//go:build windows || (darwin && !ios) || (linux && !android)

package player

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/tphakala/go-m4a/aacm4a"
)

const supportsM4A = true

// Desktop uses the same file and playback contracts as Android, but decodes
// the DASH container and AAC-LC in Go, even in CGO_ENABLED=0 builds.
type desktopM4AStream struct {
	dl          *download
	decoder     *aacm4a.Decoder
	rate, input int
	frames, pos int64
	spec        *spectrum
	pcm         []byte
	pending     []byte
	drop        func()
	closed      sync.Once
	errMu       sync.Mutex
	decodeErr   error
}

func openM4AStream(d *download, shared bool) (stream, error) {
	d.mu.Lock()
	f, size, complete := d.file, d.n, d.done && d.err == nil
	d.mu.Unlock()
	if f == nil || !complete {
		return nil, errors.New("player: AAC needs a complete local file")
	}
	// Each decoder gets a private cursor, not a Seek on the shared *os.File.
	s, err := newDesktopM4A(f, size)
	if err != nil {
		return nil, err
	}
	s.dl, s.drop = d, d.Close
	if shared {
		s.drop = d.release
	} else {
		s.enableSpectrum()
	}
	return s, nil
}

func checkDesktopM4A(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	_, err = newDesktopM4A(f, info.Size())
	return err
}

func newDesktopM4A(f io.ReaderAt, size int64) (*desktopM4AStream, error) {
	dec, info, err := aacm4a.NewSeekableDecoder(io.NewSectionReader(f, 0, size))
	if err != nil {
		return nil, err
	}
	if info.SampleRate <= 0 || info.Channels < 1 || info.Channels > 8 || info.Duration <= 0 || info.StartOffset != 0 {
		return nil, errors.New("player: unsupported AAC output timeline")
	}
	rate := int64(info.SampleRate)
	// Duration is floored to nanoseconds. Round up to the presentation sample
	// count (not to the decoded length, which includes AAC priming and padding).
	frames := int64(info.Duration/time.Second)*rate + (int64(info.Duration%time.Second)*rate+int64(time.Second)-1)/int64(time.Second)
	// Some DASH muxers round the presentation timeline to milliseconds.
	// Never expose samples beyond the end of the encoded stream.
	available := int64(info.FrameCount)*1024 - int64(info.EncoderDelay)
	if frames > available && frames-available <= rate/1000 {
		frames = available
	}
	if frames <= 0 || frames > available {
		return nil, errors.New("player: invalid AAC presentation length")
	}
	s := &desktopM4AStream{decoder: dec, rate: info.SampleRate, input: info.Channels, frames: frames,
		pcm: make([]byte, 4096*info.Channels)}
	if err := s.SetPosition(0); err != nil {
		return nil, err
	}
	// Reject files that have timing metadata but don't decode before caching or
	// selecting the source. Keep the block for the first Read.
	if err := s.fill(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *desktopM4AStream) SampleRate() int                { return s.rate }
func (s *desktopM4AStream) Channels() int                  { return s.input }
func (s *desktopM4AStream) Len() int64                     { return s.frames }
func (s *desktopM4AStream) declaredFrames() int64          { return s.frames }
func (s *desktopM4AStream) source() (*download, *spectrum) { return s.dl, s.spec }
func (s *desktopM4AStream) enableSpectrum()                { s.spec = newSpectrum(s.rate, s.frames) }

func (s *desktopM4AStream) Err() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.decodeErr
}

func (s *desktopM4AStream) fill() error {
	n, err := s.decoder.Read(s.pcm[:])
	if err == io.EOF {
		// We only fill while inside the declared presentation window.
		err = io.ErrUnexpectedEOF
	}
	if err == nil && (n == 0 || n%(2*s.input) != 0) {
		err = errors.New("player: invalid AAC PCM block")
	}
	if err != nil {
		s.errMu.Lock()
		s.decodeErr = err
		s.errMu.Unlock()
		return err
	}
	s.pending = s.pcm[:n]
	return nil
}

func (s *desktopM4AStream) Read(dst []float32) (int, error) {
	ch := s.input
	if len(dst) < ch {
		return 0, nil
	}
	if s.pos >= s.frames {
		return 0, io.EOF
	}
	if len(s.pending) == 0 {
		if err := s.fill(); err != nil {
			return 0, err
		}
	}
	stride := 2 * ch
	frames := int(min(int64(min(len(dst)/ch, len(s.pending)/stride)), s.frames-s.pos))
	for i := range frames {
		p := s.pending[i*stride:]
		for c := 0; c < ch; c++ {
			dst[i*ch+c] = float32(int16(binary.LittleEndian.Uint16(p[c*2:]))) / 32768
		}
	}
	s.pending = s.pending[frames*stride:]
	s.spec.feed(s.pos, dst[:frames*ch], ch)
	s.pos += int64(frames)
	return frames * ch, nil
}

func (s *desktopM4AStream) SetPosition(frame int64) error {
	frame = min(max(frame, 0), s.frames)
	if frame < s.frames {
		rate := int64(s.rate)
		at := time.Duration(frame/rate)*time.Second + time.Duration(frame%rate)*time.Second/time.Duration(rate)
		if err := s.decoder.SeekTime(at); err != nil {
			return err
		}
	}
	s.pos, s.pending = frame, nil
	s.errMu.Lock()
	s.decodeErr = nil
	s.errMu.Unlock()
	return nil
}

func (s *desktopM4AStream) Close() error {
	s.closed.Do(s.drop)
	return nil
}
