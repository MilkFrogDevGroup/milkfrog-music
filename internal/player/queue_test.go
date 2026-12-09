package player

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

func queueFixture() *Player {
	p := New(func(func()) {})
	p.Cue([]netease.Track{{ID: 1, Name: "one"}, {ID: 2, Name: "two"}, {ID: 3, Name: "three"}, {ID: 4, Name: "four"}})
	p.Hold(37 * time.Second)
	p.gain = 0.72
	return p
}

func visibleTrackIDs(p *Player) []int64 {
	ids := make([]int64, len(p.queue))
	for i := range p.queue {
		ids[i] = p.queue[i].ID
	}
	return ids
}

func requireQueue(t *testing.T, p *Player, want ...int64) {
	t.Helper()
	if got := visibleTrackIDs(p); !slices.Equal(got, want) {
		t.Fatalf("queue=%v want=%v", got, want)
	}
	order, at := p.PlayOrder()
	if at != 0 || len(order) != len(want) {
		t.Fatalf("cursor/order=%d/%v", at, order)
	}
	for i, row := range order {
		if i != row {
			t.Fatalf("non-identity visible order %v", order)
		}
	}
}

func TestQueueCurrentFirstHistoryAndJump(t *testing.T) {
	p := queueFixture()
	p.Next()
	requireQueue(t, p, 2, 3, 4)
	p.Next()
	requireQueue(t, p, 3, 4)
	if len(p.history) != 2 || p.history[0].Track.ID != 1 || p.history[1].Track.ID != 2 {
		t.Fatalf("history=%v", p.history)
	}
	p.Prev()
	requireQueue(t, p, 2, 3, 4)
	p.Next()
	requireQueue(t, p, 3, 4)
	oldID := p.history[0].ID
	if !p.JumpEntry(oldID) {
		t.Fatal("could not select a history occurrence")
	}
	requireQueue(t, p, 1, 4)
}

func TestQueueJumpKeepsSkippedEntriesAndStableDuplicates(t *testing.T) {
	p := queueFixture()
	// Duplicate song IDs are distinct queue occurrences.
	p.queue[1].ID, p.queue[2].ID = 1, 1
	currentID := p.queueIDs[0]
	p.Jump(3)
	requireQueue(t, p, 4, 1, 1)
	if len(p.history) != 1 || p.history[0].ID != currentID {
		t.Fatal("departed occurrence not recorded")
	}
	if slices.Contains(p.QueueEntryIDs(), currentID) {
		t.Fatal("departed current occurrence was duplicated in upcoming queue")
	}
}

func TestQueuePlayNextAndMoveOnlyUpcoming(t *testing.T) {
	p := queueFixture()
	p.PlayNext(p.queue[3])
	requireQueue(t, p, 1, 4, 2, 3)
	if !p.MoveQueue(3, 1) {
		t.Fatal("moving an upcoming row to the next slot failed")
	}
	requireQueue(t, p, 1, 3, 4, 2)
	if p.MoveQueue(0, 4) || p.MoveQueue(2, 0) {
		t.Fatal("current row was movable")
	}
	if !p.RemoveQueue(2) {
		t.Fatal("failed to remove upcoming row")
	}
	requireQueue(t, p, 1, 3, 2)
}

func TestQueueRemoveCurrentAdvancesAndRecordsHistory(t *testing.T) {
	p := queueFixture()
	p.playing = false
	if !p.RemoveQueue(0) {
		t.Fatal("failed to remove current")
	}
	requireQueue(t, p, 2, 3, 4)
	if len(p.history) != 1 || p.history[0].Track.ID != 1 {
		t.Fatal("removed current not added to history")
	}
}

func TestQueueShuffleIsFixedAndModeChangeClearsHistory(t *testing.T) {
	p := queueFixture()
	p.shuffle = true
	p.PlayQueue([]netease.Track{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}, 0)
	if len(p.queue) != 4 || p.queue[0].ID != 1 {
		t.Fatalf("shuffled queue not fully initialized: %v", visibleTrackIDs(p))
	}
	fixed := slices.Clone(p.queueIDs)
	p.Next()
	p.Next()
	if !slices.Equal(fixed[2:], p.queueIDs) {
		t.Fatalf("shuffle order changed during playback: %v -> %v", fixed, p.queueIDs)
	}
	current := p.queue[0].ID
	p.ToggleShuffle()
	if len(p.history) != 0 || p.queue[0].ID != current {
		t.Fatal("mode change did not pin current and clear history")
	}
}

