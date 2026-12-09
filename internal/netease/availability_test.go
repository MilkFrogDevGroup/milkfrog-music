package netease_test

import (
	"testing"

	ncm "milkfrog-music/internal/netease"
	neteasesource "milkfrog-music/internal/source/netease"
)

// Availability follows privileges the way the old playable check did: VIP
// songs play for subscribers, while a zero or taken-down privilege does not.
func TestPlayableFollowsPrivilege(t *testing.T) {
	tracks := []ncm.Track{{ID: 1, Fee: 1}, {ID: 2, Fee: 8}, {ID: 3, Fee: 8}, {ID: 4, Fee: 1}}
	if got := neteasesource.AvailabilityFromLegacy(tracks[0]).Available(); got {
		t.Fatal("without privileges, VIP songs do not play")
	}
	if got := neteasesource.AvailabilityFromLegacy(tracks[1]).Available(); !got {
		t.Fatal("without privileges, free songs play")
	}
	tracks[0].Privilege = &ncm.Privilege{ID: 1, Pl: 320000}           // VIP song, the listener subscribes
	tracks[1].Privilege = &ncm.Privilege{ID: 2, Pl: 0}                // nothing to play
	tracks[2].Privilege = &ncm.Privilege{ID: 3, St: -200, Pl: 128000} // taken down
	want := []bool{true, false, false, false}
	for i, tr := range tracks {
		if got := neteasesource.AvailabilityFromLegacy(tr).Available(); got != want[i] {
			t.Errorf("track %d: available %v, want %v", tr.ID, got, want[i])
		}
	}
}

// Unlocking takes the songs NetEase will not play in full: VIP songs,
// those of paid albums, songs it has taken down, and those the listener
// has no rights to. Episodes and ones it may play stay out.
func TestUnlockableCoversLockedAndGoneSongs(t *testing.T) {
	tracks := []ncm.Track{
		{ID: 1, Name: "a", Fee: 1},                                        // VIP
		{ID: 2, Name: "b", Fee: 4},                                        // paid album
		{ID: 3, Name: "c", Fee: 8},                                        // free
		{ID: 4, Name: "d", Fee: 1, Privilege: &ncm.Privilege{St: -200}},   // taken down
		{ID: 5, Name: "e", Fee: 8, Privilege: &ncm.Privilege{Pl: 0}},      // no rights
		{ID: 6, Name: "f", Fee: 1, Privilege: &ncm.Privilege{Pl: 320000}}, // subscribed
		{ID: 7, Name: "g", Fee: 1, ProgramID: 9},                          // an episode
	}
	want := []bool{true, true, false, true, true, false, false}
	for i, tr := range tracks {
		if got := neteasesource.TrackFromLegacy(tr).Unlockable(); got != want[i] {
			t.Errorf("track %d: unlockable %v, want %v", tr.ID, got, want[i])
		}
	}
}
