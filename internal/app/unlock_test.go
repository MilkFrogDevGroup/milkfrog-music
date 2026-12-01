package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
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
