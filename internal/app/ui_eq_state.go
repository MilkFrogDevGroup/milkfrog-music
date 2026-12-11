package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/effects"
)

// The Digital EQ is an app-local pane, like channelStrip: its values stay in
// the display domain, and toEffectsEQ/eqPanelFromEffects are the boundary to
// the audio layer's effects.EQParams.

// eqBandType is one of the five RBJ filter shapes the curve editor offers.
type eqBandType string

const (
	eqTypeHP eqBandType = "hp"
	eqTypeLS eqBandType = "ls"
	eqTypePK eqBandType = "pk"
	eqTypeHS eqBandType = "hs"
	eqTypeLP eqBandType = "lp"
)

func (t eqBandType) hasGain() bool { return t == eqTypeLS || t == eqTypePK || t == eqTypeHS }

func (t eqBandType) label() string {
	switch t {
	case eqTypeHP:
		return "高通"
	case eqTypeLS:
		return "低频搁架"
	case eqTypePK:
		return "钟形峰值"
	case eqTypeHS:
		return "高频搁架"
	case eqTypeLP:
		return "低通"
	}
	return string(t)
}

func (t eqBandType) short() string {
	switch t {
	case eqTypeHP, eqTypeLS, eqTypePK, eqTypeHS, eqTypeLP:
		return string(t)
	}
	return string(eqTypePK)
}

const (
	eqFMin       float32 = 20
	eqFMax       float32 = 20000
	eqMaxDB      float32 = 18
	eqQMin       float32 = 0.1
	eqQMax       float32 = 12
	eqCurveCount         = 260
)

var eqBandNames = [7]string{"HP", "Low", "Bell 1", "Bell 2", "Bell 3", "High", "LP"}

// The design's seven jewel colors.
var eqBandColors = [7]ui.Color{
	ui.Hex("#e05a47"), ui.Hex("#eb8c38"), ui.Hex("#e6c23a"), ui.Hex("#52b788"),
	ui.Hex("#46a8c2"), ui.Hex("#6988d9"), ui.Hex("#b074d6"),
}

// eqBand is one editable band in physical units: hertz, dB and Q.
type eqBand struct {
	Type eqBandType
	Freq float32
	Gain float32
	Q    float32
	On   bool
}

// eqDragState is a node drag in the curve. Its X and Y are the last pointer
// position, so Shift scales each incremental move as the design does.
type eqDragState struct {
	Active bool
	Index  int
	X, Y   float32
}

// eqPanel holds the seven bands, the editor selection, output trim and the
// active preset name. Hover and Drag are transient UI state.
type eqPanel struct {
	Bands    [7]eqBand
	Selected int
	Output   float32
	Preset   string
	Hover    int
	Drag     eqDragState
}

func eqFlatBands() [7]eqBand {
	return [7]eqBand{
		{Type: eqTypeHP, Freq: 30, Gain: 0, Q: 0.71, On: false},
		{Type: eqTypeLS, Freq: 110, Gain: 0, Q: 0.71, On: true},
		{Type: eqTypePK, Freq: 350, Gain: 0, Q: 1, On: true},
		{Type: eqTypePK, Freq: 1200, Gain: 0, Q: 1, On: true},
		{Type: eqTypePK, Freq: 3800, Gain: 0, Q: 1, On: true},
		{Type: eqTypeHS, Freq: 9000, Gain: 0, Q: 0.71, On: true},
		{Type: eqTypeLP, Freq: 18000, Gain: 0, Q: 0.71, On: false},
	}
}

func defaultEQPanel() eqPanel {
	return eqPanel{Bands: eqFlatBands(), Selected: 3, Preset: "flat", Hover: -1}
}

// ensure replaces a zero panel with the neutral flat one and keeps the
// selection inside the seven bands. A node made by an older build or a
// hand-built test node stays renderable.
func (e *eqPanel) ensure() {
	if e.Bands[0].Type == "" {
		*e = defaultEQPanel()
		return
	}
	if e.Selected < 0 || e.Selected >= len(e.Bands) {
		e.Selected = 3
	}
}

// resetToNeutral flattens the curve to the values that do not change the
// audio: all gains at 0 dB, HP and LP off, output at 0 dB. It is also the
// Flat preset; node-level bypass is applied by the caller.
func (e *eqPanel) resetToNeutral() {
	sel := e.Selected
	*e = defaultEQPanel()
	e.Selected = sel
}

