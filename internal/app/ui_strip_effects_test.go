package app

import (
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/effects"
	"milkfrog-music/internal/netease"
)

func closeEnough(got, want float64) bool {
	if math.IsNaN(got) || math.IsInf(got, 0) {
		return false
	}
	scale := math.Max(1, math.Abs(want))
	return math.Abs(got-want) <= 1e-4*scale
}

func wantClose(t *testing.T, name string, got, want float64) {
	t.Helper()
	if !closeEnough(got, want) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func wantBand(t *testing.T, name string, got, want effects.Band) {
	t.Helper()
	wantClose(t, name+".hz", got.Hz, want.Hz)
	wantClose(t, name+".gain", got.GainDB, want.GainDB)
	wantClose(t, name+".q", got.Q, want.Q)
	if got.Bell != want.Bell {
		t.Errorf("%s.bell = %v, want %v", name, got.Bell, want.Bell)
	}
}

func wantParams(t *testing.T, got, want effects.Params) {
	t.Helper()
	wantClose(t, "trim", got.InputTrimDB, want.InputTrimDB)
	wantClose(t, "output", got.OutputDB, want.OutputDB)
	if got.Phase != want.Phase || got.BypassEQ != want.BypassEQ || got.BypassDyn != want.BypassDyn {
		t.Errorf("routing = %+v, want %+v", got, want)
	}
	wantClose(t, "hpf", got.EQ.HPFHz, want.EQ.HPFHz)
	wantClose(t, "lpf", got.EQ.LPFHz, want.EQ.LPFHz)
	wantBand(t, "hf", got.EQ.HF, want.EQ.HF)
	wantBand(t, "hmf", got.EQ.HMF, want.EQ.HMF)
	wantBand(t, "lmf", got.EQ.LMF, want.EQ.LMF)
	wantBand(t, "lf", got.EQ.LF, want.EQ.LF)
	wantClose(t, "threshold", got.Dyn.ThresholdDB, want.Dyn.ThresholdDB)
	wantClose(t, "ratio", got.Dyn.Ratio, want.Dyn.Ratio)
	wantClose(t, "knee", got.Dyn.KneeDB, want.Dyn.KneeDB)
	wantClose(t, "attack", got.Dyn.AttackMS, want.Dyn.AttackMS)
	wantClose(t, "release", got.Dyn.ReleaseMS, want.Dyn.ReleaseMS)
	wantClose(t, "makeup", got.Dyn.MakeupDB, want.Dyn.MakeupDB)
	if got.Dyn.Gate.On != want.Dyn.Gate.On {
		t.Errorf("gate on = %v, want %v", got.Dyn.Gate.On, want.Dyn.Gate.On)
	}
	wantClose(t, "gate threshold", got.Dyn.Gate.ThresholdDB, want.Dyn.Gate.ThresholdDB)
	wantClose(t, "gate range", got.Dyn.Gate.RangeDB, want.Dyn.Gate.RangeDB)
	wantClose(t, "gate release", got.Dyn.Gate.ReleaseMS, want.Dyn.Gate.ReleaseMS)
}

func wantEQParams(t *testing.T, got, want effects.EQParams) {
	t.Helper()
	for i := range want.Bands {
		g, w := got.Bands[i], want.Bands[i]
		if g.Type != w.Type || g.On != w.On {
			t.Errorf("EQ band %d type/on = %q/%v, want %q/%v", i, g.Type, g.On, w.Type, w.On)
		}
		wantClose(t, "EQ band "+strconv.Itoa(i)+" freq", g.FreqHz, w.FreqHz)
		wantClose(t, "EQ band "+strconv.Itoa(i)+" gain", g.GainDB, w.GainDB)
		wantClose(t, "EQ band "+strconv.Itoa(i)+" Q", g.Q, w.Q)
	}
	wantClose(t, "EQ output", got.OutputDB, want.OutputDB)
}

// The default voicing survives a trip through the display domain unchanged.
func TestStripEffectsDefaultRoundTrip(t *testing.T) {
	want := effects.Default()
	got := channelStripFromEffects(want).effectsParams()
	wantParams(t, got, want)
}

// Display endpoints become the DSP's endpoints, and the inverse brings them
// back, with the cuts' "Out" ends staying off.
func TestStripEffectsBoundaries(t *testing.T) {
	c := defaultChannelStrip()
	c.HPF, c.LPF = 1, 0
	c.HighGain, c.HighFreq, c.HighBell = -15, 0, true
	c.HighMidGain, c.HighMidFreq, c.HighMidQ = 15, 1, 0.5
	c.LowMidGain, c.LowMidFreq, c.LowMidQ = -15, 0, 3
	c.LowGain, c.LowFreq, c.LowBell = 15, 1, false
	c.CompRatio, c.CompThreshold = 20, -30
	c.CompRelease, c.CompAttack = 4, 0.1
	c.GateThreshold, c.GateRange, c.GateRelease, c.Gate = -40, 40, 0, true
	c.InputTrim, c.OutputFader = -18, 10
	c.Phase, c.EQBypass, c.DynBypass = true, false, false

	p := c.effectsParams()
	wantClose(t, "hpf", p.EQ.HPFHz, effects.HPFMaxHz)
	wantClose(t, "lpf", p.EQ.LPFHz, effects.LPFMinHz)
	wantClose(t, "hf", p.EQ.HF.Hz, effects.HFMinHz)
	wantClose(t, "hmf", p.EQ.HMF.Hz, effects.HMFMaxHz)
	wantClose(t, "lmf", p.EQ.LMF.Hz, effects.LMFMinHz)
	wantClose(t, "lf", p.EQ.LF.Hz, effects.LFMaxHz)
	wantClose(t, "gate release", p.Dyn.Gate.ReleaseMS, 100)
	if !p.Phase || p.BypassEQ || p.BypassDyn {
		t.Errorf("routing = %+v", p)
	}

	back := channelStripFromEffects(p)
	wantClose(t, "hpf back", float64(back.HPF), 1)
	wantClose(t, "lpf back", float64(back.LPF), 0)
	wantClose(t, "hf freq back", float64(back.HighFreq), 0)
	wantClose(t, "hmf freq back", float64(back.HighMidFreq), 1)
	wantClose(t, "lmf freq back", float64(back.LowMidFreq), 0)
	wantClose(t, "lf freq back", float64(back.LowFreq), 1)
	if back.Phase != c.Phase || back.EQBypass != c.EQBypass || back.DynBypass != c.DynBypass {
		t.Errorf("routing back = %+v", back)
	}
}

// NaN and infinities from a hostile file never reach the meter or the DSP.
func TestStripEffectsHostileValues(t *testing.T) {
	p := effects.Params{
		InputTrimDB: math.NaN(), OutputDB: math.Inf(1),
		EQ: effects.StripEQParams{
			HPFHz: math.NaN(), LPFHz: math.Inf(1),
			HF:  effects.Band{Hz: math.Inf(-1), GainDB: math.NaN(), Q: math.Inf(1)},
			HMF: effects.Band{Hz: math.NaN(), GainDB: math.Inf(1), Q: math.NaN()},
			LMF: effects.Band{Hz: math.Inf(1), GainDB: math.Inf(-1), Q: 0},
			LF:  effects.Band{Hz: math.NaN(), GainDB: math.NaN(), Q: math.NaN()},
		},
		Dyn: effects.DynParams{
			ThresholdDB: math.NaN(), Ratio: math.Inf(1), KneeDB: math.NaN(),
			AttackMS: math.Inf(-1), ReleaseMS: math.NaN(), MakeupDB: math.Inf(1),
			Gate: effects.GateParams{ThresholdDB: math.NaN(), RangeDB: math.Inf(1), ReleaseMS: math.NaN()},
		},
	}
	got := channelStripFromEffects(p).effectsParams()
	if got.Clamp() != got {
		t.Errorf("hostile params left the clamp: %+v", got)
	}

	c := defaultChannelStrip()
	c.HPF, c.LPF = float32(math.NaN()), float32(math.Inf(1))
	c.HighGain, c.HighFreq = float32(math.Inf(1)), float32(math.NaN())
	c.CompRatio, c.CompRelease, c.CompAttack = float32(math.Inf(1)), float32(math.NaN()), float32(math.Inf(-1))
	c.GateRelease, c.InputTrim, c.OutputFader = float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))
	got = c.effectsParams()
	if got.Clamp() != got {
		t.Errorf("hostile display values left the clamp: %+v", got)
	}
}

