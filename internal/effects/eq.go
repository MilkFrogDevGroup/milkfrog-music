package effects

import (
	"math"

	"github.com/cwbudde/algo-dsp/dsp/filter/biquad"
	"github.com/cwbudde/algo-dsp/dsp/filter/design"
)

// EQBandCount is the digital EQ's fixed number of bands: a high-pass, a low
// shelf, three peaks, a high shelf and a low-pass, in that order.
const EQBandCount = 7

const (
	EQMinHz     = 20.0
	EQMaxHz     = 20000.0
	EQMinGainDB = -18.0
	EQMaxGainDB = 18.0
	EQMinQ      = 0.1
	EQMaxQ      = 12.0
)

// The digital EQ's band types, as a settings file carries them.
const (
	EQTypeHighpass  = "hp"
	EQTypeLowShelf  = "ls"
	EQTypePeak      = "pk"
	EQTypeHighShelf = "hs"
	EQTypeLowpass   = "lp"
)

// EQBand is one band of the digital EQ. On false leaves it out of the chain
// and out of the neutral check; Type names which filter the other fields feed.
type EQBand struct {
	Type   string  `json:"type"`
	FreqHz float64 `json:"freq_hz"`
	GainDB float64 `json:"gain_db"`
	Q      float64 `json:"q"`
	On     bool    `json:"on"`
}

// EQParams is a whole digital EQ: seven fixed bands and an output trim. It is
// comparable by design, so the audio thread can tell a changed snapshot from
// an unchanged one with == and without hashing or allocation.
type EQParams struct {
	Bands    [EQBandCount]EQBand `json:"bands"`
	OutputDB float64             `json:"output_db"`
}

// EQPreset is a named starting point for the pane. It is a voicing to tweak,
// not a reproduction of any one record.
type EQPreset struct {
	Name   string
	Params EQParams
}

// EQDefault is the flat starting curve: seven bands at the designed
// frequencies, no gain, the two cuts off. It is neutral, so a new EQ node
// plays exactly as it found the signal.
func EQDefault() EQParams {
	return EQParams{Bands: [EQBandCount]EQBand{
		{Type: EQTypeHighpass, FreqHz: 30, GainDB: 0, Q: 0.71, On: false},
		{Type: EQTypeLowShelf, FreqHz: 110, GainDB: 0, Q: 0.71, On: true},
		{Type: EQTypePeak, FreqHz: 350, GainDB: 0, Q: 1, On: true},
		{Type: EQTypePeak, FreqHz: 1200, GainDB: 0, Q: 1, On: true},
		{Type: EQTypePeak, FreqHz: 3800, GainDB: 0, Q: 1, On: true},
		{Type: EQTypeHighShelf, FreqHz: 9000, GainDB: 0, Q: 0.71, On: true},
		{Type: EQTypeLowpass, FreqHz: 18000, GainDB: 0, Q: 0.71, On: false},
	}}
}

// Clamp returns p with every field inside the DSP's ranges. A non-finite
// value falls back to a neutral setting, and an unknown band type becomes a
// peak rather than an effect the audio thread cannot name.
func (p EQParams) Clamp() EQParams {
	for i := range p.Bands {
		p.Bands[i] = clampEQBand(p.Bands[i])
	}
	p.OutputDB = clamp(finiteOr(p.OutputDB, 0), EQMinGainDB, EQMaxGainDB)
	return p
}

func clampEQBand(b EQBand) EQBand {
	switch b.Type {
	case EQTypeHighpass, EQTypeLowShelf, EQTypePeak, EQTypeHighShelf, EQTypeLowpass:
	default:
		b.Type = EQTypePeak
	}
	b.FreqHz = clamp(finiteOr(b.FreqHz, 1000), EQMinHz, EQMaxHz)
	b.GainDB = clamp(finiteOr(b.GainDB, 0), EQMinGainDB, EQMaxGainDB)
	b.Q = clamp(finiteOr(b.Q, 1), EQMinQ, EQMaxQ)
	return b
}

// Sanitize clamps p and keeps every band below a sample rate's Nyquist. A rate
// of zero uses 48 kHz, matching the player and the strip's own fallback, so a
// curve handed over before the stream's rate is known is never designed at DC.
func (p EQParams) Sanitize(sampleRate float64) EQParams {
	p = p.Clamp()
	if !(sampleRate > 0) {
		sampleRate = 48000
	}
	top := 0.45 * sampleRate
	for i := range p.Bands {
		p.Bands[i].FreqHz = min(p.Bands[i].FreqHz, top)
	}
	return p
}

