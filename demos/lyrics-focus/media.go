package main

import (
	"time"

	"rookie-music/demos/lyrics-focus/mediasession"
)

// The stamp changes only on a transport operation, never as the clock ticks.
// Android extrapolates the position itself; publishing each frame would reset
// the system seek animation and waste work while the screen is off.
type mediaStamp struct {
	key      string
	position float64
	anchor   time.Time
	playing  bool
}

func (a *demo) syncMedia(now time.Time) {
	if a.media == nil {
		return
	}
	stamp := mediaStamp{a.trackKey(), a.position, a.anchor, a.playing}
	if a.mediaSent && stamp == a.mediaStamp {
		return
	}
	a.mediaSent, a.mediaStamp = true, stamp
	a.mediaRevision++
	t := a.current()
	cover := "forest-cover.png"
	if !a.collectionPlaying {
		cover = []string{"battery-cover.png", "night-cover.png", "fearless-cover.png"}[a.song]
	}
	data, _ := assets.ReadFile("assets/" + cover)
	a.media.Publish(mediasession.State{
		ID: a.trackKey(), Title: t.title, Artist: t.artist,
		Duration: int64(t.duration * 1000), Position: int64(a.at(now) * 1000),
		Playing: a.playing, Revision: a.mediaRevision, Cover: data,
	})
}

func (a *demo) mediaCommand(cmd mediasession.Command, now time.Time) {
	switch cmd.Action {
	case "play":
		if !a.playing {
			a.toggle(now)
		}
	case "pause":
		if a.playing {
			a.toggle(now)
		}
	case "stop":
		a.position, a.anchor, a.playing = a.at(now), now, false
	case "previous":
		a.skip(-1, now)
	case "next":
		a.skip(1, now)
	case "seek":
		// A seek for the previous song must not seek the newly selected song.
		if cmd.Revision != a.mediaRevision {
			return
		}
		a.seek(float64(cmd.Position)/1000, now)
	case "ended":
		// UI and the service can notice the same boundary. Finish it only once.
		if cmd.Revision != a.mediaRevision || !a.playing {
			return
		}
		a.finish(now)
	default:
		return
	}
	a.syncMedia(now)
}
