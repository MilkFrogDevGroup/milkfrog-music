package player

import (
	"slices"

	"milkfrog-music/internal/netease"
)

// PlayQueueTrack keeps the established queue when a row from its source playlist is selected.
func (p *Player) PlayQueueTrack(tracks []netease.Track, start int) {
	if len(tracks) == 0 {
		return
	}
	start = min(max(start, 0), len(tracks)-1)
	if p.localOnly || !sameTracks(p.source, tracks) || len(p.sourceIDs) != len(tracks) {
		p.PlayQueue(tracks, start)
		return
	}
	id := p.sourceIDs[start]
	p.queueTrace("playlist-select", id, tracks[start].ID)
	if p.queueIDIndex(id) == 0 {
		if !p.loading {
			if p.out != nil {
				p.TogglePlay()
			} else {
				// A previous failure leaves the selected entry current without output.
				// Double-clicking it must retry, not silently become a no-op.
				p.queueTrace("playlist-retry-current", id, tracks[start].ID)
				p.loadWith(0, 0, true, 0, true)
			}
		}
		return
	}
	p.JumpEntry(id)
}

func sameTracks(a, b []netease.Track) bool {
	return slices.EqualFunc(a, b, func(x, y netease.Track) bool {
		return x.ID == y.ID && x.ProgramID == y.ProgramID && x.PodcastID == y.PodcastID
	})
}

// QueueRevision changes whenever queue contents or order change.
func (p *Player) QueueRevision() uint64 { return p.queueRevision }

// QueueEntryIDs returns the identity of each visible queue row in current-first order.
func (p *Player) QueueEntryIDs() []uint64 { return slices.Clone(p.queueIDs) }

func (p *Player) newQueueID() uint64 {
	p.nextQueueID++
	if p.nextQueueID == 0 {
		p.nextQueueID++
	}
	return p.nextQueueID
}

func (p *Player) identityOrder() {
	p.order = make([]int, len(p.queue))
	for i := range p.order {
		p.order[i] = i
	}
	if len(p.queue) == 0 {
		p.at = -1
	} else {
		p.at = 0
	}
}

func (p *Player) queueIDIndex(id uint64) int {
	return slices.Index(p.queueIDs, id)
}

func (p *Player) sourceIDIndex(id uint64) int {
	return slices.Index(p.sourceIDs, id)
}

func (p *Player) roundIDIndex(id uint64) int {
	return slices.Index(p.round, id)
}

func (p *Player) syncRoundSuffix() {
	if len(p.queueIDs) == 0 || len(p.round) == 0 {
		return
	}
	at := p.roundIDIndex(p.queueIDs[0])
	if at < 0 {
		return
	}
	p.roundAt = at
	if at+len(p.queueIDs) > len(p.round) {
		return
	}
	copy(p.round[at:at+len(p.queueIDs)], p.queueIDs)
}

func (p *Player) rememberCurrent() {
	if len(p.queue) == 0 || len(p.queueIDs) == 0 {
		return
	}
	p.history = append(p.history, queueHistoryEntry{ID: p.queueIDs[0], Track: p.queue[0]})
}

func (p *Player) dropQueueHead() {
	if len(p.queue) == 0 {
		return
	}
	p.queue = slices.Delete(p.queue, 0, 1)
	p.queueIDs = slices.Delete(p.queueIDs, 0, 1)
	p.identityOrder()
	p.syncRoundSuffix()
}

func (p *Player) setCurrentFirst(row int) bool {
	if row <= 0 || row >= len(p.queue) {
		return row == 0
	}
	track, id := p.queue[row], p.queueIDs[row]
	p.queue = slices.Delete(p.queue, row, row+1)
	p.queueIDs = slices.Delete(p.queueIDs, row, row+1)
	p.queue = slices.Insert(p.queue, 0, track)
	p.queueIDs = slices.Insert(p.queueIDs, 0, id)
	p.identityOrder()
	p.syncRoundSuffix()
	return true
}

// PlayNext schedules a track after the current one; an existing future entry is moved, not copied.
func (p *Player) PlayNext(t netease.Track) {
	if len(p.queue) == 0 {
		p.PlayQueue([]netease.Track{t}, 0)
		return
	}
	row := -1
	for i := 1; i < len(p.queue); i++ {
		if sameTrack(p.queue[i], t) {
			row = i
			break
		}
	}
	if row >= 0 {
		track, id := p.queue[row], p.queueIDs[row]
		p.queue = slices.Delete(p.queue, row, row+1)
		p.queueIDs = slices.Delete(p.queueIDs, row, row+1)
		p.queue = slices.Insert(p.queue, 1, track)
		p.queueIDs = slices.Insert(p.queueIDs, 1, id)
	} else {
		id := p.newQueueID()
		p.queue = slices.Insert(p.queue, 1, t)
		p.queueIDs = slices.Insert(p.queueIDs, 1, id)
		p.source = append(p.source, t)
		p.sourceIDs = append(p.sourceIDs, id)
		p.round = append(p.round, id)
	}
	p.identityOrder()
	p.syncRoundSuffix()
	p.queueEdited()
	if p.awaiting && len(p.queue) > 1 {
		p.advanceToNext(true)
	}
}

func sameTrack(a, b netease.Track) bool {
	return a.ID == b.ID && a.ProgramID == b.ProgramID && a.PodcastID == b.PodcastID
}

