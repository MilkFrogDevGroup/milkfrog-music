// Package effects holds the effect chain's parameters and their pure
// conversions, apart from the player and the audio thread.
package effects

import (
	"math"

	"github.com/cwbudde/algo-dsp/dsp/filter/biquad"
	"github.com/cwbudde/algo-dsp/dsp/filter/design"
)

// Params is one channel strip. Distances in dB are relative to full scale
// unless a field says otherwise; times are milliseconds and frequencies are
// hertz.
type Params struct {
	InputTrimDB float64       `json:"input_trim_db"`
	OutputDB    float64       `json:"output_db"`
	Phase       bool          `json:"phase"`
	BypassEQ    bool          `json:"bypass_eq"`
	BypassDyn   bool          `json:"bypass_dyn"`
	EQ          StripEQParams `json:"eq"`
	Dyn         DynParams     `json:"dyn"`
}

// StripEQParams is the four-band EQ and its two cuts. HPFHz and LPFHz are off at
// zero or below 20 Hz.
type StripEQParams struct {
	HPFHz float64 `json:"hpf_hz"`
	LPFHz float64 `json:"lpf_hz"`
	HF    Band    `json:"hf"`
	HMF   Band    `json:"hmf"`
	LMF   Band    `json:"lmf"`
	LF    Band    `json:"lf"`
}

// Band is one EQ band. GainDB is its boost or cut at Hz, Q its width, and
// Bell selects a peaking filter rather than a shelf.
type Band struct {
	Hz     float64 `json:"hz"`
	GainDB float64 `json:"gain_db"`
	Q      float64 `json:"q"`
	Bell   bool    `json:"bell"`
}

// DynParams is the gate and compressor. MakeupDB is applied after the
// compressor; RangeDB is the gate's attenuation depth in positive dB.
type DynParams struct {
	ThresholdDB float64    `json:"threshold_db"`
	Ratio       float64    `json:"ratio"`
	KneeDB      float64    `json:"knee_db"`
	AttackMS    float64    `json:"attack_ms"`
	ReleaseMS   float64    `json:"release_ms"`
	MakeupDB    float64    `json:"makeup_db"`
	Gate        GateParams `json:"gate"`
}

// GateParams is the noise gate. RangeDB is how far it attenuates when shut,
// as a positive number.
type GateParams struct {
	On          bool    `json:"on"`
	ThresholdDB float64 `json:"threshold_db"`
	RangeDB     float64 `json:"range_db"`
	ReleaseMS   float64 `json:"release_ms"`
}

// The EQ's display ranges: a position from 0 to 1 maps exponentially across
// each pair. They are also the ranges Clamp keeps the bands in.
const (
	HFMinHz  = 1500.0
	HFMaxHz  = 16000.0
	HMFMinHz = 600.0
	HMFMaxHz = 7000.0
	LMFMinHz = 200.0
	LMFMaxHz = 2500.0
	LFMinHz  = 30.0
	LFMaxHz  = 450.0
	HPFMinHz = 20.0
	HPFMaxHz = 350.0
	LPFMinHz = 3000.0
	LPFMaxHz = 20000.0
)

// shelfQ is the width a shelf uses when its band is not a bell.
const shelfQ = 1 / math.Sqrt2

// Default returns the strip's Ferrite voicing. Both stages are bypassed, so a
// new player sounds exactly as it did before the strip existed; the voicing
// is there for when the listener turns it on.
func Default() Params {
	return Params{
		EQ: StripEQParams{
			// The first detent is about 22 Hz: low enough to be inaudible on
			// most material, high enough to take out rumble when enabled.
			HPFHz: 22,
			LPFHz: 0,
			HF:    Band{Hz: 6000, GainDB: 3, Q: shelfQ, Bell: false},
			HMF:   Band{Hz: 2600, GainDB: -2, Q: 1.2, Bell: true},
			LMF:   Band{Hz: 800, GainDB: 0, Q: 1, Bell: true},
			LF:    Band{Hz: 100, GainDB: 1.5, Q: 0.7, Bell: true},
		},
		Dyn: DynParams{
			ThresholdDB: -14,
			Ratio:       4,
			KneeDB:      6,
			AttackMS:    10,
			ReleaseMS:   400,
			MakeupDB:    0,
			Gate: GateParams{
				On:          false,
				ThresholdDB: -28,
				RangeDB:     12,
				ReleaseMS:   500,
			},
		},
		BypassEQ:  true,
		BypassDyn: true,
	}
}

