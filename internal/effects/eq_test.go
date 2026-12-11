package effects

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/cwbudde/algo-dsp/dsp/filter/biquad"
)

// The default curve is flat and neutral: the designed frequencies and Qs are
// there for the pane, but neither the bands nor the output change the sound.
func TestEQDefaultNeutral(t *testing.T) {
	p := EQDefault()
	if !p.Neutral() {
		t.Fatalf("default EQ is not neutral: %+v", p)
	}
	if p.OutputDB != 0 {
		t.Errorf("output = %v dB, want 0", p.OutputDB)
	}
	want := [EQBandCount]EQBand{
		{Type: EQTypeHighpass, FreqHz: 30, GainDB: 0, Q: 0.71, On: false},
		{Type: EQTypeLowShelf, FreqHz: 110, GainDB: 0, Q: 0.71, On: true},
		{Type: EQTypePeak, FreqHz: 350, GainDB: 0, Q: 1, On: true},
		{Type: EQTypePeak, FreqHz: 1200, GainDB: 0, Q: 1, On: true},
		{Type: EQTypePeak, FreqHz: 3800, GainDB: 0, Q: 1, On: true},
		{Type: EQTypeHighShelf, FreqHz: 9000, GainDB: 0, Q: 0.71, On: true},
		{Type: EQTypeLowpass, FreqHz: 18000, GainDB: 0, Q: 0.71, On: false},
	}
	if p.Bands != want {
		t.Errorf("default bands = %+v\nwant %+v", p.Bands, want)
	}
}

// Hostile values become safe ones: non-finite fields take the neutral value,
// unknown types become a peak, and every range is clamped.
func TestEQClamp(t *testing.T) {
	p := EQParams{OutputDB: math.NaN()}
	for i := range p.Bands {
		p.Bands[i] = EQBand{Type: "future", FreqHz: math.NaN(), GainDB: math.Inf(1), Q: math.Inf(-1)}
	}
	p.Bands[1] = EQBand{Type: EQTypeLowShelf, FreqHz: 1e9, GainDB: -1e9, Q: 1e9}
	got := p.Clamp()
	if got.OutputDB != 0 {
		t.Errorf("output = %v, want 0", got.OutputDB)
	}
	for i, b := range got.Bands[:1] {
		if b.Type != EQTypePeak || b.FreqHz != 1000 || b.GainDB != 0 || b.Q != 1 {
			t.Errorf("band %d = %+v, want pk/1000/0/1", i, b)
		}
	}
	if b := got.Bands[1]; b.FreqHz != EQMaxHz || b.GainDB != EQMinGainDB || b.Q != EQMaxQ {
		t.Errorf("clamped band = %+v", b)
	}
	for i := 2; i < EQBandCount; i++ {
		if got.Bands[i].Type != EQTypePeak || got.Bands[i].FreqHz != 1000 {
			t.Errorf("band %d = %+v, want pk at 1000", i, got.Bands[i])
		}
	}
}

// A curve full of NaN and Inf still designs finite sections: the clamp runs
// before the designers, so none of the hostile values reaches a coefficient.
func TestEQHostileCoefficientsFinite(t *testing.T) {
	p := EQParams{OutputDB: math.NaN()}
	types := []string{EQTypeHighpass, EQTypeLowShelf, EQTypePeak, EQTypeHighShelf, EQTypeLowpass, "future"}
	for i := range p.Bands {
		p.Bands[i] = EQBand{Type: types[i%len(types)], FreqHz: math.Inf(1), GainDB: math.NaN(), Q: math.Inf(-1), On: true}
	}
	coeffs := p.Coefficients(48000)
	for i, c := range coeffs {
		for _, v := range [...]float64{c.B0, c.B1, c.B2, c.A1, c.A2} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Errorf("band %d coefficient = %+v, want finite", i, c)
				break
			}
		}
	}
	for i, db := range p.ResponseDB([]float64{30, 1000, 10000}, 48000) {
		if math.IsNaN(db) || math.IsInf(db, 0) {
			t.Errorf("response %d = %v dB, want finite", i, db)
		}
	}
}

// sanitize(0) uses 48 kHz rather than designing at DC, so a +12 dB bell keeps
// the same coefficients it would at 48 kHz and never a zero frequency.
func TestEQSanitizeZeroRate(t *testing.T) {
	p := EQDefault()
	p.Bands[3] = EQBand{Type: EQTypePeak, FreqHz: 1000, GainDB: 12, Q: 1, On: true}
	zero := p.Sanitize(0)
	if zero != p.Sanitize(48000) {
		t.Fatalf("sanitize(0) = %+v, want 48000's %+v", zero, p.Sanitize(48000))
	}
	for i, b := range zero.Bands {
		if b.FreqHz <= 0 {
			t.Errorf("band %d frequency = %v, want above DC", i, b.FreqHz)
		}
	}
	cz := p.Coefficients(0)
	cf := p.Coefficients(48000)
	if cz != cf {
		t.Fatalf("coefficients at 0 = %+v, want 48 kHz's", cz)
	}
	if cz[3] == biquad.Identity() {
		t.Error("a +12 dB bell designed at 0 rate came out as identity")
	}
}

