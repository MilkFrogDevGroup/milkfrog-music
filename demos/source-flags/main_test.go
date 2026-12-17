package main

import (
	"image/png"

	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/sourceflags"
)

func picker() (*demo, *ui.Tester) {
	d := newDemo(append(catalog, catalog[0]), rand.New(rand.NewPCG(7, 89)))
	tt := ui.NewTester(d.view, 1120, 720)
	tt.Frame()
	return d, tt
}

// Opening should stagger at most five banners; hover only previews, clicking switches, and Escape cancels.
func TestSourceFlagsInteraction(t *testing.T) {
	d, tt := picker()
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
	}
	advance := func(dt time.Duration) { tt.Advance(dt); tt.Frame() }
	click("切换音源")
	if !d.Open || len(d.Sources) != 5 {
		t.Fatal("picker was not opened or capped")
	}
	seen := map[time.Duration]bool{}
	for _, f := range d.Flags {
		if seen[f.Delay] {
			t.Fatal("identical drop times")
		}
		seen[f.Delay] = true
	}
	advance(time.Second)
	tt.Move(780, 300)
	advance(350 * time.Millisecond)
	if !d.Flags[1].Focused || d.Current != 0 {
		t.Fatal("hover did not preview only")
	}
	tt.Move(20, 600)
	advance(350 * time.Millisecond)
	if d.Flags[1].Focused {
		t.Fatal("hover stuck on previous Banner")
	}
	click(catalog[2].Name)
	advance(time.Second)
	if d.wipe == nil || d.Current != 0 || d.wipe.next != 2 {
		t.Fatal("the old source must stay visible until the wipe finishes")
	}
	tt.Key(0, ui.Key4)
	tt.Key(0, ui.KeyEscape)
	tt.ClickAt(560, 300)
	advance(999 * time.Millisecond)
	if d.wipe == nil || d.wipe.next != 2 {
		t.Fatal("input interrupted the wipe or changed the pending source")
	}
	advance(time.Millisecond)
	if d.Current != 2 || d.Open {
		t.Fatal("selection did not update Current source and close")
	}
	click("切换音源")
	advance(140 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	advance(time.Second)
	if d.Open || d.Current != 2 {
		t.Fatal("escape during drop changed selection")
	}
	click("切换音源")
	advance(time.Second)
	tt.ClickAt(8, 400)
	advance(time.Second)
	if d.Open || d.Current != 2 {
		t.Fatal("outside click did not dismiss")
	}
}

// Hover extends the chosen Banner, including its hit area; leaving retracts it without changing Sources.
func TestBannerExtension(t *testing.T) {
	d, tt := picker()
	if err := tt.Click("切换音源"); err != nil {
		t.Fatal(err)
	}
	advance := func() { tt.Advance(time.Second); tt.Frame() }
	advance()
	bounds := func(i int) ui.Rect {
		t.Helper()
		r, ok := tt.Find(catalog[i].Name)
		if !ok {
			t.Fatalf("missing source %d", i)
		}
		return r
	}
	bottom := func(r ui.Rect) float32 { return r.Y + r.H }
	qq, net, nav, local, bili := bounds(1), bounds(0), bounds(2), bounds(3), bounds(4)
	if !(local.X < bili.X && bili.X < net.X && net.X < qq.X && qq.X < nav.X && bottom(net) > bottom(bili) && bottom(bili) > bottom(local) && bottom(net) > bottom(qq) && bottom(qq) > bottom(nav)) {
		t.Fatal("the center flag must hang lowest with two stepped tails on each side")
	}
	x := qq.X + qq.W/4
	tt.Move(x, 300)
	advance()
	extended := bottom(bounds(1))
	if extended <= bottom(qq) || bottom(bounds(0)) != bottom(net) {
		t.Fatal("hover should extend only the chosen flag")
	}
	tt.Move(x, bottom(qq)+2)
	advance()
	if !d.Flags[1].Focused {
		t.Fatal("newly exposed fabric lost hover")
	}
	tt.Move(20, 600)
	advance()
	if bottom(bounds(1)) != bottom(qq) || d.Current != 0 {
		t.Fatal("leaving should retract without switching")
	}
	tt.Key(0, ui.Key4)
	tt.Advance(sourceflags.WipeDuration)
	tt.Frame()
	if d.Current != 1 || d.Open {
		t.Fatal("the fourth shortcut should select the fourth visible flag")
	}
}

// Inspect the resting view, stagger, and rotating arc pairs against actual source artwork.
func TestSourceFlagsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for review")
	}
	_, tt := picker()
	save := func(Name string, dt time.Duration) {
		t.Helper()
		tt.Advance(dt)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, Name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	save("home", 0)
	if err := tt.Click("切换音源"); err != nil {
		t.Fatal(err)
	}
	save("drop", 168*time.Millisecond)
	save("Flags", time.Second)
	tt.Move(780, 300)
	save("arrival", 185*time.Millisecond)
	save("focus", 60*time.Millisecond)
	save("assembly", 90*time.Millisecond)
	save("docking", 70*time.Millisecond)
	save("qq", 430*time.Millisecond)
	save("qq-turn", 3*time.Second)
	tt.Move(1000, 240)
	save("nav", 720*time.Millisecond)
	tt.Move(560, 300)
	save("netease", 720*time.Millisecond)
	tt.Move(780, 300)
	save("before", time.Second)
	tt.ClickAt(780, 300)
	save("reveal-start", 400*time.Millisecond)
	save("reveal", 600*time.Millisecond)
	save("reveal-end", 600*time.Millisecond)
	save("after", 400*time.Millisecond)
	// Fractional window and device scales used to expose a dark horizontal tile boundary.
	tt.SetSize(1066, 692)
	tt.SetScale(1.25)
	if err := tt.Click("切换音源"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	tt.Move(646, 300)
	save("scaled", time.Second)
}
