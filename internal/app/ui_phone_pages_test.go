package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/lyrics"
)

// The cover preloads the current verse; switching tabs must not reset a manually browsed lyric position.
func TestMilkPagesKeepLyrics(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	lines := make([]lyrics.Line, 80)
	for i := range lines {
		lines[i] = lyrics.Line{At: time.Duration(i) * time.Second, Text: fmt.Sprintf("Verse %02d", i)}
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(lines[40].At)
	tt := milkPagesFrame(a)
	tt.Advance(time.Second)
	if a.milkNow.follow != 40 || a.milkNow.scroll.Y <= 0 {
		t.Fatalf("cover did not preload current verse: follow=%d, scroll=%g", a.milkNow.follow, a.milkNow.scroll.Y)
	}
	if err := tt.Click("切换到歌词"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	// Browse with real input while automatic lyric following is suspended.
	tt.Move(180, 400)
	tt.Wheel(180, 400, 0, 160)
	tt.Advance(time.Second)
	browsed := a.milkNow.scroll.Y
	if a.milkNow.browseUntil.IsZero() {
		t.Fatal("scroll did not enter manual lyric browsing")
	}
	for _, label := range []string{"切换到封面", "切换到歌词"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	if a.milkNow.scroll.Y != browsed {
		t.Fatalf("tab switch reset browsed position: %g -> %g", browsed, a.milkNow.scroll.Y)
	}
	if a.pl.Position() != lines[40].At {
		t.Fatal("changing tabs sought the song")
	}
}

// Swiping the cover changes pages without seeking, and swiping back must still work over the lyric scroller.
func TestMilkPagesSwipe(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.pl.Hold(time.Second)
	tt := milkPagesFrame(a)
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
		if a.milkNow.lyrics != step.lyrics {
			t.Fatalf("swipe to lyrics=%v left page=%v offset=%v", step.lyrics, a.milkNow.lyrics, a.milkNow.tabOffset)
		}
		if a.pl.Position() != time.Second {
			t.Fatal("page swipe clicked a lyric or player control")
		}
	}
}

// An empty preload animation used to spring-scroll the incoming verse even after the tab slide finished.
func TestMilkPagesPreloadIncomingVerse(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	lines := make([]lyrics.Line, 80)
	for i := range lines {
		lines[i] = lyrics.Line{At: time.Duration(i) * time.Second, Text: fmt.Sprintf("Verse %02d", i)}
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(time.Second)
	tt := milkPagesFrame(a)
	tt.Advance(time.Second)
	// The player can publish a new position in the same input frame as the tab switch.
	a.pl.Hold(lines[60].At)
	if err := tt.Click("切换到歌词"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(80 * time.Millisecond)
	if a.milkNow.follow != 60 {
		t.Fatalf("incoming lyrics are not prepared during the slide: follow=%d", a.milkNow.follow)
	}
	warm := a.milkNow.scroll.Y
	tt.Advance(time.Second)
	if a.milkNow.scroll.Y != warm || a.milkNow.scroll.Scrolling() {
		t.Fatalf("lyrics jump after entering: %g -> %g", warm, a.milkNow.scroll.Y)
	}
}

// The first lyric tap after a quiet tab animation must seek, without an extra tap to reactivate the retained page.
func TestMilkPagesSeekAfterSlide(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	lines := []lyrics.Line{{Text: "First verse", At: time.Second}, {Text: "Next verse", At: 4 * time.Second}}
	a.pl.SetLyrics(lines)
	a.pl.Hold(time.Second)
	tt := milkPagesFrame(a)
	tt.Advance(time.Second)
	if err := tt.Click("切换到歌词"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("Next verse"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Position() != lines[1].At {
		t.Fatalf("first tap did not seek: %v", a.pl.Position())
	}
}

// Render both pages without playback timers that could mask a missing wake-up after a tab animation.
func milkPagesFrame(a *app) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			a.milkPlayerNav(c)
			a.milkPlayerPages(c, a.pl.Current(), nil, true, false)
		})
	}, 414, 896)
}
