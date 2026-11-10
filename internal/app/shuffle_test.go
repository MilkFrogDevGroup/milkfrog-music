package app

import (
	"math/rand/v2"
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Shuffling a playlist starts somewhere in it: it shuffled the order but
// started on the first song, so 随机播放 played the same song every time.
func TestShuffleStartsAnywhere(t *testing.T) {
	picked := 0
	shufflePick = func(n int) int { picked = n; return n - 1 }
	defer func() { shufflePick = rand.IntN }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[7] = &netease.Playlist{ID: 7, Name: "歌单", Tracks: []netease.Track{
		{ID: 1, Name: "一", Duration: 200000},
		{ID: 2, Name: "二", Duration: 200000},
		// Taken down: a shuffle doesn't start there.
		{ID: 3, Name: "三", Duration: 200000, Privilege: &netease.Privilege{St: -200}},
	}}
	a.open(route{page: pagePlaylist, id: 7})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("随机播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.pl.Shuffle() {
		t.Fatal("shuffle off after 随机播放")
	}
	if picked != 2 {
		t.Errorf("chose among %d, want the 2 songs that play", picked)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != 2 {
		t.Fatalf("playing %+v, want the last song that plays", cur)
	}
}

// 播放 next to it turns shuffle off and plays the list from the top, as it
// says.
func TestPlayFromTheTopTurnsShuffleOff(t *testing.T) {
	shufflePick = func(int) int { return 1 }
	defer func() { shufflePick = rand.IntN }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[7] = &netease.Playlist{ID: 7, Name: "歌单", Tracks: []netease.Track{
		{ID: 1, Name: "一", Duration: 200000},
		{ID: 2, Name: "二", Duration: 200000},
	}}
	a.pl.ToggleShuffle()
	a.open(route{page: pagePlaylist, id: 7})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pl.Shuffle() {
		t.Error("still shuffling after 播放")
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != 1 {
		t.Fatalf("playing %+v, want the first song", cur)
	}
}
