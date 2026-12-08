package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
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
	a.daily = a.artists[catalogRef(7)].profile.Songs
	a.playlists[catalogRef(30)] = &netease.Playlist{
		ID: 30, Name: "通勤路上", TrackCount: 40, Creator: a.mine[0].Creator,
	}
	a.playlists[catalogRef(30)].Tracks = append([]netease.Track(nil), a.artists[catalogRef(7)].profile.Songs...)
	a.pl.Cue(a.artists[catalogRef(7)].profile.Songs)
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
		{"artist", func(a *app) { a.open(route{page: pageArtist, ref: catalogRef(7)}) }},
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
		{"album", func(a *app) { a.open(route{page: pageAlbum, ref: catalogRef(8)}) }},
		{"user", func(a *app) { a.open(route{page: pageUser, ref: catalogRef(9)}) }},
		{"podcast", func(a *app) { a.open(route{page: pagePodcast, ref: catalogRef(5)}) }},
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
		{"playlist", func(a *app) { a.open(route{page: pagePlaylist, ref: catalogRef(30)}) }},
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

// The rows of My Music open what they name: a place on the app, then a
// playlist of the listener's own.
func TestPhoneMineNavigation(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	tt := phoneFrame(a)
	a.open(route{page: pageMine})
	tt.Frame()
	if err := tt.Click("每日推荐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageDaily {
		t.Fatalf("opened %+v", a.route)
	}
	a.open(route{page: pageMine})
	tt.Frame()
	if err := tt.Click("通勤路上"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pagePlaylist || routeLegacyID(a.route) != 30 {
		t.Fatalf("opened %+v", a.route)
	}
}

// Both themes return from My Music to Home without leaving a back-loop, and still open the mini player.
func TestPhoneHomeNavigation(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneApp()
			a.settings.MobileTheme = theme
			tt := phoneFrame(a)
			tt.Frame()
			tt.Scroll(200, 500, 0, 2000)
			tt.Frame()
			if err := tt.Click("我的音乐"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.route.page != pageMine {
				t.Fatalf("opened %+v", a.route)
			}
			if err := tt.Click("返回首页"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.route.page != pageHome || a.canBack() {
				t.Fatalf("home retained a back-loop: route=%+v, stacks=%v", a.route, a.stacks)
			}
			if err := tt.Click("打开正在播放"); err != nil {
				t.Fatal(err)
			}
			if !a.nowPlaying {
				t.Fatal("mini player did not open Now Playing")
			}
		})
	}
}

// Back on a phone closes what plays over the page before it goes back to
// the page it was opened from, and does nothing at the page it started on:
// there the system takes the key and closes the app.
func TestPhoneBack(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	tt := phoneFrame(a)
	a.open(route{page: pageArtist, ref: catalogRef(7)})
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

// The system theme uses the same queue and comments sheets as the mascot theme.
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
	tapLabel(t, tt, "打开播放队列")
	if !a.queueSheet {
		t.Fatal("the queue button did not bring the queue up")
	}
	a.queueSheet = false
	tt.Frame()
	if err := tt.RightClick("添加到歌单"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("查看评论"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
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
