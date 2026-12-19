package app

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
)

// ⌘E opens the full-screen page, and Escape closes it before Now Playing
// itself.
func TestEffectsPageOpensFromShortcutAndEscape(t *testing.T) {
	a := proTestApp()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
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
	a := proTestApp()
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
	a := proTestApp()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = stripState{Seq: 1}
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if !a.effectsOpen {
		t.Fatal("⌘E did not open the effects page")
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
	a := proTestApp()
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
	a := proTestApp()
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

// The effects entrance closes the pro block, after the analysis panes and
// before the queue, but choosing it opens the page without changing the
// pane.
func TestEffectsEntryIsNotAPaneTab(t *testing.T) {
	a := proTestApp()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	entries := a.npTabs()
	analysis, effects, queue := -1, -1, -1
	for i, tab := range entries {
		switch {
		case tab.label == "分析":
			analysis = i
		case tab.label == "待播清单":
			queue = i
		case tab.label == "效果器":
			effects = i
			if !tab.effects || tab.pane != -1 {
				t.Fatalf("the effects entry is a pane: %+v", tab)
			}
		}
	}
	if analysis < 0 || queue < 0 || effects != queue-1 || effects < analysis {
		t.Fatalf("analysis at %d, effects entry at %d, queue at %d: want the entry last of the pro block",
			analysis, effects, queue)
	}

	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneLyrics
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	aTab, ok := tt.Find("分析")
	if !ok {
		t.Fatalf("no analysis tab in %q", tt.Texts())
	}
	entry, ok := tt.Find("效果器")
	if !ok {
		t.Fatalf("no effects entry in %q", tt.Texts())
	}
	if entry.X <= aTab.X || entry.Y != aTab.Y {
		t.Errorf("effects entry at %v,%v, analysis at %v,%v: want it to its right", entry.X, entry.Y, aTab.X, aTab.Y)
	}
	if err := tt.Click("效果器"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.npPane != paneLyrics {
		t.Errorf("the effects entrance chose pane %d", a.npPane)
	}
	if !a.effectsOpen {
		t.Fatal("the effects entrance did not open the page")
	}
}

// With the professional mode off, its analysis, effects entrance and volume
// icon are all gone, and ⌘E leaves the page closed.
func TestProModeOffHidesAnalysisAndEffects(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	for _, tab := range a.npTabs() {
		if tab.label == "分析" || tab.label == "效果器" {
			t.Fatalf("professional mode is off, but npTabs has %q", tab.label)
		}
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	for _, label := range []string{"分析", "效果器", "效果器 开", "效果器 关"} {
		if _, ok := tt.Find(label); ok {
			t.Errorf("professional mode is off, but %q is shown", label)
		}
	}
	tt.Key(ui.Cmd, ui.KeyE)
	tt.Frame()
	if a.effectsOpen {
		t.Fatal("⌘E opened the effects page while professional mode was off")
	}
}

// The professional mode switch applies in the same process: the row and the
// volume icon come back, and turning it off closes a page already open.
func TestProModeSwitchAppliesImmediately(t *testing.T) {
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	defer func() { setThemeSource = oldSource }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsSection = settingsExperimental
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true

	settingsTT := ui.NewTester(a.settingsView, 760, 720)
	settingsTT.Frame()
	settingsTT.Advance(250 * time.Millisecond)
	settingsTT.Frame()
	if err := settingsTT.Click("切换：专业模式"); err != nil {
		t.Fatal(err)
	}
	settingsTT.Frame()
	if !a.settings.ProMode {
		t.Fatal("the professional mode switch did not turn on")
	}
	saved, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var onDisk settings
	if err := json.Unmarshal(saved, &onDisk); err != nil {
		t.Fatal(err)
	}
	if !onDisk.ProMode {
		t.Fatal("the professional mode was not saved")
	}

	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("分析") {
		t.Fatal("the analysis tab did not come back without a restart")
	}
	if _, ok := tt.Find("效果器 开"); !ok {
		t.Fatal("the volume icon did not come back without a restart")
	}
	if err := tt.Click("效果器"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.effectsOpen {
		t.Fatal("the effects entrance did not open the page")
	}

	if err := settingsTT.Click("切换：专业模式"); err != nil {
		t.Fatal(err)
	}
	settingsTT.Frame()
	if a.settings.ProMode {
		t.Fatal("the professional mode switch did not turn off")
	}
	if a.effectsOpen {
		t.Fatal("turning professional mode off left the effects page open")
	}
	tt.Advance(npSettle + 50*time.Millisecond)
	tt.Frame()
	if tt.HasText("分析") {
		t.Fatal("the analysis tab stayed after professional mode went off")
	}
	if _, ok := tt.Find("效果器 开"); ok {
		t.Fatal("the volume icon stayed after professional mode went off")
	}
}

// Hiding the analysis with professional mode off does not move the ⌘
// numbers of the other panes.
func TestProModeShortcutsStayOnTheirPanes(t *testing.T) {
	for _, pro := range []bool{false, true} {
		t.Run(map[bool]string{false: "off", true: "on"}[pro], func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.ProMode = pro
			a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
			a.pl.SetLyrics(nil)
			a.nowPlaying = true
			tt := ui.NewTester(a.view, 1200, 900)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			for key, pane := range map[ui.Key]int{
				ui.Key1: paneLyrics, ui.Key2: paneStage, ui.Key4: paneQueue,
				ui.Key5: paneWall, ui.Key6: paneComments,
			} {
				a.npPane = paneLyrics
				tt.Key(ui.Cmd, key)
				tt.Frame()
				if a.npPane != pane {
					t.Errorf("⌘%v chose pane %d, want %d", key-ui.Key1+1, a.npPane, pane)
				}
			}
			a.npPane = paneLyrics
			tt.Key(ui.Cmd, ui.Key3)
			tt.Frame()
			if pro && a.npPane != paneAnalysis {
				t.Errorf("⌘3 chose pane %d, want the analysis", a.npPane)
			}
			if !pro && a.npPane != paneLyrics {
				t.Errorf("⌘3 chose hidden pane %d with professional mode off", a.npPane)
			}
		})
	}
}

// The slider icon switches the whole chain: off hands the player an empty
// chain, on restores every node's parameters, and the state survives a
// restart.
func TestEffectsPowerSwitch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a := proTestApp()
	a.settings.path = path
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.effects.Chain[0].Bypass = false
	a.effects.Chain[0].Params.EQBypass = false
	a.effects.Chain[0].Params.HighGain = 6
	a.syncEffectsAudio()
	before := a.pl.EffectChain()
	if len(before.Nodes) != 1 || before.Nodes[0].Params.EQ.HF.GainDB != 6 {
		t.Fatalf("player chain before the switch = %+v", before)
	}
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("效果器 开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.EffectsOn {
		t.Fatal("the slider icon left the chain on")
	}
	if got := a.pl.EffectChain(); len(got.Nodes) != 0 {
		t.Fatalf("player chain while off = %+v, want empty", got)
	}
	if a.settings.EffectsChain == nil || !reflect.DeepEqual(*a.settings.EffectsChain, before) {
		t.Fatalf("saved chain while off = %+v, want %+v", a.settings.EffectsChain, before)
	}
	if _, ok := tt.Find("效果器 关"); !ok {
		t.Fatalf("no off icon in %q", tt.Texts())
	}
	if err := a.settings.save(); err != nil {
		t.Fatal(err)
	}
	loaded := loadSettingsFile(path)
	if loaded.EffectsOn {
		t.Fatal("the off state did not survive the settings round trip")
	}
	restarted := newTestApp()
	restarted.settings = loaded
	restarted.loadEffectsSettings()
	if got := restarted.pl.EffectChain(); len(got.Nodes) != 0 {
		t.Fatalf("restarted player chain = %+v, want empty", got)
	}

	if err := tt.Click("效果器 关"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	after := a.pl.EffectChain()
	if len(after.Nodes) != len(before.Nodes) || !reflect.DeepEqual(after.Nodes[0].Params, before.Nodes[0].Params) ||
		after.Nodes[0].EQ != before.Nodes[0].EQ {
		t.Fatalf("player chain after turning back on = %+v, want %+v", after, before)
	}
}

// Both library cards drag into the full-screen chain, in the order dropped.
func TestEffectsPageDropsBothEffects(t *testing.T) {
	a := proTestApp()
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
	a := proTestApp()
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
	a := proTestApp()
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

// With NM_FRAMES set, saves Now Playing with professional mode on and off,
// and the volume-side effects icon at twice the scale.
func TestProModeFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	page := func(pro bool, name string) image.Image {
		t.Helper()
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.ProMode = pro
		a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
		a.pl.SetLyrics(nil)
		a.nowPlaying = true
		tt := ui.NewTester(a.view, 1200, 900)
		tt.Move(600, 450)
		tt.Advance(time.Second)
		tt.Frame()
		img := tt.Image()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		return img
	}

	page(true, "pro-mode-on.png")
	page(false, "pro-mode-off.png")

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ProMode = true
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.SetScale(2)
	tt.Move(600, 450)
	tt.Advance(time.Second)
	tt.Frame()
	icon, ok := tt.Find("效果器 开")
	if !ok {
		t.Fatalf("no volume-side effects icon in %q", tt.Texts())
	}
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 1200
	pad := float32(8)
	r := image.Rect(
		int((icon.X-pad)*scale), int((icon.Y-pad)*scale),
		int((icon.X+icon.W+pad)*scale), int((icon.Y+icon.H+pad)*scale),
	)
	crop := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(crop, crop.Bounds(), img, r.Min, draw.Src)
	f, err := os.Create(filepath.Join(dir, "pro-mode-effects-icon-2x.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, crop); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	colors := map[color.RGBA]int{}
	for y := crop.Bounds().Min.Y; y < crop.Bounds().Max.Y; y++ {
		for x := crop.Bounds().Min.X; x < crop.Bounds().Max.X; x++ {
			r, g, b, a := crop.At(x, y).RGBA()
			colors[color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}]++
		}
	}
	t.Logf("effects icon crop: %d x %d, %d unique RGBA values", crop.Bounds().Dx(), crop.Bounds().Dy(), len(colors))
	stroke, strokeN := color.RGBA{}, 0
	for c, n := range colors {
		if int(c.R)+int(c.G)+int(c.B) > 0x180 && n > strokeN {
			stroke, strokeN = c, n
		}
	}
	t.Logf("dominant stroke colour #%02x%02x%02x, %d px", stroke.R, stroke.G, stroke.B, strokeN)
}

// With NM_FRAMES set, saves the chain power icon at twice the scale, on and
// off, for the two states to be compared by eye.
func TestEffectsPowerIconFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	for _, state := range []struct {
		on    bool
		label string
		name  string
	}{
		{on: true, label: "效果器 开", name: "effects-on-2x.png"},
		{on: false, label: "效果器 关", name: "effects-off-2x.png"},
	} {
		a := proTestApp()
		a.settings.EffectsOn = state.on
		a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
		a.pl.SetLyrics(nil)
		a.nowPlaying = true
		tt := ui.NewTester(a.view, 1200, 900)
		tt.SetScale(2)
		tt.Move(600, 450)
		tt.Advance(time.Second)
		tt.Frame()
		icon, ok := tt.Find(state.label)
		if !ok {
			t.Fatalf("no %q icon in %q", state.label, tt.Texts())
		}
		img := tt.Image()
		scale := float32(img.Bounds().Dx()) / 1200
		pad := float32(8)
		r := image.Rect(
			int((icon.X-pad)*scale), int((icon.Y-pad)*scale),
			int((icon.X+icon.W+pad)*scale), int((icon.Y+icon.H+pad)*scale),
		)
		crop := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		draw.Draw(crop, crop.Bounds(), img, r.Min, draw.Src)
		f, err := os.Create(filepath.Join(dir, state.name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, crop); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
