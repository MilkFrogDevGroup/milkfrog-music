package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
)

// A VIP song can always be selected for playback from another enabled source.
func TestUnlockMakesVIPRowsPlayable(t *testing.T) {
	a := editTestApp()
	a.playlists[catalogRef(10)].Tracks[0].Fee = 1
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("一张相片"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != 1 {
		t.Fatalf("playing %+v", cur)
	}
}

// A taken-down song remains selectable in the queue for fallback playback.
func TestUnlockMakesTakenDownQueueRowsPlayable(t *testing.T) {
	a, tt := editableQueue(t, 3)
	q := a.pl.Queue()
	q[1].Privilege = &netease.Privilege{St: -200}
	a.pl.Cue(q)
	a.pl.Hold(31 * time.Second)
	tt.Frame()

	if err := tt.Click("队列歌曲02"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != 2 {
		t.Fatalf("playing %+v", cur)
	}
}
