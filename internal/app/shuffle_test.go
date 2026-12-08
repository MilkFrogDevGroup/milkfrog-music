package app

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
)

// Shuffling a playlist starts somewhere in it: it shuffled the order but
// started on the first song, so 随机播放 played the same song every time.
func TestShuffleStartsAnywhere(t *testing.T) {
	picked := 0
	shufflePick = func(n int) int { picked = n; return n - 1 }
	defer func() { shufflePick = rand.IntN }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[catalogRef(7)] = &netease.Playlist{ID: 7, Name: "歌单", Tracks: []netease.Track{
		{ID: 1, Name: "一", Duration: 200000},
		{ID: 2, Name: "二", Duration: 200000},
		// Taken down: a shuffle doesn't start there.
		{ID: 3, Name: "三", Duration: 200000, Privilege: &netease.Privilege{St: -200}},
	}}
	a.open(route{page: pagePlaylist, ref: catalogRef(7)})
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
	a.playlists[catalogRef(7)] = &netease.Playlist{ID: 7, Name: "歌单", Tracks: []netease.Track{
		{ID: 1, Name: "一", Duration: 200000},
		{ID: 2, Name: "二", Duration: 200000},
	}}
	a.pl.ToggleShuffle()
	a.open(route{page: pagePlaylist, ref: catalogRef(7)})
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

// Selecting and double-clicking a playlist row must not rebuild its random order.
func TestShufflePlaylistSelectionKeepsOrder(t *testing.T) {
	for _, sameQueue := range []bool{true, false} {
		name := "same-playlist"
		if !sameQueue {
			name = "different-playlist"
		}
		t.Run(name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			tracks := []netease.Track{{ID: 1, Name: "第一首", Duration: 200000}, {ID: 2, Name: "第二首", Duration: 200000}, {ID: 3, Name: "第三首", Duration: 200000}}
			a.playlists[catalogRef(7)] = &netease.Playlist{ID: 7, Name: "歌单", Tracks: tracks}
			if sameQueue {
				a.pl.Cue(tracks)
			} else {
				a.pl.Cue([]netease.Track{{ID: 99}})
			}
			a.pl.ToggleShuffle()
			before, _ := a.pl.PlayOrder()
			before = append([]int(nil), before...)
			revision := a.pl.QueueRevision()
			a.open(route{page: pagePlaylist, ref: catalogRef(7)})
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			var firstLoad int
			wantNext := int64(0)
			for click := range 2 {
				if err := tt.Click("第二首"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if tr := a.pl.Current(); tr == nil || tr.ID != 2 {
					t.Fatalf("selected wrong track: %+v", tr)
				}
				load, _ := a.pl.TimelineVersion()
				order, at := a.pl.PlayOrder()
				if click == 0 {
					firstLoad = load
					if !sameQueue {
						before = append([]int(nil), order...)
						revision = a.pl.QueueRevision()
					}
				} else if load != firstLoad {
					t.Fatal("double click restarted loading")
				}
				if a.pl.Queue()[0].ID != 2 || at != 0 {
					t.Fatalf("selected entry was not promoted: %v at %d", appQueueIDs(a), at)
				}
				if click == 0 {
					if len(a.pl.Queue()) > 1 {
						wantNext = a.pl.Queue()[1].ID
					}
					if sameQueue && a.pl.QueueRevision() == revision {
						t.Fatal("promoting a playlist selection did not revise the queue")
					}
					revision = a.pl.QueueRevision()
				}
				if click == 1 && a.pl.QueueRevision() != revision {
					t.Fatal("double-click changed the queue a second time")
				}
			}
			if !sameQueue {
				wantNext = a.pl.Queue()[1].ID
			}
			a.pl.Next()
			if tr := a.pl.Current(); tr.ID != wantNext {
				t.Fatalf("next selected %+v, want %d", tr, wantNext)
			}
		})
	}
}

// Scrolling a shuffled playlist must keep each visible row bound to its own
// occurrence; using a song ID as the widget key collides for repeated entries.
func TestShufflePlaylistLongScrollSelectsClickedOccurrence(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tracks := make([]netease.Track, 180)
	for i := range tracks {
		id := int64(i + 1)
		if i == 34 || i == 146 {
			id = 35 // Repeated song IDs are distinct playlist occurrences.
		}
		tracks[i] = netease.Track{ID: id, Name: fmt.Sprintf("长列表第%03d首", i+1), Duration: 200000}
	}
	a.playlists[catalogRef(8)] = &netease.Playlist{ID: 8, Name: "长歌单", Tracks: tracks}
	a.pl.PlayQueue(tracks, 0)
	a.pl.ToggleShuffle()
	a.open(route{page: pagePlaylist, ref: catalogRef(8)})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	// Move the virtual list past many rows before selecting a song.
	a.trackList.ScrollTo(147, ui.Start) // The playlist header is row zero.
	tt.Frame()
	name := tracks[146].Name
	if !tt.HasText(name) {
		t.Fatalf("target row %q did not scroll into view", name)
	}
	for range 2 {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	cur := a.pl.Current()
	if cur == nil || cur.Name != name {
		t.Fatalf("double-click selected %+v, want %q", cur, name)
	}
	order, at := a.pl.PlayOrder()
	if at != 0 || len(order) != len(a.pl.Queue()) || a.pl.Queue()[0].Name != name {
		t.Fatalf("clicked occurrence was not promoted: order=%v at=%d queue-head=%q", order, at, a.pl.Queue()[0].Name)
	}
	if len(a.pl.Queue()) < 2 {
		t.Fatal("selecting a distant row discarded all upcoming entries")
	}
	wantNext := a.pl.Queue()[1].ID
	a.pl.Next()
	if cur := a.pl.Current(); cur == nil || cur.ID != wantNext {
		t.Fatalf("next after selecting a distant song=%+v, want next queued occurrence %d", cur, wantNext)
	}
}
