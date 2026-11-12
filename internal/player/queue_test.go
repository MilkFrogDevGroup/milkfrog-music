package player

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/netease"
)

func queueFixture() *Player {
	p := New(func(func()) {})
	p.Cue([]netease.Track{{ID: 1, Name: "one"}, {ID: 2, Name: "two"}, {ID: 3, Name: "three"}, {ID: 4, Name: "four"}})
	p.Hold(37 * time.Second)
	p.gain = 0.72
	return p
}

func queueIDs(p *Player) []int64 {
	ids := make([]int64, len(p.order))
	for r, i := range p.order {
		ids[r] = p.queue[i].ID
	}
	return ids
}

// Scheduling another song moves an existing occurrence, without restarting the audible entry.
func TestQueuePlayNext(t *testing.T) {
	for _, tc := range []struct {
		name    string
		current int
		track   netease.Track
		want    []int64
		at      int
	}{
		{"new", 0, netease.Track{ID: 5}, []int64{1, 5, 2, 3, 4}, 0},
		{"future", 0, netease.Track{ID: 4}, []int64{1, 4, 2, 3}, 0},
		{"already next", 0, netease.Track{ID: 2}, []int64{1, 2, 3, 4}, 0},
		{"history", 2, netease.Track{ID: 1}, []int64{2, 3, 1, 4}, 1},
		{"current repeat", 0, netease.Track{ID: 1}, []int64{1, 1, 2, 3, 4}, 0},
		{"episode identity", 0, netease.Track{ID: 2, ProgramID: 99}, []int64{1, 2, 2, 3, 4}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := queueFixture()
			p.at = tc.current
			p.track = &p.queue[p.order[p.at]]
			current := p.track
			gen := p.gen
			p.PlayNext(tc.track)
			if got := queueIDs(p); !slices.Equal(got, tc.want) {
				t.Fatalf("order %v want %v", got, tc.want)
			}
			if p.at != tc.at || p.track != current || p.gen != gen || p.Position() != 37*time.Second || p.gain != 0.72 || !p.playing {
				t.Fatal("changed audible playback")
			}
		})
	}
}

// Moving rows edits actual play order, including shuffle, while retaining playback and pause intent.
func TestQueueMovePreservesPlayback(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to int
		want     []int64
		at       int
		changed  bool
	}{
		{"down", 1, 4, []int64{1, 3, 4, 2}, 0, true},
		{"up", 3, 1, []int64{1, 4, 2, 3}, 0, true},
		{"current to end", 0, 4, []int64{2, 3, 4, 1}, 3, true},
		{"before current", 3, 0, []int64{4, 1, 2, 3}, 1, true},
		{"same", 1, 1, []int64{1, 2, 3, 4}, 0, false},
		{"next boundary", 1, 2, []int64{1, 2, 3, 4}, 0, false},
		{"negative", -1, 2, []int64{1, 2, 3, 4}, 0, false},
		{"past end", 1, 5, []int64{1, 2, 3, 4}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, playing := range []bool{false, true} {
				p := queueFixture()
				p.playing = playing
				rev, gen, current := p.QueueRevision(), p.gen, p.track
				changed := p.MoveQueue(tc.from, tc.to)
				if changed != tc.changed || !slices.Equal(queueIDs(p), tc.want) {
					t.Fatalf("changed=%v order=%v", changed, queueIDs(p))
				}
				if p.at != tc.at || p.track != current || p.gen != gen || p.Position() != 37*time.Second || p.playing != playing || p.gain != 0.72 {
					t.Fatal("changed audible playback")
				}
				if (p.QueueRevision() > rev) != tc.changed {
					t.Fatal("revision did not follow actual edit")
				}
			}
		})
	}
	p := queueFixture()
	p.shuffle = true
	p.order = []int{0, 3, 1, 2}
	p.MoveQueue(3, 1)
	s, ok := p.Session()
	if !ok || !s.Shuffle || !slices.Equal(s.Order, []int{0, 2, 3, 1}) {
		t.Fatal("edited shuffle order not persisted")
	}
}

// Removing other rows preserves the current physical entry, including duplicated song IDs.
func TestQueueRemoveOther(t *testing.T) {
	for _, remove := range []int{0, 2, 3} {
		p := queueFixture()
		p.at = 1
		p.track = &p.queue[1]
		p.playing = false
		// All IDs can be identical; physical indexes must still identify entries.
		for i := range p.queue {
			p.queue[i].ID = 1
		}
		current, gen := p.track, p.gen
		rev := p.QueueRevision()
		if !p.RemoveQueue(remove) {
			t.Fatal("not removed")
		}
		if len(p.queue) != 3 || len(p.order) != 3 || p.track != current || p.queue[p.order[p.at]].Name != "two" || p.gen != gen || p.Position() != 37*time.Second || p.playing || p.gain != 0.72 {
			t.Fatal("removed wrong duplicate or interrupted playback")
		}
		if p.QueueRevision() <= rev {
			t.Fatal("revision unchanged")
		}
		for i, k := range p.order {
			if i != k {
				t.Fatal("physical indexes not compacted")
			}
		}
		if p.RemoveQueue(-1) || p.RemoveQueue(99) {
			t.Fatal("invalid removal accepted")
		}
	}
}