// Two nodes keep their own voicings, bypasses and order through both mappings;
// an emptied chain stays empty.
func TestStripChainEffectsRoundTrip(t *testing.T) {
	first, second := effects.Default(), effects.Default()
	first.EQ.HF.GainDB = -7
	first.BypassEQ = false
	second.EQ.LF.GainDB = 4
	second.Dyn.Ratio = 12
	second.BypassDyn = false
	want := effects.Chain{Nodes: []effects.Node{
		{ID: "strip-7", Kind: effects.KindStrip, Bypass: true, Params: first},
		{ID: "strip-9", Kind: effects.KindStrip, Bypass: false, Params: second},
	}}
	state := stripStateFromChain(want)
	if len(state.Chain) != 2 || state.Chain[0].ID != 7 || state.Chain[1].ID != 9 {
		t.Fatalf("ids = %+v, want 7 then 9", state.Chain)
	}
	if !state.Chain[0].Bypass || state.Chain[1].Bypass {
		t.Fatalf("bypass = %v/%v, want true/false", state.Chain[0].Bypass, state.Chain[1].Bypass)
	}
	got := stripChainEffects(state.Chain)
	if len(got.Nodes) != 2 {
		t.Fatalf("chain = %+v", got)
	}
	for i, n := range got.Nodes {
		if n.ID != want.Nodes[i].ID || n.Kind != effects.KindStrip || n.Bypass != want.Nodes[i].Bypass {
			t.Errorf("node %d = %+v, want %+v", i, n, want.Nodes[i])
		}
		wantParams(t, n.Params, want.Nodes[i].Params)
	}

	empty := stripStateFromChain(effects.Chain{})
	if len(empty.Chain) != 0 || empty.Seq == 0 {
		t.Fatalf("empty chain = %+v", empty)
	}
	if nodes := stripChainEffects(empty.Chain).Nodes; len(nodes) != 0 {
		t.Errorf("empty chain came back with %d nodes", len(nodes))
	}
}

