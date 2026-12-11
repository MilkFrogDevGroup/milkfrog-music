package player

import (
	"math"
	"sync/atomic"
	"testing"

	"milkfrog-music/internal/effects"
)

// fxWithChain plays src through c, whose snapshot can be swapped later.
func fxWithChain(src source, c effects.Chain) (*fxStage, *atomic.Pointer[effects.Chain]) {
	var chain atomic.Pointer[effects.Chain]
	chain.Store(&c)
	return newFXStage(src, &chain), &chain
}

// stripChain is the old single-strip API as a chain with its node active.
func stripChain(p effects.Params) effects.Chain {
	c := effects.DefaultChain()
	c.Nodes[0].Bypass = false
	c.Nodes[0].Params = p
	return c
}

func fxWith(src source, p effects.Params) (*fxStage, *atomic.Pointer[effects.Chain]) {
	return fxWithChain(src, stripChain(p))
}

func stripNode(id string, p effects.Params) effects.Node {
	return effects.Node{ID: id, Kind: effects.KindStrip, Params: p}
}

func zeroBands(p effects.Params) effects.Params {
	p.EQ.HF.GainDB, p.EQ.HMF.GainDB, p.EQ.LMF.GainDB, p.EQ.LF.GainDB = 0, 0, 0, 0
	return p
}

func sineAmp(rate, seconds int, hz, amp float64) []float32 {
	out := make([]float32, rate*seconds*2)
	for i := range rate * seconds {
		v := float32(amp * math.Sin(2*math.Pi*hz*float64(i)/float64(rate)))
		out[i*2], out[i*2+1] = v, v
	}
	return out
}

func tailPeak(data []float32, n int) float64 {
	n = min(n, len(data))
	var p float64
	for _, v := range data[len(data)-n:] {
		p = max(p, math.Abs(float64(v)))
	}
	return p
}

// An empty chain, a default bypassed node and a bypassed node with active
// settings all leave every sample exactly as it came in, channels in place.
func TestFXBypassIsExact(t *testing.T) {
	data := make([]float32, 4096*2)
	for i := range 4096 {
		v := float32(math.Sin(2 * math.Pi * 997 * float64(i) / 48000))
		data[2*i] = v
		data[2*i+1] = -0.25*v + 0.01
	}
	data[2*777], data[2*777+1] = 0.9, -0.7

	active := zeroBands(effects.Default())
	active.BypassEQ = false
	active.EQ.HMF = effects.Band{Hz: 1000, GainDB: 12, Q: 1, Bell: true}
	bypassed := stripNode("b", active)
	bypassed.Bypass = true
	bypassed2 := stripNode("c", active)
	bypassed2.Bypass = true
	for _, tc := range []struct {
		name  string
		chain effects.Chain
	}{
		{"default", effects.DefaultChain()},
		{"empty", effects.Chain{}},
		{"bypassed active node", effects.Chain{Nodes: []effects.Node{bypassed}}},
		{"two bypassed nodes", effects.Chain{Nodes: []effects.Node{bypassed, bypassed2}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := append([]float32(nil), data...)
			src := &bufSource{data: append([]float32(nil), data...), ch: 2, rate: 48000}
			f, _ := fxWithChain(src, tc.chain)
			got := drain(f)
			if len(got) != len(want) {
				t.Fatalf("read %d samples, want %d", len(got), len(want))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("sample %d = %v, want %v", i, got[i], want[i])
				}
			}
		})
	}
}

// A high-pass at 200 Hz takes 40 Hz down and leaves 1 kHz alone.
func TestFXHighPass(t *testing.T) {
	for _, tc := range []struct {
		hz   float64
		want float64
		down bool
	}{
		{40, 0.2, true},
		{1000, 0.95, false},
	} {
		p := zeroBands(effects.Default())
		p.BypassEQ, p.EQ.HPFHz = false, 200
		f, _ := fxWith(&tone{hz: tc.hz, rate: 48000, ch: 2, n: 1 << 20}, p)
		got := peak(t, f)
		if tc.down && got > tc.want {
			t.Errorf("%v Hz = %v, want below %v", tc.hz, got, tc.want)
		}
		if !tc.down && got < tc.want {
			t.Errorf("%v Hz = %v, want above %v", tc.hz, got, tc.want)
		}
	}
}

