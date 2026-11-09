package analysis

import (
	"math"
	"math/cmplx"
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

// features measures the song's spectrum, frame by frame.
func features(mono []float32, rate int) spectral {
	x, rate := downsample(mono, rate)
	s := spectral{rate: rate, fps: float64(rate) / hopSize}
	if len(x) < frameSize {
		return s
	}
	// Half a frame of silence on either side, so that each frame is heard
	// around its middle: frame i is the song at i/hop a second, and an
	// onset at the very start is not lost off the edge.
	x = append(make([]float32, frameSize/2, len(x)+frameSize), x...)
	x = append(x, make([]float32, frameSize/2)...)
	n := 1 + (len(x)-frameSize)/hopSize
	s.flux = make([]float32, n)
	s.low = make([]float32, n)

	window := make([]float64, frameSize)
	for i := range window {
		window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(frameSize-1))
	}
	buf := make([]complex128, frameSize)
	prev := make([]float64, frameSize/2+1)
	mag := make([]float64, frameSize/2+1)
	binHz := float64(rate) / frameSize

	for i := range n {
		off := i * hopSize
		for k := range frameSize {
			buf[k] = complex(float64(x[off+k])*window[k], 0)
		}
		fft(buf)
		var flux, low float64
		for k := 0; k <= frameSize/2; k++ {
			m := cmplx.Abs(buf[k])
			mag[k] = m
			// Change heard as loudness: what grew, not what shrank.
			if d := math.Log1p(10*m) - math.Log1p(10*prev[k]); d > 0 {
				flux += d
			}
			if hz := float64(k) * binHz; hz < 150 {
				low += m * m
			}
		}
		copy(prev, mag)
		s.flux[i] = float32(flux / float64(frameSize/2+1))
		s.low[i] = float32(low)
		// Notes, from the bins a listener hears as pitch, weighed by
		// their energy.
		for k := 1; k <= frameSize/2; k++ {
			hz := float64(k) * binHz
			if hz < 55 || hz > 2000 {
				continue
			}
			pc := pitchClass(hz)
			s.chroma[pc] += mag[k] * mag[k]
		}
	}
	return s
}

// pitchClass returns the note a frequency is, 0 for C.
func pitchClass(hz float64) int {
	midi := 69 + 12*math.Log2(hz/440)
	pc := int(math.Round(midi)) % 12
	if pc < 0 {
		pc += 12
	}
	return pc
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

// fft transforms x in place; len(x) is a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*wk
				x[start+k], x[start+k+size/2] = a+b, a-b
				wk *= w
			}
		}
	}
}