// Clamp returns p with every field inside the range the DSP supports. It is
// safe on zero values and never returns NaN or an infinity.
func (p Params) Clamp() Params {
	p.InputTrimDB = clamp(p.InputTrimDB, -24, 24)
	p.OutputDB = clamp(p.OutputDB, -24, 24)

	p.EQ.HPFHz = clampOff(p.EQ.HPFHz, HPFMinHz, HPFMaxHz)
	p.EQ.LPFHz = clampOff(p.EQ.LPFHz, 20, LPFMaxHz)
	p.EQ.HF = clampBand(p.EQ.HF, HFMinHz, HFMaxHz, shelfQ)
	p.EQ.HMF = clampBand(p.EQ.HMF, HMFMinHz, HMFMaxHz, 1)
	p.EQ.LMF = clampBand(p.EQ.LMF, LMFMinHz, LMFMaxHz, 1)
	p.EQ.LF = clampBand(p.EQ.LF, LFMinHz, LFMaxHz, 0.7)

	p.Dyn.ThresholdDB = clamp(p.Dyn.ThresholdDB, -60, 0)
	p.Dyn.Ratio = clamp(p.Dyn.Ratio, 1, 20)
	p.Dyn.KneeDB = clamp(p.Dyn.KneeDB, 0, 24)
	p.Dyn.AttackMS = clamp(p.Dyn.AttackMS, 0.1, 1000)
	p.Dyn.ReleaseMS = clamp(p.Dyn.ReleaseMS, 1, 5000)
	p.Dyn.MakeupDB = clamp(p.Dyn.MakeupDB, -24, 24)

	p.Dyn.Gate.ThresholdDB = clamp(p.Dyn.Gate.ThresholdDB, -90, 0)
	p.Dyn.Gate.RangeDB = clamp(p.Dyn.Gate.RangeDB, 0, 120)
	p.Dyn.Gate.ReleaseMS = clamp(p.Dyn.Gate.ReleaseMS, 1, 5000)
	return p
}

// Sanitize clamps p and keeps every filter below a sample rate's Nyquist.
// A rate of zero leaves the frequency limits as Clamp's.
func (p Params) Sanitize(sampleRate float64) Params {
	p = p.Clamp()
	if sampleRate <= 0 {
		return p
	}
	top := 0.45 * sampleRate
	p.EQ.HPFHz = minOff(p.EQ.HPFHz, top)
	p.EQ.LPFHz = minOff(p.EQ.LPFHz, top)
	p.EQ.HF.Hz = min(p.EQ.HF.Hz, top)
	p.EQ.HMF.Hz = min(p.EQ.HMF.Hz, top)
	p.EQ.LMF.Hz = min(p.EQ.LMF.Hz, top)
	p.EQ.LF.Hz = min(p.EQ.LF.Hz, top)
	return p
}

func clamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	return min(max(v, lo), hi)
}

// clampFinite treats NaN and either infinity as a missing value, falling back
// to the field's default before applying the range.
func clampFinite(v, fallback, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = fallback
	}
	return clamp(v, lo, hi)
}

// clampOff leaves a cut off when it is set below 20 Hz.
func clampOff(v, lo, hi float64) float64 {
	if math.IsNaN(v) || v <= 20 {
		return 0
	}
	return clamp(v, lo, hi)
}

func minOff(v, top float64) float64 {
	if v == 0 {
		return 0
	}
	return min(v, top)
}

func clampBand(b Band, lo, hi, q float64) Band {
	b.Hz = clamp(b.Hz, lo, hi)
	b.GainDB = clamp(b.GainDB, -24, 24)
	if math.IsNaN(b.Q) || b.Q <= 0 {
		b.Q = q
	} else {
		b.Q = clamp(b.Q, 0.1, 10)
	}
	return b
}

// DBToGain turns a level in decibels into a linear multiplier.
func DBToGain(db float64) float64 {
	if math.IsNaN(db) {
		return 1
	}
	if math.IsInf(db, 1) {
		return math.MaxFloat64
	}
	if math.IsInf(db, -1) {
		return 0
	}
	return math.Pow(10, db/20)
}

// GainToDB turns a linear multiplier into decibels, floored at -120.
func GainToDB(g float64) float64 {
	if g <= 0 || math.IsNaN(g) {
		return -120
	}
	if math.IsInf(g, 1) {
		return 120
	}
	return max(-120, 20*math.Log10(g))
}

// NormToFreq maps a control position 0..1 exponentially onto lo..hi.
func NormToFreq(t, lo, hi float64) float64 {
	if math.IsNaN(t) || t <= 0 {
		return lo
	}
	if t >= 1 {
		return hi
	}
	return lo * math.Pow(hi/lo, t)
}

