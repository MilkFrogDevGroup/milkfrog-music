package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/effects"
	"milkfrog-music/internal/netease"
)

// newRealtimeEffectsApp opens the full effects page on a chosen local chain.
func newRealtimeEffectsApp(t *testing.T, s stripState) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = s
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1400)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

// A channel-strip knob reaches the player on the pointer move itself, before
// the pointer is released.
func TestStripKnobReachesPlayerWhilePressed(t *testing.T) {
	a, tt := newRealtimeEffectsApp(t, newStripState())
	knob, ok := tt.Find("High Gain")
	if !ok {
		t.Fatalf("no High Gain knob in %q", tt.Texts())
	}
	was := a.effects.Chain[0].Params.HighGain
	x, y := knob.X+knob.W/2, knob.Y+knob.H/2
	tt.Press(x, y)
	tt.Move(x, y-20)
	tt.Frame()
	mid := a.effects.Chain[0].Params.HighGain
	if mid == was {
		t.Fatal("the knob did not move on the pointer move")
	}
	wantClose(t, "player HF gain mid-drag", a.pl.EffectChain().Nodes[0].Params.EQ.HF.GainDB, float64(mid))

	tt.Move(x, y-40)
	tt.Frame()
	end := a.effects.Chain[0].Params.HighGain
	if end == mid {
		t.Fatal("the second pointer move did not reach the knob")
	}
	wantClose(t, "player HF gain before release", a.pl.EffectChain().Nodes[0].Params.EQ.HF.GainDB, float64(end))
	tt.Release(x, y-40)
}

// The output fader follows the pointer move too, not only the release.
func TestStripOutputFaderReachesPlayerWhilePressed(t *testing.T) {
	a, tt := newRealtimeEffectsApp(t, newStripState())
	fader, ok := tt.Find("Output fader")
	if !ok {
		t.Fatalf("no output fader in %q", tt.Texts())
	}
	x, y := fader.X+fader.W/2, fader.Y+fader.H/2
	tt.Press(x, y)
	tt.Move(x, y+20)
	tt.Frame()
	mid := a.effects.Chain[0].Params.OutputFader
	if mid == 0 {
		t.Fatal("the fader did not move on the pointer move")
	}
	wantClose(t, "player output mid-drag", a.pl.EffectChain().Nodes[0].Params.OutputDB, float64(mid))

	tt.Move(x, y+40)
	tt.Frame()
	end := a.effects.Chain[0].Params.OutputFader
	if end == mid {
		t.Fatal("the second pointer move did not reach the fader")
	}
	wantClose(t, "player output before release", a.pl.EffectChain().Nodes[0].Params.OutputDB, float64(end))
	tt.Release(x, y+40)
}