// toEffectsEQ maps the display panel to the DSP's seven bands and output
// trim. An unknown band type falls back to a peak, as effects.EQParams.Clamp
// does, so a stale file still names a filter the audio thread can build.
func (e eqPanel) toEffectsEQ() effects.EQParams {
	p := effects.EQParams{OutputDB: float64(e.Output)}
	for i, b := range e.Bands {
		t := b.Type
		switch t {
		case eqTypeHP, eqTypeLS, eqTypePK, eqTypeHS, eqTypeLP:
		default:
			t = eqTypePK
		}
		p.Bands[i] = effects.EQBand{
			Type:   string(t),
			FreqHz: float64(b.Freq),
			GainDB: float64(b.Gain),
			Q:      float64(b.Q),
			On:     b.On,
		}
	}
	return p
}

// eqPanelFromEffects is toEffectsEQ's inverse. The editor selection, preset
// name and hover are view state that the DSP does not carry, so they start
// at the pane's defaults.
func eqPanelFromEffects(p effects.EQParams) eqPanel {
	e := defaultEQPanel()
	for i, b := range p.Bands {
		t := eqBandType(b.Type)
		switch t {
		case eqTypeHP, eqTypeLS, eqTypePK, eqTypeHS, eqTypeLP:
		default:
			t = eqTypePK
		}
		e.Bands[i] = eqBand{
			Type: t,
			Freq: float32(b.FreqHz),
			Gain: float32(b.GainDB),
			Q:    float32(b.Q),
			On:   b.On,
		}
	}
	e.Output = float32(p.OutputDB)
	return e
}

// isNeutral reports whether the curve is sample-neutral: every gain at 0 dB,
// both cuts off and no output trim. A band that is off is identity whatever
// its stored gain; Q, frequency and type do not matter at 0 dB unless a cut
// is on.
func (e eqPanel) isNeutral() bool {
	if e.Output != 0 {
		return false
	}
	for _, b := range e.Bands {
		if !b.On {
			continue
		}
		if b.Type == eqTypeHP || b.Type == eqTypeLP {
			return false
		}
		if b.Gain != 0 {
			return false
		}
	}
	return true
}

// eqPreset is one of the six v1 presets. Each override changes only the
// fields it sets; NaN leaves the flat value alone, and on is -1 for "leave".
type eqPreset struct {
	Name, Label string
	Bands       [7]eqPresetBand
}

type eqPresetBand struct {
	Freq, Gain, Q float32
	On            int8 // -1 leave, 0 off, 1 on
}

func eqPresetList() []eqPreset {
	flat := [7]eqPresetBand{
		{Freq: 30, Q: 0.71, On: 0}, {Freq: 110, Q: 0.71, On: 1},
		{Freq: 350, Q: 1, On: 1}, {Freq: 1200, Q: 1, On: 1},
		{Freq: 3800, Q: 1, On: 1}, {Freq: 9000, Q: 0.71, On: 1},
		{Freq: 18000, Q: 0.71, On: 0},
	}
	keep := func() [7]eqPresetBand {
		out := flat
		for i := range out {
			out[i].Gain = 0
		}
		return out
	}
	pop := keep()
	pop[1] = eqPresetBand{Freq: 80, Gain: 3, Q: flat[1].Q, On: -1}
	pop[2] = eqPresetBand{Freq: 400, Gain: -1.5, Q: 1, On: -1}
	pop[3] = eqPresetBand{Freq: 2000, Gain: 2, Q: 1, On: -1}
	pop[4] = eqPresetBand{Freq: 5000, Gain: 2.5, Q: 1, On: -1}
	pop[5] = eqPresetBand{Freq: 10000, Gain: 2, Q: flat[5].Q, On: -1}

	vocal := keep()
	vocal[0] = eqPresetBand{Freq: 90, Q: flat[0].Q, On: 1}
	vocal[1].Gain = -2
	vocal[2] = eqPresetBand{Freq: 300, Gain: -3, Q: 1.2, On: -1}
	vocal[3] = eqPresetBand{Freq: 2800, Gain: 3, Q: 0.9, On: -1}
	vocal[4] = eqPresetBand{Freq: 5500, Gain: 2, Q: 1.4, On: -1}
	vocal[5] = eqPresetBand{Freq: 11000, Gain: 3, Q: flat[5].Q, On: -1}

	bass := keep()
	bass[0] = eqPresetBand{Freq: 25, Q: flat[0].Q, On: 1}
	bass[1] = eqPresetBand{Freq: 70, Gain: 6, Q: 0.8, On: -1}
	bass[2] = eqPresetBand{Freq: 180, Gain: 2.5, Q: 0.9, On: -1}
	bass[3] = eqPresetBand{Freq: 500, Gain: -3, Q: 0.8, On: -1}

	treble := keep()
	treble[4] = eqPresetBand{Freq: 5000, Gain: 2, Q: 0.8, On: -1}
	treble[5] = eqPresetBand{Freq: 8000, Gain: 5, Q: 0.7, On: -1}

	air := keep()
	air[2] = eqPresetBand{Freq: 250, Gain: -1.5, Q: flat[2].Q, On: -1}
	air[4] = eqPresetBand{Freq: 6500, Gain: 1.5, Q: 0.7, On: -1}
	air[5] = eqPresetBand{Freq: 12000, Gain: 5, Q: 0.6, On: -1}

	return []eqPreset{
		{Name: "flat", Label: "FLAT", Bands: flat},
		{Name: "pop", Label: "POP", Bands: pop},
		{Name: "vocal", Label: "VOCAL", Bands: vocal},
		{Name: "bass", Label: "BASS", Bands: bass},
		{Name: "treble", Label: "TREBLE", Bands: treble},
		{Name: "air", Label: "AIR", Bands: air},
	}
}