// A low-pass at 500 Hz leaves 100 Hz and takes 1 kHz down.
func TestFXLowPass(t *testing.T) {
	for _, tc := range []struct {
		hz   float64
		want float64
		down bool
	}{
		{1000, 0.3, true},
		{100, 0.95, false},
	} {
		p := zeroBands(effects.Default())
		p.BypassEQ, p.EQ.LPFHz = false, 500
		f, _ := fxWith(&tone{hz: tc.hz, rate: 48000, ch: 2, n: 1 << 20}, p)
		got := peak(t, f)
		if tc.down && got > tc.want {
			t.Errorf("%v Hz = %v, want below %v", tc.hz, got, tc.want)
		}
		if !tc.down && got < tc.want {
			t.Errorf("%v Hz = %v, want above %v", tc.hz, got, tc.want)
		}
	}
}

// A +12 dB bell at 1 kHz makes a 1 kHz tone four times louder, and leaves
// the other channel's state alone.
func TestFXBandGainAndStereoState(t *testing.T) {
	data := make([]float32, 48000*2)
	for i := range 48000 {
		data[i*2] = float32(math.Sin(2 * math.Pi * 1000 * float64(i) / 48000))
	}
	p := zeroBands(effects.Default())
	p.BypassEQ = false
	p.EQ.HMF = effects.Band{Hz: 1000, GainDB: 12, Q: 1, Bell: true}
	f, _ := fxWith(&bufSource{data: data, ch: 2, rate: 48000}, p)
	got := drain(f)
	var left, right float64
	for i := len(got)/2 - 4096; i < len(got)/2; i++ {
		left = max(left, math.Abs(float64(got[i*2])))
		right = max(right, math.Abs(float64(got[i*2+1])))
	}
	if left < 3.6 || left > 4.4 {
		t.Errorf("boosted left = %v, want about 4", left)
	}
	if right > 0.01 {
		t.Errorf("silent right = %v, want silence", right)
	}
}

// Two +6 dB bells in series stack: the chain boosts the centre by 12 dB, not
// by 6 dB once.
func TestFXChainStacksGain(t *testing.T) {
	p := zeroBands(effects.Default())
	p.BypassEQ = false
	p.EQ.HMF = effects.Band{Hz: 1000, GainDB: 6, Q: 1, Bell: true}
	c := effects.Chain{Nodes: []effects.Node{stripNode("a", p), stripNode("b", p)}}
	data := sineAmp(48000, 1, 1000, 1)
	f, _ := fxWithChain(&bufSource{data: data, ch: 2, rate: 48000}, c)
	got := drain(f)
	level := tailPeak(got, 8192)
	if level < 3.6 || level > 4.4 {
		t.Fatalf("two +6 dB nodes = %v, want about 4", level)
	}
}

// Bypassing one node skips only that node; the other still boosts.
func TestFXChainNodeBypass(t *testing.T) {
	p := zeroBands(effects.Default())
	p.BypassEQ = false
	p.EQ.HMF = effects.Band{Hz: 1000, GainDB: 6, Q: 1, Bell: true}
	for _, tc := range []struct {
		name   string
		bypass bool
		want   float64
	}{
		{"both active", false, 4},
		{"one bypassed", true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			second := stripNode("b", p)
			second.Bypass = tc.bypass
			c := effects.Chain{Nodes: []effects.Node{stripNode("a", p), second}}
			data := sineAmp(48000, 1, 1000, 1)
			f, _ := fxWithChain(&bufSource{data: data, ch: 2, rate: 48000}, c)
			level := tailPeak(drain(f), 8192)
			if math.Abs(level-tc.want) > 0.2 {
				t.Fatalf("level = %v, want about %v", level, tc.want)
			}
		})
	}
}

