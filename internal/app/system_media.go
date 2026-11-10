package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

// Windows media consumers such as Fusion read timeline snapshots, rather
// than the UI's progress estimate. Publish the actual audio position even
// while the window is hidden, without redrawing it or saving the session.
func (a *app) syncSystemMedia() {
	if runtime.GOOS != "windows" || a.quitting || a.pl.Current() == nil {
		return
	}
	state := mygo.PlaybackPaused
	if a.pl.Playing() && a.pl.Ready() && !a.pl.Loading() {
		state = mygo.PlaybackPlaying
	}
	publishSystemPlayback(state, a.pl.Position())
	if state != mygo.PlaybackPlaying || a.mediaDue {
		return
	}
	a.mediaDue = true
	mediaAfter(time.Second, func() {
		a.mediaDue = false
		a.syncSystemMedia()
	})
}

// Like sessionAfter, callbacks run on the main thread, not a timer worker.
// Tests replace these to check scheduling and playback without a clock.
var (
	publishSystemPlayback = mygo.NowPlaying.SetPlayback
	mediaAfter            = func(d time.Duration, fn func()) {
		time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
	}
)