// A neutral curve has identity coefficients; an enabled peak with no gain and
// an unknown type are identity too, while an enabled cut is not.
func TestEQCoefficientsShortCircuit(t *testing.T) {
	id := biquad.Identity()
	for i, c := range EQDefault().Coefficients(48000) {
		if c != id {
			t.Errorf("default band %d = %+v, want identity", i, c)
		}
	}
	p := EQDefault()
	p.Bands[2] = EQBand{Type: EQTypePeak, FreqHz: 350, GainDB: 0, Q: 1, On: true}
	if c := p.Coefficients(48000)[2]; c != id {
		t.Errorf("zero-gain peak = %+v, want identity", c)
	}
	p.Bands[2] = EQBand{Type: "future", FreqHz: 350, GainDB: 12, Q: 1, On: true}
	if c := p.Coefficients(48000)[2]; c != id {
		t.Errorf("unknown type = %+v, want identity", c)
	}
	p.Bands[0] = EQBand{Type: EQTypeHighpass, FreqHz: 30, Q: 0.71, On: true}
	if c := p.Coefficients(48000)[0]; c == id {
		t.Error("an enabled high-pass came out as identity")
	}
}

// ResponseDB is the sum of the seven sections' magnitudes at each frequency.
func TestEQResponseDB(t *testing.T) {
	p := EQDefault()
	p.Bands[1].GainDB = 3
	p.Bands[2].GainDB = -2
	p.Bands[4].GainDB = 4
	p.Bands[5].GainDB = 2
	p.OutputDB = -12
	const rate = 48000.0
	freqs := []float64{30, 80, 200, 1000, 5000, 10000, 18000}
	got := p.ResponseDB(freqs, rate)
	coeffs := p.Coefficients(rate)
	for i, f := range freqs {
		var want float64
		for j := range coeffs {
			c := coeffs[j]
			want += (&c).MagnitudeDB(f, rate)
		}
		if math.Abs(got[i]-want) > 0.01 {
			t.Errorf("%v Hz = %.4f dB, want %.4f", f, got[i], want)
		}
	}
	// The response is the curve, not the output trim.
	if math.Abs(got[3]-p.Clamp().ResponseDB([]float64{1000}, rate)[0]) > 0.01 {
		t.Error("OutputDB leaked into ResponseDB")
	}
}

// The whole node and its EQ survive JSON, so a chain can carry both kinds.
func TestEQJSONRoundTrip(t *testing.T) {
	p := EQDefault()
	p.Bands[3].GainDB = 6
	p.OutputDB = -3
	n := Node{ID: "eq-1", Kind: KindEQ, EQ: p}
	b, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	var got Node
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got != n {
		t.Fatalf("round trip = %+v, want %+v", got, n)
	}
}

// An old strip node carries only "params"; its missing "eq" stays zero and
// validation keeps the strip's own parameters and bypass untouched.
func TestEQOldStripNodeWithoutEQ(t *testing.T) {
	b, err := json.Marshal(map[string]any{
		"id":     "strip-1",
		"kind":   KindStrip,
		"bypass": false,
		"params": Default(),
	})
	if err != nil {
		t.Fatal(err)
	}
	var n Node
	if err := json.Unmarshal(b, &n); err != nil {
		t.Fatal(err)
	}
	if n.EQ != (EQParams{}) {
		t.Fatalf("missing eq decoded as %+v, want zero", n.EQ)
	}
	c := Chain{Nodes: []Node{n}}.Validate()
	if len(c.Nodes) != 1 || c.Nodes[0].Kind != KindStrip || c.Nodes[0].Bypass {
		t.Fatalf("validated old strip = %+v", c)
	}
	if c.Nodes[0].Params != Default() {
		t.Errorf("old strip params = %+v, want defaults", c.Nodes[0].Params)
	}
	// A strip's zero EQ is ignored by Sanitize and still plays.
	s := c.Sanitize(48000)
	if len(s.Nodes) != 1 || s.Nodes[0].Kind != KindStrip {
		t.Errorf("sanitized old strip = %+v", s)
	}
}

// An EQ node is never forced to bypass by a zero Params: its own EQ is what
// sanitizes, and a node with no EQ at all is a neutral, playing node.
func TestEQNodeNotForcedBypass(t *testing.T) {
	c := Chain{Nodes: []Node{{ID: "eq-1", Kind: KindEQ, Bypass: false}}}
	got := c.Sanitize(48000)
	if len(got.Nodes) != 1 || got.Nodes[0].Bypass {
		t.Fatalf("zero-param EQ node = %+v, want one playing node", got)
	}
	if !got.Nodes[0].EQ.Neutral() {
		t.Errorf("zero EQ = %+v, want neutral", got.Nodes[0].EQ)
	}
}

// Six presets, each a balanced starting point with gains inside ±6 dB.
func TestEQPresets(t *testing.T) {
	presets := EQPresets()
	names := []string{"Flat", "Pop", "Vocal", "Bass", "Treble", "Air"}
	if len(presets) != len(names) {
		t.Fatalf("%d presets, want %d", len(presets), len(names))
	}
	for i, p := range presets {
		if p.Name != names[i] {
			t.Errorf("preset %d name = %q, want %q", i, p.Name, names[i])
		}
		if p.Params.OutputDB != 0 {
			t.Errorf("%s output = %v, want 0", p.Name, p.Params.OutputDB)
		}
		for j, b := range p.Params.Bands {
			if math.Abs(b.GainDB) > 6 {
				t.Errorf("%s band %d gain = %v, want within ±6", p.Name, j, b.GainDB)
			}
		}
	}
	if !presets[0].Params.Neutral() {
		t.Error("Flat preset is not neutral")
	}
}
