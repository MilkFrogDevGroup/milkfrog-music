package app

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
)

// Switching the phone theme persists the choice without touching playback or light/dark mode.
func TestMilkThemeSelection(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Appearance = "light"
	a.open(route{page: pageSettings, section: settingsAppearance})
	current, pos := a.pl.Current().ID, a.pl.Position()
	var visible ui.Theme
	tt := ui.NewTester(func(c *ui.Context) { a.view(c); visible = *c.Theme() }, 414, 896)
	tt.SetInsets(59, 0, 34, 0)
	tt.Advance(time.Second)
	for _, choice := range []struct{ label, id string }{{"原生主题", "native"}, {"奶蛙主题", "milk"}} {
		if err := tt.Click(choice.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settings.MobileTheme != choice.id || a.settings.Appearance != "light" {
			t.Fatalf("settings after theme click: %+v", a.settings)
		}
		data, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		var saved settings
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		if saved.MobileTheme != choice.id {
			t.Fatalf("persisted theme %q", saved.MobileTheme)
		}
		if a.pl.Current().ID != current || a.pl.Position() != pos {
			t.Fatal("theme selection changed playback")
		}
		want := a.tokens(ui.LightTheme())
		if visible.Background != want.BG || visible.Text != want.Text {
			t.Fatal("the visible palette did not follow the choice")
		}
	}
}

// A section picked from the phone's settings opens, and back returns to the list it came from.
func TestPhoneSettingsNavigation(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	tt := phoneFrame(a)
	a.open(route{page: pageSettings})
	tt.Frame()
	if err := tt.Click("缓存与下载"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageSettings, section: settingsCache}) {
		t.Fatalf("opened %+v", a.route)
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageSettings}) {
		t.Fatalf("back went to %+v", a.route)
	}
	if !a.settingsBack {
		t.Fatal("back did not mark the slide as a return")
	}
}

// Expanding a collection is reversible and must not expand a different collection after navigation.
func TestPhoneCollectionExpansion(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneApp()
			a.settings.MobileTheme = theme
			a.playlists[catalogRef(30)].Description = "歌单简介。" + strings.Repeat("这是一段用于展开的真实简介。", 18)
			tt := phoneFrame(a)
			for _, r := range []route{{page: pagePlaylist, ref: catalogRef(30)}, {page: pageArtist, ref: catalogRef(7)}, {page: pageAlbum, ref: catalogRef(8)}} {
				a.open(r)
				tt.Frame()
				if a.collectionExpanded {
					t.Fatal("expansion leaked across routes")
				}
				if err := tt.Click("展开或收起简介"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if !a.collectionExpanded {
					t.Fatal("description did not expand")
				}
				if err := tt.Click("展开或收起简介"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if a.collectionExpanded {
					t.Fatal("description did not collapse")
				}
				if err := tt.Click("展开或收起简介"); err != nil {
					t.Fatal(err)
				}
			}
			a.back()
			tt.Frame()
			if a.collectionExpanded {
				t.Fatal("back retained another collection's expanded description")
			}

		})
	}
}

// Home shortcuts open the account's actual favorite playlist and daily songs without starting another queue.
func TestPhoneHomeDestinations(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneApp()
			a.settings.MobileTheme = theme
			a.mine[0].SpecialType = 5
			current, pos := a.pl.Current().ID, a.pl.Position()
			tt := phoneFrame(a)
			tt.Frame()
			if err := tt.Click("我喜欢"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.route != (route{page: pagePlaylist, ref: catalogRef(a.mine[0].ID)}) {
				t.Fatalf("opened %+v", a.route)
			}
			a.back()
			tt.Frame()
			if err := tt.Click("每日推荐"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.route.page != pageDaily {
				t.Fatalf("opened %+v", a.route)
			}
			if a.pl.Current().ID != current || a.pl.Position() != pos {
				t.Fatal("opening a home destination replaced playback")
			}

		})
	}
}

