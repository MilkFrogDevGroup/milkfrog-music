package app

import (
	"strconv"
	"testing"
	"time"

	"milkfrog-music/internal/androidmedia"
)

// A delayed system scrubber release must not seek a different track after a queue change.
func TestAndroidMediaRejectsStaleSeek(t *testing.T) {
	a := phoneApp()
	id := strconv.FormatInt(a.pl.Current().ID, 10)
	a.androidMediaCommand(androidmedia.Command{Action: "seek", ID: id, Position: 10000})
	if a.pl.Position() != 10*time.Second {
		t.Fatal("current track did not seek")
	}
	a.androidMediaCommand(androidmedia.Command{Action: "seek", ID: "other", Position: 60000})
	if a.pl.Position() != 10*time.Second {
		t.Fatal("stale seek changed the current track")
	}
	a.quitting = true
	a.androidMediaCommand(androidmedia.Command{Action: "seek", ID: id, Position: 20000})
	if a.pl.Position() != 10*time.Second {
		t.Fatal("command reached a quitting player")
	}
}
