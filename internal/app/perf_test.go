package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"rookie-music/internal/lyrics"
	"rookie-music/internal/netease"
)

// playingApp is an app playing a track with lyrics, at a position the test
// sets with pl.Seek, and the number of times its view was built.
func playingApp() (*app, *ui.Tester, *int) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 7, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	// A line every 10 seconds, sung over the first 5 of them.
	var lrc string
	for i := range 12 {
		lrc += "[0" + string(rune('0'+i*10/60)) + ":" + string(rune('0'+i*10%60/10)) + "0.00]一二三四五六\n"
	}
	lines := lyrics.Build(lrc, "", "")
	for i := range lines {
		l := &lines[i]
		l.End = l.At + 5*time.Second
		l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(0)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) { builds++; a.view(c) }, 1200, 800)
	return a, tt, &builds
}

// framesAt counts the frames the view asks for over a second, at 60 a
// second, with playback held at pos.
func framesAt(a *app, tt *ui.Tester, pos time.Duration) int {
	a.pl.Seek(pos)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			asked++
			tt.Frame()
		}
	}
	return asked
}

// Now Playing asks for frames only as fast as what it shows changes. The
// Tester runs timers as it settles a frame, so this counts only what does
// not change for a while: a frame log of the app (MYGO_FRAME_STATS) measures
// the rest.
func TestNowPlayingFrameBudget(t *testing.T) {
	a, tt, _ := playingApp()
	if n := framesAt(a, tt, 12*time.Second); n > 3 {
		t.Errorf("a page under the player: %d frames a second", n)
	}
	// Its rows still, the wall asks for no more than the lyrics beside it
	// do: it moves only as it is moved.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.nowPlaying, a.npPane = true, paneLyrics
	lyricsFrames := framesAt(a, tt, 12*time.Second)
	a.npPane = paneWall
	if n := framesAt(a, tt, 12*time.Second); n > lyricsFrames+3 {
		t.Errorf("the wall, still: %d frames a second, the lyrics %d", n, lyricsFrames)
	}
	tt.SetPreferences(ui.Preferences{})
	a.npPane = paneStage
	a.settings.StageSparks = true
	for _, s := range stageStyles {
		a.settings.StageStyle = s.id
		if n := framesAt(a, tt, 18*time.Second); n > 12 {
			t.Errorf("the stage between lines, in %s: %d frames a second", s.label, n)
		}
	}
}

// Another song's backdrop fades in over the last one's, which is then let
// go, so that the backdrop stops asking for frames.
func TestBackdropFadeEnds(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.art.art[netease.Sized("a", 600)+"#backdrop"] = &artwork{tint: ui.RGB(200, 40, 40)}
	a.art.art[netease.Sized("b", 600)+"#backdrop"] = &artwork{tint: ui.RGB(40, 40, 200)}
	q := a.pl.Queue()
	q[0].Album.PicURL, q[1].Album.PicURL = "a", "b"
	tt.Frame()
	a.pl.Next()
	tt.Frame()
	if a.backdropCache.before == nil {
		t.Fatal("the backdrop changed songs without fading")
	}
	tt.Advance(backdropFade + 100*time.Millisecond)
	tt.Frame()
	if a.backdropCache.before != nil {
		t.Error("the last song's backdrop still fades after the fade")
	}
}

// Paused and disabled compact lyrics settle instead of requesting perpetual redraws.
func TestIslandFrameBudget(t *testing.T) {
	a, n := lyricNotch()
	a.pl.SetLyrics(lyrics.Build("[00:00.00]静かな歌\n[00:10.00]下一句", "", ""))
	tt := ui.NewTester(n.view, 800, 260)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	count := func() int {
		asked := 0
		for range 60 {
			tt.Advance(time.Second / 60)
			if tt.FramePending() {
				asked++
				tt.Frame()
			}
		}
		return asked
	}
	if frames := count(); frames > 3 {
		t.Errorf("paused lyrics asked for %d frames", frames)
	}
	a.pl.SetLyrics(nil)
	a.pl.Hold(0)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if frames := count(); frames > 3 {
		t.Errorf("missing lyrics with no live spectrum asked for %d frames", frames)
	}
	a.settings.NotchLyrics = false
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()
	if frames := count(); frames > 3 {
		t.Errorf("disabled lyrics asked for %d frames", frames)
	}
}

