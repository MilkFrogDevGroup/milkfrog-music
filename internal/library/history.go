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

// The channels the history keeps apart. A catalog source's id is its own; the
// local kernel's is repeated here because internal/source reads this package
// rather than the other way round.
const (
	HistoryLocal   = "local"
	HistoryCatalog = "netease"
)

type Play struct {
	Track  netease.Track `json:"track"`
	Source string        `json:"source,omitempty"` // the channel it played from
	At     time.Time     `json:"at"`
}

// playKey names a song in one channel: a downloaded file and its catalog
// identity are two plays, not one.
type playKey struct {
	source string
	id     int64
}

// History receives mix notifications asynchronously, so delivery order need
// not be playback order. Its writer never holds the state lock during I/O.
type History struct {
	mu      sync.Mutex
	plays   []Play
	removed map[playKey]time.Time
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
	// Files written before the channels were kept apart: a negative identity
	// is the only sign of where a play came from.
	for i := range h.plays {
		p := &h.plays[i]
		if p.Source != "" {
			continue
		}
		p.Source = HistoryCatalog
		if p.Track.ID < 0 {
			p.Source = HistoryLocal
		}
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

// PlaysFrom is Plays of one channel, newest first.
func (h *History) PlaysFrom(source string) []Play {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]Play, 0, len(h.plays))
	for _, p := range h.plays {
		if p.Source == source {
			out = append(out, p)
		}
	}
	return out
}

func (h *History) Record(track netease.Track, source string, mixedAt time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || track.ID == 0 || track.ProgramID != 0 || !mixedAt.After(h.cutoff) {
		return false
	}
	key := playKey{source, track.ID}
	if at, ok := h.removed[key]; ok {
		if !mixedAt.After(at) {
			return false
		}
		delete(h.removed, key)
	}
	if i := slices.IndexFunc(h.plays, func(p Play) bool { return p.Source == source && p.Track.ID == track.ID }); i >= 0 {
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
	h.plays = slices.Insert(h.plays, i, Play{Track: track, Source: source, At: mixedAt})
	if len(h.plays) > HistoryLimit {
		clear(h.plays[HistoryLimit:])
		h.plays = h.plays[:HistoryLimit]
	}
	h.changed()
	return true
}

// Remove rejects older, in-flight mix callbacks only for the songs removed,
// in the channel they were listed under.
func (h *History) Remove(source string, ids []int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	if h.removed == nil {
		h.removed = map[playKey]time.Time{}
	}
	at := time.Now()
	for _, id := range ids {
		h.removed[playKey{source, id}] = at
	}
	h.plays = slices.DeleteFunc(h.plays, func(p Play) bool { _, ok := h.removed[playKey{p.Source, p.Track.ID}]; return ok })
	h.changed()
}

// Clear empties one channel's plays, leaving the others as they were.
func (h *History) Clear(at time.Time, source string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.plays = slices.DeleteFunc(h.plays, func(p Play) bool { return p.Source == source })
	for k := range h.removed {
		if k.source == source {
			delete(h.removed, k)
		}
	}
	h.cutoff = at
	h.changed()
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
