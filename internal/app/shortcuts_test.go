package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// stubGlobalShortcuts replaces the system shortcut registry with a map, so a
// test can see which accelerators the app holds without touching the desktop.
func stubGlobalShortcuts(t *testing.T) map[string]func() {
	t.Helper()
	held := map[string]func(){}
	oldReg, oldUnreg := registerGlobalShortcut, unregisterGlobalShortcut
	registerGlobalShortcut = func(acc string, opts mygo.GlobalShortcutOptions, fn func()) error {
		if _, ok := held[acc]; ok {
			return fmt.Errorf("already registered")
		}
		held[acc] = fn
		return nil
	}
	unregisterGlobalShortcut = func(acc string) { delete(held, acc) }
	t.Cleanup(func() { registerGlobalShortcut, unregisterGlobalShortcut = oldReg, oldUnreg })
	return held
}

func mustAccelerator(t *testing.T, s string) string {
	t.Helper()
	c, ok := parseShortcut(s)
	if !ok {
		t.Fatalf("parseShortcut(%q) failed", s)
	}
	return c.accelerator()
}

// Turning a shortcut on registers it with the system, and turning it off
// gives the keys back.
func TestShortcutToggleRegisters(t *testing.T) {
	held := stubGlobalShortcuts(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")

	acc := mustAccelerator(t, "CmdOrCtrl+Alt+M")
	a.setShortcutEnabled("mute", true)
	if _, ok := held[acc]; !ok {
		t.Fatalf("enabling mute did not register %s (held %v)", acc, held)
	}
	if !a.shortcutItem("mute").Enabled {
		t.Fatal("mute not marked enabled")
	}
	if got := loadSettingsFile(a.settings.path).Shortcuts; !shortcutEnabledIn(got, "mute") {
		t.Fatal("enabled shortcut not saved")
	}

	a.setShortcutEnabled("mute", false)
	if len(held) != 0 {
		t.Fatalf("disabling mute left %v registered", held)
	}
}

func shortcutEnabledIn(list []shortcutSetting, action string) bool {
	for _, s := range list {
		if s.Action == action {
			return s.Enabled
		}
	}
	return false
}

// A shortcut registered with the system runs the player action when pressed,
// and re-recording its keys moves the registration to the new chord.
func TestShortcutRunsActionAndRerecords(t *testing.T) {
	held := stubGlobalShortcuts(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.volume = 0.7
	a.setShortcutEnabled("mute", true)

	old := mustAccelerator(t, "CmdOrCtrl+Alt+M")
	held[old]()
	if a.volume != 0 {
		t.Fatalf("pressing mute left volume at %v", a.volume)
	}
	held[old]()
	if a.volume != 0.7 {
		t.Fatalf("pressing mute again restored volume to %v, want 0.7", a.volume)
	}

	if msg := a.setShortcutKeys("mute", "Ctrl+Alt+Shift+K"); msg != "" {
		t.Fatalf("recording gave %q", msg)
	}
	want := mustAccelerator(t, "Ctrl+Alt+Shift+K")
	if _, ok := held[old]; ok {
		t.Fatal("old chord still registered after recording a new one")
	}
	if _, ok := held[want]; !ok {
		t.Fatalf("new chord %s not registered", want)
	}
}

// A shortcut cannot take keys another enabled action already holds, and
// resetting puts back the default chord.
func TestShortcutRejectsConflictAndResets(t *testing.T) {
	held := stubGlobalShortcuts(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.setShortcutEnabled("prev", true)
	a.setShortcutEnabled("next", true)

	prevAcc := mustAccelerator(t, "CmdOrCtrl+Alt+Left")
	msg := a.setShortcutKeys("next", "CmdOrCtrl+Alt+Left")
	if !strings.Contains(msg, "上一首") {
		t.Fatalf("conflict message = %q, want it to name 上一首", msg)
	}
	if got := a.shortcutItem("next").Keys; got != "CmdOrCtrl+Alt+Right" {
		t.Fatalf("next keys changed to %q on a conflict", got)
	}
	if _, ok := held[prevAcc]; !ok {
		t.Fatal("conflict dropped the other action's registration")
	}

	// Turning next off frees the chord it used to hold for prev.
	a.setShortcutEnabled("next", false)
	if msg := a.setShortcutKeys("prev", "CmdOrCtrl+Alt+Right"); msg != "" {
		t.Fatalf("disabled action still blocked its chord: %q", msg)
	}
	if _, ok := held[mustAccelerator(t, "CmdOrCtrl+Alt+Right")]; !ok {
		t.Fatal("taking the disabled action's chord did not register it for prev")
	}

	a.resetShortcut("prev")
	if got := a.shortcutItem("prev").Keys; got != "CmdOrCtrl+Alt+Left" {
		t.Fatalf("reset keys = %q", got)
	}
}

// The settings page turns a shortcut on, records a new chord through the
// dialog, and saves both.
func TestShortcutSettingsRecordAndSave(t *testing.T) {
	held := stubGlobalShortcuts(t)
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	defer func() { setThemeSource = oldSource }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsSection = settingsShortcuts

	tt := ui.NewTester(a.settingsView, 760, 720)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	if err := tt.Click("切换：静音"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.shortcutItem("mute").Enabled {
		t.Fatal("the switch did not enable the shortcut")
	}
	if len(held) != 1 {
		t.Fatalf("held = %v, want one shortcut", held)
	}

	if err := tt.Click("录制静音快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.shortcutRec == nil || !a.shortcutRec.open {
		t.Fatal("the recorder dialog did not open")
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	tt.Frame()
	if a.shortcutRec != nil {
		t.Fatal("the recorder dialog stayed open after recording")
	}
	want := mustAccelerator(t, "Ctrl+Alt+K")
	if got := a.shortcutItem("mute").Keys; got != want {
		t.Fatalf("recorded keys = %q, want %q", got, want)
	}
	if _, ok := held[want]; !ok {
		t.Fatalf("recorded chord %s was not registered", want)
	}

	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if !shortcutEnabledIn(saved.Shortcuts, "mute") {
		t.Fatal("enabled shortcut was not saved to disk")
	}
}

// Recording keys an enabled action already holds keeps the dialog open and
// says which action uses them; the old keys stay.
func TestShortcutSettingsShowConflict(t *testing.T) {
	stubGlobalShortcuts(t)
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) {}
	defer func() { setThemeSource = oldSource }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsSection = settingsShortcuts
	a.setShortcutEnabled("prev", true)
	a.setShortcutEnabled("next", true)

	tt := ui.NewTester(a.settingsView, 760, 720)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	if err := tt.Click("录制下一首快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd|ui.Alt, ui.KeyLeft)
	tt.Frame()
	if a.shortcutRec == nil || !a.shortcutRec.open {
		t.Fatal("the recorder closed on a conflict")
	}
	if !strings.Contains(a.shortcutRec.message, "上一首") {
		t.Fatalf("message = %q, want it to name 上一首", a.shortcutRec.message)
	}
	if got := a.shortcutItem("next").Keys; got != "CmdOrCtrl+Alt+Right" {
		t.Fatalf("next keys = %q, want the old chord kept", got)
	}
}
