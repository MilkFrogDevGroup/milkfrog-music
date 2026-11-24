package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Regression: a non-accelerated painter used to receive no background animation frames.
func TestBackgroundFrames(t *testing.T) {
	a := newDemo()
	tt := ui.NewTester(func(c *ui.Context) { a.background(c, true) }, 180, 396)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("moving background did not request another frame")
	}
	tt.Advance(50 * time.Millisecond)
	if a.glow.at(tt.Now()) <= 0 {
		t.Fatal("scheduled frames did not advance background")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("reduced-motion background kept requesting frames")
	}
}

// Paused lyrics and a browsing page stop rebuilding after their transitions settle.
func TestIdleFrameBudget(t *testing.T) {
	for _, page := range []string{"lyrics", "cover", "artist", "album", "home", "settings", "playlist"} {
		t.Run(page, func(t *testing.T) {
			a := newDemo()
			a.playing = page != "lyrics" && page != "cover"
			a.closed = page != "lyrics" && page != "cover"
			a.playerPage = page
			a.page = page
			builds := 0
			tt := ui.NewTester(func(c *ui.Context) { builds++; a.view(c) }, 360, 792)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			tt.Advance(time.Second)
			before := builds
			tt.Advance(time.Second)
			if tt.FramePending() || builds != before {
				t.Fatalf("idle page still asks for frames: %d builds", builds-before)
			}
		})
	}
}

// Regression: settling an idle sheet needs extra builds, but must stop once it rests.
func TestIdleSheets(t *testing.T) {
	for _, sheet := range []string{"queue", "playlists"} {
		t.Run(sheet, func(t *testing.T) {
			a := newDemo()
			a.playing = false
			a.openCover()
			a.queueOpen, a.playlistsOpen = sheet == "queue", sheet == "playlists"
			builds := 0
			tt := ui.NewTester(func(c *ui.Context) { builds++; a.view(c) }, 360, 792)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			tt.Advance(time.Second)
			before := builds
			tt.Advance(time.Second)
			if tt.FramePending() || before != builds {
				t.Fatal("resting sheet keeps rebuilding")
			}
		})
	}
}