// An unknown kind is dropped by validation instead of panicking, and the
// known node after it still plays.
func TestFXChainUnknownKind(t *testing.T) {
	p := zeroBands(effects.Default())
	p.BypassEQ = false
	p.EQ.HMF = effects.Band{Hz: 1000, GainDB: 6, Q: 1, Bell: true}
	c := effects.Chain{Nodes: []effects.Node{
		{ID: "future", Kind: "future-effect", Params: p},
		stripNode("a", p),
	}}
	data := sineAmp(48000, 1, 1000, 1)
	f, _ := fxWithChain(&bufSource{data: data, ch: 2, rate: 48000}, c)
	level := tailPeak(drain(f), 8192)
	if math.Abs(level-2) > 0.2 {
		t.Fatalf("level = %v, want the known node's 2x", level)
	}
	if got := len(f.nodes); got != 1 {
		t.Fatalf("kept %d nodes, want 1", got)
	}
}

// Swapping the order of a boost and a compressor changes the result: the
// compressor sees a hotter signal in one order.
func TestFXChainOrder(t *testing.T) {
	comp := effects.Default()
	comp.BypassDyn = false
	comp.Dyn = effects.DynParams{
		ThresholdDB: -30, Ratio: 4, KneeDB: 0, AttackMS: 1, ReleaseMS: 100,
		Gate: effects.GateParams{On: false},
	}
	boost := effects.Default()
	boost.InputTrimDB = 12
	data := sineAmp(48000, 2, 1000, 0.1)

	first := effects.Chain{Nodes: []effects.Node{stripNode("boost", boost), stripNode("comp", comp)}}
	second := effects.Chain{Nodes: []effects.Node{stripNode("comp", comp), stripNode("boost", boost)}}
	level := func(c effects.Chain) float64 {
		f, _ := fxWithChain(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: 48000}, c)
		return tailPeak(drain(f), 8192)
	}
	a, b := level(first), level(second)
	if math.Abs(a-b) < 0.05 {
		t.Fatalf("boost→comp = %v, comp→boost = %v, want different results", a, b)
	}
}

// At ratio 4 and a low threshold, a hot tone is compressed well down and the
// meter reports gain reduction.
func TestFXCompressor(t *testing.T) {
	data := sineAmp(48000, 2, 1000, 4)
	p := effects.Default()
	p.BypassDyn = false
	p.Dyn = effects.DynParams{
		ThresholdDB: -30, Ratio: 4, KneeDB: 0, AttackMS: 1, ReleaseMS: 100,
		Gate: effects.GateParams{On: false},
	}
	f, _ := fxWith(&bufSource{data: data, ch: 2, rate: 48000}, p)
	got := drain(f)
	in := tailPeak(data, 8192)
	out := tailPeak(got, 8192)
	if out >= in*0.5 {
		t.Errorf("output peak %v against input %v, want well down", out, in)
	}
	_, gr := f.Metrics()
	if gr <= 3 {
		t.Errorf("gain reduction = %v dB, want compression", gr)
	}
}

// The chain meter adds each audible node's reduction, so two compressors
// report more than one.
func TestFXChainMetricsSum(t *testing.T) {
	p := effects.Default()
	p.BypassDyn = false
	p.Dyn = effects.DynParams{
		ThresholdDB: -30, Ratio: 4, KneeDB: 0, AttackMS: 1, ReleaseMS: 100,
		Gate: effects.GateParams{On: false},
	}
	data := sineAmp(48000, 2, 1000, 4)
	level := func(c effects.Chain) float64 {
		f, _ := fxWithChain(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: 48000}, c)
		drain(f)
		_, gr := f.Metrics()
		return gr
	}
	one := level(effects.Chain{Nodes: []effects.Node{stripNode("a", p)}})
	two := level(effects.Chain{Nodes: []effects.Node{stripNode("a", p), stripNode("b", p)}})
	if one <= 3 || two <= one+1 {
		t.Fatalf("one node GR = %v, two nodes GR = %v, want the second to add", one, two)
	}
}