func (e *eqPanel) applyPreset(name string) bool {
	for _, p := range eqPresetList() {
		if p.Name != name {
			continue
		}
		base := eqFlatBands()
		for i := range base {
			o := p.Bands[i]
			base[i].Type = flatType(i)
			base[i].Freq = o.Freq
			base[i].Gain = o.Gain
			base[i].Q = o.Q
			if o.On >= 0 {
				base[i].On = o.On == 1
			}
		}
		e.Bands = base
		e.Preset = name
		e.Hover = -1
		return true
	}
	return false
}

func flatType(i int) eqBandType {
	switch i {
	case 0:
		return eqTypeHP
	case 1:
		return eqTypeLS
	case 5:
		return eqTypeHS
	case 6:
		return eqTypeLP
	default:
		return eqTypePK
	}
}

// formatEQFreq matches the design's readout ("350 Hz", "2.80 kHz", "12.0 kHz").
func formatEQFreq(f float32) string {
	if f >= 1000 {
		decimals := 2
		if f >= 10000 {
			decimals = 1
		}
		return fmt.Sprintf("%.*f kHz", decimals, f/1000)
	}
	return fmt.Sprintf("%.0f Hz", f)
}

func formatEQFreqValue(f float32) string { return fmt.Sprintf("%.0f", f) }

func formatEQGain(g float32) string {
	if g > 0 {
		return fmt.Sprintf("+%.1f dB", g)
	}
	return fmt.Sprintf("%.1f dB", g)
}

func formatEQGainValue(g float32) string { return fmt.Sprintf("%.1f", g) }

func formatEQQ(q float32) string { return fmt.Sprintf("%.2f", q) }

func eqFreqToNorm(f float32) float32 {
	return clamp(float32(math.Log(float64(max(f, eqFMin)/eqFMin))/math.Log(float64(eqFMax/eqFMin))), 0, 1)
}

func eqNormToFreq(n float32) float32 {
	return eqFMin * float32(math.Pow(float64(eqFMax/eqFMin), float64(clamp(n, 0, 1))))
}

func eqQToNorm(q float32) float32 {
	return clamp(float32(math.Log(float64(max(q, eqQMin)/eqQMin))/math.Log(float64(eqQMax/eqQMin))), 0, 1)
}

func eqNormToQ(n float32) float32 {
	return eqQMin * float32(math.Pow(float64(eqQMax/eqQMin), float64(clamp(n, 0, 1))))
}

func eqFreqToX(f, w float32) float32 {
	return eqFreqToNorm(f) * w
}

func eqXToFreq(x, w float32) float32 {
	if w <= 0 {
		return eqFMin
	}
	return eqNormToFreq(x / w)
}

func eqGainToY(g, h float32) float32 {
	return h/2 - g/eqMaxDB*(h/2-16)
}

func eqYToGain(y, h float32) float32 {
	if h <= 32 {
		return 0
	}
	return (h/2 - y) / (h/2 - 16) * eqMaxDB
}

