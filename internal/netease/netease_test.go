package netease

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
)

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

// Unlocking takes the songs NetEase will not play in full: VIP songs,
// those of paid albums, songs it has taken down, and those the listener
// has no rights to. Episodes and ones it may play stay out.
func TestUnlockableCoversLockedAndGoneSongs(t *testing.T) {
	tracks := []Track{
		{ID: 1, Name: "a", Fee: 1},                                    // VIP
		{ID: 2, Name: "b", Fee: 4},                                    // paid album
		{ID: 3, Name: "c", Fee: 8},                                    // free
		{ID: 4, Name: "d", Fee: 1, Privilege: &Privilege{St: -200}},   // taken down
		{ID: 5, Name: "e", Fee: 8, Privilege: &Privilege{Pl: 0}},      // no rights
		{ID: 6, Name: "f", Fee: 1, Privilege: &Privilege{Pl: 320000}}, // subscribed
		{ID: 7, Name: "g", Fee: 1, ProgramID: 9},                      // an episode
	}
	want := []bool{true, true, false, true, true, false, false}
	for i, tr := range tracks {
		if got := tr.Unlockable(); got != want[i] {
			t.Errorf("track %d: unlockable %v", tr.ID, got)
		}
	}
}

// A playlist the server sends more tracks in full than it asks ids for used
// to slice past the end of them: the ids to fetch stop at the 1000th.
func TestMissingIDsStopsAt1000(t *testing.T) {
	ids := make([]struct {
		ID int64 `json:"id"`
	}, 1500)
	for i := range ids {
		ids[i].ID = int64(i + 1)
	}
	for _, tc := range []struct {
		tracks int   // tracks in full
		want   int   // tracks listed by id alone
		first  int64 // the first of them
	}{
		{0, 1000, 1},
		{999, 1, 1000},
		{1000, 0, 0},
		{1001, 0, 0},
	} {
		p := &Playlist{Tracks: make([]Track, tc.tracks), TrackIDs: ids}
		got := missingIDs(p)
		if len(got) != tc.want || tc.want > 0 && got[0] != tc.first {
			t.Errorf("%d tracks in full: %v", tc.tracks, got)
		}
	}
}

// A refused song URL call answers a code, as -460 for a risk check, which is
// not the song being unplayable: only a 200 answer with no URL says that.
func TestSongURLCodeIsNotUnavailable(t *testing.T) {
	for _, code := range []int{-460, 301} {
		var a songURL
		body := `{"code":` + strconv.Itoa(code) + `,"data":[{"url":"http://m8.music.126.net/a.mp3","type":"mp3","level":"exhigh"}]}`
		if err := json.Unmarshal([]byte(body), &a); err != nil {
			t.Fatal(err)
		}
		st, err := a.stream("exhigh")
		if err == nil || st != nil {
			t.Fatalf("code %d: stream %v, error %v", code, st, err)
		}
		if errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "code "+strconv.Itoa(code)) {
			t.Errorf("code %d: %v", code, err)
		}
	}
	var empty songURL
	if err := json.Unmarshal([]byte(`{"code":200,"data":[{"url":""}]}`), &empty); err != nil {
		t.Fatal(err)
	}
	if _, err := empty.stream("exhigh"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no url: %v", err)
	}
}
