package app

import (
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font/gofont/goregular"
	"milkfrog-music/internal/island"
	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
)

// Selecting and resetting the global font changes the actual theme and survives save/reload.
func TestAppFontPickerAppliesAndPersists(t *testing.T) {
	old := availableFontFamilies
	availableFontFamilies = func() []ui.FontFamily { return []ui.FontFamily{{Name: "JetBrains Mono"}} }
	defer func() { availableFontFamilies = old }()
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	var seen string
	tt := ui.NewTester(func(c *ui.Context) {
		a.applyAppFont(c)
		seen = c.Theme().Font
		a.appFontPicker(c)
	}, 500, 240)
	tt.Frame()
	for _, choice := range []string{"JetBrains Mono", "跟随系统字体"} {
		if err := tt.Click("全局字体"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click(choice); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		want := choice
		if choice == "跟随系统字体" {
			want = ""
		}
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		var saved settings
		if err = json.Unmarshal(b, &saved); err != nil {
			t.Fatal(err)
		}
		if seen != want || saved.FontFamily != want || a.settings.FontFamily != want {
			t.Fatalf("font=%q persisted=%q want=%q", seen, saved.FontFamily, want)
		}
	}
}

// Font changes reshape the island at its real position, without changing playback or lyric timing.
func TestAppFontReshapesIslandWithoutRestarting(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Notch, a.settings.NotchLyrics, a.settings.NotchVirtual = true, true, true
	a.pl.Cue([]netease.Track{{ID: 1, Duration: 200000}})
	a.pl.Hold(3 * time.Second)
	a.pl.SetLyrics([]lyrics.Line{{At: time.Second, End: 10 * time.Second, Text: "hello"}})
	n := &notch{a: a}
	now := time.Unix(100, 0)
	n.syncLyrics(now)
	original := n.lyrics.renderer
	version, _ := a.pl.TimelineVersion()
	a.settings.FontFamily = "JetBrains Mono"
	n.syncLyrics(now)
	if n.lyrics.renderer == original || n.lyrics.renderer.Family() != "JetBrains Mono, "+island.SystemFamily() {
		t.Fatal("island did not reshape with global font")
	}
	if got, _ := a.pl.TimelineVersion(); got != version || a.pl.Position() != 3*time.Second || n.lyrics.model.Position(now) != 3*time.Second {
		t.Fatal("font change modified playback")
	}
	a.settings.IslandFont = "system"
	n.syncLyrics(now)
	if n.lyrics.renderer.Family() != island.SystemFamily() {
		t.Fatal("explicit island override lost")
	}
}

// Optional frames inspect the font controls in the real settings layout, without opening windows.
func TestAppFontSettingsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	for _, tc := range []struct {
		name      string
		width     int
		textScale float32
		fontScale float64
	}{
		{"480", 480, 1, 0},
		{"560", 560, 1, 0},
		{"760-100", 760, 1, 0},
		{"760-sys136", 760, 1.3636, 0},
		{"760-custom150", 760, 1, 1.5},
	} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.notch = &notch{a: a}
		a.settings.FontFamily = "JetBrains Mono"
		a.settings.FontScale = tc.fontScale
		a.settingsSection = settingsFont
		tt := ui.NewTesterWith(a.settingsView, tc.width, 720, ui.TesterOptions{
			Preferences: ui.Preferences{TextScale: tc.textScale},
		})
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("font-settings-%s.png", tc.name)))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