// The home's radio card opens the phone's radio page: pageOf did not name
// the page, so the card was a dead click.
func TestPhoneHomeRadio(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.settings.MobileTheme = "milk"
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("电台"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pagePhoneRadio {
		t.Fatalf("opened %+v", a.route)
	}
}

// The compact album metadata still opens the credited artist rather than starting a song.
func TestPhoneAlbumArtistLink(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneApp()
			a.settings.MobileTheme = theme
			a.open(route{page: pageAlbum, ref: catalogRef(8)})
			current, pos := a.pl.Current().ID, a.pl.Position()
			tt := phoneFrame(a)
			tt.Frame()
			if err := tt.Click(a.albums[catalogRef(8)].album.Artists[0].Name); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.route != (route{page: pageArtist, ref: catalogRef(7)}) {
				t.Fatalf("opened %+v", a.route)
			}
			if a.pl.Current().ID != current || a.pl.Position() != pos {
				t.Fatal("artist metadata started playback")
			}

		})
	}
}

// Scroll beside the player, then open and dismiss its real queue without leaving the page.
func TestPhoneFloatingQueue(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	tt := phoneFrame(a)
	tt.Frame()
	before, ok := tt.Find("打开播放队列")
	if !ok {
		t.Fatal("missing queue control")
	}
	tt.Scroll(4, before.Y+before.H/2, 0, 160)
	if a.pageScroll.Y <= 0 {
		t.Fatal("player blocked scrolling at its side")
	}
	if after, ok := tt.Find("打开播放队列"); !ok || before != after {
		t.Fatal("player moved when content scrolled")
	}
	if err := tt.Click("打开播放队列"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.miniQueueSheet || a.route.page != pageHome {
		t.Fatal("queue replaced home")
	}
	tt.Key(0, ui.KeyEscape)
	if a.miniQueueSheet || a.route.page != pageHome {
		t.Fatal("back did not close only the queue")
	}
}

// A category selection from the combined search keeps the keyword, and back from a result restores the same category.
func TestPhoneSearchResultBack(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	r := phoneSearchFixture(a)
	a.settings.SearchHistory = []string{r.query}
	tt := phoneFrame(a)
	tt.Frame()
	for _, label := range []string{"打开搜索", "搜索 " + r.query, "搜索分类 歌手", "打开搜索结果 " + a.artists[catalogRef(7)].profile.Name} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if a.route != (route{page: pageArtist, ref: catalogRef(7)}) {
		t.Fatalf("opened %+v", a.route)
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	r.kind = netease.SearchArtists
	if a.route != r {
		t.Fatalf("back restored %+v, want %+v", a.route, r)
	}
}

// Publishing automatic results while editing the middle of a keyword must not move its caret or restart the debounce early.
func TestPhoneSearchDebouncesWithoutMovingCaret(t *testing.T) {
	asPhone(t)
	fakeSearch(t)
	a := phoneApp()
	// Keep the test on the ordinary results path without depending on worker timing.
	for _, q := range []string{"abcd", "abXcd", "abXYcd"} {
		for _, k := range searchKinds[:searchOverviewCount] {
			a.searches[route{page: pageSearch, query: q, kind: k.kind}] = &searchData{page: paged{loaded: true}}
		}
	}
	a.open(route{page: pageSearch})
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("搜索关键词"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abcd ")
	tt.Advance(499 * time.Millisecond)
	if a.route.query != "" {
		t.Fatalf("published before debounce: %q", a.route.query)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	tt.Type("X")
	tt.Advance(499 * time.Millisecond)
	if a.route.query != "" {
		t.Fatalf("edit did not restart debounce: %q", a.route.query)
	}
	tt.Advance(time.Millisecond)
	if a.route.query != "abXcd" || a.query != "abXcd " {
		t.Fatalf("input=%q, search=%q", a.query, a.route.query)
	}
	tt.Type("Y")
	if a.query != "abXYcd " {
		t.Fatalf("search moved the caret: %q", a.query)
	}
}

// The Demo-style lyric tab seeks to the original line timestamp, and toggling translation leaves playback alone.
func TestPhoneNowLyricsSeek(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneApp()
			a.settings.MobileTheme = theme
			lines := []lyrics.Line{{Text: "First line", At: time.Second, Translation: "第一句"}, {Text: "Second line", At: 4 * time.Second, Translation: "第二句"}}
			a.pl.SetLyrics(lines)
			a.pl.Hold(time.Second)
			a.nowPlaying = true
			tt := phoneFrame(a)
			tt.Frame()
			tt.Advance(time.Second)
			swipePlayerPage(tt, true)
			tt.Advance(time.Second)
			for _, label := range []string{"Second line", "翻译"} {
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
			}
			if !a.phoneNow.hideTranslation || a.pl.Position() != lines[1].At {
				t.Fatalf("translation hidden=%v, position=%v", a.phoneNow.hideTranslation, a.pl.Position())
			}

		})
	}
}

// Back dismisses the real queue sheet first without collapsing the current lyrics screen.
func TestPhoneNowQueueBack(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.nowPlaying = true
	tt := phoneFrame(a)
	tt.Frame()
	tt.Advance(time.Second)
	swipePlayerPage(tt, true)
	tapLabel(t, tt, "打开播放队列")
	if !a.queueSheet || !a.nowPlaying || !a.phoneNow.lyrics {
		t.Fatal("queue replaced the lyrics tab")
	}
	// Android offers Back to the modal as Escape before dispatching KeyBack.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.queueSheet || !a.nowPlaying || !a.phoneNow.lyrics {
		t.Fatal("back did not dismiss only the queue")
	}
}

