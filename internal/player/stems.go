//go:build !android && !ios

package player

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sync/atomic"
)

// A StemMix is a song separated into stems, played instead of the song's
// stream: the player mixes them at their gains as it reads, so a mixer can
// move them while the song plays, without opening it again.
type StemMix struct {
	TrackID int64
	Names   []string
	Paths   []string
	Rate    int   // of the stems, and of the bytes they decode to
	Frames  int64 // how long the song is

	gains []atomic.Uint64 // float64 bits: 1 is the stem as it was separated
	muted []atomic.Bool   // a stem the listener silenced
	solo  []atomic.Bool   // a stem the listener hears alone
}

// NewStemMix returns stems of the song trackID, playing at full level.
func NewStemMix(trackID int64, rate int, frames int64, names, paths []string) *StemMix {
	m := &StemMix{TrackID: trackID, Rate: rate, Frames: frames, Names: names, Paths: paths}
	m.gains = make([]atomic.Uint64, len(paths))
	m.muted = make([]atomic.Bool, len(paths))
	m.solo = make([]atomic.Bool, len(paths))
	for i := range m.gains {
		m.gains[i].Store(math.Float64bits(1))
	}
	return m
}

// SetGain sets what of stem i plays, from 0 to 1 or more.
func (m *StemMix) SetGain(i int, gain float64) {
	if i < 0 || i >= len(m.gains) {
		return
	}
	if gain < 0 || math.IsNaN(gain) {
		gain = 0
	}
	m.gains[i].Store(math.Float64bits(gain))
}

// Level returns the level the listener set for stem i, whether or not a
// mute or a solo keeps it out of the mix.
func (m *StemMix) Level(i int) float64 {
	if i < 0 || i >= len(m.gains) {
		return 0
	}
	return math.Float64frombits(m.gains[i].Load())
}

// Mute silences stem i, or lets it back into the mix, keeping its level.
func (m *StemMix) Mute(i int, mute bool) {
	if i < 0 || i >= len(m.muted) {
		return
	}
	m.muted[i].Store(mute)
}

// Muted reports whether stem i is silenced.
func (m *StemMix) Muted(i int) bool {
	return i >= 0 && i < len(m.muted) && m.muted[i].Load()
}

// Solo makes stem i play alone, or stops it doing so; more than one stem
// may be soloed at once.
func (m *StemMix) Solo(i int, solo bool) {
	if i < 0 || i >= len(m.solo) {
		return
	}
	m.solo[i].Store(solo)
}

// Soloed reports whether stem i is playing alone.
func (m *StemMix) Soloed(i int) bool {
	return i >= 0 && i < len(m.solo) && m.solo[i].Load()
}

// SoloAny reports whether a stem is soloed, which keeps every stem that is
// not out of the mix.
func (m *StemMix) SoloAny() bool {
	for i := range m.solo {
		if m.solo[i].Load() {
			return true
		}
	}
	return false
}

// Gain returns what of stem i plays: its level, or silence when it is
// muted, or when another stem is soloed and it is not.
func (m *StemMix) Gain(i int) float64 {
	if i < 0 || i >= len(m.gains) {
		return 0
	}
	if m.Muted(i) || m.SoloAny() && !m.Soloed(i) {
		return 0
	}
	return m.Level(i)
}

// SetStemMix makes m play in place of the current track's stream, or none
// with nil, and reloads the track where it is if either is about it.
func (p *Player) SetStemMix(m *StemMix) {
	old := p.stemMix.Swap(m)
	if p.track == nil || p.out == nil {
		return
	}
	if m != nil && m.TrackID == p.track.ID || old != nil && old.TrackID == p.track.ID {
		pos := p.Position()
		p.loadWith(0, 0, p.playing, pos, false)
	}
}

// StemMix returns the stems set to play, if any.
func (p *Player) StemMix() *StemMix { return p.stemMix.Load() }

// StemsPlaying reports whether what plays now is the song's stems.
func (p *Player) StemsPlaying() bool { return p.stemsPlaying.Load() }

// stemsStream reads a StemMix, mixing its stems as the player reads it.
// It has no download behind it: it is the files the stems were written to.
type stemsStream struct {
	mix    *StemMix
	rate   int
	frames int64
	pos    int64
	files  []*os.File
	wavs   []*wavReader
	raw    []byte // the last stem read, as it is in its file
}

