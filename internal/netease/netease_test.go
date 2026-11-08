package netease

import "testing"

func TestPlayableFollowsPrivilege(t *testing.T) {
	tracks := []Track{{ID: 1, Fee: 1}, {ID: 2, Fee: 8}, {ID: 3, Fee: 8}, {ID: 4, Fee: 1}}
	if tracks[0].Playable() || !tracks[1].Playable() {
		t.Fatal("without privileges, VIP songs do not play and free ones do")
	}
	withPrivileges(tracks, []Privilege{
		{ID: 1, Pl: 320000},           // VIP song, the listener subscribes
		{ID: 2, Pl: 0},                // nothing to play
		{ID: 3, St: -200, Pl: 128000}, // taken down
	})
	want := []bool{true, false, false, false}
	for i, tr := range tracks {
		if tr.Playable() != want[i] {
			t.Errorf("track %d: playable %v", tr.ID, tr.Playable())
		}
	}
}

// Unlocking takes VIP songs and those of paid albums, but not songs taken
// down, episodes, or those the listener may already play.
func TestUnlockableKeepsGoneSongsGone(t *testing.T) {
	tracks := []Track{
		{ID: 1, Name: "a", Fee: 1},                                    // VIP
		{ID: 2, Name: "b", Fee: 4},                                    // paid album
		{ID: 3, Name: "c", Fee: 8},                                    // free
		{ID: 4, Name: "d", Fee: 1, Privilege: &Privilege{St: -200}},   // taken down
		{ID: 5, Name: "e", Fee: 8, Privilege: &Privilege{Pl: 0}},      // no rights
		{ID: 6, Name: "f", Fee: 1, Privilege: &Privilege{Pl: 320000}}, // subscribed
		{ID: 7, Name: "g", Fee: 1, ProgramID: 9},                      // an episode
	}
	want := []bool{true, true, false, false, true, false, false}
	for i, tr := range tracks {
		if got := tr.Unlockable(); got != want[i] {
			t.Errorf("track %d: unlockable %v", tr.ID, got)
		}
	}
}
