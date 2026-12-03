package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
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

// fakeChannel swaps the updater's choice of prereleases for one in memory,
// until the returned function puts the real setter back.
func fakeChannel(on *bool) func() {
	real := setPrereleases
	setPrereleases = func(v bool) { *on = v }
	return func() { setPrereleases = real }
}

// 阿尔法更新渠道 offers the prereleases, keeps the choice, and a restart sets
// it again before the plugin's first check, which starts with them off.
func TestAlphaUpdateChannel(t *testing.T) {
	checks, downloads, checked := true, false, 0
	defer fakeUpdater(&checks, &downloads, &checked)()
	alpha := false
	defer fakeChannel(&alpha)()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.updates = true
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	tt.Scroll(280, 1000, 0, 1600)
	// The row's title is labelled as its switch is: click the switch, at the
	// row's end.
	title, ok := tt.Find("阿尔法更新渠道")
	desc, ok2 := tt.Find("跟随 main 的构建，比正式版新但不保证稳定；关闭后会停留在当前阿尔法版，直到下一个正式版")
	if !ok || !ok2 {
		t.Fatal("no 阿尔法更新渠道 row")
	}
	tt.ClickAt(560-28-16-12, (title.Y+desc.Y+desc.H)/2)
	tt.Frame()
	if !alpha {
		t.Fatal("the updater was not told to offer prereleases")
	}
	if checked == 0 {
		t.Fatal("turning on the alpha channel asked for no check")
	}
	if !loadSettingsFile(a.settings.path).AlphaUpdates {
		t.Fatal("the alpha channel was not saved")
	}
	// The next start reads the choice and sets it before the plugin's check.
	alpha = false
	a.settings = loadSettingsFile(a.settings.path)
	a.applyUpdateChannel()
	if !alpha {
		t.Fatal("a restart forgot the alpha channel")
	}
}
