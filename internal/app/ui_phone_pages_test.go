package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/bilibili"
)

// The cover preloads the current verse; switching tabs must not reset a manually browsed lyric position.
func TestPhonePagesKeepLyrics(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	lines := make([]lyrics.Line, 80)
	for i := range lines {
		lines[i] = lyrics.Line{At: time.Duration(i) * time.Second, Text: fmt.Sprintf("Verse %02d", i)}
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(lines[40].At)
	tt := phonePagesFrame(a)
	tt.Advance(time.Second)
	if a.phoneNow.follow != 40 || a.phoneNow.scroll.Y <= 0 {
		t.Fatalf("cover did not preload current verse: follow=%d, scroll=%g", a.phoneNow.follow, a.phoneNow.scroll.Y)
	}
	swipePlayerPage(tt, true)
	tt.Advance(time.Second)
	// Browse with real input while automatic lyric following is suspended.
	tt.Move(180, 400)
	tt.Wheel(180, 400, 0, 160)
	tt.Advance(time.Second)
	browsed := a.phoneNow.scroll.Y
	if a.phoneNow.browseUntil.IsZero() {
		t.Fatal("scroll did not enter manual lyric browsing")
	}
	for _, show := range []bool{false, true} {
		swipePlayerPage(tt, show)
		tt.Advance(time.Second)
	}
	if a.phoneNow.scroll.Y != browsed {
		t.Fatalf("tab switch reset browsed position: %g -> %g", browsed, a.phoneNow.scroll.Y)
	}
	if a.pl.Position() != lines[40].At {
		t.Fatal("changing tabs sought the song")
	}
}

// Swiping the cover changes pages without seeking, and swiping back must still work over the lyric scroller.
func TestPhonePagesSwipe(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.pl.Hold(time.Second)
	tt := phonePagesFrame(a)
	tt.Advance(time.Second)
	for _, step := range []struct {
		from, to float32
		lyrics   bool
	}{{330, 70, true}, {70, 330, false}} {
		tt.FingerDown(step.from, 350)
		for i := 1; i <= 5; i++ {
			tt.Advance(20 * time.Millisecond)
			tt.FingerMove(step.from+(step.to-step.from)*float32(i)/5, 350)
		}
		tt.FingerUp(step.to, 350)
		tt.Advance(time.Second)
		if a.phoneNow.lyrics != step.lyrics {
			t.Fatalf("swipe to lyrics=%v left page=%v offset=%v", step.lyrics, a.phoneNow.lyrics, a.phoneNow.tabOffset)
		}
		if a.pl.Position() != time.Second {
			t.Fatal("page swipe clicked a lyric or player control")
		}
	}
}

// A finger on either seek bar must scrub without turning the page or seeking before release.
func TestPhoneScrubOwnsFinger(t *testing.T) {
	asPhone(t)
	for _, lyricsPage := range []bool{false, true} {
		a := phoneApp()
		a.phoneNow.lyrics = lyricsPage
		a.pl.Hold(time.Second)
		tt := phonePagesFrame(a)
		tt.Advance(time.Second)
		n, ok := tt.AccessByRole(ui.RoleSlider, "播放进度")
		if !ok {
			t.Fatal("missing seek bar")
		}
		b := n.Bounds
		y := b.Y + b.H/2
		b.X, b.W = b.X+13, b.W-26 // centres of the two fully visible end stops
		from, to := float32(.85), float32(.15)
		if lyricsPage {
			from, to = to, from
		}
		tt.FingerDown(b.X+b.W*from, y)
		tt.Frame()
		st := &a.phoneNow.coverScrub
		if lyricsPage {
			st = &a.phoneNow.lyricsScrub
		}
		for i := 1; i <= 5; i++ {
			tt.Advance(20 * time.Millisecond)
			tt.FingerMove(b.X+b.W*(from+(to-from)*float32(i)/5), y-4)
			tt.Frame()
		}
		if !st.held || !a.pl.Playing() || a.pl.Position() != time.Second || a.phoneNow.tabSliding {
			t.Fatalf("scrub stolen: held=%v playing=%v pos=%v sliding=%v", st.held, a.pl.Playing(), a.pl.Position(), a.phoneNow.tabSliding)
		}
		want := time.Duration(float64(to) * float64(a.pl.Duration()))
		if d := secs(st.v) - want; d > time.Second || d < -time.Second {
			t.Fatalf("preview %v want %v", secs(st.v), want)
		}
		// The audio clock keeps ticking while the finger is stationary.
		preview := st.v
		a.pl.Hold(3 * time.Second)
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		if st.v != preview || !a.pl.Playing() || a.pl.Position() != 3*time.Second {
			t.Fatalf("playback tick replaced held preview: preview=%v now=%v pos=%v", preview, st.v, a.pl.Position())
		}
		tt.FingerUp(b.X+b.W*to, y-4)
		tt.Advance(time.Second)
		if d := a.pl.Position() - want; d > time.Second || d < -time.Second || st.held || a.phoneNow.lyrics != lyricsPage {
			t.Fatalf("release: pos=%v want %v, page=%v", a.pl.Position(), want, a.phoneNow.lyrics)
		}
	}
}

// An empty preload animation used to spring-scroll the incoming verse even after the tab slide finished.
func TestPhonePagesPreloadIncomingVerse(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	lines := make([]lyrics.Line, 80)
	for i := range lines {
		lines[i] = lyrics.Line{At: time.Duration(i) * time.Second, Text: fmt.Sprintf("Verse %02d", i)}
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(time.Second)
	tt := phonePagesFrame(a)
	tt.Advance(time.Second)
	// The player can publish a new position in the same input frame as the tab switch.
	a.pl.Hold(lines[60].At)
	swipePlayerPage(tt, true)
	tt.Advance(80 * time.Millisecond)
	if a.phoneNow.follow != 60 {
		t.Fatalf("incoming lyrics are not prepared during the slide: follow=%d", a.phoneNow.follow)
	}
	warm := a.phoneNow.scroll.Y
	tt.Advance(time.Second)
	if a.phoneNow.scroll.Y != warm || a.phoneNow.scroll.Scrolling() {
		t.Fatalf("lyrics jump after entering: %g -> %g", warm, a.phoneNow.scroll.Y)
	}
}

// The first lyric tap after a quiet tab animation must seek, without an extra tap to reactivate the retained page.
func TestPhonePagesSeekAfterSlide(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	lines := []lyrics.Line{{Text: "First verse", At: time.Second}, {Text: "Next verse", At: 4 * time.Second}}
	a.pl.SetLyrics(lines)
	a.pl.Hold(time.Second)
	tt := phonePagesFrame(a)
	tt.Advance(time.Second)
	swipePlayerPage(tt, true)
	tt.Advance(time.Second)
	if err := tt.Click("Next verse"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Position() != lines[1].At {
		t.Fatalf("first tap did not seek: %v", a.pl.Position())
	}
}

// Render both pages without playback timers that could mask a missing wake-up after a tab animation.
func phonePagesFrame(a *app) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		a.phoneNowShell(c, false, nil, func(c *ui.Context) {
			a.phonePlayerPages(c, a.pl.Current(), nil, true, false)
		})
	}, 414, 896)
}