// A short flick in the lyrics browses with momentum; a new sung line must not yank it back mid-gesture.
func TestPhoneLyricsFlickAndFollow(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	var lines []lyrics.Line
	for i := range 80 {
		at := time.Duration(i) * 2 * time.Second
		lines = append(lines, lyrics.Line{At: at, End: at + time.Second, Text: fmt.Sprintf("Lyric line %02d", i), Translation: "读一读这一句的翻译"})
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(time.Second)
	a.nowPlaying = true
	tt := phoneFrame(a)
	tt.Frame()
	tt.Advance(time.Second)
	swipePlayerPage(tt, true)
	tt.Advance(time.Second)
	start := a.phoneNow.scroll.Y
	tt.FingerDown(150, 470)
	tt.Advance(12 * time.Millisecond)
	tt.FingerMove(150, 460)
	tt.Advance(12 * time.Millisecond)
	tt.FingerMove(150, 453)
	if a.phoneNow.scroll.Y <= start {
		t.Fatalf("short drag didn't move lyrics: %g -> %g", start, a.phoneNow.scroll.Y)
	}
	tt.Advance(12 * time.Millisecond)
	atRelease := a.phoneNow.scroll.Y
	tt.FingerUp(150, 450)
	tt.Advance(80 * time.Millisecond)
	if a.phoneNow.scroll.Y <= atRelease {
		t.Fatalf("lyrics stopped on release: %g -> %g", atRelease, a.phoneNow.scroll.Y)
	}
	a.pl.Hold(2 * time.Second)
	tt.Frame()
	if a.phoneNow.scroll.Scrolling() {
		t.Fatal("line change started auto-follow during manual browsing")
	}
	// Seek to a line well outside the built rows; after browsing expires,
	// follow must show it without requiring the user to scroll there first.
	a.pl.Hold(lines[60].At)
	for range 6 {
		tt.Advance(time.Second)
	}
	r, ok := tt.Find(lines[60].Text)
	if !ok || r.Y < 150 || r.Y+r.H > 800 {
		t.Fatalf("follow did not reveal the new position: %v %v, %g", r, ok, a.phoneNow.scroll.Y)
	}
}

// Lyric follow must wait for the finger to lift, then for two seconds and playback.
func TestPhoneLyricsFollowWaitsForReleaseAndPlayback(t *testing.T) {
	asPhone(t)
	for _, paused := range []bool{false, true} {
		t.Run(fmt.Sprintf("paused=%t", paused), func(t *testing.T) {
			a := phoneApp()
			lines := make([]lyrics.Line, 80)
			for i := range lines {
				at := time.Duration(i) * 2 * time.Second
				lines[i] = lyrics.Line{At: at, End: at + time.Second, Text: fmt.Sprintf("Lyric line %02d", i)}
			}
			a.pl.SetLyrics(lines)
			a.pl.Hold(time.Second)
			moving := true
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() { a.phoneLyrics(c, moving, true) })
			}, 414, 600)
			tt.Frame()
			tt.Advance(400 * time.Millisecond)

			start := a.phoneNow.scroll.Y
			tt.FingerDown(150, 280)
			tt.FingerMove(150, 260)
			tt.FingerMove(150, 170)
			browsed := a.phoneNow.scroll.Y
			if browsed <= start {
				t.Fatalf("gesture did not scroll lyrics: %g -> %g", start, browsed)
			}
			// Simulate the song advancing far beyond the currently browsed rows.
			a.pl.Hold(lines[60].At)
			tt.Frame()
			tt.Advance(5 * time.Second)
			assertPosition := func(when string) {
				t.Helper()
				if got := a.phoneNow.scroll.Y; got != browsed || a.phoneNow.scroll.Scrolling() {
					t.Fatalf("lyrics moved while %s: offset %g, want %g", when, got, browsed)
				}
			}
			assertPosition("finger was still down")

			moving = !paused
			tt.FingerUp(150, 170)
			tt.Advance(1999 * time.Millisecond)
			assertPosition("within two seconds of release")
			if paused {
				tt.Advance(time.Second)
				assertPosition("paused after the delay")
				moving = true
				tt.Frame()
			}
			tt.Advance(600 * time.Millisecond)
			if r, ok := tt.Find(lines[60].Text); !ok || r.Y < 0 || r.Y+r.H > 600 || a.phoneNow.scroll.Y <= browsed {
				t.Fatalf("follow did not return to the sung line: %v %v, offset %g", r, ok, a.phoneNow.scroll.Y)
			}
		})
	}
}

