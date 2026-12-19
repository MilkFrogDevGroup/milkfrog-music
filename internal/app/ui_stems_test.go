//go:build !android && !ios

package app

import (
	"archive/zip"
	"context"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/stems"
)

// stemsPaneApp is the professional mode's Now Playing, on the song the
// playingApp helper cues, with a separated mix of six stems.
func stemsPaneApp() (*app, *ui.Tester) {
	a, tt, _ := playingApp()
	a.settings.ProMode = true
	a.nowPlaying, a.npPane = true, paneStems
	a.stems.mix = player.NewStemMix(7, stems.SampleRate, 200*stems.SampleRate, stemNames(stems.Six.Names()), []string{
		"/tmp/drums.wav", "/tmp/bass.wav", "/tmp/other.wav", "/tmp/vocals.wav", "/tmp/guitar.wav", "/tmp/piano.wav",
	})
	return a, tt
}

// A mute silences a stem without losing its level, and a solo leaves only
// the soloed stems in the mix.
func TestStemsMuteAndSolo(t *testing.T) {
	a, tt := stemsPaneApp()
	tt.Frame()
	if err := tt.Click("静音 鼓"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if g := a.stems.mix.Gain(0); g != 0 {
		t.Fatalf("muting left the gain at %v", g)
	}
	if l := a.stems.mix.Level(0); l != 1 {
		t.Fatalf("muting lost the level: %v", l)
	}
	if err := tt.Click("取消静音 鼓"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if g := a.stems.mix.Gain(0); g != 1 {
		t.Fatalf("restoring gave %v", g)
	}
	if err := tt.Click("独奏 贝斯"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if g := a.stems.mix.Gain(0); g != 0 {
		t.Fatalf("a solo left another stem playing at %v", g)
	}
	if g := a.stems.mix.Gain(1); g != 1 {
		t.Fatalf("the soloed stem plays at %v", g)
	}
	if err := tt.Click("取消独奏 贝斯"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if g := a.stems.mix.Gain(0); g != 1 {
		t.Fatalf("dropping the solo did not return the other stem: %v", g)
	}
}

// The pack of stems is a zip with every track in it, named after the song.
func TestStemsPackWritesZip(t *testing.T) {
	dir := t.TempDir()
	names := []string{"鼓.wav", "人声.wav"}
	entries := make([]zipEntry, len(names))
	for i, name := range names {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("wav data "+name), 0o644); err != nil {
			t.Fatal(err)
		}
		entries[i] = zipEntry{src: path, name: "歌 - " + name}
	}
	dest := filepath.Join(dir, "pack.zip")
	if err := writeZip(dest, entries); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if len(zr.File) != len(names) {
		t.Fatalf("the pack has %d files, want %d", len(zr.File), len(names))
	}
	for i, f := range zr.File {
		if f.Name != entries[i].name {
			t.Fatalf("entry %d is %q, want %q", i, f.Name, entries[i].name)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || string(b) != "wav data "+names[i] {
			t.Fatalf("entry %d reads %q, err %v", i, b, err)
		}
	}
}

// Putting the stems away deletes their scratch files, so a separation is
// not kept for a song that is no longer playing.
func TestDropStemsDeletesScratch(t *testing.T) {
	a, _ := stemsPaneApp()
	dir, err := stemsTempDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vocals.wav"), make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	a.stems.dir = dir
	a.dropStems()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the scratch files are still there: %v", err)
	}
	if a.stems.mix != nil || a.stems.dir != "" {
		t.Fatal("dropping the stems left the mix behind")
	}
}

// The mode buttons of the stems pane pick which model a separation uses,
// and the choice outlives the app.
func TestStemsModeButtonsPickTheModel(t *testing.T) {
	a, tt, _ := playingApp()
	a.settings.ProMode = true
	a.nowPlaying, a.npPane = true, paneStems
	tt.Frame()
	if err := tt.Click("6 轨 · 加吉他 钢琴"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.StemsMode != int(stems.Six) {
		t.Fatalf("the six-stem button left the mode at %d", a.settings.StemsMode)
	}
	if err := tt.Click("4 轨 · 鼓 贝斯 其他 人声"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.StemsMode != int(stems.Four) {
		t.Fatalf("the four-stem button left the mode at %d", a.settings.StemsMode)
	}
}

// With NM_FRAMES set, saves the stems pane with a separated song, in the
// light and the dark.
func TestStemsPaneFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		_, tt := stemsPaneApp()
		tt.SetDark(dark)
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		name := "stems-light.png"
		if dark {
			name = "stems-dark.png"
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
}

// The experimental settings' stems switch takes the tab out of Pro mode and
// brings it back.
func TestStemsSettingShowsAndHidesTab(t *testing.T) {
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	defer func() { setThemeSource = oldSource }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.ProMode = true
	a.settingsSection = settingsExperimental
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.nowPlaying = true

	hasStems := func() bool {
		for _, tab := range a.npTabs() {
			if tab.pane == paneStems {
				return true
			}
		}
		return false
	}
	settingsTT := ui.NewTester(a.settingsView, 760, 720)
	settingsTT.Frame()
	settingsTT.Advance(250 * time.Millisecond)
	settingsTT.Frame()
	if err := settingsTT.Click("切换：分轨"); err != nil {
		t.Fatal(err)
	}
	settingsTT.Frame()
	if !a.settings.StemsOff {
		t.Fatal("the stems switch did not turn off")
	}
	if hasStems() {
		t.Fatal("the tabs still offer the stems")
	}
	if err := settingsTT.Click("切换：分轨"); err != nil {
		t.Fatal(err)
	}
	settingsTT.Frame()
	if a.settings.StemsOff || !hasStems() {
		t.Fatal("turning the stems back on did not return the tab")
	}
}

// The professional mode holds the stems, so turning it off takes their
// settings away with the tab.
func TestStemsSettingsFollowProMode(t *testing.T) {
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	defer func() { setThemeSource = oldSource }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsSection = settingsExperimental

	shows := func() bool {
		tt := ui.NewTester(a.settingsView, 760, 720)
		tt.Frame()
		for _, text := range tt.Texts() {
			if text == "把歌曲拆成几条轨，播放时单独调音量；分轨页在专业模式的播放页里" {
				return true
			}
		}
		return false
	}
	if shows() {
		t.Fatal("the stems settings show without professional mode")
	}
	a.settings.ProMode = true
	if !shows() {
		t.Fatal("professional mode does not show the stems settings")
	}
}

// The GPU switch is offered only when an NVIDIA driver can actually back it:
// machines without one see no dead toggle.
func TestStemsGPUSettingsOnlyShowWithDriver(t *testing.T) {
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	defer func() { setThemeSource = oldSource }()
	oldProbe := stemsGPUProbe
	defer func() { stemsGPUProbe = oldProbe }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.ProMode = true
	a.settingsSection = settingsExperimental

	showsGPU := func() bool {
		tt := ui.NewTester(a.settingsView, 760, 720)
		tt.Frame()
		for _, text := range tt.Texts() {
			if text == "GPU 加速（NVIDIA）" {
				return true
			}
		}
		return false
	}
	stemsGPUProbe = func() bool { return false }
	if showsGPU() {
		t.Fatal("the GPU switch shows without an NVIDIA driver")
	}
	stemsGPUProbe = func() bool { return true }
	if !showsGPU() {
		t.Fatal("the GPU switch is missing with an NVIDIA driver")
	}
}

// Turning the GPU switch off stops a separation already running with it, so
// the next one starts on the CPU rather than carrying on with the old worker.
func TestStemsGPUSwitchCancelsRunningTask(t *testing.T) {
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	defer func() { setThemeSource = oldSource }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.StemsGPU = true
	ctx, cancel := context.WithCancel(context.Background())
	a.stems.task = &stemsTask{ID: 7, cancel: cancel}

	a.setSetting("stems-gpu", 0)

	if a.settings.StemsGPU {
		t.Fatal("the GPU switch stayed on")
	}
	if a.stems.task != nil {
		t.Fatal("the running separation survived turning the GPU off")
	}
	if ctx.Err() == nil {
		t.Fatal("the running separation's worker was not cancelled")
	}
}
