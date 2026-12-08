package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
)

// A VIP song is clickable when unlocking is on, and not when it is off.
func TestUnlockMakesVIPRowsPlayable(t *testing.T) {
	a := editTestApp()
	a.playlists[catalogRef(10)].Tracks[0].Fee = 1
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

// A song NetEase has taken down is clickable in the queue when unlocking is
// on, and not when it is off.
func TestUnlockMakesTakenDownQueueRowsPlayable(t *testing.T) {
	a, tt := editableQueue(t, 3)
	q := a.pl.Queue()
	q[1].Privilege = &netease.Privilege{St: -200}
	a.pl.Cue(q)
	a.pl.Hold(31 * time.Second)

	a.settings.Unlock = false
	tt.Frame()
	if err := tt.Click("队列歌曲02"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != 1 {
		t.Fatalf("jumped to %+v with unlocking off", cur)
	}

	a.settings.Unlock = true
	tt.Frame()
	if err := tt.Click("队列歌曲02"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != 2 {
		t.Fatalf("playing %+v", cur)
	}
}
