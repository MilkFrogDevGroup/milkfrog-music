package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 检查更新 on a phone's settings asks the release feed, and what it answers
// shows: the newest version and the APK to download.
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
	tt := ui.NewTester(a.settingsView, 414, 896)
	tt.Frame()
	tt.Scroll(200, 500, 0, 2000)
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
	// The answer replaces the button with the download.
	tt.Frame()
	tt.Scroll(200, 500, 0, 2000)
	if err := tt.Click("下载 0.4.0"); err != nil {
		t.Fatal(err)
	}
	if opened != "https://example.com/arm64.apk" {
		t.Fatalf("download opened %q", opened)
	}
}