// Bypass, phase and gate switches change the player on the click's own frame.
func TestStripTogglesReachPlayerSameFrame(t *testing.T) {
	a, tt := newRealtimeEffectsApp(t, newStripState())
	params := func() effects.Params { return a.pl.EffectChain().Nodes[0].Params }

	if err := tt.Click("EQ bypass"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.effects.Chain[0].Params.EQBypass || !params().BypassEQ {
		t.Fatalf("EQ bypass: display %v, player %v", a.effects.Chain[0].Params.EQBypass, params().BypassEQ)
	}

	if err := tt.Click("Dyn bypass"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.effects.Chain[0].Params.DynBypass || !params().BypassDyn {
		t.Fatalf("Dyn bypass: display %v, player %v", a.effects.Chain[0].Params.DynBypass, params().BypassDyn)
	}

	if err := tt.Click("相位反转"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.effects.Chain[0].Params.Phase || !params().Phase {
		t.Fatalf("phase: display %v, player %v", a.effects.Chain[0].Params.Phase, params().Phase)
	}

	if !a.effects.Chain[0].Params.Gate {
		t.Fatal("setup expected the gate on")
	}
	if err := tt.Click("Gate"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.effects.Chain[0].Params.Gate || params().Dyn.Gate.On {
		t.Fatalf("gate: display %v, player %v", a.effects.Chain[0].Params.Gate, params().Dyn.Gate.On)
	}
}

// A drop, a removal and a reorder land in the player's chain on the release
// or click frame.
func TestChainEditsReachPlayerSameFrame(t *testing.T) {
	t.Run("drop", func(t *testing.T) {
		a, tt := newRealtimeEffectsApp(t, stripState{Seq: 1})
		src, ok := tt.Find("拖动 Channel Strip 到效果器链")
		if !ok {
			t.Fatalf("no library item in %q", tt.Texts())
		}
		dst, ok := tt.Find("空效果器槽")
		if !ok {
			t.Fatalf("no empty slot in %q", tt.Texts())
		}
		x, y := src.X+src.W/2, src.Y+src.H/2
		tx, ty := dst.X+dst.W*0.55, dst.Y+dst.H/2
		tt.Press(x, y)
		tt.Move(x+8, y)
		tt.Move(tx, ty)
		tt.Frame()
		tt.Release(tx, ty)
		tt.Frame()
		c := a.pl.EffectChain()
		if len(c.Nodes) != 1 || c.Nodes[0].Kind != effects.KindStrip {
			t.Fatalf("player chain after drop = %+v, want one strip", c.Nodes)
		}
	})

	t.Run("remove", func(t *testing.T) {
		a, tt := newRealtimeEffectsApp(t, newStripState())
		if err := tt.Click("移除 Channel Strip"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if c := a.pl.EffectChain(); len(c.Nodes) != 0 {
			t.Fatalf("player chain after remove = %+v, want empty", c.Nodes)
		}
	})

	t.Run("reorder", func(t *testing.T) {
		s := newStripState()
		s.insert(stripChannelStrip, 2)
		a, tt := newRealtimeEffectsApp(t, s)
		first, ok := tt.Find("Channel Strip 效果器节点 1")
		if !ok {
			t.Fatalf("no first node in %q", tt.Texts())
		}
		second, ok := tt.Find("Channel Strip 效果器节点 2")
		if !ok {
			t.Fatalf("no second node in %q", tt.Texts())
		}
		x, y := first.X+first.W/2, first.Y+first.H/2
		tx, ty := second.X+second.W*0.8, second.Y+second.H/2
		tt.Press(x, y)
		tt.Move(x+8, y)
		tt.Move(tx, ty)
		tt.Frame()
		tt.Release(tx, ty)
		tt.Frame()
		c := a.pl.EffectChain()
		if len(c.Nodes) != 2 || c.Nodes[0].ID != "strip-2" || c.Nodes[1].ID != "strip-1" {
			t.Fatalf("player order after reorder = %+v, want strip-2, strip-1", c.Nodes)
		}
	})
}

// A plain frame, with no input at all, still pushes a changed strip to the
// player: syncEffectsAudio runs on every build, not only on an event.
func TestEffectsPageSyncsOnEveryFrame(t *testing.T) {
	a, tt := newRealtimeEffectsApp(t, newStripState())
	a.effects.Chain[0].Params.HighGain = 9
	tt.Frame()
	wantClose(t, "player HF gain on an idle frame", a.pl.EffectChain().Nodes[0].Params.EQ.HF.GainDB, 9)
}

// The audio push is immediate while the 200 ms debounce belongs to the save:
// the player is already on the new gain with the save timer still pending.
func TestEffectsAudioIsPushedBeforeSaveDebounce(t *testing.T) {
	a, tt := newRealtimeEffectsApp(t, newStripState())
	if a.effectsSaveTimer != nil {
		a.effectsSaveTimer.Stop()
	}
	a.effectsSaveTimer = nil
	knob, ok := tt.Find("High Gain")
	if !ok {
		t.Fatalf("no High Gain knob in %q", tt.Texts())
	}
	x, y := knob.X+knob.W/2, knob.Y+knob.H/2
	tt.Press(x, y)
	tt.Move(x, y-20)
	tt.Frame()
	gain := a.effects.Chain[0].Params.HighGain
	wantClose(t, "player gain before the save timer", a.pl.EffectChain().Nodes[0].Params.EQ.HF.GainDB, float64(gain))
	if a.settings.EffectsChain == nil || a.settings.EffectsChain.Nodes[0].Params.EQ.HF.GainDB != a.pl.EffectChain().Nodes[0].Params.EQ.HF.GainDB {
		t.Error("the in-memory settings copy did not follow the player")
	}
	if a.effectsSaveTimer == nil {
		t.Error("the save was not scheduled")
	}
	tt.Release(x, y-20)
	if a.effectsSaveTimer != nil {
		a.effectsSaveTimer.Stop()
	}
}
