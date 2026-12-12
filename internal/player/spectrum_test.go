package player

import (
	"math"
	"math/rand/v2"
	"testing"
)

// spectrumPlayer enables capture and plays data through a fresh primary stage.
func spectrumPlayer(t *testing.T, data []float32, rate int) (*Player, *fxStage) {
	t.Helper()
	var p Player
	p.SetSpectrumEnabled(true)
	f := p.newFXStageForPlayer(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: rate}, true)
	return &p, f
}

func peakBand(s Spectrum) (int, float32) {
	at, best := 0, s.Bands[0]
	for i, v := range s.Bands[1:] {
		if v > best {
			at, best = i+1, v
		}
	}
	return at, best
}

// A 1 kHz tone peaks in the band around 1 kHz and is above both neighbours.
func TestSpectrumToneFindsBand(t *testing.T) {
	const rate = 48000
	p, f := spectrumPlayer(t, sineAmp(rate, 1, 1000, 0.5), rate)
	drain(f)
	s := p.Spectrum()
	if !s.Valid {
		t.Fatal("spectrum is invalid after a second of tone")
	}
	at, best := peakBand(s)
	center := spectrumBandCenter(at)
	t.Logf("peak band %d at %.0f Hz, value %.3f", at, center, best)
	if center < 500 || center > 2000 {
		t.Fatalf("peak band center = %.0f Hz, want within an octave of 1 kHz", center)
	}
	if at > 0 && s.Bands[at] <= s.Bands[at-1] {
		t.Errorf("peak %v does not rise above its lower neighbour %v", s.Bands[at], s.Bands[at-1])
	}
	if at+1 < len(s.Bands) && s.Bands[at] <= s.Bands[at+1] {
		t.Errorf("peak %v does not rise above its upper neighbour %v", s.Bands[at], s.Bands[at+1])
	}
}

// White noise fills the log bands roughly evenly; the spread stays well under
// a quarter of the display's 0..1 range.
func TestSpectrumWhiteNoiseIsFlat(t *testing.T) {
	const rate = 48000
	rng := rand.New(rand.NewPCG(1, 2))
	data := make([]float32, rate*2*2)
	for i := 0; i < rate*2; i++ {
		v := float32((rng.Float64()*2 - 1) * 0.3)
		data[2*i], data[2*i+1] = v, v
	}
	p, f := spectrumPlayer(t, data, rate)
	drain(f)
	s := p.Spectrum()
	if !s.Valid {
		t.Fatal("spectrum is invalid after noise")
	}
	var mean float64
	for _, v := range s.Bands {
		mean += float64(v)
	}
	mean /= SpectrumBands
	var variance float64
	lo, hi := s.Bands[0], s.Bands[0]
	for _, v := range s.Bands {
		d := float64(v) - mean
		variance += d * d
		lo, hi = min(lo, v), max(hi, v)
	}
	variance /= SpectrumBands
	t.Logf("noise mean = %.3f, variance = %.4f, range %.3f..%.3f", mean, variance, lo, hi)
	if variance > 0.01 {
		t.Fatalf("band variance = %.4f, want roughly flat", variance)
	}
}

// Silence reads as zero in every band while still being a valid frame.
func TestSpectrumSilence(t *testing.T) {
	const rate = 48000
	p, f := spectrumPlayer(t, make([]float32, rate*2*2), rate)
	drain(f)
	s := p.Spectrum()
	if !s.Valid {
		t.Fatal("spectrum is invalid after silence")
	}
	for i, v := range s.Bands {
		if v > 0.001 {
			t.Fatalf("band %d = %v on silence, want near 0", i, v)
		}
	}
}

// Turning capture off publishes an invalid frame and leaves the audio samples
// exactly as they were before.
func TestSpectrumDisabledIsPassthrough(t *testing.T) {
	const rate = 48000
	data := sineAmp(rate, 1, 997, 0.3)
	p, f := spectrumPlayer(t, data, rate)
	buf := make([]float32, 4096)
	var got []float32
	enabled, disabled := false, false
	for i := 0; ; i++ {
		n, err := f.Read(buf)
		got = append(got, buf[:n]...)
		if i == 4 {
			enabled = p.Spectrum().Valid
			p.SetSpectrumEnabled(false)
			disabled = !p.Spectrum().Valid
		}
		if err != nil || n == 0 {
			break
		}
	}
	if !enabled {
		t.Error("spectrum was not valid before capture was turned off")
	}
	if !disabled {
		t.Error("spectrum stayed valid after capture was turned off")
	}
	if len(got) != len(data) {
		t.Fatalf("read %d samples, want %d", len(got), len(data))
	}
	for i := range data {
		if got[i] != data[i] {
			t.Fatalf("sample %d = %v after disable, want %v", i, got[i], data[i])
		}
	}
}

// The same tone lands in the same log band at 44.1 and 48 kHz; the reported
// rate follows the source, so the FFT's bin frequencies scale with it.
func TestSpectrumSampleRateScaling(t *testing.T) {
	bands := make(map[int]int, 2)
	for _, rate := range []int{44100, 48000} {
		p, f := spectrumPlayer(t, sineAmp(rate, 1, 8000, 0.5), rate)
		drain(f)
		s := p.Spectrum()
		if !s.Valid {
			t.Fatalf("%d Hz: spectrum is invalid", rate)
		}
		if s.SampleRate != float64(rate) {
			t.Errorf("%d Hz: reported rate = %v", rate, s.SampleRate)
		}
		at, _ := peakBand(s)
		bands[rate] = at
		t.Logf("%d Hz: peak band %d at %.0f Hz", rate, at, spectrumBandCenter(at))
	}
	if d := bands[44100] - bands[48000]; d < -1 || d > 1 {
		t.Fatalf("8 kHz peak bands = %d at 44.1k and %d at 48k, want the same log band", bands[44100], bands[48000])
	}
}

// A seek clears the ring and publishes invalid, so the old position's curve
// cannot remain on screen while the new bytes arrive.
func TestSpectrumSeekClears(t *testing.T) {
	const rate = 48000
	p, f := spectrumPlayer(t, sineAmp(rate, 1, 1000, 0.5), rate)
	drain(f)
	if !p.Spectrum().Valid {
		t.Fatal("spectrum is invalid before the seek")
	}
	if err := f.SetPosition(0); err != nil {
		t.Fatal(err)
	}
	if p.Spectrum().Valid {
		t.Fatal("spectrum stayed valid after SetPosition")
	}
}

// The published values stay inside the display's 0..1 range.
func TestSpectrumRange(t *testing.T) {
	const rate = 48000
	p, f := spectrumPlayer(t, sineAmp(rate, 1, 1000, 0.9), rate)
	drain(f)
	for i, v := range p.Spectrum().Bands {
		if math.IsNaN(float64(v)) || v < 0 || v > 1 {
			t.Fatalf("band %d = %v, want 0..1", i, v)
		}
	}
}

// A steady block into an enabled collector does not allocate, FFT included.
func TestSpectrumNoAllocations(t *testing.T) {
	c := newSpectrumCollector()
	if c == nil {
		t.Fatal("could not create the FFT plan")
	}
	data := make([]float32, 4096)
	for i := 0; i < len(data); i += 2 {
		v := float32(math.Sin(2 * math.Pi * 1000 * float64(i/2) / 48000))
		data[i], data[i+1] = v, v
	}
	c.add(data, 2, 48000) // fill the ring and warm the FFT's internal pool
	if allocs := testing.AllocsPerRun(20, func() { c.add(data, 2, 48000) }); allocs != 0 {
		t.Fatalf("spectrum add allocated %.1f times per block, want 0", allocs)
	}
}
