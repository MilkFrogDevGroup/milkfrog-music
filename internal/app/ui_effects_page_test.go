package app

import (
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
)

// The volume button opens the full-screen page, and Escape closes it before
// Now Playing itself.
func TestEffectsPageOpensFromVolumeButtonAndEscape(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("效果器链"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.effectsOpen {
		t.Fatal("the volume button did not open the effects page")
	}
	if !tt.HasText("FX CHAIN") {
		t.Fatalf("no full-screen page in %q", tt.Texts())
	}
	if _, ok := tt.Find("拖动 Digital EQ 到效果器链"); !ok {
		t.Fatalf("no library in the page: %q", tt.Texts())
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.effectsOpen || !a.effectsClose {
		t.Fatalf("Escape did not start the close: open %v, closing %v", a.effectsOpen, a.effectsClose)
	}
	if !tt.HasText("FX CHAIN") {
		t.Fatal("the page vanished before its close animation")
	}
	if !a.nowPlaying {
		t.Fatal("Escape closed Now Playing with the page")
	}
	tt.Advance(npSettle + 50*time.Millisecond)
	tt.Frame()
	if a.effectsOpen {
		t.Fatal("the effects page stayed open after its close settled")
	}
	if tt.HasText("FX CHAIN") {
		t.Fatal("the effects page still painted after its close settled")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.nowPlaying {
		t.Fatal("a second Escape did not close Now Playing")
	}
}

// ⌘E toggles the page while Now Playing is open.
func TestEffectsPageCmdEToggles(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if !a.effectsOpen {
		t.Fatal("⌘E did not open the effects page")
	}
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if !a.effectsOpen || !a.effectsClose {
		t.Fatalf("⌘E did not start the close: open %v, closing %v", a.effectsOpen, a.effectsClose)
	}
	tt.Advance(npSettle + 50*time.Millisecond)
	tt.Frame()
	if a.effectsOpen {
		t.Fatal("⌘E left the page open after its close settled")
	}
}

// The chevron button in the top bar closes the page, keeping it on screen
// until the slide-out settles.
func TestEffectsPageCloseButton(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = stripState{Seq: 1}
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("效果器链"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.effectsOpen {
		t.Fatal("the volume button did not open the effects page")
	}
	tt.Advance(npSettle + 50*time.Millisecond)
	tt.Frame()
	if err := tt.Click("关闭效果器链"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.effectsOpen || !a.effectsClose {
		t.Fatalf("the chevron did not start the close: open %v, closing %v", a.effectsOpen, a.effectsClose)
	}
	if !tt.HasText("FX CHAIN") {
		t.Fatal("the page vanished before its close animation")
	}
	tt.Advance(npSettle + 50*time.Millisecond)
	tt.Frame()
	if a.effectsOpen || a.effectsClose {
		t.Fatalf("the page stayed open after the chevron close: open %v, closing %v", a.effectsOpen, a.effectsClose)
	}
	if tt.HasText("FX CHAIN") {
		t.Fatal("the effects page still painted after its close settled")
	}
}

// Pulling the top strip down past the threshold starts the slide-out, and
// effectsOpen stays true until the close animation settles.
func TestEffectsPagePullDownCloses(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = stripState{Seq: 1}
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	grip, ok := tt.Find("拖动关闭效果器链")
	if !ok {
		t.Fatalf("no drag grip in %q", tt.Texts())
	}
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	tt.Press(x, y)
	tt.Move(x, y+40)
	tt.Frame()
	if a.effectsClose {
		t.Fatal("a short pull closed the page already")
	}
	tt.Advance(120 * time.Millisecond)
	tt.Move(x, y+120)
	tt.Frame()
	tt.Release(x, y+120)
	tt.Frame()
	if !a.effectsOpen || !a.effectsClose {
		t.Fatalf("release after 120 px: open %v, closing %v", a.effectsOpen, a.effectsClose)
	}
	if !tt.HasText("FX CHAIN") {
		t.Fatal("the page vanished before its close animation")
	}
	tt.Advance(npSettle + 50*time.Millisecond)
	tt.Frame()
	if a.effectsOpen {
		t.Fatal("the page stayed open after the pull-down close settled")
	}
}

// A pull under the threshold springs back and leaves the page open.
func TestEffectsPageShortPullSpringsBack(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = stripState{Seq: 1}
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	grip, ok := tt.Find("拖动关闭效果器链")
	if !ok {
		t.Fatalf("no drag grip in %q", tt.Texts())
	}
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	tt.Press(x, y)
	tt.Advance(200 * time.Millisecond)
	tt.Move(x, y+40)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Release(x, y+40)
	tt.Frame()
	tt.Advance(npSettle + 50*time.Millisecond)
	tt.Frame()
	if !a.effectsOpen || a.effectsClose {
		t.Fatalf("short pull: open %v, closing %v; want it back open", a.effectsOpen, a.effectsClose)
	}
	if !tt.HasText("FX CHAIN") {
		t.Fatal("short pull left the page gone")
	}
}

// The effects page is not a tab of Now Playing any more.
func TestEffectsPageIsNotATab(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	for _, tab := range a.npTabs() {
		if tab.label == "效果器" {
			t.Fatal("the effects tab is still in Now Playing")
		}
	}
}

// Both library cards drag into the full-screen chain, in the order dropped.
func TestEffectsPageDropsBothEffects(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = stripState{Seq: 1}
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1400)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	dropLibraryIntoChain(t, tt)
	tt.Frame()
	src, ok := tt.Find("拖动 Digital EQ 到效果器链")
	if !ok {
		t.Fatalf("no Digital EQ library item in %q", tt.Texts())
	}
	dst, ok := tt.Find("Channel Strip 效果器节点 2")
	if !ok {
		t.Fatalf("no first node in %q", tt.Texts())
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
	if len(a.effects.Chain) != 2 {
		t.Fatalf("chain has %d nodes, want 2", len(a.effects.Chain))
	}
	if a.effects.Chain[0].Kind != stripChannelStrip || a.effects.Chain[1].Kind != stripDigitalEQ {
		t.Fatalf("chain order = %s, %s", a.effects.Chain[0].Kind, a.effects.Chain[1].Kind)
	}
}

// The strip keeps its 480 px console in the page, while the EQ takes the 960
// px page and keeps its 2.35:1 well.
func TestEffectsPagePanelWidths(t *testing.T) {
	_, tt := newChainTestApp(t)
	strip, ok := tt.Find("通道条面板")
	if !ok {
		t.Fatalf("no strip panel in %q", tt.Texts())
	}
	if math.Abs(float64(strip.W-480)) > 1 {
		t.Errorf("strip panel is %.0f px wide, want 480", strip.W)
	}
	dropEQIntoChain(t, tt)
	tt.Frame()
	scope, ok := tt.Find("数字 EQ 频响曲线")
	if !ok {
		t.Fatalf("no EQ scope in %q", tt.Texts())
	}
	if math.Abs(float64(scope.W-934)) > 2 {
		t.Errorf("EQ scope is %.0f px wide, want about 934 (the 960 px panel less padding and border)", scope.W)
	}
	if ratio := scope.W / scope.H; math.Abs(float64(ratio-2.35)) > 0.03 {
		t.Errorf("EQ scope ratio %.2f, want 2.35", ratio)
	}
}

// The empty editor placeholder is the strip's width and sits in the middle of
// the page, so switching between empty and selected states does not shift the
// panel sideways.
func TestEffectsPageEmptyPanelIsCentered(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.effects.Chain = nil
	a.effects.Selected = 0
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1200)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	r, ok := tt.Find("效果器面板占位")
	if !ok {
		t.Fatal("the empty editor placeholder is missing")
	}
	if math.Abs(float64(r.W-effectsContentWidth)) > 2 {
		t.Errorf("placeholder width = %.0f, want %.0f", r.W, effectsContentWidth)
	}
	if center, want := r.X+r.W/2, float32(1440)/2; math.Abs(float64(center-want)) > 2 {
		t.Errorf("placeholder center = %.0f, want %.0f (x %.0f..%.0f)", center, want, r.X, r.X+r.W)
	}
}

// With NM_FRAMES set, saves the full-screen EQ, the full-screen strip, and a
// close-up of the chain row.
func TestEffectsPageFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	id := a.effects.insert(stripDigitalEQ, 2)
	if n := a.effects.node(id); n != nil {
		n.Bypass = false
		n.EQ.applyPreset("vocal")
	}
	a.nowPlaying, a.effectsOpen = true, true
	feed := &fakeSpectrumFeed{playing: true, frame: player.Spectrum{Valid: true, Bands: fakeSpectrumBands()}}
	a.spectrum.feed = feed
	tt := ui.NewTester(a.view, 1440, 1200)
	tt.Advance(time.Second)
	tt.Frame()

	saveImage := func(t *testing.T, dir, name string, img image.Image) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, img)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	save := func(name string) {
		t.Helper()
		saveImage(t, dir, name, tt.Image())
	}
	save("effects-page-eq.png")
	for range 12 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	save("effects-page-spectrum.png")
	save("effects-page-spectrum-smooth.png")

	// SPEC off is its own state: no curve and no floor line, unlike silence.
	if err := tt.Click("频谱显示"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.spectrum.off {
		t.Fatal("SPEC did not switch off for the screenshot")
	}
	save("effects-page-spectrum-off.png")
	if err := tt.Click("频谱显示"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.spectrum.off {
		t.Fatal("SPEC did not switch back on")
	}

	// Silence lets the slow 260ms tail settle instead of blinking the curve
	// away; the panel stays otherwise unchanged.
	feed.frame.Valid = false
	for range 24 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	save("effects-page-silent.png")
	feed.frame.Valid = true
	tt.Frame()

	// A close-up of the chevron button that dismisses the page.
	if btn, ok := tt.Find("关闭效果器链"); ok {
		b := tt.Image().Bounds()
		pad := float32(10)
		x, y := int(btn.X-pad), int(btn.Y-pad)
		w, h := int(btn.W+pad*2), int(btn.H+pad*2)
		x, y = max(0, x), max(0, y)
		w, h = min(w, b.Dx()-x), min(h, b.Dy()-y)
		crop := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(crop, crop.Bounds(), tt.Image(), image.Pt(x, y), draw.Src)
		saveImage(t, dir, "effects-page-close.png", crop)
	}

	// The hover readout replaces the hint and hugs the well's right edge.
	if n := a.effects.node(id); n != nil {
		n.EQ.Hover = n.EQ.Selected
	}
	tt.Frame()
	save("effects-page-hover.png")
	if n := a.effects.node(id); n != nil {
		n.EQ.Hover = -1
	}

	// The chain close-up is the page's top band, where the library, ports and
	// node cards are.
	img := tt.Image()
	b := img.Bounds()
	cropH := min(260, b.Dy())
	crop := image.NewRGBA(image.Rect(0, 0, b.Dx(), cropH))
	draw.Draw(crop, crop.Bounds(), img, image.Pt(0, 0), draw.Src)
	f, err := os.Create(filepath.Join(dir, "effects-page-chain.png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, crop)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatal(err)
	}

	a.effects.Selected = 1
	tt.Frame()
	save("effects-page-strip.png")

	// A bypassed node shows the BYPASSED badge in place of ACTIVE.
	if n := a.effects.node(1); n != nil {
		n.Bypass = true
	}
	tt.Frame()
	save("effects-page-bypassed.png")

	// The sheet half-way down under a pull, before the pointer lets go.
	if grip, ok := tt.Find("拖动关闭效果器链"); ok {
		x, y := grip.X+grip.W/2, grip.Y+grip.H/2
		tt.Press(x, y)
		tt.Move(x, y+120)
		tt.Frame()
		tt.Advance(32 * time.Millisecond)
		tt.Frame()
		save("effects-page-pull.png")
		// Put it back and let go without passing the close threshold.
		tt.Move(x, y)
		tt.Release(x, y)
		tt.Advance(npSettle + 50*time.Millisecond)
		tt.Frame()
	}
	if !a.effectsOpen || a.effectsClose {
		a.effectsOpen, a.effectsClose = true, false
		tt.Advance(time.Second)
		tt.Frame()
	}

	// Emptying the chain shows the dashed slot, the dim 未接线 badge and the
	// panel placeholder.
	a.effects.Chain = nil
	a.effects.Selected = 0
	tt.Frame()
	save("effects-page-empty.png")
}
