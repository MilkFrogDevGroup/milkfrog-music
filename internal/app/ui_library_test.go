package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/netease"
)

// A signed-out listener can open local history and clear it only after confirming.
func TestLibraryClearFromSidebar(t *testing.T) {
	a := newTestApp()
	var err error
	a.recent, err = library.OpenHistory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.recent.Close()
	a.recent.Record(netease.Track{ID: 10, Name: "Offline"}, library.HistoryCatalog, time.Unix(1, 0))
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("最近播放")
	click("清空记录")
	click("取消")
	if len(a.recent.Plays()) != 1 {
		t.Fatal("cancel cleared history")
	}
	click("清空记录")
	click("确认")
	if len(a.recent.Plays()) != 0 || len(a.pl.Queue()) != 0 {
		t.Fatal("confirmation failed or changed playback")
	}
}

// The phone's Mine page opens the offline library from the source chooser,
// without an account or a cloud playlist.
func TestLibraryPhoneEntry(t *testing.T) {
	asPhone(t)
	a, _ := sourceSwitchTestApp(t)
	a.route = route{page: pageMine}
	tt := ui.NewTester(a.view, 420, 870)
	tt.Frame()
	if err := tt.Click("切换音源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("本地音乐，本机文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageLocal || a.profile != nil {
		t.Fatal("guest could not enter the offline library")
	}
}

// Opening the folder opens the music folder the scan reads, and follows the download preference when there is none, without starting playback.
func TestOpenLocalMusicFolder(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageLocal}
	opened := make(chan string, 1)
	orig, origRoot := openDownloadDirectory, musicRoot
	openDownloadDirectory = func(dir string) error { opened <- dir; return nil }
	root := t.TempDir()
	musicRoot = func() string { return root }
	defer func() { openDownloadDirectory, musicRoot = orig, origRoot }()
	tt := ui.NewTester(a.view, 1000, 640)
	tt.Frame()
	if err := tt.Click("打开本地目录"); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, opened, "open music folder"); got != root {
		t.Fatalf("opened %q, want the music folder %q", got, root)
	}
	musicRoot = func() string { return "" }
	for _, dest := range []string{t.TempDir(), ""} {
		a.settings.DownloadDir = dest
		if err := tt.Click("打开本地目录"); err != nil {
			t.Fatal(err)
		}
		if got := wait(t, opened, "open download directory"); got != dest {
			t.Fatalf("opened %q, want %q", got, dest)
		}
		tt.Frame()
	}
	if a.pl.Current() != nil || a.route.page != pageLocal {
		t.Fatal("opening folder changed playback or navigation")
	}
}

// The recent page lists the active source's plays, not every source's.
func TestRecentPlaysPerChannel(t *testing.T) {
	a := newTestApp()
	var err error
	a.recent, err = library.OpenHistory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.recent.Close()
	a.recent.Record(netease.Track{ID: 5, Name: "Cloud"}, library.HistoryCatalog, time.Unix(2, 0))
	a.recent.Record(netease.Track{ID: -1, Name: "File"}, library.HistoryLocal, time.Unix(3, 0))
	if got := trackNames(a.libraryTracks(false)); len(got) != 1 || got[0] != "Cloud" {
		t.Fatalf("catalog recent listed %v", got)
	}
}
