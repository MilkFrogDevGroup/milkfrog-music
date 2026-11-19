package main

import (
	"fmt"
	"math/rand/v2"
	"time"
)

type playbackMode int

const (
	loopQueue playbackMode = iota
	shuffleQueue
	repeatTrack
)

func (m playbackMode) String() string {
	switch m {
	case shuffleQueue:
		return "随机播放"
	case repeatTrack:
		return "单曲循环"
	default:
		return "列表循环"
	}
}
func (a *demo) queueSize() int {
	if !a.collectionPlaying {
		return len(a.tracks)
	}
	if a.collectionAlbum {
		return len(albumSongs)
	}
	return len(artistSongs)
}
func (a *demo) queueIndex() int {
	if a.collectionPlaying {
		return a.collectionSong
	}
	return a.song
}
func (a *demo) trackKey() string {
	if a.collectionPlaying {
		return fmt.Sprintf("collection-%t-%d", a.collectionAlbum, a.collectionSong)
	}
	return fmt.Sprintf("demo-%d", a.song)
}
func (a *demo) selectQueue(index int, now time.Time) {
	if a.collectionPlaying {
		a.loadCollection(index, a.collectionAlbum, now)
	} else {
		a.song = index
		a.seek(0, now)
		a.playing = true
		a.scroll.Y = 0
		clear(a.layouts)
	}
}
func (a *demo) skip(direction int, now time.Time) {
	index, n := a.queueIndex(), a.queueSize()
	next := (index + direction + n) % n
	if direction > 0 {
		a.history = append(a.history, index)
		if len(a.history) > 100 {
			a.history = a.history[len(a.history)-100:]
		}
		if a.mode == shuffleQueue && n > 1 {
			next = (index + 1 + rand.IntN(n-1)) % n
		}
	} else if len(a.history) > 0 {
		next = a.history[len(a.history)-1]
		a.history = a.history[:len(a.history)-1]
	}
	playing := a.playing
	a.selectQueue(next, now)
	a.playing = playing
}
func (a *demo) finish(now time.Time) {
	if a.mode == repeatTrack {
		a.seek(0, now)
		return
	}
	a.skip(1, now)
}
func (a *demo) toggleSaved(index int) {
	key := a.trackKey()
	if a.saved[key] == nil {
		a.saved[key] = make(map[int]bool)
	}
	a.saved[key][index] = !a.saved[key][index]
}
func clockText(seconds float64) string {
	s := max(0, int(seconds))
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
