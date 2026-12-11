package effects

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/cwbudde/algo-dsp/dsp/filter/biquad"
)

// Default voices the strip but leaves both stages bypassed, so a new player
// sounds unchanged until the listener opts in.
func TestDefault(t *testing.T) {
	p := Default()
	if !p.BypassEQ || !p.BypassDyn {
		t.Fatalf("defaults must bypass both stages: %+v", p)
	}
	if p.InputTrimDB != 0 || p.OutputDB != 0 || p.Phase {
		t.Fatalf("default gain or phase changed: %+v", p)
	}
	if p.EQ.HPFHz != 22 || p.EQ.LPFHz != 0 {
		t.Errorf("cuts = %v/%v, want 22/off", p.EQ.HPFHz, p.EQ.LPFHz)
	}
	want := [4]Band{
		{Hz: 6000, GainDB: 3, Q: shelfQ, Bell: false},
		{Hz: 2600, GainDB: -2, Q: 1.2, Bell: true},
		{Hz: 800, GainDB: 0, Q: 1, Bell: true},
		{Hz: 100, GainDB: 1.5, Q: 0.7, Bell: true},
	}
	got := [4]Band{p.EQ.HF, p.EQ.HMF, p.EQ.LMF, p.EQ.LF}
	if got != want {
		t.Errorf("bands = %+v, want %+v", got, want)
	}
	if p.Dyn.Ratio != 4 || p.Dyn.ThresholdDB != -14 || p.Dyn.ReleaseMS != 400 || p.Dyn.AttackMS != 10 || p.Dyn.MakeupDB != 0 {
		t.Errorf("dynamics = %+v", p.Dyn)
	}
	if p.Dyn.Gate.On || p.Dyn.Gate.ThresholdDB != -28 || p.Dyn.Gate.RangeDB != 12 || p.Dyn.Gate.ReleaseMS != 500 {
		t.Errorf("gate = %+v", p.Dyn.Gate)
	}
}

// Clamp brings hostile or stale settings into the ranges the DSP accepts.
func TestClamp(t *testing.T) {
	p := Params{
		InputTrimDB: math.Inf(1), OutputDB: math.Inf(-1),
		EQ: StripEQParams{
			HPFHz: 5, LPFHz: 5,
			HF:  Band{Hz: 1e9, GainDB: 99, Q: 0},
			HMF: Band{Hz: -1, GainDB: -99, Q: 99},
			LMF: Band{Hz: math.NaN(), GainDB: math.Inf(1), Q: math.NaN()},
			LF:  Band{Hz: 1e9, GainDB: 0, Q: 0},
		},
		Dyn: DynParams{
			ThresholdDB: -1e9, Ratio: 0, KneeDB: 99, AttackMS: 0, ReleaseMS: 1e9, MakeupDB: 99,
			Gate: GateParams{ThresholdDB: 1, RangeDB: 999, ReleaseMS: 0},
		},
	}
	p = p.Clamp()
	if p.InputTrimDB != 24 || p.OutputDB != -24 {
		t.Errorf("trim/output = %v/%v", p.InputTrimDB, p.OutputDB)
	}
	if p.EQ.HPFHz != 0 || p.EQ.LPFHz != 0 {
		t.Errorf("cuts at 5 Hz should be off: %v/%v", p.EQ.HPFHz, p.EQ.LPFHz)
	}
	if p.EQ.HF.Hz != HFMaxHz || p.EQ.HF.GainDB != 24 || p.EQ.HF.Q != shelfQ {
		t.Errorf("HF = %+v", p.EQ.HF)
	}
	if p.EQ.HMF.Hz != HMFMinHz || p.EQ.HMF.GainDB != -24 || p.EQ.HMF.Q != 10 {
		t.Errorf("HMF = %+v", p.EQ.HMF)
	}
	if p.EQ.LMF.Hz != LMFMinHz || p.EQ.LMF.GainDB != 24 || p.EQ.LMF.Q != 1 {
		t.Errorf("LMF = %+v", p.EQ.LMF)
	}
	if p.EQ.LF.Hz != LFMaxHz || p.EQ.LF.Q != 0.7 {
		t.Errorf("LF = %+v", p.EQ.LF)
	}
	if p.Dyn.ThresholdDB != -60 || p.Dyn.Ratio != 1 || p.Dyn.KneeDB != 24 || p.Dyn.AttackMS != 0.1 || p.Dyn.ReleaseMS != 5000 || p.Dyn.MakeupDB != 24 {
		t.Errorf("dynamics = %+v", p.Dyn)
	}
	if p.Dyn.Gate.ThresholdDB != 0 || p.Dyn.Gate.RangeDB != 120 || p.Dyn.Gate.ReleaseMS != 1 {
		t.Errorf("gate = %+v", p.Dyn.Gate)
	}
}

