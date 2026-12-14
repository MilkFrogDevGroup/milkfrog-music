package app

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/transfer"
)

// Right-click starts a selection without playback; only confirmed song IDs reach the playlist edit.
func TestSongSelectionDesktop(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 7}
	pl := netease.Playlist{ID: 42, Name: "歌单", Tracks: []netease.Track{{ID: 1, Name: "First"}, {ID: 2, Name: "Second"}, {ID: 3, Name: "Third"}}}
	a.mine = []netease.Playlist{pl}
	a.playlists[catalogRef(42)] = &pl
	a.route = route{page: pagePlaylist, ref: catalogRef(42)}
	got := make(chan []int64, 1)
	old := removeFromPlaylist
	removeFromPlaylist = func(pid int64, ids ...int64) error { got <- append([]int64{pid}, ids...); return nil }
	defer func() { removeFromPlaylist = old }()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("First"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("多选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("Third")
	click("移出歌单")
	click("取消")
	if a.selection == nil || !a.selection.ids[1] || !a.selection.ids[3] || a.pl.Current() != nil {
		t.Fatal("cancel lost selection or started playback")
	}
	click("移出歌单")
	click("确认")
	if ids := <-got; !slices.Equal(ids, []int64{42, 1, 3}) {
		t.Fatal(ids)
	}
}

// The phone's more menu selects liked tracks; downloading enqueues them without changing any hearts or playback.
func TestSongSelectionPhoneDownloads(t *testing.T) {
	asPhone(t)
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 7}
	pl := netease.Playlist{ID: 42, SpecialType: 5, Name: "我喜欢", Tracks: []netease.Track{{ID: 1, Name: "First"}, {ID: 2, Name: "Second"}}}
	a.mine = []netease.Playlist{pl}
	a.playlists[catalogRef(42)] = &pl
	a.route = route{page: pagePlaylist, ref: catalogRef(42)}
	a.liked = map[int64]bool{1: true, 2: true}
	var err error
	ready := make(chan struct{})
	a.downloads, err = library.OpenDownloads(t.TempDir(), library.PlatformStorage{}, func(ctx context.Context, _ netease.Track, _ player.ExportOptions, _ string, report func(string)) (player.Exported, error) {
		report("下载 · 网易云")
		transfer.Report(ctx, transfer.Progress{Done: 3 << 20, Total: 8 << 20})
		close(ready)
		<-ctx.Done()
		return player.Exported{}, ctx.Err()
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.downloads.Close()
	tt := ui.NewTester(a.view, 420, 870)
	tt.Frame()
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("更多：Second")
	if err := tt.ChooseMenuItem("多选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	click("全选")
	click("取消喜欢")
	click("取消")
	click("下载")
	<-ready
	jobs := a.downloads.Tasks()
	if len(jobs) != 2 || jobs[0].Track.ID != 1 || jobs[1].Track.ID != 2 || len(a.liked) != 2 || a.pl.Current() != nil {
		t.Fatal("unexpected queue or playback")
	}
	a.route = route{page: pageLocal}
	tt.Frame()
	click("下载队列")
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		savePrivateFrame(t, tt, dir, "downloads")
	}
	click("取消：Second")
	jobs = a.downloads.Tasks()
	if len(jobs) != 1 || jobs[0].Track.ID != 1 || jobs[0].Progress.Done != 3<<20 {
		t.Fatal("wrong queued job cancelled")
	}
	click("本地歌曲")
	if a.downloadTab {
		t.Fatal("queue still selected")
	}
}
