package player

import (
	"math"
	"testing"

	"milkfrog-music/internal/effects"
)

// neutralResetParams mirrors the DSP side of app's channelStrip.resetToNeutral.
// The app test pins resetToNeutral's fields; this test proves that contract is
// sample-exact through the real fxStage. Keep the two in sync.
func neutralResetParams() effects.Params {
	d := effects.Default()
	p := d
	p.BypassEQ, p.BypassDyn = true, true
	p.Phase = false
	p.InputTrimDB, p.OutputDB = 0, 0
	p.EQ.HPFHz, p.EQ.LPFHz = 0, 0
	p.EQ.HF = effects.Band{Hz: effects.NormToHF(0.6), GainDB: 0, Q: d.EQ.HF.Q, Bell: false}
	p.EQ.HMF = effects.Band{Hz: effects.NormToHMF(0.55), GainDB: 0, Q: 1.2, Bell: d.EQ.HMF.Bell}
	p.EQ.LMF = effects.Band{Hz: effects.NormToLMF(0.4), GainDB: 0, Q: 1, Bell: d.EQ.LMF.Bell}
	p.EQ.LF = effects.Band{Hz: effects.NormToLF(0.35), GainDB: 0, Q: d.EQ.LF.Q, Bell: true}
	p.Dyn.ThresholdDB, p.Dyn.Ratio, p.Dyn.KneeDB, p.Dyn.MakeupDB = 0, 1, 0, 0
	p.Dyn.AttackMS, p.Dyn.ReleaseMS = 10, 400
	p.Dyn.Gate = effects.GateParams{On: false, ThresholdDB: 0, RangeDB: 0, ReleaseMS: effects.NormToReleaseS(0.5) * 1000}
	return p.Clamp()
}

// A reset-to-neutral strip leaves every sample exactly as it came in, the same
// way the bypassed cases in TestFXBypassIsExact do.
func TestFXNeutralResetIsExact(t *testing.T) {
	data := make([]float32, 4096*2)
	for i := 0; i < 4096; i++ {
		v := float32(math.Sin(2 * math.Pi * 997 * float64(i) / 48000))
		data[2*i] = v
		data[2*i+1] = -0.25*v + 0.01
	}
	data[2*777], data[2*777+1] = 0.9, -0.7

	want := append([]float32(nil), data...)
	src := &bufSource{data: append([]float32(nil), data...), ch: 2, rate: 48000}
	chain := effects.Chain{Nodes: []effects.Node{{
		ID: "neutral", Kind: effects.KindStrip, Params: neutralResetParams(),
	}}}
	f, _ := fxWithChain(src, chain)
	got := drain(f)
	if len(got) != len(want) {
		t.Fatalf("read %d samples, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sample %d = %v, want %v", i, got[i], want[i])
		}
	}
}