// The display mappings are exponential, reach their ends exactly, and invert.
func TestMappings(t *testing.T) {
	for _, tc := range []struct {
		name string
		lo   float64
		hi   float64
		fn   func(float64) float64
	}{
		{"HF", HFMinHz, HFMaxHz, NormToHF},
		{"HMF", HMFMinHz, HMFMaxHz, NormToHMF},
		{"LMF", LMFMinHz, LMFMaxHz, NormToLMF},
		{"LF", LFMinHz, LFMaxHz, NormToLF},
		{"HPF", HPFMinHz, HPFMaxHz, NormToHPF},
		{"LPF", LPFMinHz, LPFMaxHz, NormToLPF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.fn(0); got != tc.lo {
				t.Errorf("0 -> %v, want %v", got, tc.lo)
			}
			if got := tc.fn(1); got != tc.hi {
				t.Errorf("1 -> %v, want %v", got, tc.hi)
			}
			last := tc.fn(0)
			for i := 1; i <= 100; i++ {
				got := tc.fn(float64(i) / 100)
				if got < last {
					t.Fatalf("mapping fell at %d: %v after %v", i, got, last)
				}
				if back := FreqToNorm(got, tc.lo, tc.hi); math.Abs(back-float64(i)/100) > 1e-9 {
					t.Fatalf("inverse at %d = %v", i, back)
				}
				last = got
			}
		})
	}
	s := NormToReleaseS(0)
	if s != 0.1 {
		t.Errorf("release 0 -> %v s, want 0.1", s)
	}
	if s := NormToReleaseS(1); s != 4 {
		t.Errorf("release 1 -> %v s, want 4", s)
	}
	n := ReleaseSToNorm(0.5)
	if n <= 0 || n >= 1 || math.Abs(NormToReleaseS(n)-0.5) > 1e-9 {
		t.Errorf("release 0.5 s maps to %v and back to %v", n, NormToReleaseS(n))
	}
}

// A chain serialises as the settings value the UI stores and reads back.
func TestChainJSONRoundTrip(t *testing.T) {
	chain := DefaultChain()
	if len(chain.Nodes) != 1 || chain.Nodes[0].Kind != KindStrip || chain.Nodes[0].ID == "" || !chain.Nodes[0].Bypass {
		t.Fatalf("default chain = %+v", chain)
	}
	b, err := json.Marshal(chain)
	if err != nil {
		t.Fatal(err)
	}
	var back Chain
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(chain, back) {
		t.Fatalf("round trip = %+v, want %+v", back, chain)
	}
}

// Validation drops unknown kinds and repeated IDs, gives an empty ID a stable
// one, and replaces an all-zero parameter set with the bypassed defaults.
func TestChainValidate(t *testing.T) {
	chain := Chain{Nodes: []Node{
		{ID: "a", Kind: KindStrip, Params: Default()},
		{ID: "future", Kind: "future", Params: Default()},
		{ID: "a", Kind: KindStrip, Params: Default()},
		{ID: "", Kind: KindStrip, Params: Params{}},
	}}
	got := chain.Validate()
	if len(got.Nodes) != 2 {
		t.Fatalf("validated %d nodes, want 2: %+v", len(got.Nodes), got)
	}
	if got.Nodes[0].ID != "a" || got.Nodes[1].ID != "strip-4" {
		t.Errorf("IDs = %q/%q", got.Nodes[0].ID, got.Nodes[1].ID)
	}
	if !got.Nodes[1].Bypass || got.Nodes[1].Params != Default() {
		t.Errorf("empty node = %+v, want bypassed defaults", got.Nodes[1])
	}
	if sanitized := (Chain{Nodes: []Node{{ID: "x", Kind: "future"}}}).Sanitize(48000); len(sanitized.Nodes) != 0 {
		t.Errorf("sanitize kept an unknown kind: %+v", sanitized)
	}
}

// A bypassed or gainless EQ is the identity, so nothing changes the signal
// before the listener turns a band up.
func TestDefaultCoefficientsIdentity(t *testing.T) {
	identity := biquad.Identity()
	check := func(name string, c Coefficients) {
		t.Helper()
		for _, sec := range []struct {
			name string
			c    biquad.Coefficients
		}{
			{"HPF", c.HPF}, {"LF", c.LF}, {"LMF", c.LMF},
			{"HMF", c.HMF}, {"HF", c.HF}, {"LPF", c.LPF},
		} {
			if sec.c != identity {
				t.Errorf("%s %s = %+v, want identity", name, sec.name, sec.c)
			}
		}
	}
	check("default", Default().Coefficients(48000))

	zero := Default()
	zero.BypassEQ = false
	zero.EQ.HPFHz, zero.EQ.LPFHz = 0, 0
	zero.EQ.HF.GainDB, zero.EQ.HMF.GainDB = 0, 0
	zero.EQ.LMF.GainDB, zero.EQ.LF.GainDB = 0, 0
	check("zero gain", zero.Coefficients(48000))
}

// Designing without a known rate falls back to 48 kHz: SetEffectChain hands
// over a chain sanitized at 0, and a zero-rate design must not be identity.
func TestDesignCoefficientsZeroRateFallsBack(t *testing.T) {
	p := Default()
	p.BypassEQ = false
	p.EQ.HMF = Band{Hz: 1000, GainDB: 12, Q: 1, Bell: true}
	zero := p.DesignCoefficients(0)
	fixed := p.DesignCoefficients(48000)
	if zero != fixed {
		t.Fatalf("zero rate design = %+v, want 48 kHz's %+v", zero, fixed)
	}
	if zero.HMF == biquad.Identity() {
		t.Error("a +12 dB bell designed at zero rate came out as identity")
	}
}
