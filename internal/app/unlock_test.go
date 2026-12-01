package app

import (
	"testing"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
)

// A VIP song is clickable when unlocking is on, and not when it is off.
func TestUnlockMakesVIPRowsPlayable(t *testing.T) {
	a := editTestApp()
	a.playlists[10].Tracks[0].Fee = 1
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	a.settings.Unlock = false
	tt.Frame()
	if err := tt.Click("一张相片"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Current() != nil {
		t.Fatal("played a VIP song with unlocking off")
	}

	a.settings.Unlock = true
	tt.Frame()
	if err := tt.Click("一张相片"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != 1 {
		t.Fatalf("playing %+v", cur)
	}
}

// The Android test build can tap a song that NetEase marks as taken down.
func TestYouTubeOnlyTapTakenDownSong(t *testing.T) {
	asPhone(t)
	a := editTestApp()
	a.pl.YouTubeOnly = true
	a.settings.Unlock, a.settings.YouTube = false, false
	tracks := a.playlists[10].Tracks
	tracks[0].Privilege = &netease.Privilege{St: -200}
	a.pl.Cue(tracks)
	out := audio.NewPlayer(&silence{}) // Toggle the queued song without fetching audio or lyrics.
	defer out.Close()
	a.pl.Attach(out)
	tt := phoneFrame(a)
	if err := tt.Click(tracks[0].Name); err != nil {
		t.Fatal(err)
	}
	if a.pl.Playing() {
		t.Fatal("the NetEase takedown flag blocked tapping the song")
	}
}
