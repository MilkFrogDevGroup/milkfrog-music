package player

import (
	"math"
	"sync/atomic"
	"testing"

	"github.com/mewkiz/flac/frame"

	"milkfrog-music/internal/effects"
)

// pointerSource records the buffer its Read is given, to prove the stereo
// bypass reads straight into the caller's block.
type pointerSource struct {
	bufSource
	got *float32
}

func (s *pointerSource) Read(dst []float32) (int, error) {
	if len(dst) > 0 {
		s.got = &dst[0]
	}
	return s.bufSource.Read(dst)
}

// A transparent stereo chain is zero-copy: the source reads the caller's
// buffer itself, not a scratch block that is copied afterwards.
func TestFXStereoBypassIsZeroCopy(t *testing.T) {
	src := &pointerSource{bufSource: bufSource{data: make([]float32, 2048), ch: 2, rate: 48000}}
	f, _ := fxWithChain(src, effects.Chain{})
	dst := make([]float32, 1024)
	if _, err := f.Read(dst); err != nil {
		t.Fatal(err)
	}
	if src.got != &dst[0] {
		t.Fatal("stereo bypass read into a scratch buffer")
	}
}

// The downmix table keeps front left and right at unity, center and surrounds
// at 1/√2, and drops LFE.
func TestDownmixCoefficients(t *testing.T) {
	if got := downmixGains[roleFrontLeft]; got != (downmixGain{left: 1, right: 0}) {
		t.Fatalf("front left = %+v", got)
	}
	if got := downmixGains[roleFrontRight]; got != (downmixGain{left: 0, right: 1}) {
		t.Fatalf("front right = %+v", got)
	}
	for _, role := range []downmixRole{roleCenter, roleBackCenter} {
		g := downmixGains[role]
		if math.Abs(g.left-math.Sqrt2/2) > 1e-15 || math.Abs(g.right-math.Sqrt2/2) > 1e-15 {
			t.Fatalf("role %d = %+v, want 1/√2 into both", role, g)
		}
	}
	for _, role := range []downmixRole{roleBackLeft, roleSideLeft} {
		g := downmixGains[role]
		if math.Abs(g.left-math.Sqrt2/2) > 1e-15 || g.right != 0 {
			t.Fatalf("role %d = %+v, want 1/√2 into left only", role, g)
		}
	}
	for _, role := range []downmixRole{roleBackRight, roleSideRight} {
		g := downmixGains[role]
		if math.Abs(g.right-math.Sqrt2/2) > 1e-15 || g.left != 0 {
			t.Fatalf("role %d = %+v, want 1/√2 into right only", role, g)
		}
	}
	if got := downmixGains[roleLFE]; got.left != 0 || got.right != 0 {
		t.Fatalf("LFE = %+v, want dropped", got)
	}
	want51 := [...]downmixRole{roleFrontLeft, roleFrontRight, roleCenter, roleLFE, roleBackLeft, roleBackRight}
	for i, want := range want51 {
		if downmixLayouts[6][i] != want {
			t.Fatalf("5.1 layout = %v, want FL/FR/FC/LFE/BL/BR", downmixLayouts[6])
		}
	}
}

