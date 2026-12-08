package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

// 检查更新 on a phone's settings asks the release feed, and what it answers
// shows; 立即更新 asks about the release through the dialog a start uses.
func TestCheckUpdatesFromPhoneSettings(t *testing.T) {
	asPhone(t)
	mygo.App.SetVersion("0.3.0")
	t.Cleanup(func() { mygo.App.SetVersion("") })
	restore, restoreOpen := fetchRelease, openRelease
	t.Cleanup(func() { fetchRelease, openRelease = restore, restoreOpen })
	opened := ""
	openRelease = func(url string) { opened = url }
	fetchRelease = func(context.Context) (release, error) {
		return release{
			TagName: "v0.4.0",
			Body:    "### 界面\n\n- 新主题",
			Assets: []releaseAsset{
				{Name: "milkfrog-music-0.4.0-arm64-v8a.apk", URL: "https://example.com/arm64.apk"},
				{Name: "milkfrog-music-0.4.0-x86_64.apk", URL: "https://example.com/arm64.apk"},
			},
		}, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	got := make(chan struct{})
	a.release.run = func(fn func()) {
		fn()
		close(got)
	}
	a.open(route{page: pageSettings, section: settingsAbout})
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	<-got
	if a.release.version != "0.4.0" || a.release.url != "https://example.com/arm64.apk" {
		t.Fatalf("release after the check = %+v", a.release)
	}
	if a.release.err != "" {
		t.Fatalf("check failed: %s", a.release.err)
	}
	// The answer adds a row offering 立即更新, which asks through the same
	// dialog a start of the app does.
	tt.Frame()
	if err := tt.Click("立即更新"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.upd.open {
		t.Fatal("立即更新 opened no prompt")
	}
	if err := tt.Click("更新"); err != nil {
		t.Fatal(err)
	}
	if a.upd.open {
		t.Fatal("更新 left the prompt open")
	}
	if opened != "https://example.com/arm64.apk" {
		t.Fatalf("download opened %q", opened)
	}
}

// 阿尔法更新渠道 on a phone's settings keeps the choice and checks again, now
// over the prereleases.
func TestAlphaChannelFromPhoneSettings(t *testing.T) {
	asPhone(t)
	mygo.App.SetVersion("0.3.3")
	t.Cleanup(func() { mygo.App.SetVersion("") })
	restore, restoreReleases := fetchRelease, fetchReleases
	t.Cleanup(func() { fetchRelease, fetchReleases = restore, restoreReleases })
	fetchRelease = func(context.Context) (release, error) {
		return release{TagName: "v0.3.3"}, nil
	}
	asked := 0
	fetchReleases = func(context.Context) ([]release, error) {
		asked++
		return []release{{TagName: "v0.3.4-alpha.20261203073000.2", Assets: []releaseAsset{
			{Name: "milkfrog-music-0.3.4-alpha.20261203073000.2-arm64-v8a.apk", URL: "https://example.com/a2.apk"},
		}}}, nil
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	got := make(chan struct{}, 1)
	a.release.run = func(fn func()) {
		fn()
		got <- struct{}{}
	}
	a.open(route{page: pageSettings, section: settingsAbout})
	tt := phoneFrame(a)
	tt.Frame()
	title, ok := tt.Find("阿尔法更新渠道")
	desc, ok2 := tt.Find("跟随 main 的构建，比正式版新但不保证稳定；关闭后会停留在当前阿尔法版，直到下一个正式版")
	if !ok || !ok2 {
		t.Fatal("no 阿尔法更新渠道 row")
	}
	tt.ClickAt(414-16-16-22, (title.Y+desc.Y+desc.H)/2)
	tt.Frame()
	if !a.settings.AlphaUpdates {
		t.Fatal("the switch left the channel off")
	}
	if asked == 0 {
		t.Fatal("turning on the channel read no releases")
	}
	<-got
	if a.release.version != "0.3.4-alpha.20261203073000.2" {
		t.Fatalf("the check offered %+v", a.release)
	}
	if !loadSettingsFile(a.settings.path).AlphaUpdates {
		t.Fatal("the channel was not saved")
	}
}

// An alpha's version is long enough that, sitting beside the control, it
// squeezed 当前版本 into a column one character wide on a phone. The version
// now has its own line, and what the check found has its own row.
func TestPhoneUpdateRowsWithAlphaVersion(t *testing.T) {
	asPhone(t)
	const version = "0.3.5-alpha.20261206124653.2"
	mygo.App.SetVersion(version)
	t.Cleanup(func() { mygo.App.SetVersion("") })

	a := newTestApp()
	a.settings = defaultSettings()
	a.release.checked = true
	a.release.version = "0.3.5-alpha.20261206141326.23"
	a.release.url = "https://example.com/arm64.apk"
	a.open(route{page: pageSettings, section: settingsAbout})
	tt := phoneFrame(a)
	tt.Frame()

	label, ok := tt.Find("当前版本")
	if !ok {
		t.Fatalf("no 当前版本 row: %v", tt.Texts())
	}
	if label.W < 60 {
		t.Fatalf("当前版本 is %v wide: the version beside it crushed the label", label.W)
	}
	if label.H > 40 {
		t.Fatalf("当前版本 is %v tall: it is still wrapping", label.H)
	}
	shown, ok := tt.Find(version)
	if !ok {
		t.Fatalf("no row shows the version: %v", tt.Texts())
	}
	if shown.X+shown.W > 414 {
		t.Fatalf("the version runs past the window: %+v", shown)
	}
	if b, ok := tt.Find("立即更新"); !ok {
		t.Fatalf("no 立即更新 button: %v", tt.Texts())
	} else if b.X+b.W > 414 {
		t.Fatalf("立即更新 runs past the window: %+v", b)
	}
}
