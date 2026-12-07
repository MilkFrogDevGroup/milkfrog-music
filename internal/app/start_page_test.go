package app

import (
	"testing"

	"milkfrog-music/internal/netease"
)

// A phone's window always reports itself full screen, so the state it
// remembered opened every launch on the player; a phone's launch belongs on
// its home page.
func TestPhoneLaunchStaysOnTheHomePage(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	tt := phoneFrame(a)
	a.restoredWindowScreen(true)
	a.settleFullscreen()
	tt.Frame()
	if a.nowPlaying || a.fullscreen {
		t.Errorf("now playing %v, full screen %v: the launch should stay on the home page", a.nowPlaying, a.fullscreen)
	}
}

// Choosing the player as the start page opens it on the song the session
// brought back.
func TestStartPageOpensThePlayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.StartPage = startPagePlayer
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.openStartPage()
	if !a.nowPlaying {
		t.Error("the player was the start page and the app stayed on the home page")
	}
}

// A launch stays on the home page unless the listener chose the player, and a
// player with nothing to play is not a page to open.
func TestStartPageStaysHome(t *testing.T) {
	for _, c := range []struct {
		name string
		page string
		song bool
	}{
		{"home", startPageHome, true},
		{"nothing to play", startPagePlayer, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.StartPage = c.page
			if c.song {
				a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
			}
			a.openStartPage()
			if a.nowPlaying {
				t.Error("the launch opened on the player")
			}
		})
	}
}
