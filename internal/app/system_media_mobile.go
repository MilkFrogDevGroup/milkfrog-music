package app

import (
	"runtime"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"milkfrog-music/internal/androidmedia"
)

func (a *app) configureAndroidMedia() {
	if runtime.GOOS != "android" {
		return
	}
	a.androidMedia = androidmedia.Open(a.androidMediaCommand)
	a.pl.MediaChanged = a.syncAndroidMedia
}

func (a *app) syncAndroidMedia() {
	if a.androidMedia == nil || a.quitting {
		return
	}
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

func (a *app) androidMediaCommand(cmd androidmedia.Command) {
	if a.quitting {
		return
	}
	switch cmd.Action {
	case "play", "pause":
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
