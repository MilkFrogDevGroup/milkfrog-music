package player

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math"
	"sync"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

// flacStream decodes a FLAC download for package audio: the lossless and
// Hi-Res streams. Its frames stand alone, borrowing nothing from those
// before, so a seek lands on the very sample: decoding from the frame that
// holds it, found by its header near where the bytes say it is.
type flacStream struct {
	dl    *download
	info  *meta.StreamInfo
	start int64 // the first frame's byte, after the metadata
	r     *bufio.Reader
	pos   int64     // the frame Read returns next
	skip  int64     // frames to drop before it, after a seek
	pend  []float32 // decoded, and not yet read: info.NChannels interleaved
	spec  *spectrum
	drop  func() // lets the download go, as the stream closes
	once  sync.Once
}

func openFLACStream(dl *download) (*flacStream, error) {
	start, err := flacDataStart(dl)
	if err != nil {
		return nil, err
	}
	from := id3Size(dl)
	st, err := flac.New(bytes.NewReader(dl.peek(from, int(start-from))))
	if err != nil {
		return nil, err
	}
	s := &flacStream{dl: dl, info: st.Info, start: start, drop: dl.Close}
	if s.info.NChannels == 0 || s.info.SampleRate == 0 {
		return nil, errors.New("flac: no stream info")
	}
	s.spec = newSpectrum(int(s.info.SampleRate), int64(s.info.NSamples))
	s.r = bufio.NewReaderSize(&downloadReader{d: dl, pos: start}, 64<<10)
	return s, nil
}

// flacDataStart returns where a FLAC file's first frame starts, after its
// ID3 tag, if any, and its metadata blocks.
func flacDataStart(dl *download) (int64, error) {
	off := id3Size(dl)
	if dl.waitFor(off+4) < off+4 || string(dl.peek(off, 4)) != "fLaC" {
		return 0, errors.New("flac: not a FLAC file")
	}
	off += 4
	for {
		if dl.waitFor(off+4) < off+4 {
			return 0, io.ErrUnexpectedEOF
		}
		h := dl.peek(off, 4)
		if len(h) < 4 {
			return 0, io.ErrUnexpectedEOF
		}
		last := h[0]&0x80 != 0
		off += 4 + (int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3]))
		if last {
			if dl.waitFor(off) < off {
				return 0, io.ErrUnexpectedEOF
			}
			return off, nil
		}
	}
}

func (s *flacStream) SampleRate() int { return int(s.info.SampleRate) }
func (s *flacStream) Channels() int   { return int(s.info.NChannels) }

func (s *flacStream) Len() int64 {
	if s.info.NSamples == 0 {
		return -1
	}
	return int64(s.info.NSamples)
}

func (s *flacStream) Err() error { return s.dl.Err() }

// parse parses the frame r is at: its header, then its samples, taking
// what the header leaves to the stream info from there.
func (s *flacStream) parse(r io.Reader) (*frame.Frame, error) {
	f, err := frame.New(r)
	if err != nil {
		return nil, err
	}
	if f.BitsPerSample == 0 {
		f.BitsPerSample = s.info.BitsPerSample
	}
	if f.SampleRate == 0 {
		f.SampleRate = s.info.SampleRate
	}
	if err := f.Parse(); err != nil {
		return nil, err
	}
	return f, nil
}

func (s *flacStream) Read(dst []float32) (int, error) {
	for len(s.pend) == 0 {
		f, err := s.parse(s.r)
		if err != nil {
			if err == io.ErrUnexpectedEOF {
				err = io.EOF
			}
			return 0, err
		}
		if err := s.decode(f); err != nil {
			return 0, err
		}
	}
	ch := int(s.info.NChannels)
	n := copy(dst[:len(dst)/ch*ch], s.pend)
	s.pend = s.pend[n:]
	s.spec.feed(s.pos, dst[:n], ch)
	s.pos += int64(n / ch)
	return n, nil
}

