package player

import (
	"math"
	"sync"
	"sync/atomic"

	algofft "github.com/cwbudde/algo-fft"
)

const (
	// SpectrumBands is the number of log-spaced bins the UI draws.
	SpectrumBands = 64
	// spectrumFFTSize is about 43 ms at 48 kHz: long enough to resolve bass
	// without making the display feel late.
	spectrumFFTSize = 2048
	// spectrumMinHz and spectrumMaxHz are the EQ curve's frequency axis.
	spectrumMinHz = 20.0
	spectrumMaxHz = 20000.0
	// spectrumFloorDB is where a band stops falling: -90 dB is silence.
	spectrumFloorDB = -90.0
	// spectrumRefreshMS is how often the audio thread may transform the ring.
	spectrumRefreshMS = 40
	// spectrumDefaultRate is used before a source hands over its real rate.
	spectrumDefaultRate = 48000
)

// Spectrum is one display frame of what plays: log-spaced bands already
// normalized to 0..1, the rate they were measured at, and whether a frame has
// been computed since the collector was enabled or cleared.
type Spectrum struct {
	Bands      [SpectrumBands]float32
	SampleRate float64
	Valid      bool
}

// Spectrum returns the latest display frame, or an invalid one while spectrum
// capture is off or nothing has played yet.
func (p *Player) Spectrum() Spectrum {
	if c := p.spectrum.Load(); c != nil {
		return c.snapshot()
	}
	return Spectrum{}
}

// SetSpectrumEnabled turns capture on for a visible EQ page and off when it
// leaves. Turning it off drops the collector, so the audio path only pays two
// atomic loads, and no ring buffer or FFT work remains active.
func (p *Player) SetSpectrumEnabled(on bool) {
	if !on {
		p.spectrum.Store(nil)
		return
	}
	if p.spectrum.Load() != nil {
		return
	}
	c := newSpectrumCollector()
	if c == nil {
		return
	}
	p.spectrum.Store(c)
	p.clearSpectrum()
}

// clearSpectrum drops the last frame and the samples behind it, so a seek, a
// new song or a stop never leaves the previous position's curve on screen.
func (p *Player) clearSpectrum() {
	if c := p.spectrum.Load(); c != nil {
		c.clear()
	}
}

// spectrumCollector owns the ring, window, FFT plan and published frame. Its
// mutex serializes the audio thread's writes with lifecycle clears; the UI
// never takes it, reading the published atomics instead.
type spectrumCollector struct {
	plan      *algofft.PlanReal[float32, complex64]
	mu        sync.Mutex
	ring      [spectrumFFTSize]float32
	window    [spectrumFFTSize]float32
	fftOut    [spectrumFFTSize/2 + 1]complex64
	hann      [spectrumFFTSize]float32
	windowSum float32
	bands     [SpectrumBands]float32
	bandLo    [SpectrumBands]int
	bandHi    [SpectrumBands]int
	rate      int
	every     int
	pos       int
	filled    int
	since     int
	published spectrumPublished
}

// spectrumPublished is the seqlock snapshot. Every field is atomic, so the race
// detector sees no shared plain memory; the odd/even sequence makes the 64
// bands and metadata one coherent frame for the UI.
type spectrumPublished struct {
	seq   atomic.Uint64
	valid atomic.Bool
	rate  atomic.Uint64
	bands [SpectrumBands]atomic.Uint32
}

func newSpectrumCollector() *spectrumCollector {
	plan, err := algofft.NewPlanReal32(spectrumFFTSize)
	if err != nil {
		return nil
	}
	c := &spectrumCollector{plan: plan, rate: spectrumDefaultRate, every: spectrumDefaultRate * spectrumRefreshMS / 1000}
	for i := range c.hann {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(spectrumFFTSize-1))
		c.hann[i] = float32(w)
		c.windowSum += float32(w)
	}
	c.setRateLocked(spectrumDefaultRate)
	return c
}