// A strip and a Digital EQ keep their order and their own parameters through
// both directions, and neither node inherits the other kind's values.
func TestMixedStripEQChainRoundTrip(t *testing.T) {
	strip := effects.Default()
	strip.EQ.HF.GainDB = -6
	strip.BypassEQ = false
	eq := effects.EQDefault()
	eq.Bands[1].GainDB = 4.5
	eq.Bands[2].On = false
	eq.Bands[4].FreqHz = 4200
	eq.OutputDB = -2.5
	want := effects.Chain{Nodes: []effects.Node{
		{ID: "strip-3", Kind: effects.KindStrip, Bypass: true, Params: strip},
		{ID: "eq-8", Kind: effects.KindEQ, Bypass: false, EQ: eq},
	}}

	state := stripStateFromChain(want)
	if len(state.Chain) != 2 || state.Chain[0].ID != 3 || state.Chain[1].ID != 8 {
		t.Fatalf("ids = %+v, want 3 then 8", state.Chain)
	}
	if state.Chain[0].Kind != stripChannelStrip || state.Chain[1].Kind != stripDigitalEQ {
		t.Fatalf("kinds = %v/%v, want strip/eq", state.Chain[0].Kind, state.Chain[1].Kind)
	}
	if !state.Chain[0].Bypass || state.Chain[1].Bypass {
		t.Fatalf("bypass = %v/%v, want true/false", state.Chain[0].Bypass, state.Chain[1].Bypass)
	}
	wantClose(t, "strip HF gain", float64(state.Chain[0].Params.HighGain), -6)
	wantClose(t, "EQ band 1 gain", float64(state.Chain[1].EQ.Bands[1].Gain), 4.5)
	wantClose(t, "EQ output", float64(state.Chain[1].EQ.Output), -2.5)
	if state.Chain[1].EQ.Bands[2].On {
		t.Error("loaded EQ band 2 lost its off state")
	}

	got := stripChainEffects(state.Chain)
	if len(got.Nodes) != 2 {
		t.Fatalf("chain = %+v, want two nodes", got)
	}
	for i, n := range got.Nodes {
		if n.ID != want.Nodes[i].ID || n.Kind != want.Nodes[i].Kind || n.Bypass != want.Nodes[i].Bypass {
			t.Errorf("node %d = %+v, want %+v", i, n, want.Nodes[i])
		}
	}
	wantParams(t, got.Nodes[0].Params, strip)
	if got.Nodes[0].EQ != (effects.EQParams{}) {
		t.Errorf("strip node carried EQ parameters: %+v", got.Nodes[0].EQ)
	}
	wantEQParams(t, got.Nodes[1].EQ, eq)
	if got.Nodes[1].Params != (effects.Params{}) {
		t.Errorf("EQ node carried strip parameters: %+v", got.Nodes[1].Params)
	}
}