// MoveQueue reorders upcoming rows; the current entry at row zero is pinned.
func (p *Player) MoveQueue(from, to int) bool {
	n := len(p.queue)
	if from <= 0 || from >= n || to < 1 || to > n || to == from || to == from+1 {
		return false
	}
	track, id := p.queue[from], p.queueIDs[from]
	p.queue = slices.Delete(p.queue, from, from+1)
	p.queueIDs = slices.Delete(p.queueIDs, from, from+1)
	if to > from {
		to--
	}
	p.queue = slices.Insert(p.queue, to, track)
	p.queueIDs = slices.Insert(p.queueIDs, to, id)
	p.identityOrder()
	p.syncRoundSuffix()
	p.queueEdited()
	return true
}

// MoveQueueEntry moves a stable queue occurrence after validating its displayed revision.
func (p *Player) MoveQueueEntry(id uint64, to int, revision uint64) bool {
	if p.queueRevision != revision {
		return false
	}
	return p.MoveQueue(p.queueIDIndex(id), to)
}

// RemoveQueue removes a visible row. Removing the current entry advances and records it in history.
func (p *Player) RemoveQueue(i int) bool {
	if i < 0 || i >= len(p.queue) || len(p.queue) == 0 {
		return false
	}
	if i == 0 {
		if len(p.queue) == 1 && p.repeat != RepeatAll && p.feed == nil {
			p.removeFinalQueue()
			return true
		}
		p.rememberCurrent()
		p.removeEntryEverywhere(p.queueIDs[0])
		p.dropQueueHead()
		if len(p.queue) == 0 {
			if p.repeat == RepeatAll && len(p.round) > 0 {
				p.restoreRound()
			} else if p.feed != nil {
				p.awaitFeed(true)
				p.queueEdited()
				return true
			} else {
				p.removeFinalQueue()
				return true
			}
		}
		p.queueEdited()
		p.loadWith(0, 0, p.playing, 0, true)
		return true
	}
	id := p.queueIDs[i]
	p.queue = slices.Delete(p.queue, i, i+1)
	p.queueIDs = slices.Delete(p.queueIDs, i, i+1)
	p.removeEntryEverywhere(id)
	p.identityOrder()
	p.syncRoundSuffix()
	p.queueEdited()
	return true
}

func (p *Player) RemoveQueueEntry(id uint64, revision uint64) bool {
	if p.queueRevision != revision {
		return false
	}
	return p.RemoveQueue(p.queueIDIndex(id))
}

func (p *Player) removeEntryEverywhere(id uint64) {
	if i := p.sourceIDIndex(id); i >= 0 {
		p.source = slices.Delete(p.source, i, i+1)
		p.sourceIDs = slices.Delete(p.sourceIDs, i, i+1)
	}
	if i := p.roundIDIndex(id); i >= 0 {
		p.round = slices.Delete(p.round, i, i+1)
		if p.roundAt > i {
			p.roundAt--
		}
	}
}

func (p *Player) removeFinalQueue() {
	p.dropPreparation()
	if p.loadCancel != nil {
		p.loadCancel()
	}
	p.gen++
	p.stop()
	p.endRadio()
	p.queue, p.queueIDs, p.source, p.sourceIDs, p.round = nil, nil, nil, nil, nil
	p.history = nil
	p.localOnly, p.firstMix = false, nil
	p.track, p.at = nil, -1
	p.report.reset(netease.Track{})
	p.loading, p.playing, p.pending, p.err = false, false, 0, ""
	p.lyrics, p.lyricsLoaded, p.lyricSource = nil, false, ""
	p.identityOrder()
	p.queueRevision++
	p.sync()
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

// Jump selects a visible queue row and promotes it to the current position.
func (p *Player) Jump(i int) {
	if i < 0 || i >= len(p.queue) {
		return
	}
	p.JumpEntry(p.queueIDs[i])
}

func (p *Player) JumpEntry(id uint64) bool {
	row := p.queueIDIndex(id)
	trackID := int64(0)
	if row >= 0 && row < len(p.queue) {
		trackID = p.queue[row].ID
	}
	p.queueTrace("jump-request", id, trackID)
	if row < 0 {
		// A playlist row may refer to an item already in playback history.
		if hi := slices.IndexFunc(p.history, func(e queueHistoryEntry) bool { return e.ID == id }); hi >= 0 {
			target := p.history[hi]
			p.history = slices.Delete(p.history, hi, hi+1)
			p.rememberCurrent()
			p.dropQueueHead()
			p.queue = slices.Insert(p.queue, 0, target.Track)
			p.queueIDs = slices.Insert(p.queueIDs, 0, target.ID)
			// Selecting a historic occurrence starts a new visible round from it
			// and the remaining upcoming entries; don't retain a conflicting prefix.
			p.round = slices.Clone(p.queueIDs)
			p.roundAt = 0
			p.identityOrder()
			p.transitionDir = -1
			p.queueEdited()
			p.loadWith(0, 0, true, 0, true)
			return true
		}
		return false
	}
	if row == 0 {
		p.loadWith(0, 0, true, 0, true)
		return true
	}
	p.rememberCurrent()
	p.dropQueueHead()
	p.setCurrentFirst(p.queueIDIndex(id))
	p.transitionDir = 1
	p.queueEdited()
	p.loadWith(0, 0, true, 0, true)
	return true
}