// A gate whose threshold sits above a quiet tone shuts it down after its
// hold, leaving near silence.
func TestFXGate(t *testing.T) {
	data := sineAmp(48000, 2, 1000, 0.01)
	p := effects.Default()
	p.BypassDyn = false
	p.Dyn = effects.DynParams{
		ThresholdDB: 0, Ratio: 1, KneeDB: 0, AttackMS: 1, ReleaseMS: 100,
		Gate: effects.GateParams{On: true, ThresholdDB: -20, RangeDB: 80, ReleaseMS: 10},
	}
	f, _ := fxWith(&bufSource{data: data, ch: 2, rate: 48000}, p)
	got := drain(f)
	if peak := tailPeak(got, 8192); peak > 0.001 {
		t.Errorf("gated tail peak = %v, want near silence", peak)
	}
}

// Swapping chains while audio runs never panics or emits a non-finite sample,
// whether the change adds nodes, reorders them, bypasses one or empties the
// chain.
func TestFXParameterSwitching(t *testing.T) {
	base := stripChain(effects.Default())
	eq := zeroBands(effects.Default())
	eq.BypassEQ = false
	eq.EQ.HPFHz, eq.EQ.LPFHz = 120, 8000
	eq.EQ.HF.GainDB, eq.EQ.LF.GainDB = 9, -6
	eq.EQ.HMF = effects.Band{Hz: 2500, GainDB: 8, Q: 2, Bell: true}
	eqChain := stripChain(eq)
	dyn := effects.Default()
	dyn.BypassDyn = false
	dyn.Dyn = effects.DynParams{
		ThresholdDB: -24, Ratio: 6, KneeDB: 6, AttackMS: 5, ReleaseMS: 200, MakeupDB: 3,
		Gate: effects.GateParams{On: true, ThresholdDB: -50, RangeDB: 30, ReleaseMS: 100},
	}
	dynChain := stripChain(dyn)
	phase := effects.Default()
	phase.Phase, phase.InputTrimDB, phase.OutputDB = true, -6, 3
	phaseChain := stripChain(phase)
	wild := effects.Params{
		InputTrimDB: 1e9, OutputDB: -1e9,
		EQ: effects.StripEQParams{
			HPFHz: 1e9, LPFHz: -1e9,
			HF:  effects.Band{Hz: 1e9, GainDB: 1e9, Q: 1e9},
			HMF: effects.Band{Hz: -1e9, GainDB: -1e9, Q: -1e9},
		},
		Dyn: effects.DynParams{Ratio: 1e9, AttackMS: -1e9, ReleaseMS: 1e9, MakeupDB: 1e9,
			Gate: effects.GateParams{On: true, ThresholdDB: 1e9, RangeDB: 1e9, ReleaseMS: 1e9}},
	}
	two := effects.Chain{Nodes: []effects.Node{eqChain.Nodes[0], dynChain.Nodes[0]}}
	two.Nodes[0].ID, two.Nodes[1].ID = "eq", "dyn"
	unknown := effects.Chain{Nodes: []effects.Node{{ID: "x", Kind: "future"}, base.Nodes[0]}}
	variants := []effects.Chain{base, eqChain, dynChain, phaseChain, stripChain(wild), two, unknown, {}}
	var chain atomic.Pointer[effects.Chain]
	chain.Store(&variants[0])
	f := newFXStage(&tone{hz: 440, rate: 48000, ch: 2, n: 1 << 20}, &chain)
	buf := make([]float32, 512*2)
	for i := range 500 {
		c := variants[i%len(variants)]
		chain.Store(&c)
		n, err := f.Read(buf)
		if n == 0 || err != nil {
			t.Fatalf("read %d: %v", n, err)
		}
		for _, v := range buf[:n] {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				t.Fatalf("sample %d after switch %d is %v", i, i%len(variants), v)
			}
		}
	}
	peakDB, grDB := f.Metrics()
	if math.IsNaN(peakDB) || math.IsInf(peakDB, 0) || math.IsNaN(grDB) || math.IsInf(grDB, 0) {
		t.Errorf("metrics = %v/%v", peakDB, grDB)
	}
}