// decode adds a frame's samples to those pending, interleaved by channel and
// in the frame's own order, but those to skip.
func (s *flacStream) decode(f *frame.Frame) error {
	n := int64(f.BlockSize)
	from := min(s.skip, n)
	s.skip -= from
	if from == n {
		return nil
	}
	ch := int(s.info.NChannels)
	scale := float32(1 / math.Exp2(float64(f.BitsPerSample-1)))
	out, err := interleaveFLAC(f.Subframes, int(n), int(from), ch, scale, s.pend[:0])
	if err != nil {
		return err
	}
	s.pend = out
	return nil
}

// interleaveFLAC maps one frame's subframes to interleaved float32, from the
// frame's sample from through its end. It is separate from the stream so the
// 5.1 order can be checked without a real multichannel file.
func interleaveFLAC(subframes []*frame.Subframe, blockSize, from, ch int, scale float32, out []float32) ([]float32, error) {
	if ch < 1 || len(subframes) < ch {
		return nil, errors.New("flac: frame channel count does not match stream info")
	}
	if from < 0 {
		from = 0
	}
	if from > blockSize {
		from = blockSize
	}
	if cap(out) < (blockSize-from)*ch {
		out = make([]float32, 0, (blockSize-from)*ch)
	}
	out = out[:0]
	for i := from; i < blockSize; i++ {
		for c := 0; c < ch; c++ {
			samples := subframes[c].Samples
			if i >= len(samples) {
				return nil, errors.New("flac: subframe shorter than its block")
			}
			out = append(out, float32(samples[i])*scale)
		}
	}
	return out, nil
}

// SetPosition goes to frame: to the frame of FLAC holding it, then drops
// what comes before it there. It finds that frame by the secant method,
// guessing where in the bytes it is from the frames found on either side,
// until one is found less than a second before it.
func (s *flacStream) SetPosition(target int64) error {
	total := int64(s.info.NSamples)
	size := s.dl.expected()
	if size <= 0 {
		size = s.dl.waitFor(math.MaxInt64)
	}
	loOff, lo := s.start, int64(0)
	hiOff, hi := size, total
	for tries := 0; tries < 8 && target-lo > int64(s.info.SampleRate) && hi > lo; tries++ {
		guess := loOff + int64(float64(hiOff-loOff)*float64(target-lo)/float64(hi-lo))
		off, at, ok := s.frameAfter(max(guess, loOff+1), hiOff)
		if !ok {
			break
		}
		if at > target {
			hiOff, hi = off, at
		} else {
			loOff, lo = off, at
		}
	}
	s.r = bufio.NewReaderSize(&downloadReader{d: s.dl, pos: loOff}, 64<<10)
	s.pos, s.skip, s.pend = target, target-lo, s.pend[:0]
	return nil
}

// frameAfter returns where the first whole frame at or after off and
// before end starts, and the frame of sound it starts with. Bytes that
// only look like a frame's header within the audio fail its checksums.
func (s *flacStream) frameAfter(off, end int64) (int64, int64, bool) {
	w := window{dl: s.dl}
	for ; off+2 < end; off++ {
		if s.dl.waitFor(off+2) < off+2 {
			return 0, 0, false
		}
		b := w.at(off, 2)
		if len(b) < 2 || b[0] != 0xff || b[1]&0xfe != 0xf8 {
			continue
		}
		if at, ok := s.frameAt(off); ok {
			return off, at, true
		}
	}
	return 0, 0, false
}

// frameAt returns the frame of sound the frame of FLAC at off starts with,
// if a whole one is there. The decoder may panic on bytes that only
// passed the header's checksum.
func (s *flacStream) frameAt(off int64) (at int64, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	f, err := s.parse(bufio.NewReaderSize(&downloadReader{d: s.dl, pos: off}, 16<<10))
	if err != nil || f.Channels.Count() != int(s.info.NChannels) {
		return 0, false
	}
	return int64(f.SampleNumber()), true
}

func (s *flacStream) Close() error {
	s.once.Do(s.drop)
	return nil
}

func (s *flacStream) source() (*download, *spectrum) { return s.dl, s.spec }
