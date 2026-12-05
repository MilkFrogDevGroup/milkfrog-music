package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
)

// Bringing what plays up to the whole screen keeps the pane it was on, and
// leaving the screen keeps Now Playing open.
func TestFullScreenKeepsThePaneAndTheView(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
	a.npPane = paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	tt.Frame()

	a.enterFullscreen()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !a.nowPlaying || !a.fullscreen {
		t.Fatalf("now playing %v, full screen %v: the screen should play", a.nowPlaying, a.fullscreen)
	}
	if a.npPane != paneQueue {
		t.Errorf("pane %v: the screen should keep the pane it was on", a.npPane)
	}
	// The chrome stays on the screen, so that leaving it is in reach.
	if err := tt.Click("退出全屏"); err != nil {
		t.Fatalf("the screen has no way out: %v", err)
	}
	if a.fullscreen {
		t.Error("still on the whole screen after leaving it")
	}
	if !a.nowPlaying {
		t.Error("leaving the screen should keep Now Playing open")
	}
}

// Escape leaves the whole screen first, and Now Playing only after it.
func TestEscapeLeavesTheScreenBeforeTheView(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	tt.Frame()
	a.enterFullscreen()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.fullscreen {
		t.Error("escape left Now Playing closing over the whole screen")
	}
	if !a.nowPlaying {
		t.Fatal("escape left the view with the screen")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.nowPlaying {
		t.Error("escape over a window should close Now Playing")
	}
}

// A screen the window state remembered waits for the song the session brings
// back, which lands after the window state does, then plays it.
func TestFullScreenRestoreWaitsForTheSession(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	tt.Frame()
	a.restoredFullScreen()
	tt.Frame()
	if !a.fullscreen {
		t.Fatal("the window state did not bring the screen back")
	}
	if a.nowPlaying {
		t.Error("nothing plays yet: the screen should wait for the session")
	}
	// The session lands with the song the screen was left playing.
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.settleFullscreen()
	tt.Frame()
	if !a.nowPlaying {
		t.Error("the screen came back with nothing playing on it")
	}
}

// A screen with no song to come back to gives the window back, rather than
// filling it with a page.
func TestFullScreenRestoreGoesBackWithoutASong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	tt.Frame()
	a.restoredFullScreen()
	a.settleFullscreen()
	tt.Frame()
	if a.fullscreen {
		t.Error("the screen stayed with nothing to play on it")
	}
}

// The screen needs something playing: without a song it stays on the page.
func TestFullScreenWaitsForASong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	a.enterFullscreen()
	if a.fullscreen || a.nowPlaying {
		t.Error("an empty player took the whole screen")
	}
}
