//go:build !android && !ios

package player

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// The stems play as one stream at their gains, and a seek lands the mix
// where the song is.
func TestStemsStreamMixesGains(t *testing.T) {
	dir := t.TempDir()
	const (
		rate   = 44100
		frames = 8
	)
	// One stem says 0.5/0.25, the other 0.1/0.2, every frame.
	var a, b [][2]float32
	for range frames {
		a = append(a, [2]float32{0.5, 0.25})
		b = append(b, [2]float32{0.1, 0.2})
	}
	pathA := filepath.Join(dir, "a.wav")
	pathB := filepath.Join(dir, "b.wav")
	writeStemWAV(t, pathA, rate, a)
	writeStemWAV(t, pathB, rate, b)

	mix := NewStemMix(7, rate, frames, []string{"甲", "乙"}, []string{pathA, pathB})
	mix.SetGain(0, 1)
	mix.SetGain(1, 0.5)
	s, err := openStems(mix)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	dst := make([]float32, 4*2)
	n, err := s.Read(dst)
	if err != nil || n != 4*2 {
		t.Fatalf("read %d frames, err %v; want 4 frames", n/2, err)
	}
	want := [2]float32{0.5 + 0.05, 0.25 + 0.1}
	for i := range 4 {
		if math.Abs(float64(dst[2*i]-want[0])) > 1e-4 || math.Abs(float64(dst[2*i+1]-want[1])) > 1e-4 {
			t.Fatalf("frame %d is %v; want %v", i, dst[2*i:2*i+2], want)
		}
	}

	// A gain moved while it plays is heard at once.
	mix.SetGain(0, 0)
	s.SetPosition(6)
	n, _ = s.Read(dst[:2*2])
	if n != 2*2 {
		t.Fatalf("read %d frames after the seek; want 2", n/2)
	}
	if math.Abs(float64(dst[0]-0.05)) > 1e-4 || math.Abs(float64(dst[1]-0.1)) > 1e-4 {
		t.Fatalf("the mix after the seek is %v; want the second stem alone", dst[:2])
	}
}

// writeStemWAV writes frames as the 16-bit stereo WAV the separation makes.
func writeStemWAV(t *testing.T, path string, rate int, frames [][2]float32) {
	t.Helper()
	b := make([]byte, 44+len(frames)*4)
	data := uint32(len(frames) * 4)
	copy(b[0:], "RIFF")
	binary.LittleEndian.PutUint32(b[4:], 36+data)
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*4))
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], data)
	for i, f := range frames {
		binary.LittleEndian.PutUint16(b[44+i*4:], uint16(int16(math.Round(float64(f[0])*32767))))
		binary.LittleEndian.PutUint16(b[44+i*4+2:], uint16(int16(math.Round(float64(f[1])*32767))))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A mute silences a stem without losing its level, and a solo leaves only
// the soloed stems in the mix.
func TestStemsMuteAndSolo(t *testing.T) {
	dir := t.TempDir()
	const (
		rate   = 44100
		frames = 4
	)
	var f [][2]float32
	for range frames {
		f = append(f, [2]float32{0.25, 0.25})
	}
	pa, pb := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	writeStemWAV(t, pa, rate, f)
	writeStemWAV(t, pb, rate, f)
	mix := NewStemMix(1, rate, frames, []string{"甲", "乙"}, []string{pa, pb})

	mix.Mute(0, true)
	if g := mix.Gain(0); g != 0 {
		t.Fatalf("a muted stem plays at %v", g)
	}
	if g := mix.Level(0); g != 1 {
		t.Fatalf("muting lost the level: %v", g)
	}
	mix.Mute(0, false)
	if g := mix.Gain(1); g != 1 {
		t.Fatalf("unmuting left the other stem at %v", g)
	}

	mix.Solo(1, true)
	if g := mix.Gain(0); g != 0 || mix.Gain(1) != 1 {
		t.Fatalf("a solo left the mix at %v and %v", mix.Gain(0), mix.Gain(1))
	}
	mix.SetGain(1, 0.5)
	if g := mix.Gain(1); g != 0.5 {
		t.Fatalf("the soloed stem lost its level: %v", g)
	}
	mix.Solo(1, false)
	if g := mix.Gain(0); g != 1 {
		t.Fatalf("dropping the solo did not return the other stem: %v", g)
	}
}
