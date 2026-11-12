package player

import (
	"slices"

	"netease-music-mygo/internal/netease"
)

// QueueRevision changes whenever entries or their order change. A menu or drag
// created for an older revision must not act on the same index in a new queue.
func (p *Player) QueueRevision() uint64 { return p.queueRevision }

// PlayNext schedules a track immediately after the current one without restarting
// it. An existing occurrence is moved rather than duplicated; requesting the
// current song explicitly queues another play of it.
func (p *Player) PlayNext(t netease.Track) {
	if len(p.order) == 0 || p.at < 0 {
		p.PlayQueue([]netease.Track{t}, 0)
		return
	}
	// Prefer a future occurrence, then one already played. Never move the current.
	from := -1
	for step := 1; step < len(p.order); step++ {
		r := (p.at + step) % len(p.order)
		q := p.queue[p.order[r]]
		if q.ID == t.ID && q.ProgramID == t.ProgramID {
			from = r
			break
		}
	}
	if from >= 0 {
		p.MoveQueue(from, p.at+1)
	} else {
		i := len(p.queue)
		p.queue = append(p.queue, t)
		p.order = slices.Insert(p.order, p.at+1, i)
		p.queueEdited()
	}
	if p.awaiting && p.at+1 < len(p.order) {
		p.loadWith(p.at+1, 0, true, 0, true)
	}
}

// MoveQueue moves one row in play order before the original boundary to (len
// means the end). The current entry, decoder, position and paused state survive.
func (p *Player) MoveQueue(from, to int) bool {
	n := len(p.order)
	if from < 0 || from >= n || to < 0 || to > n || to == from || to == from+1 {
		return false
	}
	current := -1
	if p.at >= 0 {
		current = p.order[p.at]
	}
	i := p.order[from]
	p.order = slices.Delete(p.order, from, from+1)
	if to > from {
		to--
	}
	p.order = slices.Insert(p.order, to, i)
	p.at = slices.Index(p.order, current)
	p.queueEdited()
	return true
}

// RemoveQueue removes the physical queue entry i, not a song ID (duplicates are
// distinct entries). Removing the current entry continues with its successor,
// keeping pause intent; removing the final entry stops and clears playback.
func (p *Player) RemoveQueue(i int) bool {
	row := slices.Index(p.order, i)
	if row < 0 {
		return false
	}
	current := -1
	if p.at >= 0 {
		current = p.order[p.at]
	}
	play := p.playing
	// Copy: an in-flight load or a menu may still refer to the original slice.
	q := make([]netease.Track, 0, len(p.queue)-1)
	q = append(q, p.queue[:i]...)
	q = append(q, p.queue[i+1:]...)
	order := make([]int, 0, len(p.order)-1)
	for _, k := range p.order {
		if k == i {
			continue
		}
		if k > i {
			k--
		}
		order = append(order, k)
	}
	p.queue, p.order = q, order
	p.queueRevision++
	p.disarmMix()
	if len(order) == 0 {
		p.dropPreparation()
		if p.loadCancel != nil {
			p.loadCancel()
		}
		p.gen++
		p.stop()
		p.endRadio()
		p.track, p.at = nil, -1
		p.loading, p.playing, p.pending, p.err = false, false, 0, ""
		p.lyrics, p.lyricsLoaded = nil, false
		p.sync()
		return true
	}
	if current == i {
		// Last row: continue at the beginning, like a manual Next.
		if row >= len(order) {
			row = 0
		}
		p.loadWith(row, 0, play, 0, true)
		return true
	}
	if current > i {
		current--
	}
	p.at = slices.Index(order, current)
	p.refreshEditedQueue()
	p.refill()
	return true
}

func (p *Player) queueEdited() {
	p.queueRevision++
	p.disarmMix()
	p.refreshEditedQueue()
}

func (p *Player) refreshEditedQueue() {
	p.RefreshPreparation()
	p.HearAhead()
	p.armMix()
	p.sync()
}
