package app

import (
	"encoding/json"
	"fmt"
	"image/png"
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
	for _, width := range []int{480, 560} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.notch = &notch{a: a}
		a.settings.FontFamily = "JetBrains Mono"
		a.settingsSection = settingsFont
		tt := ui.NewTester(a.settingsView, width, 720)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("font-settings-%d.png", width)))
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
