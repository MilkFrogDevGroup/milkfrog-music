package app

import (
	"context"
	"runtime"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"milkfrog-music/internal/androidmedia"
	"milkfrog-music/internal/player"
)

func (a *app) configureAndroidMedia() {
	if runtime.GOOS != "android" {
		return
	}
	player.StartPlaybackDiagnostics(func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var dir string
		if err := mygo.Native("milkfrogeMedia").Call(ctx, "diagnosticsDirectory", nil, &dir); err != nil || dir == "" {
			return mygo.App.Path(mygo.PathLogs)
		}
		return dir, nil
	})
	a.androidMedia = androidmedia.Open(a.androidMediaCommand)
	a.pl.MediaChanged = a.syncAndroidMedia
}

func (a *app) syncAndroidMedia() {
	if a.androidMedia == nil || a.quitting {
		return
	}
	a.androidOutputRecovering = a.pl.RecoveringOutput()
	a.watchAndroidOutput()
	info, ok := mygo.NowPlaying.Info()
	tr := a.pl.Current()
	if !ok || tr == nil {
		a.androidMedia.Publish(androidmedia.State{})
		return
	}
	a.androidMedia.Publish(androidmedia.State{
		ID: strconv.FormatInt(tr.ID, 10), Title: tr.Name, Artist: tr.ArtistNames(), Album: tr.Album.Name,
		Duration: a.pl.Duration().Milliseconds(), Position: a.pl.Position().Milliseconds(),
		Active: a.pl.Playing(), Buffering: a.pl.Loading() || !a.pl.Ready(), Cover: info.Artwork,
	})
}

// Output recovery can start and finish while the screen is off. Refresh the
// system clock on those edges, without republishing cover art on every check.
func (a *app) watchAndroidOutput() {
	if a.quitting || !a.pl.Playing() || a.androidOutputDue {
		return
	}
	a.androidOutputDue = true
	mediaAfter(time.Second, func() {
		a.androidOutputDue = false
		if a.quitting || !a.pl.Playing() {
			return
		}
		if a.androidOutputRecovering != a.pl.RecoveringOutput() {
			a.syncAndroidMedia()
			a.redraw()
		}
		a.watchAndroidOutput()
	})
}

func (a *app) androidMediaCommand(cmd androidmedia.Command) {
	if a.quitting {
		return
	}
	// Even a no-op (e.g. two Play presses) must let the native service
	// distinguish a current snapshot from one in flight before the command.
	if cmd.Serial != 0 {
		defer a.syncAndroidMedia()
	}
	switch cmd.Action {
	case "duck", "unduck":
		// Fallback for devices that delegate ducking instead of doing it in
		// AudioService. The mixer ramps this gain; it is not the saved volume.
		gain := 1.0
		if cmd.Action == "duck" {
			gain = 0.2
		}
		audio.SetVolume(gain)
		return
	case "play", "pause":
		// Only an initial foreground-start failure sends an unsequenced
		// pause. Don't use it to pause a song that replaced that request.
		if cmd.Serial == 0 && cmd.ID != "" {
			if tr := a.pl.Current(); tr == nil || cmd.ID != strconv.FormatInt(tr.ID, 10) {
				return
			}
		}
		if (cmd.Action == "play") != a.pl.Playing() {
			a.pl.TogglePlay()
		}
	case "next":
		a.pl.Next()
	case "previous":
		a.pl.Prev()
	case "seek":
		// The user may release the system scrubber after the next song began.
		if tr := a.pl.Current(); tr != nil && cmd.ID == strconv.FormatInt(tr.ID, 10) {
			a.pl.Seek(time.Duration(cmd.Position) * time.Millisecond)
		}
	}
	a.redraw()
}