func openStems(mix *StemMix) (stream, error) {
	if len(mix.Paths) == 0 || len(mix.Paths) != len(mix.Names) || mix.Rate <= 0 || mix.Frames <= 0 {
		return nil, errors.New("player: the stems are not a song")
	}
	s := &stemsStream{mix: mix, rate: mix.Rate, frames: mix.Frames}
	for _, path := range mix.Paths {
		f, err := os.Open(path)
		if err != nil {
			s.Close()
			return nil, err
		}
		w, err := openWAV(f)
		if err != nil {
			f.Close()
			s.Close()
			return nil, err
		}
		if w.rate != mix.Rate || w.channels != 2 || w.frames < mix.Frames {
			f.Close()
			s.Close()
			return nil, fmt.Errorf("player: %q is not a stem of %.1f s at %d Hz", path, float64(mix.Frames)/float64(mix.Rate), mix.Rate)
		}
		s.files, s.wavs = append(s.files, f), append(s.wavs, w)
	}
	return s, nil
}

func (s *stemsStream) SampleRate() int { return s.rate }
func (s *stemsStream) Channels() int   { return 2 }
func (s *stemsStream) Len() int64      { return s.frames }

func (s *stemsStream) Read(dst []float32) (int, error) {
	frames := len(dst) / 2
	if left := s.frames - s.pos; int64(frames) > left {
		frames = int(max(0, left))
	}
	if frames <= 0 {
		return 0, io.EOF
	}
	out := dst[:frames*2]
	clear(out)
	if cap(s.raw) < frames*4 {
		s.raw = make([]byte, frames*4)
	}
	buf := s.raw[:frames*4]
	read := 0
	for i, w := range s.wavs {
		n, err := w.readInto(buf, frames)
		if err != nil && err != io.EOF {
			s.pos += int64(read)
			return read * 2, err
		}
		if n > read {
			read = n
		}
		if gain := float32(s.mix.Gain(i)); gain != 0 {
			for j := range n * 2 {
				v := int16(binary.LittleEndian.Uint16(buf[j*2:]))
				out[j] += float32(v) / 32768 * gain
			}
		}
	}
	s.pos += int64(read)
	return read * 2, nil
}

func (s *stemsStream) SetPosition(frame int64) error {
	s.pos = max(0, min(frame, s.frames))
	for _, w := range s.wavs {
		w.pos = s.pos
	}
	return nil
}

func (s *stemsStream) Close() error {
	var err error
	for _, f := range s.files {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	s.files, s.wavs = nil, nil
	return err
}

// source returns nothing: the stems are no download, and no spectrum was
// measured of them.
func (s *stemsStream) source() (*download, *spectrum) { return nil, nil }
func (s *stemsStream) Err() error                     { return nil }

// wavReader decodes the 16-bit stereo WAV the stems are written as.
type wavReader struct {
	f        *os.File
	data     int64 // byte offset of the samples
	frames   int64
	rate     int
	channels int
	pos      int64 // frame read next
}

func openWAV(f *os.File) (*wavReader, error) {
	var hdr [12]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return nil, err
	}
	if string(hdr[:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return nil, errors.New("player: not a WAV")
	}
	w := &wavReader{f: f}
	var bits int
	off := int64(12)
	for {
		var ch [8]byte
		if _, err := f.ReadAt(ch[:], off); err != nil {
			return nil, err
		}
		size := int64(binary.LittleEndian.Uint32(ch[4:]))
		body := off + 8
		switch string(ch[:4]) {
		case "fmt ":
			var fmtb [16]byte
			if _, err := f.ReadAt(fmtb[:], body); err != nil {
				return nil, err
			}
			w.channels = int(binary.LittleEndian.Uint16(fmtb[2:]))
			w.rate = int(binary.LittleEndian.Uint32(fmtb[4:]))
			bits = int(binary.LittleEndian.Uint16(fmtb[14:]))
		case "data":
			w.data, w.frames = body, size/4
			if w.rate <= 0 || w.channels != 2 || bits != 16 {
				return nil, errors.New("player: a stem is not 16-bit stereo")
			}
			return w, nil
		}
		off = body + size + size%2
		if size < 0 || off > 1<<30 {
			return nil, errors.New("player: the WAV has no samples")
		}
	}
}

// readInto decodes up to frames frames at the reader's position into buf,
// which is 4 bytes a frame.
func (w *wavReader) readInto(buf []byte, frames int) (int, error) {
	n := int(min(int64(frames), w.frames-w.pos))
	if n <= 0 {
		return 0, io.EOF
	}
	nb := n * 4
	if _, err := w.f.ReadAt(buf[:nb], w.data+w.pos*4); err != nil && err != io.EOF {
		return 0, err
	}
	w.pos += int64(n)
	if w.pos >= w.frames {
		return n, io.EOF
	}
	return n, nil
}