// A knob change reaches the player in the same frame, not after the save.
func TestEffectChangeReachesPlayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.effects = newStripState()
	a.effects.Chain[0].Params.HighGain = 9
	a.effects.Chain[0].Params.EQBypass = false
	a.syncEffectsAudio()

	got := a.pl.EffectChain()
	if len(got.Nodes) != 1 {
		t.Fatalf("player chain has %d nodes, want 1", len(got.Nodes))
	}
	wantClose(t, "player HF gain", got.Nodes[0].Params.EQ.HF.GainDB, 9)
	if got.Nodes[0].Params.BypassEQ {
		t.Error("the player still bypasses an EQ the pane enabled")
	}
	if a.settings.EffectsChain == nil {
		t.Fatal("the changed strip was not written to settings")
	}
	if len(a.settings.EffectsChain.Nodes) != 1 {
		t.Errorf("saved chain has %d nodes, want 1", len(a.settings.EffectsChain.Nodes))
	}
}

// Bypass belongs to its node: the other node keeps playing untouched.
func TestBypassOnlyAffectsItsNode(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.effects = newStripState()
	a.effects.insert(stripChannelStrip, 1)
	a.effects.Chain[0].Params.HighGain = 6
	a.effects.Chain[1].Params.HighGain = -4
	a.effects.Chain[1].Params.EQBypass = false
	a.effects.Chain[0].Bypass = true
	a.syncEffectsAudio()

	c := a.pl.EffectChain()
	if len(c.Nodes) != 2 {
		t.Fatalf("player chain has %d nodes, want 2", len(c.Nodes))
	}
	if !c.Nodes[0].Bypass || c.Nodes[1].Bypass {
		t.Fatalf("bypass = %v/%v, want true/false", c.Nodes[0].Bypass, c.Nodes[1].Bypass)
	}
	wantClose(t, "bypassed node keeps its gain", c.Nodes[0].Params.EQ.HF.GainDB, 6)
	wantClose(t, "playing node keeps its gain", c.Nodes[1].Params.EQ.HF.GainDB, -4)
}

// Dropping a second strip into the pane pushes both nodes, in order.
func TestEffectsDropSecondNodeReachesPlayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1000)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	src, ok := tt.Find("拖动 Channel Strip 到效果器链")
	if !ok {
		t.Fatalf("no library item in %q", tt.Texts())
	}
	node, ok := tt.Find("Channel Strip 效果器节点 1")
	if !ok {
		t.Fatalf("no first node in %q", tt.Texts())
	}
	x, y := src.X+src.W/2, src.Y+src.H/2
	tx, ty := node.X+node.W*0.8, node.Y+node.H/2
	tt.Press(x, y)
	tt.Move(x+8, y)
	tt.Move(tx, ty)
	tt.Frame()
	tt.Release(tx, ty)
	tt.Frame()
	tt.Frame()

	if n := len(a.effects.Chain); n != 2 {
		t.Fatalf("dropped into the chain: %d nodes, want 2", n)
	}
	if n := len(a.pl.EffectChain().Nodes); n != 2 {
		t.Fatalf("player chain has %d nodes, want 2", n)
	}
}

