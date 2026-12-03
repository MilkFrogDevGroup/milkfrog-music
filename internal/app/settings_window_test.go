package app

import (
	"runtime"
	"testing"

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
