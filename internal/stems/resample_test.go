//go:build !android && !ios

package stems

import (
	"math"
	"testing"
)

// A resampler keeps a second of audio a second, at any input rate, and the
// pitch of what is in it.
func TestResample(t *testing.T) {
	for _, rate := range []int{48000, 96000, 22050} {
		const seconds = 1
		in := make([]float32, 2*rate*seconds)
		for i := range rate * seconds {
			v := float32(math.Sin(2 * math.Pi * 1000 * float64(i) / float64(rate)))
			in[2*i], in[2*i+1] = v, v
		}
		r := newResampler(rate)
		var out []float32
		// Chunks that do not divide the rate: the seams must not matter.
		for i := 0; i < len(in)/2; i += 997 {
			end := min(i+997, len(in)/2)
			out = r.push(out, in[2*i:2*end])
		}
		out = r.finish(out)
		if got, want := len(out)/2, SampleRate*seconds; got != want {
			t.Fatalf("%d Hz: %d frames, want %d", rate, got, want)
		}
		at1k := goertzel(out, 1000)
		if p := goertzel(out, 500); at1k < 100*p {
			t.Fatalf("%d Hz: 1kHz is not the tone: %g against %g at 500Hz", rate, at1k, p)
		}
		if p := goertzel(out, 2000); at1k < 100*p {
			t.Fatalf("%d Hz: 1kHz is not the tone: %g against %g at 2kHz", rate, at1k, p)
		}
	}
}

// Downsampling drops what it cannot hear: a 30kHz tone becomes near silence
// rather than aliasing back into the band.
func TestResampleAlias(t *testing.T) {
	const rate = 96000
	in := make([]float32, 2*rate)
	for i := range rate {
		v := float32(0.5 * math.Sin(2*math.Pi*30000*float64(i)/rate))
		in[2*i], in[2*i+1] = v, v
	}
	r := newResampler(rate)
	out := r.finish(r.push(nil, in))
	var sum float64
	for i := 0; i < len(out); i += 2 {
		sum += float64(out[i] * out[i])
	}
	if rms := math.Sqrt(sum / float64(len(out)/2)); rms > 0.01 {
		t.Fatalf("30kHz came through at %g RMS", rms)
	}
}

// goertzel is the power of s's left channel at freq.
func goertzel(s []float32, freq float64) float64 {
	c := 2 * math.Cos(2*math.Pi*freq/SampleRate)
	var s1, s2 float64
	for i := 0; i < len(s); i += 2 {
		x := float64(s[i]) + c*s1 - s2
		s2, s1 = s1, x
	}
	return s1*s1 + s2*s2 - c*s1*s2
}
