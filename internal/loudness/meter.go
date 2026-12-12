// Package loudness measures a complete decoded mono/stereo programme, without
// retaining its PCM. It implements the K weighting and two-stage gating of
// ITU-R BS.1770-5 / EBU Tech 3341, independently of beat/key analysis.
package loudness

import (
	"errors"
	"math"
)

const Version = 1
const floorDB = -200.0

// Result belongs to one complete audio content digest, never a song title/ID.
// Below the absolute gate there is no integrated loudness; Silent represents
// that case without putting infinity in a JSON cache.
type Result struct {
	Integrated float64 `json:"integrated_lufs"`
	TruePeak   float64 `json:"true_peak_dbtp"`
	Silent     bool    `json:"silent,omitempty"`
}

func finite(x float64) bool  { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func (r Result) Valid() bool { return finite(r.Integrated) && finite(r.TruePeak) }

// GainDB is a fixed programme gain, not a compressor or a mix-bus ceiling.
func (r Result) GainDB() float64 {
	if !r.Valid() || r.Silent {
		return 0
	}
	return min(-16-r.Integrated, -1-r.TruePeak, 12)
}
func (r Result) Gain() float64 { return math.Pow(10, r.GainDB()/20) }

type biquad struct{ b0, b1, b2, a1, a2, z1, z2 float64 }

func (b *biquad) run(x float64) float64 {
	y := b.b0*x + b.z1
	b.z1 = b.b1*x - b.a1*y + b.z2
	b.z2 = b.b2*x - b.a2*y
	return y
}

// kFilters uses the bilinear form of the BS.1770 48 kHz filters, as
// parameterized by libebur128, to preserve their response at other rates.
func kFilters(rate int) [2]biquad {
	k := math.Tan(math.Pi * 1681.974450955533 / float64(rate))
	vh := math.Pow(10, 3.999843853973347/20)
	vb := math.Pow(vh, 0.4996667741545416)
	q := 0.7071752369554196
	a := 1 + k/q + k*k
	shelf := biquad{b0: (vh + vb*k/q + k*k) / a, b1: 2 * (k*k - vh) / a, b2: (vh - vb*k/q + k*k) / a, a1: 2 * (k*k - 1) / a, a2: (1 - k/q + k*k) / a}
	k = math.Tan(math.Pi * 38.13547087602444 / float64(rate))
	q = 0.5003270373238773
	a = 1 + k/q + k*k
	// The RLB numerator is deliberately [1,-2,1], not divided by a.
	highpass := biquad{b0: 1, b1: -2, b2: 1, a1: 2 * (k*k - 1) / a, a2: (1 - k/q + k*k) / a}
	return [2]biquad{shelf, highpass}
}

// Meter keeps channel filters, a short interpolation delay and one energy
// value per 100 ms block. Left and right never cancel each other.
type Meter struct {
	channels, inChannels, hop, within, segments int
	filters                                     [][2]biquad
	energy                                      float64
	recent                                      [4]float64
	blocks                                      []float64
	peak                                        float64
	tp                                          peakMeter
	bad                                         bool
}

func New(rate, channels int) (*Meter, error) {
	if rate < 8000 || rate > 384000 || channels < 1 || channels > 8 {
		return nil, errors.New("loudness: unsupported audio format")
	}
	// A wider programme is folded to stereo before measurement; the K-weighting
	// and gating below stay a mono/stereo algorithm.
	analysis := channels
	if analysis > 2 {
		analysis = 2
	}
	m := &Meter{channels: analysis, inChannels: channels, hop: (rate + 5) / 10, filters: make([][2]biquad, analysis), tp: newPeakMeter(rate, analysis)}
	for i := range m.filters {
		m.filters[i] = kFilters(rate)
	}
	return m, nil
}

func (m *Meter) Write(pcm []float32) error {
	if len(pcm)%m.inChannels != 0 {
		return errors.New("loudness: incomplete sample frame")
	}
	for i := 0; i < len(pcm); i += m.inChannels {
		if m.inChannels > 2 {
			left, right := downmixFrame(m.inChannels, pcm[i:i+m.inChannels])
			if !m.writeSample(0, left) || !m.writeSample(1, right) {
				return errors.New("loudness: non-finite sample")
			}
		} else {
			for ch := 0; ch < m.channels; ch++ {
				if !m.writeSample(ch, float64(pcm[i+ch])) {
					return errors.New("loudness: non-finite sample")
				}
			}
		}
		m.tp.advance()
		m.within++
		if m.within == m.hop {
			m.recent[m.segments%4] = m.energy
			m.segments++
			if m.segments >= 4 {
				sum := 0.0
				for _, v := range m.recent {
					sum += v
				}
				m.blocks = append(m.blocks, sum/float64(4*m.hop))
			}
			m.within, m.energy = 0, 0
		}
	}
	return nil
}

// writeSample runs one analysis sample through the unchanged K-weighting and
// peak path, reporting false for a non-finite value.
func (m *Meter) writeSample(ch int, x float64) bool {
	if !finite(x) {
		m.bad = true
		return false
	}
	m.peak = max(m.peak, math.Abs(x), m.tp.sample(ch, x))
	f := &m.filters[ch]
	y := f[1].run(f[0].run(x))
	m.energy += y * y
	return true
}

// Finish must only be called after the caller has verified a complete EOF.
func (m *Meter) Finish() (Result, error) {
	if m.bad || len(m.blocks) == 0 {
		return Result{}, errors.New("loudness: incomplete programme")
	}
	// Drain the interpolation delay; no artificial silence enters the gates.
	for i := 0; i < m.tp.taps; i++ {
		for ch := 0; ch < m.channels; ch++ {
			m.peak = max(m.peak, m.tp.sample(ch, 0))
		}
		m.tp.advance()
	}
	r := Result{Integrated: floorDB, TruePeak: floorDB, Silent: true}
	if m.peak > 0 {
		r.TruePeak = 20 * math.Log10(m.peak)
	}
	absolute := math.Pow(10, (-70+0.691)/10)
	sum, n := 0.0, 0
	for _, e := range m.blocks {
		if e >= absolute {
			sum += e
			n++
		}
	}
	if n > 0 {
		gate := max(absolute, sum/float64(n)*0.1)
		sum, n = 0, 0
		for _, e := range m.blocks {
			if e >= gate {
				sum += e
				n++
			}
		}
		if n > 0 {
			r.Integrated = -0.691 + 10*math.Log10(sum/float64(n))
			r.Silent = false
		}
	}
	if !r.Valid() {
		return Result{}, errors.New("loudness: non-finite measurement")
	}
	return r, nil
}
