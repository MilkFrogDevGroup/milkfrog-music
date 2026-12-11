package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
)

func newChainTestApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1400)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

func dropLibraryIntoChain(t *testing.T, tt *ui.Tester) {
	t.Helper()
	src, ok := tt.Find("拖动 Channel Strip 到效果器链")
	if !ok {
		t.Fatalf("no library item in %q", tt.Texts())
	}
	dst, ok := tt.Find("Channel Strip 效果器节点 1")
	if !ok {
		dst, ok = tt.Find("空效果器槽")
	}
	if !ok {
		t.Fatalf("no chain drop target in %q", tt.Texts())
	}
	x, y := src.X+src.W/2, src.Y+src.H/2
	tx, ty := dst.X+dst.W*0.8, dst.Y+dst.H/2
	tt.Press(x, y)
	tt.Move(x+8, y)
	tt.Move(tx, ty)
	tt.Frame()
	tt.Release(tx, ty)
	tt.Frame()
	tt.Frame()
}

// Removing the last node must leave a stable empty chain that still renders
// and accepts a new effect. The old code removed while still walking the
// chain, so a click could index past the shortened slice.
func TestEffectsChainRemoveOnlyNodeStaysStable(t *testing.T) {
	a, tt := newChainTestApp(t)
	if err := tt.Click("移除 Channel Strip"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if len(a.effects.Chain) != 0 || a.effects.Selected != 0 {
		t.Fatalf("removed node: %d left, selected %d", len(a.effects.Chain), a.effects.Selected)
	}
	if _, ok := tt.Find("空效果器槽"); !ok {
		t.Fatalf("no empty slot after removing the last node: %q", tt.Texts())
	}
	dropLibraryIntoChain(t, tt)
	if len(a.effects.Chain) != 1 {
		t.Fatalf("dropped after emptying: %d nodes, want 1", len(a.effects.Chain))
	}
	if got := a.effects.Chain[0].ID; got != a.effects.Selected {
		t.Errorf("new node %d is not selected (%d)", got, a.effects.Selected)
	}
	if _, ok := tt.Find("High Gain"); !ok {
		t.Fatalf("strip did not come back after the drop: %q", tt.Texts())
	}
	tt.Frame()
}

func twoNodeChain(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a, tt := newChainTestApp(t)
	dropLibraryIntoChain(t, tt)
	if len(a.effects.Chain) != 2 || a.effects.Chain[0].ID != 1 || a.effects.Chain[1].ID != 2 {
		t.Fatalf("setup chain = %+v, want ids 1,2", a.effects.Chain)
	}
	// Give the first node its own gain through the real knob, so a mixed-up
	// index after removal is visible.
	if err := tt.Click("Channel Strip 效果器节点 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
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
		t.Fatalf("first node High Gain = %.2f, want 9", got)
	}
	return a, tt
}

// Deleting either of two nodes removes exactly that node and leaves the
// other node's parameters attached to it.
func TestEffectsChainRemoveNodeKeepsRemainingParams(t *testing.T) {
	t.Run("first", func(t *testing.T) {
		a, tt := twoNodeChain(t)
		if err := tt.Click("移除 Channel Strip"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		if len(a.effects.Chain) != 1 || a.effects.Chain[0].ID != 2 {
			t.Fatalf("after removing the first: %+v", a.effects.Chain)
		}
		if got := a.effects.Chain[0].Params.HighGain; got != 3 {
			t.Errorf("remaining node inherited the removed node's gain: %.2f, want 3", got)
		}
	})
	t.Run("second", func(t *testing.T) {
		a, tt := twoNodeChain(t)
		first, ok := tt.Find("Channel Strip 效果器节点 1")
		if !ok {
			t.Fatalf("no first card in %q", tt.Texts())
		}
		second, ok := tt.Find("Channel Strip 效果器节点 2")
		if !ok {
			t.Fatalf("no second card in %q", tt.Texts())
		}
		remove, ok := tt.Find("移除 Channel Strip")
		if !ok {
			t.Fatalf("no remove button in %q", tt.Texts())
		}
		offX := (remove.X + remove.W/2) - first.X
		offY := (remove.Y + remove.H/2) - first.Y
		tt.ClickAt(second.X+offX, second.Y+offY)
		tt.Frame()
		tt.Frame()
		if len(a.effects.Chain) != 1 || a.effects.Chain[0].ID != 1 {
			t.Fatalf("after removing the second: %+v", a.effects.Chain)
		}
		if got := a.effects.Chain[0].Params.HighGain; got < 8.9 || got > 9.1 {
			t.Errorf("remaining node lost its gain: %.2f, want 9", got)
		}
	})
	t.Run("both in a row", func(t *testing.T) {
		a, tt := twoNodeChain(t)
		if err := tt.Click("移除 Channel Strip"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("移除 Channel Strip"); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ {
			tt.Frame()
		}
		if len(a.effects.Chain) != 0 || a.effects.Selected != 0 {
			t.Fatalf("after deleting both: %d left, selected %d", len(a.effects.Chain), a.effects.Selected)
		}
		if _, ok := tt.Find("空效果器槽"); !ok {
			t.Fatalf("no empty slot after deleting both: %q", tt.Texts())
		}
	})
}