// Player settings keep the old single-strip call working as one active node,
// while the chain entry point keeps every node and drops unknown kinds.
func TestPlayerEffectSettings(t *testing.T) {
	p := &Player{}
	c := p.EffectChain()
	if len(c.Nodes) != 1 || !c.Nodes[0].Bypass || c.Nodes[0].Kind != effects.KindStrip {
		t.Errorf("unset chain = %+v", c)
	}
	p.SetEffects(effects.Params{InputTrimDB: 99, OutputDB: -99})
	c = p.EffectChain()
	if len(c.Nodes) != 1 || c.Nodes[0].Bypass {
		t.Fatalf("single-strip chain = %+v", c)
	}
	got := c.Nodes[0].Params
	if got.InputTrimDB != 24 || got.OutputDB != -24 {
		t.Errorf("stored trim/output = %v/%v", got.InputTrimDB, got.OutputDB)
	}
	if p.Effects() != got {
		t.Errorf("Effects() = %+v, want %+v", p.Effects(), got)
	}

	chain := effects.Chain{Nodes: []effects.Node{
		{ID: "a", Kind: effects.KindStrip, Params: effects.Default()},
		{ID: "future", Kind: "future", Params: effects.Default()},
		{ID: "a", Kind: effects.KindStrip, Params: effects.Default()},
	}}
	p.SetEffectChain(chain)
	if got := p.EffectChain(); len(got.Nodes) != 1 || got.Nodes[0].ID != "a" {
		t.Errorf("validated chain = %+v", got)
	}
	p.SetEffectChain(effects.Chain{})
	if len(p.EffectChain().Nodes) != 0 || p.Effects() != effects.Default() {
		t.Errorf("empty chain = %+v", p.EffectChain())
	}
	peak, gr := p.EffectMetrics()
	if peak != fxMeterFloorDB || gr != 0 {
		t.Errorf("idle meters = %v/%v", peak, gr)
	}
}

// rmsOf is the root mean square of an interleaved buffer.
func rmsOf(x []float32) float64 {
	if len(x) == 0 {
		return 0
	}
	var sum float64
	for _, v := range x {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(x)))
}

// eqPeakChain is one active strip whose EQ is a +12 dB bell at hz. A band at
// 1 kHz is the high-mid: the HF band is clamped to 1.5 kHz, the bottom of its
// detent, and its default shape is a shelf, so a 1 kHz sine would not see its
// full boost.
func eqPeakChain(hz float64, bypassEQ bool) effects.Chain {
	p := zeroBands(effects.Default())
	p.BypassEQ = bypassEQ
	p.EQ.HMF = effects.Band{Hz: hz, GainDB: 12, Q: 1, Bell: true}
	return effects.Chain{Nodes: []effects.Node{{
		ID: "strip-1", Kind: effects.KindStrip, Bypass: false, Params: p,
	}}}
}

// playerChainRMS sets the chain, plays data through the same stretch and split
// the audio player reads, and returns the settled RMS of the last frames.
func playerChainRMS(t *testing.T, p *Player, data []float32, frames int) float64 {
	t.Helper()
	src := &bufSource{data: append([]float32(nil), data...), ch: 2, rate: 48000}
	p.st = newStretch(p.newFXStageForPlayer(src, true))
	p.split = newSplit(p.st)
	got := drain(p.split)
	// A window in the middle: the stretch's own start and final block are not
	// the steady song the chain is being measured on.
	mid := len(got) / 2
	return rmsOf(got[mid-frames : mid+frames])
}