// A 5.1 block folds center and surrounds in at 1/√2 while LFE contributes
// nothing, and every output sample stays finite.
func TestFXDownmixSixChannels(t *testing.T) {
	const frames = 256
	makeData := func(lfe float32) []float32 {
		data := make([]float32, frames*6)
		for i := 0; i < frames; i++ {
			t := float64(i) / 48000
			data[i*6+0] = float32(0.10 * math.Sin(2*math.Pi*110*t)) // FL
			data[i*6+1] = float32(0.20 * math.Sin(2*math.Pi*220*t)) // FR
			data[i*6+2] = float32(0.30 * math.Sin(2*math.Pi*440*t)) // FC
			data[i*6+3] = lfe                                       // LFE
			data[i*6+4] = float32(0.40 * math.Sin(2*math.Pi*550*t)) // BL
			data[i*6+5] = float32(0.50 * math.Sin(2*math.Pi*660*t)) // BR
		}
		return data
	}

	read := func(data []float32) []float32 {
		f, _ := fxWithChain(&bufSource{data: data, ch: 6, rate: 48000}, effects.Chain{})
		if f.Channels() != 2 {
			t.Fatalf("channels = %d, want 2", f.Channels())
		}
		return drain(f)
	}
	quietData, loudData := makeData(0), makeData(1000)
	quietLFE, loudLFE := read(quietData), read(loudData)
	if len(quietLFE) != frames*2 {
		t.Fatalf("read %d samples, want %d", len(quietLFE), frames*2)
	}
	peak := 0.0
	for i := 0; i < frames; i++ {
		fl := float64(quietData[i*6+0])
		fr := float64(quietData[i*6+1])
		fc := float64(quietData[i*6+2])
		bl := float64(quietData[i*6+4])
		br := float64(quietData[i*6+5])
		wantL := fl + math.Sqrt2/2*(fc+bl)
		wantR := fr + math.Sqrt2/2*(fc+br)
		if L := float64(quietLFE[i*2]); math.Abs(L-wantL) > 1e-6 {
			t.Fatalf("frame %d left = %v, want %v", i, L, wantL)
		}
		if R := float64(quietLFE[i*2+1]); math.Abs(R-wantR) > 1e-6 {
			t.Fatalf("frame %d right = %v, want %v", i, R, wantR)
		}
		peak = max(peak, math.Abs(float64(quietLFE[i*2])), math.Abs(float64(quietLFE[i*2+1])))
	}
	if math.IsNaN(peak) || math.IsInf(peak, 0) || peak > 4 {
		t.Fatalf("output peak = %v, want a finite bound", peak)
	}
	for i := range quietLFE {
		if quietLFE[i] != loudLFE[i] {
			t.Fatalf("LFE changed sample %d: %v vs %v", i, quietLFE[i], loudLFE[i])
		}
	}
}

// Turning headphone virtualization on after a 5.1 downmix feeds the left
// impulse into the delayed right channel; off, the right stays silent.
func TestFXDownmixHeadphoneVirtualization(t *testing.T) {
	const frames = 256
	data := make([]float32, frames*6)
	data[10*6] = 1 // an impulse in front left
	var on atomic.Bool
	read := func() []float32 {
		var chain atomic.Pointer[effects.Chain]
		chain.Store(&effects.Chain{})
		f := newFXStageWithHeadphone(&bufSource{data: append([]float32(nil), data...), ch: 6, rate: 48000}, &chain, &on)
		return drain(f)
	}
	dry := read()
	on.Store(true)
	wet := read()
	if len(dry) != frames*2 || len(wet) != frames*2 {
		t.Fatalf("lengths %d and %d, want %d", len(dry), len(wet), frames*2)
	}
	var dryRight, wetRight float64
	for i := 0; i < frames; i++ {
		dryRight = max(dryRight, math.Abs(float64(dry[i*2+1])))
		wetRight = max(wetRight, math.Abs(float64(wet[i*2+1])))
	}
	if dryRight != 0 {
		t.Fatalf("virtualization off leaked %v into the right channel", dryRight)
	}
	if wetRight == 0 {
		t.Fatal("virtualization on did not crossfeed into the right channel")
	}
}

// The 5.1 FLAC subframe order is interleaved as FL/FR/FC/LFE/BL/BR, and a seek
// skip drops whole frames at the front.
func TestFLACSubframeInterleave(t *testing.T) {
	var subframes []*frame.Subframe
	for c := 1; c <= 6; c++ {
		subframes = append(subframes, &frame.Subframe{Samples: []int32{int32(c), int32(c * 10)}})
	}
	got, err := interleaveFLAC(subframes, 2, 0, 6, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []float32{1, 2, 3, 4, 5, 6, 10, 20, 30, 40, 50, 60}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sample %d = %v, want %v", i, got[i], want[i])
		}
	}
	got, err = interleaveFLAC(subframes, 2, 1, 6, 1, got)
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range []float32{10, 20, 30, 40, 50, 60} {
		if got[i] != v {
			t.Fatalf("skipped sample %d = %v, want %v", i, got[i], v)
		}
	}
	if _, err := interleaveFLAC(subframes, 2, 0, 8, 1, nil); err == nil {
		t.Fatal("accepted fewer subframes than channels")
	}
}