// eqHitNode returns the band whose node is within 18 px of x, y, nearest
// first, or -1.
func eqHitNode(e *eqPanel, x, y, w, h float32) int {
	best, bestDist := -1, float32(18)
	for i := range e.Bands {
		b := &e.Bands[i]
		nx, ny := eqFreqToX(b.Freq, w), eqGainToY(eqBandGain(b), h)
		dx, dy := nx-x, ny-y
		if d := float32(math.Hypot(float64(dx), float64(dy))); d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}

func eqBandGain(b *eqBand) float32 {
	if b.Type.hasGain() {
		return b.Gain
	}
	return 0
}

// eqBiquadCoeffs follows the design's RBJ cookbook coefficients at 48 kHz.
func eqBiquadCoeffs(b eqBand) [6]float64 {
	const fs = 48000.0
	f := float64(clamp(b.Freq, eqFMin, eqFMax))
	q := float64(clamp(b.Q, eqQMin, eqQMax))
	w := 2 * math.Pi * f / fs
	cw, sw := math.Cos(w), math.Sin(w)
	alpha := sw / (2 * q)
	A := math.Pow(10, float64(b.Gain)/40)
	twoSqrtAAlpha := 2 * math.Sqrt(A) * alpha
	switch b.Type {
	case eqTypePK:
		return [6]float64{1 + alpha*A, -2 * cw, 1 - alpha*A, 1 + alpha/A, -2 * cw, 1 - alpha/A}
	case eqTypeLS:
		return [6]float64{
			A * ((A + 1) - (A-1)*cw + twoSqrtAAlpha),
			2 * A * ((A - 1) - (A+1)*cw),
			A * ((A + 1) - (A-1)*cw - twoSqrtAAlpha),
			(A + 1) + (A-1)*cw + twoSqrtAAlpha,
			-2 * ((A - 1) + (A+1)*cw),
			(A + 1) + (A-1)*cw - twoSqrtAAlpha,
		}
	case eqTypeHS:
		return [6]float64{
			A * ((A + 1) + (A-1)*cw + twoSqrtAAlpha),
			-2 * A * ((A - 1) + (A+1)*cw),
			A * ((A + 1) + (A-1)*cw - twoSqrtAAlpha),
			(A + 1) - (A-1)*cw + twoSqrtAAlpha,
			2 * ((A - 1) - (A+1)*cw),
			(A + 1) - (A-1)*cw - twoSqrtAAlpha,
		}
	case eqTypeHP:
		return [6]float64{(1 + cw) / 2, -(1 + cw), (1 + cw) / 2, 1 + alpha, -2 * cw, 1 - alpha}
	default:
		return [6]float64{(1 - cw) / 2, 1 - cw, (1 - cw) / 2, 1 + alpha, -2 * cw, 1 - alpha}
	}
}

func eqMagnitudeDB(coeffs [6]float64, f float64) float64 {
	const fs = 48000.0
	w := 2 * math.Pi * f / fs
	c1, s1 := math.Cos(w), math.Sin(w)
	c2, s2 := math.Cos(2*w), math.Sin(2*w)
	numRe := coeffs[0] + coeffs[1]*c1 + coeffs[2]*c2
	numIm := -(coeffs[1]*s1 + coeffs[2]*s2)
	denRe := coeffs[3] + coeffs[4]*c1 + coeffs[5]*c2
	denIm := -(coeffs[4]*s1 + coeffs[5]*s2)
	magSq := (numRe*numRe + numIm*numIm) / (denRe*denRe + denIm*denIm + 1e-12)
	return 10 * math.Log10(magSq)
}

// eqCurves evaluates the total response and each band's response at the
// design's 260 log-spaced points. Off bands are zero, as the design draws
// them.
func eqCurves(e *eqPanel) (total []float32, per [7][]float32) {
	for i := range per {
		per[i] = make([]float32, eqCurveCount)
	}
	total = make([]float32, eqCurveCount)
	for i := 0; i < eqCurveCount; i++ {
		f := float64(eqNormToFreq(float32(i) / (eqCurveCount - 1)))
		sum := 0.0
		for bi := range e.Bands {
			b := &e.Bands[bi]
			if !b.On {
				continue
			}
			db := eqMagnitudeDB(eqBiquadCoeffs(*b), f)
			per[bi][i] = float32(db)
			sum += db
		}
		total[i] = float32(sum)
	}
	return total, per
}