// A chain set on the Player reaches the audio it plays: a +12 dB bell at 1 kHz
// makes a 1 kHz sine four times louder, and enabling the EQ bypass brings the
// same chain back to unity.
func TestPlayerEffectChainGainRMS(t *testing.T) {
	data := sineAmp(48000, 1, 1000, 0.25)
	in := rmsOf(data)
	for _, tc := range []struct {
		name     string
		hz       float64
		bypassEQ bool
		want     float64
	}{
		{"1 kHz bell", 1000, false, 4},
		{"1 kHz bell eq bypassed", 1000, true, 1},
		{"high band bell at 10 kHz", 10000, false, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hz := tc.hz
			if hz == 10000 {
				// The same +12 dB, but through the strip's HF band, which the
				// UI's High Gain knob edits.
				p := zeroBands(effects.Default())
				p.BypassEQ = false
				p.EQ.HF = effects.Band{Hz: hz, GainDB: 12, Q: 1, Bell: true}
				var pl Player
				pl.SetEffectChain(effects.Chain{Nodes: []effects.Node{{
					ID: "strip-1", Kind: effects.KindStrip, Bypass: false, Params: p,
				}}})
				tone := sineAmp(48000, 1, hz, 0.25)
				ratio := playerChainRMS(t, &pl, tone, 8192) / rmsOf(tone)
				t.Logf("%s RMS ratio = %.3f", tc.name, ratio)
				if math.Abs(ratio-tc.want) > 0.1*tc.want {
					t.Fatalf("output RMS ratio = %.3f, want about %v", ratio, tc.want)
				}
				return
			}
			var pl Player
			pl.SetEffectChain(eqPeakChain(hz, tc.bypassEQ))
			ratio := playerChainRMS(t, &pl, data, 8192) / in
			t.Logf("%s RMS ratio = %.3f", tc.name, ratio)
			if math.Abs(ratio-tc.want) > 0.1*tc.want {
				t.Fatalf("output RMS ratio = %.3f, want about %v", ratio, tc.want)
			}
		})
	}
}

// readSettledRMS reads bufs buffers from the stage and returns the RMS of the
// last measure of them, after the filter and gain ramp have settled.
func readSettledRMS(t *testing.T, f *fxStage, bufs, measure int) float64 {
	t.Helper()
	buf := make([]float32, 4096)
	var sum float64
	var count int
	for i := 0; i < bufs; i++ {
		n, err := f.Read(buf)
		if n == 0 || err != nil {
			t.Fatalf("read %d/%d: n=%d err=%v", i, bufs, n, err)
		}
		if i < bufs-measure {
			continue
		}
		for _, v := range buf[:n] {
			sum += float64(v) * float64(v)
		}
		count += n
	}
	return math.Sqrt(sum / float64(count))
}

// Changing only a node's gain on an already playing stage reconfigures that
// node in place: its output goes from unity to four times louder and the peak
// meter moves away from the passthrough reading.
func TestPlayerChainOneParamChangesLive(t *testing.T) {
	const rate = 48000
	data := sineAmp(rate, 4, 1000, 0.25)
	in := rmsOf(data)
	flat := eqPeakChain(1000, false)
	flat.Nodes[0].Params.EQ.HMF.GainDB = 0
	loud := eqPeakChain(1000, false)

	var p Player
	p.SetEffectChain(flat)
	f := p.newFXStageForPlayer(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: rate}, true)
	if f.chain != &p.fxChain {
		t.Fatal("the stage does not read the Player's own chain atomic")
	}
	before := f.nodes[0]
	quiet := readSettledRMS(t, f, 4, 2)
	quietPeak, _ := p.EffectMetrics()

	p.SetEffectChain(loud)
	loudRMS := readSettledRMS(t, f, 4, 2)
	loudPeak, _ := p.EffectMetrics()
	if f.nodes[0] != before {
		t.Fatal("changing one field rebuilt the node instead of reconfiguring it")
	}

	t.Logf("flat/input RMS = %.3f, boosted/flat RMS = %.3f, peak %.1f -> %.1f dB", quiet/in, loudRMS/quiet, quietPeak, loudPeak)
	if ratio := quiet / in; math.Abs(ratio-1) > 0.1 {
		t.Fatalf("flat output RMS ratio = %.3f, want 1", ratio)
	}
	if ratio := loudRMS / quiet; math.Abs(ratio-4) > 0.4 {
		t.Fatalf("changed output ratio = %.3f, want 4", ratio)
	}
	if loudPeak <= quietPeak+6 {
		t.Fatalf("meter peak = %.1f dB with the boost against %.1f dB passthrough, want it to move", loudPeak, quietPeak)
	}
}

