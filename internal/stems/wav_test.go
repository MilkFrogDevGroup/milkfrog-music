//go:build !android && !ios

package stems

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// The WAV a stem is written as has a 44-byte header and its two channels
// interleaved, left then right.
func TestWAVInterleaves(t *testing.T) {
	frames := int64(2)
	var b bytes.Buffer
	b.Write(wavHeader(frames))
	if err := writePCM16(&b, []float32{1, -1, 0.5, -0.5}); err != nil {
		t.Fatal(err)
	}
	h := b.Bytes()
	if string(h[0:4]) != "RIFF" || string(h[8:16]) != "WAVEfmt " || string(h[36:40]) != "data" {
		t.Fatalf("header is %q", h[:44])
	}
	if got, want := binary.LittleEndian.Uint32(h[4:]), uint32(36+frames*4); got != want {
		t.Fatalf("RIFF size %d, want %d", got, want)
	}
	if got := binary.LittleEndian.Uint16(h[22:]); got != 2 {
		t.Fatalf("channels %d, want 2", got)
	}
	if got := binary.LittleEndian.Uint32(h[24:]); got != SampleRate {
		t.Fatalf("rate %d, want %d", got, SampleRate)
	}
	if got := binary.LittleEndian.Uint16(h[34:]); got != 16 {
		t.Fatalf("bits %d, want 16", got)
	}
	got := h[44:]
	want := []int16{32767, -32767, 16384, -16384}
	for i, w := range want {
		if g := int16(binary.LittleEndian.Uint16(got[i*2:])); g != w {
			t.Fatalf("sample %d is %d, want %d", i, g, w)
		}
	}
}

// Two chunks that overlap add up, their windows divided out, to what the
// whole would be: 1.0 everywhere, the first and last frames included, which
// the spike lost by ramping every edge to zero.
func TestOverlapAddsBackToOne(t *testing.T) {
	stride := SegmentFrames - Overlap
	frames := int64(stride + SegmentFrames)
	dst := make([]float32, 2*frames)
	weight := make([]float32, frames)
	chunk := make([]float32, 2*SegmentFrames)
	for i := range chunk {
		chunk[i] = 1
	}
	add := func(start int64, win []float32) {
		addWindowed(dst[2*start:], chunk, win, SegmentFrames)
		for i := range SegmentFrames {
			weight[start+int64(i)] += win[i]
		}
	}
	add(0, window(true, false))
	add(int64(stride), window(false, true))
	for i := int64(0); i < frames; i++ {
		if weight[i] == 0 {
			t.Fatalf("frame %d has no weight", i)
		}
		for ch := range 2 {
			if got := dst[2*i+int64(ch)] / weight[i]; math.Abs(float64(got)-1) > 1e-6 {
				t.Fatalf("frame %d channel %d is %f after the overlap", i, ch, got)
			}
		}
	}
}
