package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"rookie-music/internal/netease"
)

// fakeUpdater swaps the update plugin's preferences for ones in memory,
// counting the checks asked for, until the returned function puts them
// back.
func fakeUpdater(checks, downloads *bool, checked *int) func() {
	check, getChecks, setChecks := checkForUpdates, updateChecks, setUpdateChecks
	getDownloads, setDownloads, last := updateDownloads, setUpdateDownloads, lastUpdateCheck
	checkForUpdates = func() { *checked++ }
	updateChecks = func() bool { return *checks }
	setUpdateChecks = func(on bool) { *checks = on }
	updateDownloads = func() bool { return *downloads }
	setUpdateDownloads = func(on bool) { *downloads = on }
	lastUpdateCheck = func() time.Time { return time.Time{} }
	return func() {
		checkForUpdates, updateChecks, setUpdateChecks = check, getChecks, setChecks
		updateDownloads, setUpdateDownloads, lastUpdateCheck = getDownloads, setDownloads, last
	}
}

// Turning off checking for updates turns it off in the updater, and
// installing updates without asking can't be turned on without it.
func TestTurnOffUpdateChecks(t *testing.T) {
	checks, downloads, checked := true, false, 0
	defer fakeUpdater(&checks, &downloads, &checked)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.updates = true
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	// New optional settings can place the update controls below the viewport.
	tt.Scroll(280, 1000, 0, 1600)
	// The row's title is labelled as its switch is: click the switch, at
	// the row's end.
	toggle := func(title, desc string) {
		t.Helper()
		top, ok1 := tt.Find(title)
		bottom, ok2 := tt.Find(desc)
		if !ok1 || !ok2 {
			t.Fatalf("no row %s", title)
		}
		tt.ClickAt(560-28-16-12, (top.Y+bottom.Y+bottom.H)/2)
		tt.Frame()
	}
	toggle("自动检查更新", "每天检查一次是否有新版本")
	if checks {
		t.Fatal("checks for updates still")
	}
	toggle("自动下载并安装", "在后台下载新版本，下次打开时生效")
	if downloads {
		t.Fatal("turned on installing updates without checking for them")
	}
	// It does turn on while the updater checks.
	checks = true
	tt.Frame()
	toggle("自动下载并安装", "在后台下载新版本，下次打开时生效")
	if !downloads {
		t.Fatal("didn't turn on installing updates")
	}
}

// 检查更新 in the settings checks for updates as the user asked.
func TestCheckForUpdatesFromSettings(t *testing.T) {
	checks, downloads, checked := true, false, 0
	defer fakeUpdater(&checks, &downloads, &checked)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.updates = true
	a.profile = &netease.Profile{UserID: 1}
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	tt.Scroll(280, 1000, 0, 1600)
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	if checked != 1 {
		t.Fatalf("checked %d times", checked)
	}
}

// The data kept under the app's old name moves to the directory of its
// name, which Path made empty, but not over data kept there already.
func TestMoveOldData(t *testing.T) {
	root := t.TempDir()
	old, dir := filepath.Join(root, oldNames[0]), filepath.Join(root, "MilkFrog Music")
	os.MkdirAll(old, 0o700)
	os.WriteFile(filepath.Join(old, "settings.json"), []byte("old"), 0o600)
	os.MkdirAll(dir, 0o700)
	moveDir(old, dir)
	if b, _ := os.ReadFile(filepath.Join(dir, "settings.json")); string(b) != "old" {
		t.Fatalf("settings %q after moving", b)
	}

	os.MkdirAll(old, 0o700)
	os.WriteFile(filepath.Join(old, "settings.json"), []byte("older"), 0o600)
	moveDir(old, dir)
	if b, _ := os.ReadFile(filepath.Join(dir, "settings.json")); string(b) != "old" {
		t.Fatalf("settings %q, moved over what was there", b)
	}
}

// Renaming Rookie Music preserves settings and cached songs without replacing MilkFrog data.
func TestMilkFrogDataMigration(t *testing.T) {
	for _, path := range []mygo.PathName{mygo.PathUserData, mygo.PathCache} {
		original, err := mygo.App.Path(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { mygo.App.SetPath(path, original) })
		root := t.TempDir()
		old := filepath.Join(root, "Rookie Music")
		dest := filepath.Join(root, "MilkFrog Music")
		for _, dir := range []string{old, dest} {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(old, "saved"), []byte("existing data"), 0o600); err != nil {
			t.Fatal(err)
		}
		mygo.App.SetPath(path, dest)
	}
	moveOldData()
	for _, path := range []mygo.PathName{mygo.PathUserData, mygo.PathCache} {
		dest, _ := mygo.App.Path(path)
		if data, err := os.ReadFile(filepath.Join(dest, "saved")); err != nil || string(data) != "existing data" {
			t.Fatalf("%s migration lost saved data: %q, %v", path, data, err)
		}
		old := filepath.Join(filepath.Dir(dest), "Rookie Music")
		if err := os.MkdirAll(old, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(old, "saved"), []byte("stale data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	moveOldData()
	for _, path := range []mygo.PathName{mygo.PathUserData, mygo.PathCache} {
		dest, _ := mygo.App.Path(path)
		if data, err := os.ReadFile(filepath.Join(dest, "saved")); err != nil || string(data) != "existing data" {
			t.Fatalf("%s migration overwrote current data: %q, %v", path, data, err)
		}
	}
}
