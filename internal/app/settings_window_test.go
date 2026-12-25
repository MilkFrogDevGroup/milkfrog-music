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

// Under a hidden title bar the settings rows start below the traffic lights,
// instead of sliding beneath the buttons.
func TestSettingsRowsClearHiddenTitleBar(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.notch = &notch{a: a}
	tt := ui.NewTester(a.settingsView, 760, 720)
	tt.SetTitleBar(ui.TitleBar{Height: 52, Left: 76})
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	row, ok := tt.Find("外观")
	if !ok {
		t.Fatal("the appearance row is missing")
	}
	if row.Y < 56 {
		t.Fatalf("appearance row starts at y=%.1f, under the title bar strip", row.Y)
	}
	lead, ok := tt.Find("皮肤与颜色模式，桌面和手机各存一份。")
	if !ok {
		t.Fatal("the appearance pane is missing")
	}
	if lead.Y < 56 {
		t.Fatalf("appearance pane starts at y=%.1f, under the title bar strip", lead.Y)
	}
	if err := tt.Click("登录管理"); err != nil {
		t.Fatal(err)
	}
	if a.settingsSection != settingsAccount {
		t.Fatalf("section = %d, want %d", a.settingsSection, settingsAccount)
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
	if err := tt.Click("切换：间奏时显示热评"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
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

// Both settings layouts must let a listener opt into normalization and persist the next change.
func TestExperimentalNormalizationSwitch(t *testing.T) {
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	defer func() { setThemeSource = oldSource }()
	for _, platform := range []string{"desktop", "phone"} {
		t.Run(platform, func(t *testing.T) {
			if platform == "phone" {
				asPhone(t)
			}
			a := newTestApp()
			a.settings = loadSettingsFile(filepath.Join(t.TempDir(), "settings.json"))
			var tt *ui.Tester
			if phone {
				a.open(route{page: pageSettings})
				tt = ui.NewTester(a.view, 414, 1000)
			} else {
				tt = ui.NewTester(a.settingsView, 760, 800)
			}
			tt.Frame()
			tt.Advance(time.Second)
			if err := tt.Click("实验性功能"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(time.Second)
			for _, want := range []bool{true, false} {
				if err := tt.Click("切换：音量均衡"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if a.settings.Normalize != want || loadSettingsFile(a.settings.path).Normalize != want {
					t.Fatalf("normalization did not switch and persist to %v", want)
				}
			}
		})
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