// Removing the final entry cancels old work and leaves no playback or restorable queue.
func TestQueueRemoveFinal(t *testing.T) {
	p := queueFixture()
	p.queue = p.queue[:1]
	p.order = p.order[:1]
	cancelled := false
	p.loadCancel = func() { cancelled = true }
	p.loading = true
	gen, rev := p.gen, p.QueueRevision()
	if !p.RemoveQueue(0) || !cancelled || p.gen <= gen || p.QueueRevision() <= rev {
		t.Fatal("did not invalidate old work")
	}
	if p.Current() != nil || p.Playing() || p.Loading() || p.Position() != 0 || len(p.Queue()) != 0 || len(p.order) != 0 || p.at != -1 {
		t.Fatal("playback not cleared")
	}
	if _, ok := p.Session(); ok {
		t.Fatal("empty queue still restorable")
	}
}

// Removing the current entry opens its successor, retains pause intent, and wraps at the final row.
func TestQueueRemoveCurrent(t *testing.T) {
	for _, last := range []bool{false, true} {
		for _, playing := range []bool{false, true} {
			t.Run(fmtQueueCase(last, playing), func(t *testing.T) {
				p, posts, _ := preloadFixture(t)
				p.Normalize = func() bool { return false } // Queue selection does not exercise calibration grace.
				wait := stubFetch(t)
				p.repeat = RepeatOne
				p.playing = playing
				row, want := 0, int64(2)
				if last {
					row, want = 2, 1
				}
				p.at = row
				p.track = &p.queue[row]
				p.RemoveQueue(row)
				if p.Current().ID != want || p.playing != playing || !p.loading {
					t.Fatal("wrong successor or pause intent")
				}
				// Toggle a pending start back to paused before output is created, avoiding a real audio clock.
				p.playing = false
				for p.loading {
					next(t, posts)
				}
				wait()
				if p.Err() != "" || p.Current().ID != want || p.Position() != 0 {
					t.Fatalf("successor failed: %s", p.Err())
				}
			})
		}
	}
}

func fmtQueueCase(last, playing bool) string {
	if last {
		if playing {
			return "last playing"
		}
		return "last paused"
	}
	if playing {
		return "first playing"
	}
	return "first paused"
}

// Queue edits replace only next-song preparation, never closing the currently decoded stream.
func TestQueueEditRefreshesPreparation(t *testing.T) {
	p, _, _ := preloadFixture(t)
	p.RefreshPreparation()
	old := p.prepared.source
	<-old.measured
	active := p.stream
	p.MoveQueue(2, 1)
	fresh := p.prepared.source
	if fresh == old || p.prepared.key.id != 3 || p.stream != active {
		t.Fatal("did not switch only the next preparation")
	}
	<-fresh.measured
	if err := active.SetPosition(0); err != nil {
		t.Fatalf("audible stream closed: %v", err)
	}
	b := make([]float32, 128)
	if n, err := active.Read(b); n == 0 || err != nil {
		t.Fatalf("audible read: %d %v", n, err)
	}
	p.RemoveQueue(2)
	if p.prepared.key.id != 2 {
		t.Fatal("removed next song still prepared")
	}
	<-p.prepared.source.measured
}

// A failed in-flight load skips relative to its edited row, not a row number captured before dragging.
func TestQueueMoveWhileLoadingFailure(t *testing.T) {
	p, posts, _ := preloadFixture(t)
	p.Normalize = func() bool { return false } // Queue selection does not exercise calibration grace.
	p.repeat = RepeatOne
	originalURL, cover, lyrics := songURL, fetchCover, fetchLyrics
	entered, release := make(chan struct{}), make(chan struct{})
	var fetched sync.WaitGroup
	fetched.Add(4) // two cover/lyrics pairs: the failed song and its successor
	fetchCover = func(string) ([]byte, error) { defer fetched.Done(); return nil, errors.New("none") }
	fetchLyrics = func(int64) (string, string, string, error) {
		defer fetched.Done()
		return "", "", "", errors.New("none")
	}
	songURL = func(id int64, level string) (*netease.Stream, error) {
		if id == 1 {
			close(entered)
			<-release
			return nil, netease.ErrUnavailable
		}
		return originalURL(id, level)
	}
	t.Cleanup(func() { songURL, fetchCover, fetchLyrics = originalURL, cover, lyrics })
	p.loadWith(0, 0, false, 0, true)
	<-entered
	p.MoveQueue(0, 3) // [2,3,1]: failure of 1 must wrap to 2, not select 3.
	close(release)
	for p.loading {
		next(t, posts)
	}
	fetched.Wait()
	if p.Current().ID != 2 || p.Err() != "" || p.playing {
		t.Fatalf("wrong successor after edit: %v, %s", p.Current(), p.Err())
	}
}

// Editing another entry keeps the exact output device, fixed gain and decoder; no stop/reopen is allowed.
func TestQueueEditsKeepOutput(t *testing.T) {
	for _, edit := range []string{"move", "remove", "next"} {
		t.Run(edit, func(t *testing.T) {
			p := queueFixture()
			out := audio.NewPlayer(silence{})
			defer out.Close()
			p.out = out
			p.playing = false
			gen, gain := p.gen, p.gain
			switch edit {
			case "move":
				p.MoveQueue(3, 1)
			case "remove":
				p.RemoveQueue(2)
			case "next":
				p.PlayNext(netease.Track{ID: 9})
			}
			if p.out != out || p.gen != gen || p.gain != gain || p.playing || p.loading {
				t.Fatal("editing reopened playback")
			}
		})
	}
}
