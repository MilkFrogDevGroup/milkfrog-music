//go:build windows

package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/netease"
)

type mediaSample struct {
	state    mygo.PlaybackState
	position time.Duration
}

func captureSystemMedia(t *testing.T) (*[]func(), *[]mediaSample) {
	t.Helper()
	after, publish := mediaAfter, publishSystemPlayback
	t.Cleanup(func() { mediaAfter, publishSystemPlayback = after, publish })
	var due []func()
	var samples []mediaSample
	mediaAfter = func(d time.Duration, fn func()) {
		if d != time.Second {
			t.Errorf("heartbeat interval: %v", d)
		}
		due = append(due, fn)
	}
	publishSystemPlayback = func(s mygo.PlaybackState, p time.Duration) {
		samples = append(samples, mediaSample{s, p})
	}
	return &due, &samples
}

// Playing publishes a fresh position once per tick, not one loop per change.
func TestSystemMediaHeartbeat(t *testing.T) {
	due, samples := captureSystemMedia(t)
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 7, Duration: 200000}})
	out := audio.NewPlayer(&silence{})
	t.Cleanup(out.Close)
	a.pl.Attach(out)
	a.pl.Seek(12 * time.Second)
	a.syncSystemMedia()
	a.syncSystemMedia()
	if len(*due) != 1 {
		t.Fatalf("%d callbacks, want one", len(*due))
	}
	a.pl.Seek(38 * time.Second)
	(*due)[0]()
	got := (*samples)[len(*samples)-1]
	if got.state != mygo.PlaybackPlaying || got.position != 38*time.Second {
		t.Fatalf("stale timeline: %+v", got)
	}
	if len(*due) != 2 {
		t.Fatalf("%d callbacks, want next heartbeat", len(*due))
	}
}

// A pause publishes immediately, and the one pending tick stops the loop.
func TestSystemMediaPauseRests(t *testing.T) {
	due, samples := captureSystemMedia(t)
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 7, Duration: 200000}})
	out := audio.NewPlayer(&silence{})
	t.Cleanup(out.Close)
	a.pl.Attach(out)
	a.syncSystemMedia()
	a.pl.Changed = a.syncSystemMedia
	a.pl.TogglePlay()
	a.pl.Seek(17 * time.Second)
	got := (*samples)[len(*samples)-1]
	if got.state != mygo.PlaybackPaused || got.position != 17*time.Second {
		t.Fatalf("paused seek not published: %+v", got)
	}
	(*due)[0]()
	if len(*due) != 1 || a.mediaDue {
		t.Fatal("paused heartbeat rearmed")
	}
}

// A desired play with no loaded audio must not make Fusion's clock advance.
func TestSystemMediaWaitsForAudio(t *testing.T) {
	due, samples := captureSystemMedia(t)
	a := newTestApp()
	a.syncSystemMedia()
	if len(*samples) != 0 {
		t.Fatal("published an empty session")
	}
	a.pl.Cue([]netease.Track{{ID: 7, Duration: 200000}})
	a.pl.Hold(9 * time.Second)
	a.syncSystemMedia()
	if len(*due) != 0 || (*samples)[0].state != mygo.PlaybackPaused {
		t.Fatal("announced playback before audio loaded")
	}
}

// A queued tick cannot resurrect a media session after shutdown begins.
func TestSystemMediaStopsOnQuit(t *testing.T) {
	due, samples := captureSystemMedia(t)
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 7, Duration: 200000}})
	out := audio.NewPlayer(&silence{})
	t.Cleanup(out.Close)
	a.pl.Attach(out)
	a.syncSystemMedia()
	a.quitting = true
	(*due)[0]()
	if len(*samples) != 1 || len(*due) != 1 || a.mediaDue {
		t.Fatal("shutdown published or rearmed the session")
	}
}