// FreqToNorm is NormToFreq's inverse, for drawing a control where Hz is.
func FreqToNorm(hz, lo, hi float64) float64 {
	if hz <= lo || math.IsNaN(hz) {
		return 0
	}
	if hz >= hi {
		return 1
	}
	return math.Log(hz/lo) / math.Log(hi/lo)
}

// NormToHF maps 0..1 onto the HF band's 1.5–16 kHz.
func NormToHF(t float64) float64 { return NormToFreq(t, HFMinHz, HFMaxHz) }

// NormToHMF maps 0..1 onto the HMF band's 600–7000 Hz.
func NormToHMF(t float64) float64 { return NormToFreq(t, HMFMinHz, HMFMaxHz) }

// NormToLMF maps 0..1 onto the LMF band's 200–2500 Hz.
func NormToLMF(t float64) float64 { return NormToFreq(t, LMFMinHz, LMFMaxHz) }

// NormToLF maps 0..1 onto the LF band's 30–450 Hz.
func NormToLF(t float64) float64 { return NormToFreq(t, LFMinHz, LFMaxHz) }

// NormToHPF maps 0..1 onto the high-pass cut's 20–350 Hz.
func NormToHPF(t float64) float64 { return NormToFreq(t, HPFMinHz, HPFMaxHz) }

// NormToLPF maps 0..1 onto the low-pass cut's 3–20 kHz.
func NormToLPF(t float64) float64 { return NormToFreq(t, LPFMinHz, LPFMaxHz) }

// NormToReleaseS maps 0..1 onto a release of 0.1–4 seconds.
func NormToReleaseS(t float64) float64 { return NormToFreq(t, 0.1, 4) }

// ReleaseSToNorm is NormToReleaseS's inverse.
func ReleaseSToNorm(s float64) float64 { return FreqToNorm(s, 0.1, 4) }

// Coefficients is the six sections the strip runs, in processing order.
type Coefficients struct {
	HPF biquad.Coefficients
	LF  biquad.Coefficients
	LMF biquad.Coefficients
	HMF biquad.Coefficients
	HF  biquad.Coefficients
	LPF biquad.Coefficients
}

// Coefficients designs the EQ for a sample rate. A bypassed EQ is all
// identity, and so is a band with no gain; undesignable settings fall back
// to identity in algo-dsp rather than mute.
func (p Params) Coefficients(sampleRate float64) Coefficients {
	if p.BypassEQ {
		return identityCoefficients()
	}
	return p.DesignCoefficients(sampleRate)
}

// DesignCoefficients designs the EQ whether it is bypassed or not. The audio
// path uses it to keep the sections' state current while the EQ is bypassed,
// so turning it back on does not start from a stale tail.
func (p Params) DesignCoefficients(sampleRate float64) Coefficients {
	out := identityCoefficients()
	// SetEffectChain sanitizes at 0 before the stream's rate is known. A zero
	// rate would design at DC and leave the filters identity; 48 kHz is the
	// player's own fallback, so use it here too and clamp the bands to it.
	if !(sampleRate > 0) {
		sampleRate = 48000
	}
	p = p.Sanitize(sampleRate)
	if p.EQ.HPFHz > 0 {
		out.HPF = design.Highpass(p.EQ.HPFHz, shelfQ, sampleRate)
	}
	out.LF = bandCoefficients(p.EQ.LF, true, sampleRate)
	out.LMF = bandCoefficients(p.EQ.LMF, true, sampleRate)
	out.HMF = bandCoefficients(p.EQ.HMF, false, sampleRate)
	out.HF = bandCoefficients(p.EQ.HF, false, sampleRate)
	if p.EQ.LPFHz > 0 {
		out.LPF = design.Lowpass(p.EQ.LPFHz, shelfQ, sampleRate)
	}
	return out
}

func identityCoefficients() Coefficients {
	return Coefficients{
		HPF: biquad.Identity(), LF: biquad.Identity(), LMF: biquad.Identity(),
		HMF: biquad.Identity(), HF: biquad.Identity(), LPF: biquad.Identity(),
	}
}

// bandCoefficients designs one band. A bell is a peaking filter; a shelf is
// low for the two lower bands and high for the two upper ones.
func bandCoefficients(b Band, lowShelf bool, sampleRate float64) biquad.Coefficients {
	if b.GainDB == 0 {
		return biquad.Identity()
	}
	if b.Bell {
		return design.Peak(b.Hz, b.GainDB, b.Q, sampleRate)
	}
	if lowShelf {
		return design.LowShelf(b.Hz, b.GainDB, b.Q, sampleRate)
	}
	return design.HighShelf(b.Hz, b.GainDB, b.Q, sampleRate)
}