func TestQueueModeChangeStartsAConsistentCurrentFirstRound(t *testing.T) {
	p := queueFixture()
	p.Next()
	p.Next()
	p.CycleRepeat()
	requireQueue(t, p, 3, 1, 2, 4)
	if len(p.history) != 0 || !slices.Equal(p.round, p.queueIDs) || p.roundAt != 0 {
		t.Fatal("mode change did not rebuild the round from current-first queue")
	}
	p.Next()
	requireQueue(t, p, 1, 2, 4)
}

func TestRemovingOnlyRepeatAllEntryClearsPlayback(t *testing.T) {
	p := queueFixture()
	p.Cue([]netease.Track{{ID: 1}})
	p.repeat = RepeatAll
	if !p.RemoveQueue(0) {
		t.Fatal("failed to remove only queue item")
	}
	if len(p.queue) != 0 || p.Current() != nil || p.playing {
		t.Fatalf("removing sole item left playback state: queue=%v current=%v playing=%v", p.queue, p.Current(), p.playing)
	}
}

func TestQueueRepeatPolicies(t *testing.T) {
	t.Run("repeat one", func(t *testing.T) {
		p := queueFixture()
		p.repeat = RepeatOne
		p.ended()
		requireQueue(t, p, 1, 2, 3, 4)
		if len(p.history) != 0 {
			t.Fatal("repeat-one added history")
		}
	})
	t.Run("repeat all", func(t *testing.T) {
		p := queueFixture()
		p.repeat = RepeatAll
		p.Next()
		p.Next()
		p.Next()
		p.Next()
		requireQueue(t, p, 1, 2, 3, 4)
		if len(p.history) != 4 {
			t.Fatalf("history length=%d", len(p.history))
		}
	})
	t.Run("repeat off", func(t *testing.T) {
		p := queueFixture()
		p.Next()
		p.Next()
		p.Next()
		p.ended()
		requireQueue(t, p, 4)
		if p.playing {
			t.Fatal("repeat-off played past tail")
		}
	})
}

func TestQueueSessionRoundTripAndLegacy(t *testing.T) {
	p := queueFixture()
	p.Next()
	p.Next()
	s, ok := p.Session()
	if !ok {
		t.Fatal("session missing")
	}
	q := New(func(func()) {})
	q.Restore(s)
	requireQueue(t, q, 3, 4)
	if len(q.history) != 2 || q.history[1].Track.ID != 2 {
		t.Fatalf("history did not persist: %v", q.history)
	}
	legacy := Session{Queue: []netease.Track{{ID: 1}, {ID: 2}, {ID: 3}}, Order: []int{2, 0, 1}, At: 1}
	r := New(func(func()) {})
	r.Restore(legacy)
	requireQueue(t, r, 1, 2)
	if len(r.history) != 0 {
		t.Fatal("legacy session should start with empty history")
	}
}

func TestQueueRevisionRejectsStaleActions(t *testing.T) {
	p := queueFixture()
	ids, rev := p.QueueEntryIDs(), p.QueueRevision()
	if !p.MoveQueueEntry(ids[3], 1, rev) {
		t.Fatal("valid move rejected")
	}
	if p.RemoveQueueEntry(ids[2], rev) {
		t.Fatal("stale remove accepted")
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
	p.RemoveQueue(1)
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
	var once sync.Once
	var fetched sync.WaitGroup
	fetched.Add(4) // two cover/lyrics pairs: the failed song and its successor
	fetchCover = func(string) ([]byte, error) { defer fetched.Done(); return nil, errors.New("none") }
	fetchLyrics = func(int64) (string, string, string, error) {
		defer fetched.Done()
		return "", "", "", errors.New("none")
	}
	songURL = func(ctx context.Context, id int64, level string) (*sourcepkg.StreamInfo, error) {
		if id == 1 {
			once.Do(func() { close(entered) })
			<-release
			return nil, netease.ErrUnavailable
		}
		return originalURL(ctx, id, level)
	}
	t.Cleanup(func() { songURL, fetchCover, fetchLyrics = originalURL, cover, lyrics })
	p.loadWith(0, 0, false, 0, false)
	<-entered
	p.MoveQueue(2, 1) // [1,3,2]: failure must follow the edited next entry by identity.
	close(release)
	for p.loading {
		next(t, posts)
	}
	fetched.Wait()
	if p.Current().ID != 3 || p.Err() != "" || p.playing {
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