// add mixes a block to mono and appends it to the ring. It computes at most
// once per spectrumRefreshMS, counted in sample frames so a test has no wall
// clock and a 44.1 kHz song keeps the same cadence as a 48 kHz one.
func (c *spectrumCollector) add(buf []float32, ch, rate int) {
	if ch <= 0 || len(buf) < ch {
		return
	}
	if rate <= 0 {
		rate = spectrumDefaultRate
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if rate != c.rate {
		c.setRateLocked(rate)
	}
	frames := len(buf) / ch
	mask := spectrumFFTSize - 1
	for i := 0; i < frames; i++ {
		base := i * ch
		var sum float32
		for j := 0; j < ch; j++ {
			sum += buf[base+j]
		}
		c.ring[c.pos] = sum / float32(ch)
		c.pos = (c.pos + 1) & mask
	}
	c.filled = min(spectrumFFTSize, c.filled+frames)
	c.since += frames
	if c.filled == spectrumFFTSize && c.since >= c.every {
		c.computeLocked()
		c.since = 0
	}
}

func (c *spectrumCollector) setRateLocked(rate int) {
	c.rate = rate
	c.every = max(1, rate*spectrumRefreshMS/1000)
	c.pos, c.filled, c.since = 0, 0, 0
	c.ring = [spectrumFFTSize]float32{}
	c.bands = [SpectrumBands]float32{}
	c.buildBandsLocked()
	c.publishInvalidLocked()
}

// buildBandsLocked maps the 64 log edges to inclusive FFT-bin ranges. A band
// narrower than one bin shares the nearest bin, so the low end never goes
// blank just because 20 Hz is below the first bin.
func (c *spectrumCollector) buildBandsLocked() {
	const ratio = spectrumMaxHz / spectrumMinHz
	binHz := float64(c.rate) / float64(spectrumFFTSize)
	nyquist := spectrumFFTSize / 2
	for i := 0; i < SpectrumBands; i++ {
		loHz := spectrumMinHz * math.Pow(ratio, float64(i)/SpectrumBands)
		hiHz := spectrumMinHz * math.Pow(ratio, float64(i+1)/SpectrumBands)
		lo := max(1, int(math.Ceil(loHz/binHz)))
		hi := int(math.Ceil(hiHz/binHz)) - 1
		if lo > nyquist {
			lo, hi = nyquist, nyquist
		} else if hi < lo {
			k := max(1, min(nyquist, int(math.Round(math.Sqrt(loHz*hiHz)/binHz))))
			lo, hi = k, k
		}
		c.bandLo[i], c.bandHi[i] = lo, min(hi, nyquist)
	}
}

func (c *spectrumCollector) computeLocked() {
	for i := 0; i < spectrumFFTSize; i++ {
		c.window[i] = c.ring[(c.pos+i)&(spectrumFFTSize-1)] * c.hann[i]
	}
	if err := c.plan.Forward(c.fftOut[:], c.window[:]); err != nil {
		return
	}
	scale := 2 / float64(c.windowSum)
	for b := 0; b < SpectrumBands; b++ {
		best := 0.0
		for k := c.bandLo[b]; k <= c.bandHi[b]; k++ {
			x := c.fftOut[k]
			amp := math.Hypot(float64(real(x)), float64(imag(x))) * scale
			db := spectrumFloorDB
			if amp > 0 {
				db = 20 * math.Log10(amp)
			}
			norm := (min(0, max(spectrumFloorDB, db)) - spectrumFloorDB) / -spectrumFloorDB
			best = max(best, norm)
		}
		c.bands[b] = float32(best)
	}
	c.publishLocked()
}

func (c *spectrumCollector) publishLocked() {
	c.published.seq.Add(1)
	for i, v := range c.bands {
		c.published.bands[i].Store(math.Float32bits(v))
	}
	c.published.rate.Store(math.Float64bits(float64(c.rate)))
	c.published.valid.Store(true)
	c.published.seq.Add(1)
}

func (c *spectrumCollector) publishInvalidLocked() {
	c.published.seq.Add(1)
	for i := range c.published.bands {
		c.published.bands[i].Store(0)
	}
	c.published.rate.Store(math.Float64bits(float64(c.rate)))
	c.published.valid.Store(false)
	c.published.seq.Add(1)
}

func (c *spectrumCollector) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pos, c.filled, c.since = 0, 0, 0
	c.ring = [spectrumFFTSize]float32{}
	c.bands = [SpectrumBands]float32{}
	c.publishInvalidLocked()
}

func (c *spectrumCollector) snapshot() Spectrum {
	for {
		seq := c.published.seq.Load()
		if seq&1 != 0 {
			continue
		}
		var s Spectrum
		for i := range s.Bands {
			s.Bands[i] = math.Float32frombits(c.published.bands[i].Load())
		}
		s.SampleRate = math.Float64frombits(c.published.rate.Load())
		s.Valid = c.published.valid.Load()
		if c.published.seq.Load() == seq {
			return s
		}
	}
}

// spectrumBandCenter is the geometric center of a band on the UI's fixed
// 20 Hz–20 kHz axis; the sample rate only changes which FFT bins feed it.
func spectrumBandCenter(i int) float64 {
	const ratio = spectrumMaxHz / spectrumMinHz
	return spectrumMinHz * math.Pow(ratio, (float64(i)+0.5)/SpectrumBands)
}