// Turning the EQ bypass off on a playing stage switches from the passthrough
// path to the wet one: the same tone goes from unity to four times louder and
// the meter leaves the passthrough reading. This is the DSP side of the
// reported "EQ bypass off, High Gain up, nothing changes".
func TestPlayerChainEQUnbypassChangesLive(t *testing.T) {
	const rate = 48000
	data := sineAmp(rate, 4, 1000, 0.25)
	in := rmsOf(data)
	bypassed := eqPeakChain(1000, true)
	active := eqPeakChain(1000, false)

	var p Player
	p.SetEffectChain(bypassed)
	f := p.newFXStageForPlayer(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: rate}, true)
	flat := readSettledRMS(t, f, 4, 2)
	flatPeak, _ := p.EffectMetrics()

	p.SetEffectChain(active)
	wet := readSettledRMS(t, f, 4, 2)
	wetPeak, _ := p.EffectMetrics()

	t.Logf("bypassed/input RMS = %.3f, wet/input RMS = %.3f, peak %.1f -> %.1f dB", flat/in, wet/in, flatPeak, wetPeak)
	if ratio := flat / in; math.Abs(ratio-1) > 0.1 {
		t.Fatalf("bypassed output RMS ratio = %.3f, want 1", ratio)
	}
	if ratio := wet / in; math.Abs(ratio-4) > 0.4 {
		t.Fatalf("unbypassed output RMS ratio = %.3f, want 4", ratio)
	}
	if wetPeak <= flatPeak+6 {
		t.Fatalf("meter peak = %.1f dB unbypassed against %.1f dB bypassed, want it to move", wetPeak, flatPeak)
	}
}

// A lifted EQ is still silent while its node's own Bypass is on: the stage
// takes the passthrough path and both the sound and the meter stay put. This
// is the DSP face of the report; an app that toggles only Params.BypassEQ and
// leaves Node.Bypass on shows exactly these values.
func TestPlayerChainNodeUnbypassChangesLive(t *testing.T) {
	const rate = 48000
	data := sineAmp(rate, 4, 1000, 0.25)
	in := rmsOf(data)
	nodeOff := eqPeakChain(1000, false)
	nodeOff.Nodes[0].Bypass = true
	nodeOn := eqPeakChain(1000, false)

	var p Player
	p.SetEffectChain(nodeOff)
	f := p.newFXStageForPlayer(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: rate}, true)
	dead := readSettledRMS(t, f, 4, 2)
	deadPeak, _ := p.EffectMetrics()

	p.SetEffectChain(nodeOn)
	wet := readSettledRMS(t, f, 4, 2)
	wetPeak, _ := p.EffectMetrics()

	t.Logf("node bypassed/input RMS = %.3f, node active/input RMS = %.3f, peak %.1f -> %.1f dB", dead/in, wet/in, deadPeak, wetPeak)
	if ratio := dead / in; math.Abs(ratio-1) > 0.1 {
		t.Fatalf("node bypassed output RMS ratio = %.3f, want 1", ratio)
	}
	if ratio := wet / in; math.Abs(ratio-4) > 0.4 {
		t.Fatalf("node active output RMS ratio = %.3f, want 4", ratio)
	}
	if wetPeak <= deadPeak+6 {
		t.Fatalf("meter peak = %.1f dB active against %.1f dB bypassed, want it to move", wetPeak, deadPeak)
	}
}

// eqNode is a digital EQ node whose third peak sits at hz with gain dB.
func eqNode(id string, hz, gainDB float64, bypass bool) effects.Node {
	p := effects.EQDefault()
	p.Bands[3] = effects.EQBand{Type: effects.EQTypePeak, FreqHz: hz, GainDB: gainDB, Q: 1, On: true}
	return effects.Node{ID: id, Kind: effects.KindEQ, Bypass: bypass, EQ: p}
}

// A neutral EQ node is sample-exact passthrough: its seven identity sections
// and unity output trim must not colour even an arbitrary stereo buffer.
func TestFXEQNeutralIsExact(t *testing.T) {
	data := make([]float32, 4096*2)
	for i := range 4096 {
		v := float32(math.Sin(2 * math.Pi * 997 * float64(i) / 48000))
		data[2*i] = v
		data[2*i+1] = -0.25*v + 0.01
	}
	data[2*777], data[2*777+1] = 0.9, -0.7

	c := effects.Chain{Nodes: []effects.Node{eqNode("eq-1", 1000, 0, false)}}
	f, _ := fxWithChain(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: 48000}, c)
	got := drain(f)
	if len(got) != len(data) {
		t.Fatalf("read %d samples, want %d", len(got), len(data))
	}
	for i := range data {
		if got[i] != data[i] {
			t.Fatalf("sample %d = %v, want %v", i, got[i], data[i])
		}
	}
}

