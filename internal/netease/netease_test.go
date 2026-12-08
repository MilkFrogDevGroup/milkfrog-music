package netease

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
)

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
// not the song being unplayable. A 200 answer with no URL either names a
// per-song reason or, with no reason, deserves a retry rather than a skip.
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
	for _, tc := range []struct {
		name string
		body string
		want error
	}{
		{"no copyright", `{"code":200,"data":[{"url":"","code":404}]}`, ErrNoCopyright},
		{"region", `{"code":200,"data":[{"url":"","code":403}]}`, ErrRegionRestricted},
		{"taken down", `{"code":200,"data":[{"url":"","code":410}]}`, ErrTakenDown},
		{"other reason", `{"code":200,"data":[{"url":"","code":-1}]}`, ErrUnavailableOther},
		{"no reason", `{"code":200,"data":[{"url":"","code":200}]}`, ErrSongURLRetry},
		{"preview", `{"code":200,"data":[{"url":"https://example.invalid/a.mp3","type":"mp3","level":"exhigh","freeTrialInfo":{"start":0,"end":45}}]}`, ErrNeedsPayment},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var a songURL
			if err := json.Unmarshal([]byte(tc.body), &a); err != nil {
				t.Fatal(err)
			}
			_, err := a.stream("exhigh")
			if !errors.Is(err, tc.want) {
				t.Fatalf("error %v, want %v", err, tc.want)
			}
			if tc.want != ErrSongURLRetry && !errors.Is(err, ErrUnavailable) {
				t.Fatalf("%v lost ErrUnavailable", err)
			}
		})
	}
}

// Every named unavailable reason still satisfies the old ErrUnavailable check.
func TestUnavailableReasonsKeepUmbrella(t *testing.T) {
	for _, err := range []error{ErrNoCopyright, ErrRegionRestricted, ErrNeedsPayment, ErrTakenDown, ErrUnavailableOther} {
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("%v does not wrap ErrUnavailable", err)
		}
	}
	if errors.Is(ErrNoCopyright, ErrRegionRestricted) || errors.Is(ErrRegionRestricted, ErrNeedsPayment) {
		t.Fatal("unavailable reasons are not distinct")
	}
}
