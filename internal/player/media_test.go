package player

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"milkfrog-music/internal/netease"
)

// The Android adapter must hear buffering metadata and later cover/position updates, not just ready audio.
func TestMediaObserverReceivesMetadataAndTransport(t *testing.T) {
	p := New(func(func()) {})
	tr := netease.Track{ID: 13, Name: "Test", Duration: 100000}
	p.track = &tr
	p.loading, p.playing = true, true
	var snapshots []mygo.NowPlayingInfo
	p.MediaChanged = func() { info, _ := mygo.NowPlaying.Info(); snapshots = append(snapshots, info) }
	p.announce(&tr, nil)
	p.announce(&tr, []byte("cover"))
	p.pending = 12 * time.Second
	p.playing = false
	p.sync()
	if len(snapshots) != 3 {
		t.Fatalf("got %d media events", len(snapshots))
	}
	if snapshots[0].Title != tr.Name || snapshots[0].State != mygo.PlaybackPlaying {
		t.Fatal("buffering track not published")
	}
	if string(snapshots[1].Artwork) != "cover" {
		t.Fatal("cover not published")
	}
	if snapshots[2].Position != 12*time.Second || snapshots[2].State != mygo.PlaybackPaused {
		t.Fatalf("transport not published: %+v", snapshots[2])
	}
}