// A downloaded font selected globally is restored on restart without overriding an island's system choice.
func TestAppFontRestoresDownloadedFamily(t *testing.T) {
	dir := t.TempDir()
	defer fakeIslandFont(dir)()
	island.Release()
	extendedIslandFont.size = int64(len(goregular.TTF))
	if err := os.WriteFile(filepath.Join(dir, extendedIslandFont.file), goregular.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.settings.FontFamily = island.ExtendedFamily()
	a.settings.IslandFont = "system"
	tt := ui.NewTester(func(c *ui.Context) {
		a.applyAppFont(c)
		ui.Text(c, "Sample 字体").FontSize(14)
	}, 300, 100)
	tt.Frame()
	if !island.InUse() || a.islandFamily() != island.SystemFamily() {
		t.Fatal("global downloaded font was not restored independently of island override")
	}
}

// Default font scaling follows the system text scale live without double-scaling Theme.FontSize.
func TestAppFontScaleFollowsSystemAndNormalizesThemeFontSize(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	var seenZoom, seenThemeSize float32
	tt := ui.NewTesterWith(func(c *ui.Context) {
		a.view(c)
		seenZoom = c.Zoom()
		seenThemeSize = c.Theme().FontSize
	}, 960, 640, ui.TesterOptions{
		Preferences: ui.Preferences{TextScale: 1.3636},
	})
	tt.Frame()
	if math.Abs(float64(seenZoom-1.3636)) > 1e-3 {
		t.Fatalf("initial zoom = %v, want 1.3636", seenZoom)
	}
	if seenThemeSize != baseThemeFontSize {
		t.Fatalf("theme FontSize = %v, want unscaled base %v", seenThemeSize, baseThemeFontSize)
	}
	tt.SetPreferences(ui.Preferences{TextScale: 1.15})
	tt.Frame()
	if math.Abs(float64(seenZoom-1.15)) > 1e-3 {
		t.Fatalf("updated zoom = %v, want 1.15", seenZoom)
	}
	if seenThemeSize != baseThemeFontSize {
		t.Fatalf("theme FontSize after preference update = %v, want %v", seenThemeSize, baseThemeFontSize)
	}
}

// Changing font size in Settings → 通用 → 字体 applies a custom override, persists it, and returns to following system.
func TestAppFontSizeSettingAppliesAndPersists(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsSection = settingsFont
	var seenZoom float32
	tt := ui.NewTesterWith(func(c *ui.Context) {
		a.settingsView(c)
		seenZoom = c.Zoom()
	}, 760, 720, ui.TesterOptions{
		Preferences: ui.Preferences{TextScale: 1.3636},
	})
	tt.Frame()
	if math.Abs(float64(seenZoom-1.3636)) > 1e-3 {
		t.Fatalf("default zoom = %v, want system 1.3636", seenZoom)
	}
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("120%"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err = json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if math.Abs(saved.FontScale-1.2) > 1e-6 || math.Abs(a.settings.FontScale-1.2) > 1e-6 {
		t.Fatalf("saved=%v in-memory=%v want 1.2", saved.FontScale, a.settings.FontScale)
	}
	if math.Abs(float64(seenZoom-1.2)) > 1e-3 {
		t.Fatalf("custom zoom = %v, want 1.2", seenZoom)
	}
	// A custom font scale stays fixed even when the system text scale changes.
	tt.SetPreferences(ui.Preferences{TextScale: 1.5})
	tt.Frame()
	if math.Abs(float64(seenZoom-1.2)) > 1e-3 {
		t.Fatalf("custom zoom drifted to %v after system TextScale changed to 1.5", seenZoom)
	}
	// Switching back to 跟随系统 immediately follows the latest system scale.
	if err := tt.Click("120%"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	b, err = os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	saved = settings{}
	if err = json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.FontScale != 0 || a.settings.FontScale != 0 {
		t.Fatalf("reset saved=%v in-memory=%v want 0", saved.FontScale, a.settings.FontScale)
	}
	if math.Abs(float64(seenZoom-1.5)) > 1e-3 {
		t.Fatalf("restored system zoom = %v, want 1.5", seenZoom)
	}
}

// Custom scales saved in settings.json remain selectable and out-of-range values clamp safely.
func TestAppFontScaleOptionsAndClamp(t *testing.T) {
	options, values, choice := fontScaleOptions(1.15)
	if choice != len(options)-1 || options[choice] != "115%" || math.Abs(values[choice]-1.15) > 1e-6 {
		t.Fatalf("custom option = (%q, %v) at %d", options[choice], values[choice], choice)
	}
	if got := clampFontScale(0.1); got != minFontScale {
		t.Fatalf("low clamp = %v, want %v", got, minFontScale)
	}
	if got := clampFontScale(9); got != maxFontScale {
		t.Fatalf("high clamp = %v, want %v", got, maxFontScale)
	}
	// A saved value that rounds to a preset's label is that preset, not a duplicate option.
	options, values, choice = fontScaleOptions(1.2015)
	if len(options) != len(appFontScales) || options[choice] != "120%" || math.Abs(values[choice]-1.20) > 1e-6 {
		t.Fatalf("near-preset option = %d options, picked (%q, %v) at %d", len(options), options[choice], values[choice], choice)
	}
	options, values, choice = fontScaleOptions(1.205)
	if len(options) != len(appFontScales)+1 || choice != len(options)-1 || options[choice] != "121%" || math.Abs(values[choice]-1.205) > 1e-6 {
		t.Fatalf("custom option = %d options, picked (%q, %v) at %d", len(options), options[choice], values[choice], choice)
	}
	a := newTestApp()
	// The section summary shows the clamped scale the window actually uses.
	a.settings.FontScale = 3.0
	if got := a.settingsSummary(settingsFont); got != "系统默认 · 200%" {
		t.Fatalf("high summary = %q, want clamped 200%%", got)
	}
	a.settings.FontScale = 0.1
	if got := a.settingsSummary(settingsFont); got != "系统默认 · 75%" {
		t.Fatalf("low summary = %q, want clamped 75%%", got)
	}
}
