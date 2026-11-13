package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"image/png"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func lyricNotch() (*app, *notch) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Notch, a.settings.NotchLyrics, a.settings.NotchVirtual = true, true, true
	a.pl.Cue([]netease.Track{{ID: 7, Name: "実際の曲", Duration: 200000}})
	n := &notch{a: a, real: true, w0: 200, h0: 32, winW: 800, winH: 260}
	a.notch = n
	return a, n
}

// Late lyrics and same-ID replacements rebuild geometry; small seeks never leave old transport state.
func TestIslandFollowsPlayer(t *testing.T) {
	a, n := lyricNotch()
	now := time.Unix(1000, 0)
	n.syncLyrics(now)
	before := n.lyrics.renderer
	a.pl.SetLyrics(lyrics.Build("[01:10.00]真实歌词\n[01:15.00]下一句", "", ""))
	a.pl.Hold(70 * time.Second)
	n.syncLyrics(now.Add(time.Second))
	if n.lyrics.renderer == before || n.lyrics.model.Index != 0 {
		t.Fatal("late lyrics failed to replace loading state")
	}
	a.pl.Seek(70001 * time.Millisecond)
	n.syncLyrics(now.Add(2 * time.Second))
	if n.lyrics.model.Position(now) != a.pl.Position() {
		t.Fatal("tiny seek did not follow audio")
	}
	before = n.lyrics.renderer
	a.pl.Cue([]netease.Track{{ID: 7, Name: "same ID, different source", Duration: 200000}})
	a.pl.SetLyrics(lyrics.Build("[00:00.00]替换的歌词", "", ""))
	a.pl.Hold(0)
	n.syncLyrics(now.Add(3 * time.Second))
	if n.lyrics.renderer == before || n.lyrics.model.Lines[0].Text != "替换的歌词" {
		t.Fatal("same-ID source reused old geometry")
	}
	a.settings.NotchLyrics = false
	n.syncLyrics(now.Add(4 * time.Second))
	if n.lyrics.model != nil || n.lyrics.renderer != nil {
		t.Fatal("disabled lyrics retained effect state")
	}
}

// The legacy player still seeks and pauses after leaving lyrics-only mode.
func TestIslandExpandedControls(t *testing.T) {
	a, n := lyricNotch()
	a.settings.NotchLyrics = false
	out := audio.NewPlayer(&silence{})
	defer out.Close()
	a.pl.Attach(out)
	n.open = true
	tt := ui.NewTester(n.view, 800, 260)
	tt.Advance(2 * time.Second)
	tt.Frame()
	_, before := a.pl.TimelineVersion()
	if err := tt.Click("播放进度"); err != nil {
		t.Fatal(err)
	}
	_, after := a.pl.TimelineVersion()
	if after <= before {
		t.Fatal("existing expanded seek stopped working")
	}
	if err := tt.Click("播放/暂停"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Playing() {
		t.Fatal("expanded pause did not reach real player")
	}
	a.settings.NotchLyrics = true
	tt.Frame()
	if n.lyrics.model.Playing {
		t.Fatal("island still thought paused audio was playing")
	}
}

// Hover used to reopen controls over the fading lyrics and steal underlying clicks.
func TestIslandHoverHidesWithoutOpening(t *testing.T) {
	a, n := lyricNotch()
	a.pl.Hold(0)
	now := time.Unix(1000, 0)
	a.pl.SetLyrics(lyrics.Build("[00:00.00]当前歌词", "[00:00.00]翻译", ""))
	n.syncLyrics(now)
	width, height := n.target()
	defer func(f func() mygo.Point) { cursorPoint = f }(cursorPoint)
	inside := mygo.Point{X: int(n.winW / 2), Y: int(n.h0 / 2)}
	point := inside
	cursorPoint = func() mygo.Point { return point }
	n.open = true // A legacy panel may still be open when the option is enabled.
	for i := range 31 {
		n.pollAt(now.Add(time.Duration(i) * 33 * time.Millisecond))
	}
	if n.open || !n.passing || n.lyrics.model.Hidden(n.lyrics.model.Now) != 1 {
		t.Fatalf("hover reopened controls, captured clicks or failed to hide: open=%v passing=%v hidden=%v paused=%v playing=%v inside=%v", n.open, n.passing, n.lyrics.model.Hidden(n.lyrics.model.Now), n.pausedLyrics(), a.pl.Playing(), inside)
	}
	if w, h := n.target(); w != width || h != height {
		t.Fatal("hidden housing shrank the retained pointer region")
	}
	tt := ui.NewTester(n.view, 800, 260)
	tt.Frame()
	if err := tt.Click("播放/暂停"); err == nil {
		t.Fatal("hidden lyrics still exposed expanded controls")
	}
	// Exit and restoration run on the supplied clock, not real sleeps.
	now = tt.Now()
	point = mygo.Point{X: -100, Y: -100}
	n.pollAt(now)
	n.pollAt(now.Add(200 * time.Millisecond))
	if n.open || n.lyrics.model.Hidden(now.Add(400*time.Millisecond)) != 0 {
		t.Fatal("lyrics did not restore after a stable pointer exit")
	}
	// Turning the new mode off must retain the old dwell-to-expand behavior.
	a.settings.NotchLyrics = false
	point = inside
	for i := range 31 {
		n.pollAt(now.Add(time.Second + time.Duration(i)*33*time.Millisecond))
	}
	if !n.open || n.passing {
		t.Fatal("lyrics-only hover changed legacy control-panel behavior")
	}
}

// Optional review frames render the real notch view without opening desktop windows.
func TestIslandReviewFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a, n := lyricNotch()
	a.pl.SetLyrics(lyrics.Build("[01:10.00]星空とキミの歌\n[01:20.00]随着柔光向前走", "[01:10.00]星空与你的歌\n[01:20.00]光とともに進もう", ""))
	a.pl.Hold(70 * time.Second)
	tt := ui.NewTester(n.view, 800, 260)
	tt.Advance(time.Second)
	tt.Frame()
	save := func(name string) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 40; i++ {
		a.pl.Hold(70*time.Second + time.Duration(i)*16*time.Millisecond)
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	save("island-playing")
	n.lyrics.model.Pointer(true, tt.Now())
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	save("island-hover-hidden")
	n.lyrics.model.Pointer(false, tt.Now())
	tt.Advance(200 * time.Millisecond)
	n.lyrics.model.Pointer(false, tt.Now())
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	a.pl.Hold(78 * time.Second)
	tt.Advance(time.Second)
	tt.Frame()
	save("island-gap-retained")
	a.pl.Hold(80 * time.Second)
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	save("island-fold")
	// Paused fixtures render the same lifecycle without desktop windows or real timers.
	a.pl = newTestApp().pl
	a.pl.Cue([]netease.Track{{ID: 7, Name: "paused review", Duration: 200000}})
	a.pl.SetLyrics(lyrics.Build("[01:20.00]随着柔光向前走", "[01:20.00]光とともに進もう", ""))
	a.pl.Seek(80 * time.Second)
	tt.Frame()
	save("island-pause-start")
	tt.Advance(110 * time.Millisecond)
	tt.Frame()
	save("island-pause-half")
	tt.Advance(110 * time.Millisecond)
	tt.Frame()
	save("island-paused-hidden")
	a.pl.Hold(80200 * time.Millisecond)
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	save("island-resume-half")
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	save("island-resumed")
	a.settings.NotchLyrics = false
	n.open = true
	tt.Advance(2 * time.Second)
	tt.Frame()
	save("island-expanded")
}
