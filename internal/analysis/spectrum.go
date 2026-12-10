package analysis

import (
	"math"

	"github.com/cwbudde/algo-dsp/measure/music/chroma"
	feat "github.com/cwbudde/algo-dsp/measure/music/features"
)

// The analysis listens at a lower rate than the song plays: 11 kHz is
// enough for beats and for pitch, and a quarter of the work.
const (
	analysisRate = 11025
	frameSize    = 1024
	hopSize      = 256
)

// A spectral is what the song's spectrum says over time: how much it
// changes from frame to frame, how much of it is low, and which notes it
// holds.
type spectral struct {
	rate   int
	fps    float64 // frames a second
	flux   []float32
	low    []float32
	chroma [12]float64
}

// features measures the song's spectrum, frame by frame: where it changes,
// which the library hears as spectral flux, and how much of it is low, for
// the kick a bar starts on. What it holds is heard as chroma, through a
// constant-Q transform that puts a bin on every semitone instead of on the
// bins the FFT happens to give.
func features(mono []float32, rate int) spectral {
	x, rate := downsample(mono, rate)
	s := spectral{rate: rate, fps: float64(rate) / hopSize}
	if len(x) < frameSize {
		return s
	}
	f, err := feat.Extract([][]float64{f64s(x)}, feat.Config{
		SampleRate: float64(rate),
		FFTSize:    frameSize,
		Hop:        hopSize,
		BandEdges:  []float64{40, 150}, // the kick under the beat
	})
	if err != nil || len(f.Flux) == 0 || len(f.Bands) == 0 {
		return s
	}
	s.flux = float32s(f.Flux)
	s.low = float32s(f.Bands[0])
	s.chroma = chromaOf(x, rate)
	return s
}

// chromaOf pools the song's notes into one chroma, for the key it is in.
// The constant-Q transform puts a bin on every semitone of what is heard,
// so a low note counts as the note it is and not as the bins around it.
func chromaOf(x []float32, rate int) [12]float64 {
	var out [12]float64
	f, _, err := chroma.Compute(f64s(x), float64(rate))
	if err != nil {
		return out
	}
	for pc := range out {
		for _, v := range f[pc] {
			out[pc] += v
		}
	}
	return out
}

// f64s is the signal as the library reads it.
func f64s(x []float32) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = float64(v)
	}
	return out
}

// float32s is the signal as this package reads it.
func float32s(x []float64) []float32 {
	out := make([]float32, len(x))
	for i, v := range x {
		out[i] = float32(v)
	}
	return out
}

// A Downsampler brings a song to the rate the analysis hears at, a chunk
// at a time, so that a song of minutes is never held at its own rate: low
// enough that what is kept is not aliased, and a quarter of the work.
type Downsampler struct {
	outRate int
	k       int // samples in to one out
	alpha   float64
	y1, y2  float64
	pos     int
	out     []float32
}

// NewDownsampler returns a downsampler of mono samples at rate.
func NewDownsampler(rate int) *Downsampler {
	d := &Downsampler{outRate: rate}
	if rate > analysisRate {
		d.k = rate / analysisRate
		d.outRate = rate / d.k
		// Two one-pole low passes at 4.5 kHz, well under half of what is
		// kept.
		d.alpha = 1 - math.Exp(-2*math.Pi*4500/float64(rate))
	}
	return d
}

// Write adds mono samples at the rate it was made for.
func (d *Downsampler) Write(mono []float32) {
	if d.k <= 1 {
		d.out = append(d.out, mono...)
		return
	}
	for _, v := range mono {
		d.y1 += d.alpha * (float64(v) - d.y1)
		d.y2 += d.alpha * (d.y1 - d.y2)
		if d.pos++; d.pos == d.k {
			d.pos = 0
			d.out = append(d.out, float32(d.y2))
		}
	}
}

// Mono returns what was written, downsampled.
func (d *Downsampler) Mono() []float32 { return d.out }

// Rate is the rate Mono is at.
func (d *Downsampler) Rate() int { return d.outRate }

// downsample brings the song to the analysis rate, low enough that what is
// left is not aliased, and returns the rate it is at.
func downsample(x []float32, rate int) ([]float32, int) {
	if rate <= analysisRate {
		return x, rate
	}
	d := NewDownsampler(rate)
	d.Write(x)
	return d.Mono(), d.Rate()
}
