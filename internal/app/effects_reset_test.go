package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Resetting a scrambled strip must land on the neutral display values in one
// shot, including the hidden Q/Bell/Knee fields carried through the mapping.
func TestResetToNeutralFlattensStrip(t *testing.T) {
	got := channelStrip{
		HPF: 0.9, LPF: 0.2,
		HighGain: -12, HighFreq: 0.1, HighBell: true,
		HighMidGain: 11, HighMidFreq: 0.9, HighMidQ: 2.7,
		LowMidGain: -9, LowMidFreq: 0.8, LowMidQ: 0.6,
		LowGain: 14, LowFreq: 0.95, LowBell: false,
		CompRatio: 18, CompThreshold: -29, CompRelease: 3.5, CompAttack: 0.09,
		GateThreshold: -39, GateRange: 33, GateRelease: 0.9, Gate: true,
		FilterSplit: true, EQBypass: false, DynBypass: false, Phase: true,
		InputTrim: 17, MeterOut: false, OutputFader: 9,
		highQ: 4, lowQ: 0.2, highMidBell: false, lowMidBell: false,
		compKnee: 18, compMakeup: 7,
	}
	got.resetToNeutral()

	want := defaultChannelStrip()
	want.HighGain = 0
	want.HighMidGain = 0
	want.LowMidGain = 0
	want.LowGain = 0
	want.CompRatio = 1
	want.CompThreshold = 0
	want.compKnee = 0
	want.compMakeup = 0
	want.GateThreshold = 0
	want.GateRange = 0
	want.Gate = false
	want.EQBypass = true
	want.DynBypass = true
	want.Phase = false
	want.InputTrim = 0
	want.OutputFader = 0
	if got != want {
		t.Fatalf("reset strip = %+v\nwant %+v", got, want)
	}

	p := got.effectsParams()
	if !p.BypassEQ || !p.BypassDyn || p.Phase {
		t.Fatalf("routing = bypassEQ %v, bypassDyn %v, phase %v", p.BypassEQ, p.BypassDyn, p.Phase)
	}
	if p.InputTrimDB != 0 || p.OutputDB != 0 {
		t.Errorf("trim = %v / output = %v, want 0 / 0", p.InputTrimDB, p.OutputDB)
	}
	if p.EQ.HPFHz != 0 || p.EQ.LPFHz != 0 {
		t.Errorf("filters = HPF %v / LPF %v, want both off", p.EQ.HPFHz, p.EQ.LPFHz)
	}
	for name, gain := range map[string]float64{
		"HF": p.EQ.HF.GainDB, "HMF": p.EQ.HMF.GainDB, "LMF": p.EQ.LMF.GainDB, "LF": p.EQ.LF.GainDB,
	} {
		if gain != 0 {
			t.Errorf("%s gain = %v, want 0", name, gain)
		}
	}
	if p.Dyn.Ratio != 1 || p.Dyn.ThresholdDB != 0 || p.Dyn.KneeDB != 0 || p.Dyn.MakeupDB != 0 {
		t.Errorf("dynamics = ratio %v, threshold %v, knee %v, makeup %v, want 1/0/0/0",
			p.Dyn.Ratio, p.Dyn.ThresholdDB, p.Dyn.KneeDB, p.Dyn.MakeupDB)
	}
	if p.Dyn.Gate.On || p.Dyn.Gate.ThresholdDB != 0 || p.Dyn.Gate.RangeDB != 0 {
		t.Errorf("gate = %+v, want off at 0/0", p.Dyn.Gate)
	}
}

// isNeutral is the badge's pure predicate: the pane defaults are not neutral,
// a reset strip is, and any audio-affecting change turns it off again.
func TestIsNeutral(t *testing.T) {
	if defaultChannelStrip().isNeutral() {
		t.Fatal("Ferrite's voicing reported neutral")
	}
	c := defaultChannelStrip()
	c.resetToNeutral()
	if !c.isNeutral() {
		t.Fatal("a reset strip did not report neutral")
	}
	for name, mutate := range map[string]func(*channelStrip){
		"high gain":  func(c *channelStrip) { c.HighGain = 0.5 },
		"high-mid":   func(c *channelStrip) { c.HighMidGain = 0.5 },
		"low-mid":    func(c *channelStrip) { c.LowMidGain = 0.5 },
		"low gain":   func(c *channelStrip) { c.LowGain = 0.5 },
		"eq bypass":  func(c *channelStrip) { c.EQBypass = false },
		"dyn bypass": func(c *channelStrip) { c.DynBypass = false },
		"gate":       func(c *channelStrip) { c.Gate = true },
		"input trim": func(c *channelStrip) { c.InputTrim = 0.5 },
		"output":     func(c *channelStrip) { c.OutputFader = 0.5 },
		"phase":      func(c *channelStrip) { c.Phase = true },
	} {
		t.Run(name, func(t *testing.T) {
			c := defaultChannelStrip()
			c.resetToNeutral()
			mutate(&c)
			if c.isNeutral() {
				t.Errorf("%s still reported neutral", name)
			}
		})
	}
}

