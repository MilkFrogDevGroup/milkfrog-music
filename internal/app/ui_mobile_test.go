package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"rookie-music/internal/lyrics"
	"rookie-music/internal/netease"
)

// asPhone lays the view out as a phone's for the test, and puts it back
// after it.
func asPhone(t *testing.T) {
	t.Helper()
	was := phone
	phone = true
	t.Cleanup(func() { phone = was })
}

// phoneApp is catalogApp with what a phone shows that a desktop does not:
// the listener's own playlists, the home page's and the song playing.
func phoneApp() *app {
	a := catalogApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 9, Nickname: "听歌的人"}
	a.mine = []netease.Playlist{
		{ID: 30, Name: "通勤路上", TrackCount: 40, Creator: struct {
			UserID   int64  `json:"userId"`
			Nickname string `json:"nickname"`
		}{Nickname: "听歌的人"}},
		{ID: 31, Name: "睡前", TrackCount: 12},
	}
	a.saved = []netease.Playlist{
		{ID: 70, Name: "City Pop 选集", TrackCount: 55, Creator: struct {
			UserID   int64  `json:"userId"`
			Nickname string `json:"nickname"`
		}{Nickname: "夏日来信"}},
	}
	a.featured = []netease.Playlist{{ID: 80, Name: "今日推荐", TrackCount: 20}}
	a.charts = []netease.Playlist{{ID: 81, Name: "飙升榜", TrackCount: 100}}
	a.daily = a.artists[7].profile.Songs
	a.playlists[30] = &netease.Playlist{
		ID: 30, Name: "通勤路上", TrackCount: 40, Creator: a.mine[0].Creator,
	}
	a.playlists[30].Tracks = append([]netease.Track(nil), a.artists[7].profile.Songs...)
	a.pl.Cue(a.artists[7].profile.Songs)
	a.pl.Hold(42 * time.Second)
	a.pl.SetLyrics([]lyrics.Line{
		{At: 0, End: 20 * time.Second, Text: "まっすぐに 歩いてきた"},
		{At: 20 * time.Second, End: 40 * time.Second, Text: "迷いながらでも、前へ"},
	})
	return a
}

// phoneFrame lays the app out at the size of a phone, with the room its
// status bar and its bar along the foot take, and returns the tester.
func phoneFrame(a *app) *ui.Tester {
	tt := ui.NewTester(a.view, 414, 896)
	tt.SetInsets(59, 0, 34, 0)
	tt.Advance(time.Second)
	return tt
}

// With NM_FRAMES set, saves the screens of the phone: the pages, the field
// that searches, and what plays over them.
func TestPhoneFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	asPhone(t)
	scenes := []struct {
		name string
		set  func(a *app)
	}{
		{"home", func(a *app) {}},
		{"mine", func(a *app) { a.tab = 2; a.open(route{page: pageMine}) }},
		{"artist", func(a *app) { a.open(route{page: pageArtist, id: 7}) }},
		{"search", func(a *app) { a.phoneSearch = true }},
		{"nowplaying", func(a *app) { a.nowPlaying = true }},
		{"lyrics", func(a *app) { a.nowPlaying, a.npPane = true, paneLyrics }},
		{"np-lyrics", func(a *app) {
			a.npOpen, a.nowPlaying = true, true
			a.npPage.Page = 1
		}},
		{"np-queue", func(a *app) {
			a.npOpen, a.nowPlaying, a.queueSheet = true, true, true
		}},
		{"np-comments", func(a *app) {
			a.npOpen, a.nowPlaying, a.commentsSheet = true, true, true
		}},
		{"queue", func(a *app) { a.nowPlaying, a.npPane = true, paneQueue }},
		{"album", func(a *app) { a.open(route{page: pageAlbum, id: 8}) }},
		{"user", func(a *app) { a.open(route{page: pageUser, id: 9}) }},
		{"podcast", func(a *app) { a.open(route{page: pagePodcast, id: 5}) }},
		{"podcasts", func(a *app) { a.tab = 1; a.open(route{page: pagePodcasts}) }},
		{"daily", func(a *app) { a.open(route{page: pageDaily}) }},
		{"charts", func(a *app) { a.open(route{page: pageCharts}) }},
		{"settings", func(a *app) { a.open(route{page: pageSettings}) }},
		{"search-open", func(a *app) {
			a.settings.SearchHistory = []string{"春日影", "迷星叫"}
			a.phoneSearch, a.phoneFocus = true, true
		}},
		{"comments", func(a *app) {
			a.nowPlaying = true
			a.choosePane(paneComments)
		}},
		{"program", func(a *app) {
			a.pl.Cue([]netease.Track{{
				ID: 501, Name: "第 120 期：晚安", ProgramID: 9001, Duration: 30 * 60 * 1000,
				Artists: []netease.Artist{{Name: "夜航电台"}},
			}})
			a.nowPlaying = true
			a.choosePane(paneProgram)
		}},
		{"playlist", func(a *app) { a.open(route{page: pagePlaylist, id: 30}) }},
		{"fm", func(a *app) { a.open(route{page: pageFM}) }},
		{"search-results", func(a *app) {
			a.open(route{page: pageSearch, query: "MyGO", kind: netease.SearchSongs})
		}},
	}
	for _, s := range scenes {
		a := phoneApp()
		s.set(a)
		tt := phoneFrame(a)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "phone-"+s.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// The tabs along the foot of the phone open the pages they stand for, and
// the bar over them opens what plays.
// The original theme keeps the tabs and opens Now Playing over them.
func TestPhoneTabs(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.settings.MobileTheme = "system"
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("播客"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pagePodcasts {
		t.Fatalf("the podcasts tab opened %v", a.route.page)
	}
	if err := tt.Click("我的"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageMine {
		t.Fatalf("the mine tab opened %v", a.route.page)
	}
	tt.Frame()
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	if !a.nowPlaying {
		t.Fatal("the bar over the tabs did not open Now Playing")
	}
}

// Back on a phone closes what plays over the page before it goes back to
// the page it was opened from, and does nothing at the page it started on:
// there the system takes the key and closes the app.
func TestPhoneBack(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	tt := phoneFrame(a)
	a.open(route{page: pageArtist, id: 7})
	tt.Frame()
	a.nowPlaying = true
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	if a.nowPlaying {
		t.Fatal("back left Now Playing open")
	}
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	if a.route.page != pageHome {
		t.Fatalf("back went to %v", a.route.page)
	}
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	if a.route.page != pageHome {
		t.Fatalf("back left the page it started on, for %v", a.route.page)
	}
}

// The original phone theme opens the queue and comments as sheets over Now Playing.
func TestPhoneNowPlayingSheets(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.settings.MobileTheme = "system"
	tt := phoneFrame(a)
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	// Now Playing is drawn over the window, and takes the pointer a frame
	// after it is built.
	tt.Frame()
	tt.Frame()
	tapLabel(t, tt, "待播清单")
	if !a.queueSheet {
		t.Fatal("the queue button did not bring the queue up")
	}
	a.queueSheet = false
	tt.Frame()
	tapLabel(t, tt, "评论")
	if !a.commentsSheet {
		t.Fatal("the comments button did not bring the comments up")
	}
}

// The pages of Now Playing and the swipe down that closes it are gestures
// no test here can make: touches only reach a window on a phone or in a
// browser, so they are checked on a device.

// tapLabel clicks where a label's element is: a label is enough to find
// it, but the click has to land on the element a pointer would reach.
func tapLabel(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("nothing shows %q", label)
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Frame()
}
