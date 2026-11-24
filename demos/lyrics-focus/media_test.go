package main

import (
	"testing"
	"time"

	"rookie-music/demos/lyrics-focus/mediasession"
)

// System transport commands preserve the clock, seek bounds and demo queue.
func TestMediaTransport(t *testing.T) {
	a := newDemo()
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	a.seek(20, now)
	a.mediaRevision = 3
	a.mediaCommand(mediasession.Command{Action: "pause"}, now.Add(2*time.Second))
	if a.playing || a.position != 22 {
		t.Fatalf("pause: playing=%v, position=%v", a.playing, a.position)
	}
	a.mediaCommand(mediasession.Command{Action: "pause"}, now.Add(3*time.Second))
	if a.position != 22 {
		t.Fatal("repeated pause advanced the clock")
	}
	a.mediaCommand(mediasession.Command{Action: "seek", Position: 64000, Revision: 3}, now.Add(4*time.Second))
	if a.playing || a.position != 64 {
		t.Fatal("paused system seek changed playback state or lost position")
	}
	a.mediaCommand(mediasession.Command{Action: "play"}, now.Add(5*time.Second))
	a.mediaCommand(mediasession.Command{Action: "play"}, now.Add(6*time.Second))
	if !a.playing || a.at(now.Add(7*time.Second)) != 66 {
		t.Fatal("play did not resume continuously")
	}
	a.mediaCommand(mediasession.Command{Action: "next"}, now.Add(8*time.Second))
	if a.song != 1 || a.position != 0 || !a.playing {
		t.Fatal("system next did not advance the queue")
	}
	a.mediaCommand(mediasession.Command{Action: "previous"}, now.Add(9*time.Second))
	if a.song != 0 {
		t.Fatal("system previous did not return to history")
	}
	a.mediaCommand(mediasession.Command{Action: "seek", Position: 999999, Revision: 3}, now.Add(10*time.Second))
	if a.position != a.current().duration {
		t.Fatal("system seek exceeded track duration")
	}
	a.mediaCommand(mediasession.Command{Action: "seek", Position: -100, Revision: 3}, now.Add(10*time.Second))
	if a.position != 0 {
		t.Fatal("negative system seek was not clamped")
	}
	a.mediaCommand(mediasession.Command{Action: "stop"}, now.Add(11*time.Second))
	if a.playing || a.position != 1 {
		t.Fatal("system dismissal did not stop the clock at its current position")
	}
}

// A late seek/end from Android must not modify a new song after the UI skipped.
func TestMediaRejectsObsoleteTimeline(t *testing.T) {
	a := newDemo()
	now := time.Unix(0, 0)
	a.seek(25, now)
	a.mediaRevision = 9
	for _, action := range []string{"seek", "ended"} {
		a.mediaCommand(mediasession.Command{Action: action, Position: 100000, Revision: 8}, now)
		if a.song != 0 || a.position != 25 {
			t.Fatalf("stale %s modified the current song", action)
		}
	}
	a.playing = false
	a.mediaCommand(mediasession.Command{Action: "ended", Revision: 9}, now)
	if a.song != 0 {
		t.Fatal("end event advanced a paused queue")
	}
}

// Native clock completion follows each mode even with no UI frames running.
func TestMediaBackgroundCompletion(t *testing.T) {
	for _, mode := range []playbackMode{loopQueue, shuffleQueue, repeatTrack} {
		t.Run(mode.String(), func(t *testing.T) {
			a := newDemo()
			now := time.Unix(0, 0)
			a.mode, a.mediaRevision = mode, 7
			a.seek(a.current().duration, now)
			a.mediaCommand(mediasession.Command{Action: "ended", Revision: 7}, now)
			if a.position != 0 || !a.playing {
				t.Fatal("background completion did not restart playback")
			}
			if mode == repeatTrack && a.song != 0 {
				t.Fatal("repeat-one changed track")
			}
			if mode == loopQueue && a.song != 1 {
				t.Fatal("queue loop did not advance")
			}
			if mode == shuffleQueue && a.song == 0 {
				t.Fatal("shuffle repeated the same song")
			}
		})
	}
}