func phoneSearchFixture(a *app) route {
	r := route{page: pageSearch, query: "夜晚"}

	for i, res := range []netease.SearchResult{
		{Songs: a.playlists[catalogRef(30)].Tracks},
		{Artists: []netease.ArtistProfile{*a.artists[catalogRef(7)].profile}},
		{Albums: []netease.AlbumProfile{*a.albums[catalogRef(8)].album}},
		{Playlists: a.mine},
	} {
		part := r
		part.kind = searchKinds[i].kind
		a.searches[part] = &searchData{res: res, page: paged{loaded: true}}
	}
	return r
}

// Render the production pages with local cover fixtures for light, dark, original and narrow visual review.
func TestPhonePageFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	asPhone(t)
	for _, scene := range []struct {
		name           string
		page           pageKind
		id             int64
		dark, original bool
		width          int
	}{
		{"home", pageHome, 0, false, false, 414},
		{"playlist", pagePlaylist, 30, false, false, 414},
		{"artist", pageArtist, 7, false, false, 414},
		{"album", pageAlbum, 8, false, false, 414},
		{"settings", pageSettings, 0, false, false, 414},
		{"search", pageSearch, 0, false, false, 360},
		{"home-narrow", pageHome, 0, false, false, 360},
		{"home-dark", pageHome, 0, true, false, 414},
		{"playlist-dark", pagePlaylist, 30, true, false, 414},
		{"settings-dark", pageSettings, 0, true, false, 414},
		{"home-original", pageHome, 0, false, true, 414},
		{"playlist-original", pagePlaylist, 30, false, true, 414},
		{"playlist-narrow", pagePlaylist, 30, false, false, 360},
	} {
		a := phoneArtwork()
		if scene.original {
			a.settings.MobileTheme = "system"
		}
		if scene.page == pageSearch {
			a.open(phoneSearchFixture(a))
		} else if scene.page != pageHome {
			a.open(route{page: scene.page, ref: catalogRef(scene.id)})
		}
		tt := ui.NewTester(func(c *ui.Context) {
			if scene.dark {
				c.SetTheme(ui.DarkTheme())
			}
			a.view(c)
		}, int(scene.width), 896)
		tt.SetInsets(59, 0, 34, 0)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "milk-source-"+scene.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func phoneArtwork() *app {
	a := phoneApp()
	img := image.NewRGBA(image.Rect(0, 0, 240, 240))
	for y := range 240 {
		for x := range 240 {
			img.SetRGBA(x, y, color.RGBA{uint8(40 + x/2), uint8(65 + y/2), uint8(145 + x/4), 255})
		}
	}
	const url = "fixture://cover"
	for _, d := range a.artists {
		d.profile.PicURL = url
		for i := range d.profile.Songs {
			d.profile.Songs[i].Album.PicURL = url
		}
	}
	for _, d := range a.albums {
		d.album.PicURL = url
		for i := range d.album.Songs {
			d.album.Songs[i].Album.PicURL = url
		}
	}
	for _, pl := range a.playlists {
		pl.CoverURL = url
		pl.Description = "把喜欢的歌收进每天的生活，沿着熟悉的旋律慢慢走。"
		for i := range pl.Tracks {
			pl.Tracks[i].Album.PicURL = url
		}
	}
	for i := range a.mine {
		a.mine[i].CoverURL = url
	}
	a.mine[0].SpecialType = 5
	for i := range a.saved {
		a.saved[i].CoverURL = url
	}
	for i := range a.featured {
		a.featured[i].CoverURL = url
	}
	for i := range a.charts {
		a.charts[i].CoverURL = url
	}
	for i := range a.daily {
		a.daily[i].Album.PicURL = url
	}
	a.pl.Cue(a.playlists[catalogRef(30)].Tracks)
	a.pl.Hold(42 * time.Second)
	art := &artwork{bmp: ui.NewBitmap(img), backdrop: ui.NewBitmap(blurImage(img)), tint: dominantColor(img)}
	for _, size := range []int{96, 120, 200, 240, 400, 600} {
		key := netease.Sized(url, size)
		a.art.art[key] = art
		a.art.art[key+"#backdrop"] = art
	}
	return a
}

// Renders both full-screen player tabs, including an in-progress word, for comparison with the Demo.
func TestPhoneNowFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	asPhone(t)
	for _, size := range []struct{ width, height int }{{414, 896}, {360, 780}} {
		a := phoneArtwork()
		a.pl.SetLyrics([]lyrics.Line{
			{Text: "まっすぐに 歩いてきた", At: 36 * time.Second, Translation: "一路向前走过来"},
			{Text: "The summer we remember", At: 40 * time.Second, End: 45 * time.Second, Timed: true, Translation: "我们记得的那个夏天", Words: []lyrics.Word{
				{Text: "The", Start: 40 * time.Second, End: 41 * time.Second}, {Text: "summer", Start: 41 * time.Second, End: 43 * time.Second},
				{Text: "we", Start: 43 * time.Second, End: 44 * time.Second}, {Text: "remember", Start: 44 * time.Second, End: 45 * time.Second},
			}},
			{Text: "迷いながらでも、前へ", At: 46 * time.Second, Translation: "即使迷惘也继续向前"},
			{Text: "It never really left", At: 50 * time.Second, Translation: "它从未真正离开"},
		})
		a.nowPlaying = true
		tt := ui.NewTester(a.view, size.width, size.height)
		tt.SetInsets(59, 0, 34, 0)
		for _, page := range []string{"cover", "lyrics"} {
			if page == "lyrics" {
				swipePlayerPage(tt, true)
			}
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("milk-now-%s-%d.png", page, size.width)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Render the warmed player's opening, tab switch and dismissal for visual fade review.
func TestPhonePlayerTransitionFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	asPhone(t)
	a := phoneArtwork()
	tt := phoneFrame(a)
	save := func(name string, elapsed time.Duration) {
		t.Helper()
		tt.Advance(elapsed)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "milk-transition-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	save("closed", time.Second)
	tapLabel(t, tt, "打开正在播放")
	save("opening", 100*time.Millisecond)
	save("cover", time.Second)
	swipePlayerPage(tt, true)
	save("tab", 100*time.Millisecond)
	save("lyrics", time.Second)
	tapLabel(t, tt, "关闭歌词")
	save("closing", 130*time.Millisecond)
	save("closed-again", time.Second)
}

// A second tap on the queue's emerging panel must not turn its opening motion into a dismissal.
func TestPhoneLyricsQueueStaysOpen(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.nowPlaying = true
	tt := phoneFrame(a)
	tt.Advance(time.Second)
	swipePlayerPage(tt, true)
	tapLabel(t, tt, "打开播放队列")
	tt.Advance(60 * time.Millisecond)
	panel, ok := tt.Find("待播清单")
	if !ok || panel.Y+10 >= 896 {
		t.Fatalf("opening queue is not within reach: %+v", panel)
	}
	x, y := panel.X+panel.W/2, panel.Y+10
	tt.FingerDown(x, y)
	tt.Advance(30 * time.Millisecond)
	tt.FingerUp(x, y)
	tt.Advance(time.Second)
	panel, ok = tt.Find("待播清单")
	if !a.queueSheet || !ok || panel.Y > 896*.55 {
		t.Fatalf("queue did not finish opening: open=%v panel=%+v", a.queueSheet, panel)
	}
	// Once the panel is at rest it can still be deliberately dismissed with a drag.
	x, y = panel.X+panel.W/2, panel.Y+10
	tt.FingerDown(x, y)
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(x, y+20)
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(x, y+300)
	tt.FingerUp(x, y+300)
	tt.Advance(time.Second)
	if a.queueSheet {
		t.Fatal("dragging the settled queue down did not dismiss it")
	}
	if _, ok := tt.Find("待播清单"); ok {
		t.Fatal("dismissed queue still intercepts input")
	}
	tapLabel(t, tt, "打开播放队列")
	tt.Advance(time.Second)
	if panel, ok := tt.Find("待播清单"); !a.queueSheet || !ok || panel.Y > 896*.55 {
		t.Fatal("queue did not reopen after dismissal")
	}
}

// A short drag starting on a home card scrolls without opening it, and the next tap still opens it.
func TestPhoneHomeShortDragOnCard(t *testing.T) {
	asPhone(t)
	for _, card := range []struct {
		label string
		route route
	}{
		{"每日推荐", route{page: pageDaily}},
		{"通勤路上", route{page: pagePlaylist, ref: catalogRef(30)}},
	} {
		t.Run(card.label, func(t *testing.T) {
			a := phoneApp()
			tt := phoneFrame(a)
			tt.Frame()
			r, ok := tt.Find(card.label)
			if !ok {
				t.Fatalf("cannot start gesture on %q", card.label)
			}
			x, y := r.X+r.W/2, r.Y+r.H/2
			tt.FingerDown(x, y)
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(x, y-9)
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(x, y-19)
			tt.Advance(180 * time.Millisecond)
			if a.pageScroll.Y <= 0 {
				t.Fatal("the card did not let the page scroll during the drag")
			}
			tt.FingerUp(x, y-19)
			if a.route.page != pageHome {
				t.Fatalf("drag opened %+v", a.route)
			}
			r, ok = tt.Find(card.label)
			if !ok {
				t.Fatalf("lost the card after the short drag")
			}
			x, y = r.X+r.W/2, r.Y+r.H/2
			tt.FingerDown(x, y)
			tt.FingerUp(x, y)
			if a.route != card.route {
				t.Fatalf("tap opened %+v, want %+v", a.route, card.route)
			}
		})
	}
}

// A tap catching the rising playlist drawer must not snap it back to the closed detent.
func TestPhonePlaylistStaysOpen(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneApp()
			a.settings.MobileTheme = theme
			a.nowPlaying = true
			tt := phoneFrame(a)
			tt.Advance(time.Second)
			tt.Frame()
			tapLabel(t, tt, "添加到歌单")
			tt.Advance(60 * time.Millisecond)
			panel, ok := tt.Find("选择要添加的歌单")
			if !ok || panel.Y+10 >= 896 {
				t.Fatalf("drawer not rising: %+v playlists=%v now=%v lyrics=%v", panel, a.phoneNow.playlists, a.nowPlaying, a.phoneNow.lyrics)
			}
			x, y := panel.X+panel.W/2, panel.Y+10
			tt.FingerDown(x, y)
			tt.Advance(30 * time.Millisecond)
			tt.FingerUp(x, y)
			tt.Advance(time.Second)
			panel, ok = tt.Find("选择要添加的歌单")
			if !a.phoneNow.playlists || !ok || panel.Y > 896*.55 {
				t.Fatalf("drawer dismissed while opening: open=%v panel=%+v", a.phoneNow.playlists, panel)
			}
			x, y = panel.X+panel.W/2, panel.Y+10
			tt.FingerDown(x, y)
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(x, y+20)
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(x, y+320)
			tt.FingerUp(x, y+320)
			tt.Advance(time.Second)
			if a.phoneNow.playlists {
				t.Fatal("settled drawer cannot be dismissed")
			}
			tapLabel(t, tt, "添加到歌单")
			tt.Advance(time.Second)
			if !a.phoneNow.playlists {
				t.Fatal("drawer cannot reopen")
			}

		})
	}
}