// A fully hidden paused island must not keep its lyric, waveform or particle animation loop alive.
func TestIslandPausedFrameBudget(t *testing.T) {
	a, n := lyricNotch()
	a.pl.Hold(0)
	tt := ui.NewTester(n.view, 800, 260)
	tt.Advance(time.Second)
	tt.Frame()
	// Replace with a fixture-only paused transport, avoiding real fade timers.
	a.pl = newTestApp().pl
	a.pl.Cue([]netease.Track{{ID: 8, Name: "paused", Duration: 180000}})
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if alpha, moving := n.presence.value(tt.Now()); alpha != 0 || moving {
		t.Fatalf("not hidden: %v %v", alpha, moving)
	}
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			t.Fatal("paused island still asks for frames")
		}
	}
	a.pl.Hold(time.Second)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if alpha, moving := n.presence.value(tt.Now()); alpha != 1 || moving {
		t.Fatalf("resume: %v %v", alpha, moving)
	}
	a.settings.Notch = false
	tt.Frame()
	a.pl.Hold(2 * time.Second)
	tt.Frame()
	if n.lyricsMode() || n.lyrics.model != nil {
		t.Fatal("resume reopened a disabled island")
	}
}

// The idle milk phone controls must not introduce a continuous animation frame loop.
func TestMilkPhoneIdleFrameBudget(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneApp()
			a.settings.MobileTheme = theme
			tt := phoneFrame(a)
			tt.Frame()
			tt.Advance(2 * time.Second)
			tt.Frame()
			frames := 0
			for range 60 {
				tt.Advance(time.Second / 60)
				if tt.FramePending() {
					frames++
					tt.Frame()
				}
			}
			if frames > 3 {
				t.Fatalf("idle phone requested %d animation frames in one second", frames)
			}

		})
	}
}

// An open queue must not keep painting moving lyrics and ambient light under the dimmed sheet.
func TestMilkQueueCoveredFrameBudget(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.nowPlaying = true
	a.pl.Hold(time.Second)
	a.pl.SetLyrics([]lyrics.Line{{
		At: 0, End: 30 * time.Second, Text: "Long sustained note", Timed: true,
		Words: []lyrics.Word{{Start: 0, End: 30 * time.Second, Text: "Long sustained note"}},
	}})
	tt := phoneFrame(a)
	tt.Frame()
	tt.Advance(time.Second)
	tapLabel(t, tt, "查看歌词")
	tapLabel(t, tt, "打开播放队列")
	tt.Advance(2 * time.Second)
	tt.Frame()
	for range 60 {
		// Advance settles due work; sample the next request, not timer jobs.
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			t.Fatal("covered playback page still asks for a frame")
		}
	}
	if !a.queueSheet || a.pl.Position() != time.Second {
		t.Fatal("opening the queue changed transport")
	}
}

// A warmed but offscreen player must not run lyric-follow or decorative frame loops.
func TestMilkOffscreenPlayerFrameBudget(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneApp()
			a.settings.MobileTheme = theme
			tt := phoneFrame(a)
			a.nowPlaying = true
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			tapLabel(t, tt, "查看歌词")
			tt.Advance(time.Second)
			if !a.milkNow.lyrics {
				t.Fatalf("lyrics tap did not switch: now=%v npOpen=%v", a.nowPlaying, a.npOpen)
			}
			tapLabel(t, tt, "关闭歌词")
			tt.Advance(2 * time.Second)
			tt.Frame()
			if a.nowPlaying {
				t.Fatal("player did not close")
			}
			for range 120 {
				tt.Advance(time.Second / 60)
				if tt.FramePending() {
					t.Fatal("offscreen player kept requesting frames")
				}
			}
			// The retained layer must become interactive again after leaving the viewport.
			a.nowPlaying = true
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			tapLabel(t, tt, "切换到歌词")
			if !a.milkNow.lyrics {
				t.Fatal("reopened player no longer accepts input")
			}

		})
	}
}

// Freezing the glow used to remount the unkeyed content and rebuild a tab slide on every animation frame.
func TestMilkTabSlideFrameBudget(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		a.milkNowPlaying(c, true, true)
	}, 414, 896)
	tt.Advance(time.Second)
	if err := tt.Click("切换到歌词"); err != nil {
		t.Fatal(err)
	}
	builds = 0
	tt.Advance(180 * time.Millisecond)
	if builds > 2 {
		t.Fatalf("tab slide rebuilt its pages %d times in 180ms", builds)
	}
	tt.Advance(time.Second)
	if a.milkNow.tabSliding || !a.milkNow.glow.moving {
		t.Fatal("settled tab did not resume playback effects")
	}
}