func swipePlayerPage(tt *ui.Tester, lyrics bool) {
	from, to := float32(310), float32(60)
	if !lyrics {
		from, to = to, from
	}
	tt.FingerDown(from, 320)
	for i := 1; i <= 5; i++ {
		tt.Advance(20 * time.Millisecond)
		tt.FingerMove(from+(to-from)*float32(i)/5, 320)
	}
	tt.FingerUp(to, 320)
	tt.Frame()
}

// Opening a favorite uses the media ID, not the folder name or the active catalogue's numeric ID.
func TestPhoneBiliFolder(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.route = route{page: pageBili}
	a.bili.user = &source.User{Name: "listener"}
	a.bili.list.folders = []bilibili.Folder{{ID: 42, Title: "原声收藏", Count: 4}}
	tt := phoneFrame(a)
	tt.Advance(time.Second)
	tapLabel(t, tt, "原声收藏")
	if a.route.ref != (source.Ref{Source: source.SourceBilibili, ID: "42"}) {
		t.Fatal(a.route)
	}
	if a.bili.list.cancel != nil {
		a.bili.list.cancel()
	}
}

// Short, fast drags and single taps stay on the cover, and each pair of taps toggles only the current track.
func TestPhoneCoverDoubleTap(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	tt := phonePagesFrame(a)
	tt.Advance(time.Second)
	old := likeSong
	defer func() { likeSong = old }()
	calls := make(chan bool, 4)
	likeSong = func(_ int64, on bool) error { calls <- on; return nil }
	tt.FingerDown(245, 320)
	tt.Advance(8 * time.Millisecond)
	tt.FingerMove(225, 320)
	tt.Advance(8 * time.Millisecond)
	tt.FingerUp(215, 320)
	tt.Advance(time.Second)
	if a.phoneNow.lyrics {
		t.Fatal("short flick turned page")
	}
	tap := func() {
		tt.FingerDown(210, 310)
		tt.Advance(30 * time.Millisecond)
		tt.FingerUp(210, 310)
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	tap()
	if a.phoneNow.lyrics || a.isLiked(a.pl.Current()) {
		t.Fatal("single tap turned page or liked")
	}
	tap()
	if !a.isLiked(a.pl.Current()) || a.phoneNow.burst.IsZero() {
		t.Fatal("double tap did not like and animate")
	}
	if !<-calls {
		t.Fatal("did not send like")
	}
	tap()
	tap()
	if a.isLiked(a.pl.Current()) || a.toast == "" || !a.phoneNow.burst.IsZero() {
		t.Fatal("second double tap did not undo like")
	}
	if <-calls {
		t.Fatal("did not send unlike")
	}
}

// The comment button and playlist button were mutually exclusive, leaving no visible way to open comments.
func TestPhoneCoverActionStack(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	tt := phonePagesFrame(a)
	tt.Advance(time.Second)
	comments, ok := tt.Find("查看评论")
	add, found := tt.Find("添加到歌单")
	if !ok || !found || comments.X != add.X || comments.Y+comments.H > add.Y {
		t.Fatal("cover actions overlap or are missing")
	}
	tapLabel(t, tt, "查看评论")
	if !a.commentsSheet || a.phoneNow.playlists || a.phoneNow.lyrics {
		t.Fatal("wrong cover action")
	}
	a.commentsSheet = false
	tapLabel(t, tt, "添加到歌单")
	if !a.phoneNow.playlists || a.commentsSheet {
		t.Fatal("playlist action lost")
	}
}
