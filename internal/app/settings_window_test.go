package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A settings window at its smallest still reaches every section: the
// sidebar scrolls, where a taller window shows them all at once.
func TestSettingsSidebarScrollsAtMinimumHeight(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.notch = &notch{a: a}
	a.updates = true
	tt := ui.NewTester(a.settingsView, 700, 480)
	tt.Frame()
	tt.Wheel(90, 300, 0, 400)
	tt.Advance(600_000_000)
	tt.Frame()
	if err := tt.Click("关于"); err != nil {
		t.Fatal(err)
	}
	if a.settingsSection != settingsAbout {
		t.Fatalf("section = %d, want %d", a.settingsSection, settingsAbout)
	}
}

// A settings switch changes the setting and saves it, not only its picture.
func TestSettingsSwitchSaves(t *testing.T) {
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	defer func() { setThemeSource = oldSource }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsSection = settingsPlayback
	want := !a.settings.HotComments
	tt := ui.NewTester(a.settingsView, 760, 720)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	// The row's text and its switch share the label; the switch sits past it.
	if r, ok := tt.Find("间奏时显示热评"); ok {
		tt.ClickAt(r.X+r.W+30, r.Y+r.H/2)
	} else {
		t.Fatal("the switch is missing")
	}
	if a.settings.HotComments != want {
		t.Fatal("the switch did not change the setting")
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.HotComments != want {
		t.Fatal("the setting was not saved")
	}
}

// The app icon row is a macOS setting, and was dropped once when the
// settings were split into sections.
func TestSettingsShowAppIconOnMacOS(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the app icon is a macOS setting")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.settingsView, 760, 720)
	tt.Frame()
	if !tt.HasText("应用图标") {
		t.Fatal("the app icon row is missing")
	}
}
