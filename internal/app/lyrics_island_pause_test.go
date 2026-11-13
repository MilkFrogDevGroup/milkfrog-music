package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// A paused lyric island stays collapsed and click-through even under a stationary pointer, then returns on playback.
func TestNotchLyricsPauseLifecycle(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Notch = true
	a.settings.NotchLyrics = true
	n := &notch{a: a, real: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]netease.Track{{ID: 9, Name: "song", Duration: 180000}})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	a.pl.Attach(out)
	defer out.Close()
	if w, h := n.target(); w == 0 || h == 0 {
		t.Fatalf("playing island hidden: %v,%v", w, h)
	}
	a.pl.TogglePlay()
	if !n.pausedLyrics() {
		t.Fatal("pause was not recognized")
	}
	n.open = true
	n.pollAt(time.Unix(10, 0))
	if n.open || !n.passing {
		t.Fatalf("paused island remains interactive: open=%v passing=%v", n.open, n.passing)
	}
	if w, h := n.target(); w != 0 || h != 0 {
		t.Fatalf("paused island target not collapsed: %v,%v", w, h)
	}
	a.pl.TogglePlay()
	if n.pausedLyrics() {
		t.Fatal("resume remained hidden")
	}
	if w, h := n.target(); w == 0 || h == 0 {
		t.Fatalf("resume did not restore island: %v,%v", w, h)
	}
}

// Pause and resume share one reversible visibility transition rather than queuing stale hide callbacks.
func TestIslandPresenceTimingAndReversal(t *testing.T) {
	now := time.Unix(1000, 0)
	var v islandPresence
	if x, moving := v.update(true, now); x != 1 || moving {
		t.Fatal("initial playing state")
	}
	v.update(false, now)
	x, moving := v.update(false, now.Add(110*time.Millisecond))
	if x < .49 || x > .51 || !moving {
		t.Fatalf("half-hide: %v %v", x, moving)
	}
	y, _ := v.update(true, now.Add(110*time.Millisecond))
	if y != x {
		t.Fatal("reversal jumped")
	}
	y, moving = v.update(true, now.Add(410*time.Millisecond))
	if y != 1 || moving {
		t.Fatal("resume did not finish in 300ms")
	}
	v.update(false, now.Add(time.Second))
	y, moving = v.update(false, now.Add(time.Second+220*time.Millisecond))
	if y != 0 || moving {
		t.Fatal("pause did not finish in 220ms")
	}
}

// A lyric-source replacement and pause/resume under a stationary pointer must not reveal the old control panel or lyrics.
func TestNotchLyricsReselectWhileHovered(t *testing.T) {
	a, n := lyricNotch()
	a.pl.Hold(time.Second)
	a.pl.SetLyrics(lyrics.Build("[00:00.00]old", "", ""))
	now := time.Unix(1000, 0)
	n.syncLyrics(now)
	defer func(f func() mygo.Point) { cursorPoint = f }(cursorPoint)
	point := mygo.Point{X: 400, Y: 20}
	cursorPoint = func() mygo.Point { return point }
	n.pollAt(now)
	n.pollAt(now.Add(time.Second))
	if n.lyrics.model.Hidden(now.Add(time.Second)) != 1 {
		t.Fatal("hover did not hide")
	}
	a.pl.SetLyrics(lyrics.Build("[00:00.00]new source", "", ""))
	n.syncLyrics(now.Add(time.Second))
	if n.lyrics.model.Hidden(now.Add(time.Second)) != 1 {
		t.Fatal("reselection revealed lyrics under stationary pointer")
	}
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	a.pl.Attach(out)
	defer out.Close()
	a.pl.TogglePlay()
	n.pollAt(now.Add(2 * time.Second))
	if !n.passing || n.open {
		t.Fatal("pause left a hover hit target")
	}
	a.pl.TogglePlay()
	n.syncLyrics(now.Add(3 * time.Second))
	n.pollAt(now.Add(3 * time.Second))
	if n.open || n.lyrics.model.Hidden(now.Add(3*time.Second)) != 1 {
		t.Fatal("resume revealed hovered island")
	}
	point = mygo.Point{X: -100, Y: -100}
	n.pollAt(now.Add(4 * time.Second))
	n.pollAt(now.Add(4200 * time.Millisecond))
	if n.lyrics.model.Hidden(now.Add(4400*time.Millisecond)) != 0 {
		t.Fatal("pointer exit did not restore resumed island")
	}
}

// Emptying the queue collapses the retained last lyric instead of showing the legacy cover or controls.
func TestNotchLyricsQueueClearHides(t *testing.T) {
	a, n := lyricNotch()
	a.pl.Hold(time.Second)
	a.pl.SetLyrics(lyrics.Build("[00:00.00]retained", "", ""))
	tt := ui.NewTester(n.view, 800, 260)
	old := n.lyrics.renderer
	if !a.pl.RemoveQueue(0) {
		t.Fatal("queue clear failed")
	}
	tt.Frame()
	if !n.pausedLyrics() || n.lyrics.renderer != old || n.open {
		t.Fatal("empty queue fell back to legacy overlay")
	}
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if x, moving := n.presence.value(tt.Now()); x != 0 || moving {
		t.Fatal("empty queue did not finish hiding")
	}
}