// Coefficients designs the seven sections for a sample rate. A band that is
// off, a shelf or peak with no gain, and an unknown type are identity, so the
// audio path can run every section unconditionally.
func (p EQParams) Coefficients(sampleRate float64) [EQBandCount]biquad.Coefficients {
	if !(sampleRate > 0) {
		sampleRate = 48000
	}
	// Clamp turns an unknown type into a peak so the saved settings are
	// playable, but a caller designing the curve directly still gets identity
	// for a type this version cannot name: remember that before sanitizing.
	unknown := [EQBandCount]bool{}
	for i, b := range p.Bands {
		unknown[i] = !knownEQType(b.Type)
	}
	p = p.Sanitize(sampleRate)
	var out [EQBandCount]biquad.Coefficients
	for i, b := range p.Bands {
		if unknown[i] {
			out[i] = biquad.Identity()
			continue
		}
		out[i] = eqBandCoefficients(b, sampleRate)
	}
	return out
}

func knownEQType(t string) bool {
	switch t {
	case EQTypeHighpass, EQTypeLowShelf, EQTypePeak, EQTypeHighShelf, EQTypeLowpass:
		return true
	}
	return false
}

func eqBandCoefficients(b EQBand, sampleRate float64) biquad.Coefficients {
	if !b.On {
		return biquad.Identity()
	}
	switch b.Type {
	case EQTypeHighpass:
		return design.Highpass(b.FreqHz, b.Q, sampleRate)
	case EQTypeLowShelf:
		if b.GainDB == 0 {
			return biquad.Identity()
		}
		return design.LowShelf(b.FreqHz, b.GainDB, b.Q, sampleRate)
	case EQTypePeak:
		if b.GainDB == 0 {
			return biquad.Identity()
		}
		return design.Peak(b.FreqHz, b.GainDB, b.Q, sampleRate)
	case EQTypeHighShelf:
		if b.GainDB == 0 {
			return biquad.Identity()
		}
		return design.HighShelf(b.FreqHz, b.GainDB, b.Q, sampleRate)
	case EQTypeLowpass:
		return design.Lowpass(b.FreqHz, b.Q, sampleRate)
	default:
		return biquad.Identity()
	}
}

// Neutral reports whether p leaves the signal exactly as it found it: no
// output trim, every off band skipped, and every on band either a zero-gain
// shelf/peak. An enabled cut is not neutral.
func (p EQParams) Neutral() bool {
	p = p.Clamp()
	if p.OutputDB != 0 {
		return false
	}
	for _, b := range p.Bands {
		if !b.On {
			continue
		}
		switch b.Type {
		case EQTypeLowShelf, EQTypePeak, EQTypeHighShelf:
			if b.GainDB != 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// ResponseDB is the curve the pane draws: the sum of the seven sections'
// magnitudes at each frequency, in dB. OutputDB is an output trim, not part
// of the EQ curve, so it is not included.
func (p EQParams) ResponseDB(freqs []float64, sampleRate float64) []float64 {
	if !(sampleRate > 0) {
		sampleRate = 48000
	}
	coeffs := p.Coefficients(sampleRate)
	out := make([]float64, len(freqs))
	for i, f := range freqs {
		var db float64
		for j := range coeffs {
			// MagnitudeDB has a pointer receiver.
			c := coeffs[j]
			db += (&c).MagnitudeDB(f, sampleRate)
		}
		out[i] = db
	}
	return out
}

// EQPresets returns six starting curves for the pane, from flat to air. They
// are balanced voicings to tweak rather than exact copies of any record.
func EQPresets() []EQPreset {
	flat := EQDefault()

	pop := EQDefault()
	pop.Bands[1].GainDB = 2
	pop.Bands[2].GainDB = -1
	pop.Bands[3].GainDB = 2
	pop.Bands[4].GainDB = 3
	pop.Bands[5].GainDB = 2

	vocal := EQDefault()
	vocal.Bands[0].On = true
	vocal.Bands[0].FreqHz = 80
	vocal.Bands[2].GainDB = -2
	vocal.Bands[3].GainDB = 3
	vocal.Bands[4].GainDB = 2
	vocal.Bands[5].GainDB = 1

	bass := EQDefault()
	bass.Bands[1].GainDB = 5
	bass.Bands[2].GainDB = 2
	bass.Bands[3].GainDB = -1

	treble := EQDefault()
	treble.Bands[1].GainDB = -1
	treble.Bands[4].GainDB = 2
	treble.Bands[5].GainDB = 5

	air := EQDefault()
	air.Bands[4].GainDB = 1
	air.Bands[5].FreqHz = 12000
	air.Bands[5].GainDB = 4

	return []EQPreset{
		{Name: "Flat", Params: flat},
		{Name: "Pop", Params: pop},
		{Name: "Vocal", Params: vocal},
		{Name: "Bass", Params: bass},
		{Name: "Treble", Params: treble},
		{Name: "Air", Params: air},
	}
}

func finiteOr(v, fallback float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	return v
}