func resetTestKnobToNine(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	knob, ok := tt.Find("High Gain")
	if !ok {
		t.Fatalf("no High Gain knob in %q", tt.Texts())
	}
	x, y := knob.X+knob.W/2, knob.Y+knob.H/2
	tt.Press(x, y)
	tt.Move(x, y-32) // 32 px is 6 dB of the 30 dB range.
	tt.Frame()
	tt.Release(x, y-32)
	tt.Frame()
	if got := a.effects.Chain[0].Params.HighGain; got < 8.9 || got > 9.1 {
		t.Fatalf("setup High Gain = %.2f, want 9", got)
	}
}

// RESET flattens the selected strip, pushes it to the player, and is safe to
// click repeatedly once it is already neutral.
func TestResetButtonRestoresNeutralAndSyncs(t *testing.T) {
	a, tt := newChainTestApp(t)
	resetTestKnobToNine(t, a, tt)
	if a.effects.Chain[0].Params.EQBypass {
		t.Fatal("setup expected the EQ to be active")
	}
	if !tt.HasText("ACTIVE") {
		t.Fatalf("no ACTIVE badge before reset: %q", tt.Texts())
	}
	if a.effectsSaveTimer != nil {
		a.effectsSaveTimer.Stop()
	}
	a.effectsSaveTimer = nil
	if err := tt.Click("恢复默认参数"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()

	p := a.effects.Chain[0].Params
	if p.HighGain != 0 || !p.EQBypass || !p.DynBypass || p.CompRatio != 1 || p.OutputFader != 0 {
		t.Fatalf("reset params = %+v", p)
	}
	c := a.pl.EffectChain()
	if len(c.Nodes) != 1 {
		t.Fatalf("player chain has %d nodes, want 1", len(c.Nodes))
	}
	np := c.Nodes[0].Params
	if np.EQ.HF.GainDB != 0 || !np.BypassEQ || !np.BypassDyn || np.Dyn.Ratio != 1 {
		t.Errorf("player params = %+v, want the neutral strip", np)
	}
	if a.settings.EffectsChain == nil || len(a.settings.EffectsChain.Nodes) != 1 {
		t.Fatal("the reset strip was not written for the debounced save")
	}
	if a.settings.EffectsChain.Nodes[0].Params.EQ.HF.GainDB != 0 {
		t.Error("saved chain still has the old gain")
	}
	if a.effectsSaveTimer == nil {
		t.Error("reset did not schedule the debounced save")
	}
	if !tt.HasText("NEUTRAL") || tt.HasText("ACTIVE") {
		t.Fatalf("reset badge = %q, want NEUTRAL only", tt.Texts())
	}

	for i := 0; i < 2; i++ {
		if err := tt.Click("恢复默认参数"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(150 * time.Millisecond)
		tt.Frame()
	}
	if got := a.effects.Chain[0].Params; got != defaultNeutralStrip() {
		t.Fatalf("repeated reset changed the strip: %+v", got)
	}

	a.effects.Chain[0].Bypass = true
	tt.Frame()
	if !tt.HasText("BYPASSED") {
		t.Fatalf("no BYPASSED badge while the node is bypassed: %q", tt.Texts())
	}
	a.effects.Chain[0].Bypass = false
	tt.Frame()
	if !tt.HasText("NEUTRAL") {
		t.Fatalf("clearing bypass did not restore NEUTRAL: %q", tt.Texts())
	}
}

// RESET belongs to the selected node, never the whole chain.
func TestResetButtonOnlyResetsSelectedNode(t *testing.T) {
	a, tt := twoNodeChain(t)
	if len(a.effects.Chain) != 2 || a.effects.Selected != 1 {
		t.Fatalf("setup chain = %+v, selected %d", a.effects.Chain, a.effects.Selected)
	}
	a.effects.Chain[1].Params.HighGain = -4
	tt.Frame()
	if err := tt.Click("恢复默认参数"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()

	if got := a.effects.Chain[0].Params.HighGain; got != 0 {
		t.Errorf("selected node gain = %.2f, want 0", got)
	}
	if got := a.effects.Chain[1].Params.HighGain; got != -4 {
		t.Errorf("other node gain = %.2f, want -4", got)
	}
	c := a.pl.EffectChain()
	if len(c.Nodes) != 2 {
		t.Fatalf("player chain has %d nodes, want 2", len(c.Nodes))
	}
	if c.Nodes[0].Params.EQ.HF.GainDB != 0 || c.Nodes[1].Params.EQ.HF.GainDB != -4 {
		t.Errorf("player gains = %.2f / %.2f, want 0 / -4",
			c.Nodes[0].Params.EQ.HF.GainDB, c.Nodes[1].Params.EQ.HF.GainDB)
	}
}

func defaultNeutralStrip() channelStrip {
	c := defaultChannelStrip()
	c.resetToNeutral()
	return c
}
