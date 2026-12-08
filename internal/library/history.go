package library

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"milkfrog-music/internal/netease"
)

const HistoryLimit = 300

type Play struct {
	Track netease.Track `json:"track"`
	At    time.Time     `json:"at"`
}

// History receives mix notifications asynchronously, so delivery order need
// not be playback order. Its writer never holds the state lock during I/O.
type History struct {
	mu      sync.Mutex
	plays   []Play
	removed map[int64]time.Time
	cutoff  time.Time
	path    string
	wake    chan struct{}
	done    chan struct{}
	closed  bool
	err     error
}

func OpenHistory(dir string) (*History, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	h := &History{path: filepath.Join(dir, "recent-plays.json"), wake: make(chan struct{}, 1), done: make(chan struct{})}
	if err := readJSON(h.path, &h.plays); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	go func() {
		defer close(h.done)
		for range h.wake {
			err := writeJSON(h.path, h.Plays())
			h.mu.Lock()
			h.err = err
			h.mu.Unlock()
		}
	}()
	return h, nil
}

func (h *History) Plays() []Play {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.plays)
}

func (h *History) Record(track netease.Track, mixedAt time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || track.ID == 0 || track.ProgramID != 0 || !mixedAt.After(h.cutoff) {
		return false
	}
	if at, ok := h.removed[track.ID]; ok {
		if !mixedAt.After(at) {
			return false
		}
		delete(h.removed, track.ID)
	}
	if i := slices.IndexFunc(h.plays, func(p Play) bool { return p.Track.ID == track.ID }); i >= 0 {
		if !mixedAt.After(h.plays[i].At) {
			return false
		}
		h.plays = slices.Delete(h.plays, i, i+1)
	}
	i := slices.IndexFunc(h.plays, func(p Play) bool { return !p.At.After(mixedAt) })
	if i < 0 {
		i = len(h.plays)
	}
	if i == HistoryLimit {
		return false
	}
	h.plays = slices.Insert(h.plays, i, Play{track, mixedAt})
	if len(h.plays) > HistoryLimit {
		clear(h.plays[HistoryLimit:])
		h.plays = h.plays[:HistoryLimit]
	}
	h.changed()
	return true
}

// Remove rejects older, in-flight mix callbacks only for the songs removed.
func (h *History) Remove(ids []int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	if h.removed == nil {
		h.removed = map[int64]time.Time{}
	}
	at := time.Now()
	for _, id := range ids {
		h.removed[id] = at
	}
	h.plays = slices.DeleteFunc(h.plays, func(p Play) bool { _, ok := h.removed[p.Track.ID]; return ok })
	h.changed()
}

func (h *History) Clear(at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.closed {
		h.plays, h.cutoff = nil, at
		clear(h.removed)
		h.changed()
	}
}

func (h *History) changed() {
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

func (h *History) Close() error {
	h.mu.Lock()
	if !h.closed {
		h.closed = true
		close(h.wake)
	}
	h.mu.Unlock()
	<-h.done
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.err
}