// A +12 dB digital bell at 1 kHz makes a 1 kHz sine four times louder, and a
// bypassed EQ node leaves it exactly at unity.
func TestFXEQGainAndBypass(t *testing.T) {
	const rate = 48000
	data := sineAmp(rate, 1, 1000, 0.25)
	in := rmsOf(data)
	for _, tc := range []struct {
		name   string
		bypass bool
		want   float64
	}{
		{"active +12 dB", false, 4},
		{"bypassed", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := effects.Chain{Nodes: []effects.Node{eqNode("eq-1", 1000, 12, tc.bypass)}}
			f, _ := fxWithChain(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: rate}, c)
			got := drain(f)
			ratio := rmsOf(got[len(got)-2*8192:]) / in
			t.Logf("%s RMS ratio = %.3f", tc.name, ratio)
			if math.Abs(ratio-tc.want) > 0.1*tc.want {
				t.Fatalf("output RMS ratio = %.3f, want about %v", ratio, tc.want)
			}
		})
	}
}

// A strip and a digital EQ in one chain both contribute: two +6 dB boosts at
// 1 kHz stack to four times the input, not two.
func TestFXChainStripAndEQ(t *testing.T) {
	const rate = 48000
	strip := zeroBands(effects.Default())
	strip.BypassEQ = false
	strip.EQ.HMF = effects.Band{Hz: 1000, GainDB: 6, Q: 1, Bell: true}
	c := effects.Chain{Nodes: []effects.Node{stripNode("strip-1", strip), eqNode("eq-1", 1000, 6, false)}}
	data := sineAmp(rate, 1, 1000, 0.25)
	in := rmsOf(data)
	f, _ := fxWithChain(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: rate}, c)
	got := drain(f)
	ratio := rmsOf(got[len(got)-2*8192:]) / in
	t.Logf("strip + EQ RMS ratio = %.3f", ratio)
	if math.Abs(ratio-4) > 0.4 {
		t.Fatalf("output RMS ratio = %.3f, want about 4", ratio)
	}
}

// Changing only one band's gain on an already playing EQ node reconfigures
// that same node in place: the tone goes from unity to four times louder and
// the peak meter moves off the passthrough reading.
func TestFXEQOneBandChangesLive(t *testing.T) {
	const rate = 48000
	data := sineAmp(rate, 4, 1000, 0.25)
	in := rmsOf(data)
	flat := effects.Chain{Nodes: []effects.Node{eqNode("eq-1", 1000, 0, false)}}
	loud := effects.Chain{Nodes: []effects.Node{eqNode("eq-1", 1000, 12, false)}}

	var p Player
	p.SetEffectChain(flat)
	f := p.newFXStageForPlayer(&bufSource{data: append([]float32(nil), data...), ch: 2, rate: rate}, true)
	before := f.nodes[0]
	quiet := readSettledRMS(t, f, 4, 2)
	quietPeak, _ := p.EffectMetrics()

	p.SetEffectChain(loud)
	boosted := readSettledRMS(t, f, 4, 2)
	loudPeak, _ := p.EffectMetrics()
	if f.nodes[0] != before {
		t.Fatal("changing one EQ band rebuilt the node instead of reconfiguring it")
	}

	t.Logf("flat/input RMS = %.3f, boosted/flat RMS = %.3f, peak %.1f -> %.1f dB", quiet/in, boosted/quiet, quietPeak, loudPeak)
	if ratio := quiet / in; math.Abs(ratio-1) > 0.1 {
		t.Fatalf("neutral output RMS ratio = %.3f, want 1", ratio)
	}
	if ratio := boosted / quiet; math.Abs(ratio-4) > 0.4 {
		t.Fatalf("changed output ratio = %.3f, want 4", ratio)
	}
	if loudPeak <= quietPeak+6 {
		t.Fatalf("meter peak = %.1f dB with the boost against %.1f dB passthrough, want it to move", loudPeak, quietPeak)
	}
}