// The playlist drawer at its resting detent scrolls to its last playlist, and
// a tap there adds the playing song to it (#82).
func TestPhonePlaylistSheetReachesLastPlaylist(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	for i := range 20 {
		a.mine = append(a.mine, netease.Playlist{ID: int64(200 + i), Name: fmt.Sprintf("歌单%02d", i), TrackCount: 3})
	}
	type add struct{ pid, song int64 }
	added := make(chan add, 1)
	old := addToPlaylist
	addToPlaylist = func(pid int64, ids ...int64) error {
		added <- add{pid, ids[0]}
		return nil
	}
	t.Cleanup(func() { addToPlaylist = old })
	a.nowPlaying = true
	tt := phoneFrame(a)
	tt.Advance(time.Second)
	tt.Frame()
	tapLabel(t, tt, "添加到歌单")
	tt.Advance(time.Second)
	tt.Frame()
	visible := func() bool {
		r, ok := tt.Find("歌单19")
		return ok && r.W > 0 && r.Y >= 0 && r.Y+r.H <= 896
	}
	for range 10 {
		if visible() {
			break
		}
		tt.FingerDown(207, 700)
		tt.Advance(16 * time.Millisecond)
		for i := 1; i <= 6; i++ {
			tt.FingerMove(207, 700-float32(i*40))
			tt.Advance(16 * time.Millisecond)
		}
		tt.FingerUp(207, 700-240)
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
	}
	if !visible() {
		r, _ := tt.Find("歌单19")
		t.Fatalf("last playlist never scrolled into view: %+v", r)
	}
	tapLabel(t, tt, "歌单19")
	select {
	case got := <-added:
		if got != (add{219, 1}) {
			t.Fatalf("added %+v, want song 1 to playlist 219", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no NetEase write after tapping the last playlist")
	}
}
