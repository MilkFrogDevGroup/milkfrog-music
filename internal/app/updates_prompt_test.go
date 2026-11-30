package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// newerRelease answers the release feed with version and its phone's APK.
func newerRelease(version string) func(context.Context) (release, error) {
	return func(context.Context) (release, error) {
		return release{
			TagName: "v" + version,
			Body:    "### 界面\n\n- 新主题",
			Assets: []releaseAsset{{
				Name: "milkfrog-music-" + version + "-arm64-v8a.apk",
				URL:  "https://example.com/" + version + ".apk",
			}, {
				Name: "milkfrog-music-" + version + "-x86_64.apk",
				URL:  "https://example.com/" + version + ".apk",
			}},
		}, nil
	}
}

// promptApp is a phone that has an update feed and a settings file to keep
// the listener's answer in, and the clock the answer reads.
func promptApp(t *testing.T, version string, at time.Time) (*app, *time.Time, *string) {
	t.Helper()
	asPhone(t)
	mygo.App.SetVersion("0.3.0")
	restoreFetch, restoreOpen, restoreNow := fetchRelease, openRelease, updateNow
	t.Cleanup(func() {
		fetchRelease, openRelease, updateNow = restoreFetch, restoreOpen, restoreNow
		mygo.App.SetVersion("")
	})
	fetchRelease = newerRelease(version)
	opened := ""
	openRelease = func(url string) { opened = url }
	now := at
	updateNow = func() time.Time { return now }
	a := phoneApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	return a, &now, &opened
}

// promptCheck runs one automatic check and returns once its answer is on the
// main thread.
func promptCheck(a *app) {
	done := make(chan struct{})
	a.release.run = func(fn func()) {
		fn()
		close(done)
	}
	a.startReleaseCheck(true)
	<-done
}

// A check the app starts itself asks about the release it finds.
func TestAutoCheckAsksAboutNewRelease(t *testing.T) {
	a, _, opened := promptApp(t, "0.4.0", time.Unix(1_800_000_000, 0))
	tt := phoneFrame(a)
	promptCheck(a)
	tt.Frame()
	if !a.upd.open {
		t.Fatalf("the check found %q and asked nothing", a.release.version)
	}
	if err := tt.Click("更新"); err != nil {
		t.Fatal(err)
	}
	if a.upd.open {
		t.Fatal("更新 left the prompt open")
	}
	if *opened != "https://example.com/0.4.0.apk" {
		t.Fatalf("更新 opened %q", *opened)
	}
}

// 跳过此版本 keeps the app from asking about that release again, here and
// after a restart.
func TestSkipVersionStopsAsking(t *testing.T) {
	a, _, _ := promptApp(t, "0.4.0", time.Unix(1_800_000_000, 0))
	tt := phoneFrame(a)
	promptCheck(a)
	tt.Frame()
	if err := tt.Click("跳过此版本"); err != nil {
		t.Fatal(err)
	}
	if a.upd.open {
		t.Fatal("跳过此版本 left the prompt open")
	}
	if got := loadSettingsFile(a.settings.path).SkippedVersion; got != "0.4.0" {
		t.Fatalf("skipped version on disk = %q, want 0.4.0", got)
	}
	// The next start finds the same release, and says nothing about it.
	a.settings = loadSettingsFile(a.settings.path)
	promptCheck(a)
	if a.upd.open {
		t.Fatal("the prompt asked about the version that was skipped")
	}
}

// 晚点提醒 asks again in a day rather than at the next start.
func TestRemindLaterWaitsADay(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	a, now, _ := promptApp(t, "0.4.0", start)
	tt := phoneFrame(a)
	promptCheck(a)
	tt.Frame()
	if err := tt.Click("晚点提醒"); err != nil {
		t.Fatal(err)
	}
	if a.upd.open {
		t.Fatal("晚点提醒 left the prompt open")
	}
	if got, want := a.settings.UpdateRemindAt, start.Add(24*time.Hour).Unix(); got != want {
		t.Fatalf("reminder at %d, want %d", got, want)
	}
	if updateWanted(a.settings, "0.4.0", start.Add(time.Hour)) {
		t.Fatal("the prompt comes back an hour after 晚点提醒")
	}
	if !updateWanted(a.settings, "0.4.0", start.Add(25*time.Hour)) {
		t.Fatal("the prompt never comes back after 晚点提醒")
	}
	// A start within the day does not even ask the feed.
	*now = start.Add(2 * time.Hour)
	promptCheck2 := make(chan struct{}, 1)
	fetchRelease = func(context.Context) (release, error) {
		promptCheck2 <- struct{}{}
		return release{}, nil
	}
	a.startAutoReleaseCheck()
	select {
	case <-promptCheck2:
		t.Fatal("a check ran while a reminder was pending")
	default:
	}
}

// 自动检查更新 off keeps the app from asking the feed as it starts.
func TestAutoCheckOff(t *testing.T) {
	a, _, _ := promptApp(t, "0.4.0", time.Unix(1_800_000_000, 0))
	a.settings.CheckUpdates = false
	fetched := make(chan struct{}, 1)
	fetchRelease = func(context.Context) (release, error) {
		fetched <- struct{}{}
		return release{}, nil
	}
	a.startAutoReleaseCheck()
	select {
	case <-fetched:
		t.Fatal("the app checked the feed with 自动检查更新 off")
	default:
	}
}

// The check keeps quiet while a reminder is pending, and about a version the
// listener skipped.
func TestUpdateWanted(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cases := []struct {
		name    string
		s       settings
		version string
		want    bool
	}{
		{"nothing found", settings{}, "", false},
		{"never answered", settings{}, "0.4.0", true},
		{"another version than the one skipped", settings{SkippedVersion: "0.2.0"}, "0.4.0", true},
		{"the version skipped", settings{SkippedVersion: "0.4.0"}, "0.4.0", false},
		{"reminder pending", settings{UpdateRemindAt: now.Add(time.Hour).Unix()}, "0.4.0", false},
		{"reminder due", settings{UpdateRemindAt: now.Unix()}, "0.4.0", true},
	}
	for _, tc := range cases {
		if got := updateWanted(tc.s, tc.version, now); got != tc.want {
			t.Errorf("%s: updateWanted = %v, want %v", tc.name, got, tc.want)
		}
	}
}