// The whole UI path reaches the player: drop a strip, turn its section bypass
// off, drag High Gain up, and the chain carries both changes.
func TestEffectsUIPathPushesEQAndGain(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = stripState{Seq: 1}
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1000)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	src, ok := tt.Find("拖动 Channel Strip 到效果器链")
	if !ok {
		t.Fatalf("no library item in %q", tt.Texts())
	}
	dst, ok := tt.Find("空效果器槽")
	if !ok {
		t.Fatal("no chain drop target")
	}
	x, y := src.X+src.W/2, src.Y+src.H/2
	tx, ty := dst.X+dst.W*0.55, dst.Y+dst.H/2
	tt.Press(x, y)
	tt.Move(x+8, y)
	tt.Move(tx, ty)
	tt.Frame()
	tt.Release(tx, ty)
	tt.Frame()
	tt.Frame()

	a.effects.Chain[0].Params.EQBypass = true
	a.effects.Scroll.Y = 430
	tt.Frame()
	if err := tt.Click("EQ bypass"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	knob, ok := tt.Find("High Gain")
	if !ok {
		t.Fatalf("no High Gain knob in %q", tt.Texts())
	}
	x, y = knob.X+knob.W/2, knob.Y+knob.H/2
	tt.Press(x, y)
	tt.Move(x, y-32)
	tt.Frame()
	tt.Release(x, y-32)
	tt.Frame()

	c := a.pl.EffectChain()
	if len(c.Nodes) != 1 {
		t.Fatalf("player chain has %d nodes, want 1", len(c.Nodes))
	}
	wantClose(t, "player HF gain", c.Nodes[0].Params.EQ.HF.GainDB, 9)
	if c.Nodes[0].Params.BypassEQ {
		t.Error("the player still bypasses the EQ")
	}
}

// A startup-loaded chain has node Bypass on to keep the default sound. Turning
// the strip's own EQ bypass off must make that strip active, or neither the
// sound nor the meter can change.
func TestLoadedDefaultChainEQEnableActivatesNode(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.loadEffectsSettings()
	if len(a.effects.Chain) != 1 || !a.effects.Chain[0].Bypass {
		t.Fatalf("default chain = %+v, want one bypassed node", a.effects.Chain)
	}
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1000)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	a.effects.Scroll.Y = 430
	tt.Frame()

	if err := tt.Click("EQ bypass"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	knob, ok := tt.Find("High Gain")
	if !ok {
		t.Fatalf("no High Gain knob in %q", tt.Texts())
	}
	x, y := knob.X+knob.W/2, knob.Y+knob.H/2
	tt.Press(x, y)
	tt.Move(x, y-32)
	tt.Frame()
	tt.Release(x, y-32)
	tt.Frame()

	c := a.pl.EffectChain()
	if len(c.Nodes) != 1 {
		t.Fatalf("player chain has %d nodes, want 1", len(c.Nodes))
	}
	if c.Nodes[0].Bypass {
		t.Fatal("turning EQ bypass off left the whole node bypassed")
	}
	wantClose(t, "player HF gain", c.Nodes[0].Params.EQ.HF.GainDB, 9)
}

// With nothing playing the meter falls to its silent end, never NaN.
func TestStripMeterSilentWithoutPlayback(t *testing.T) {
	a := newTestApp()
	f := a.stripMeterSource(time.Unix(0, 0))
	for name, v := range map[string]float32{
		"in left": f.InL, "in right": f.InR, "out left": f.OutL, "out right": f.OutR,
		"gr": f.GR, "peak": f.Peak,
	} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			t.Errorf("%s = %v", name, v)
		}
		if v < stripMeterFloorDB {
			t.Errorf("%s = %v, below the silent floor %v", name, v, stripMeterFloorDB)
		}
	}
}
