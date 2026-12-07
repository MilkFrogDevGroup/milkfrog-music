package app

// Playing on the whole screen. The window takes the screen and Now Playing
// opens: a song brought up to the screen keeps the pane it was on, the
// singer, the queue or the stage from before, rather than a fixed tab.
//
// The chrome stays, so that the way out is always in reach.

// enterFullscreen plays what plays on the whole screen. It does nothing when
// nothing plays: an empty player on the whole screen is a black window.
func (a *app) enterFullscreen() {
	if a.pl == nil || a.pl.Current() == nil {
		a.toast = "还没有在播放的歌"
		return
	}
	a.nowPlaying, a.fullscreen = true, true
	a.pendingFullScreen = false
	// Before the screen slides in, not after: the island is over the menu
	// bar, and hiding it once the animation has it covered reads as a
	// flicker.
	if a.notch != nil {
		a.notch.setAside(true)
	}
	if a.win != nil {
		a.win.SetFullScreen(true)
	}
	a.redraw()
}

// exitFullscreen leaves the screen, keeping Now Playing where it is.
func (a *app) exitFullscreen() {
	// The listener left it: a screen the state remembered waits for no song.
	a.pendingFullScreen = false
	if a.fullscreen {
		a.leaveFullscreen()
	}
}

// leaveFullscreen gives the window back: the page fills it, and the island
// comes back with it as the setting has it, without waiting for the system's
// own callback to say so.
func (a *app) leaveFullscreen() {
	a.fullscreen = false
	if a.win != nil {
		a.win.SetFullScreen(false)
	}
	if a.notch != nil {
		a.notch.setAside(false)
	}
	a.redraw()
}

// toggleFullscreen enters the screen, or leaves it.
func (a *app) toggleFullscreen() {
	if a.fullscreen {
		a.exitFullscreen()
		return
	}
	a.enterFullscreen()
}

// restoredWindowScreen takes a window state that remembered full screen back
// to it, on a desktop. A phone's window reports itself full screen whatever it
// shows, so following that would open every launch on the player.
func (a *app) restoredWindowScreen(fullScreen bool) {
	if phone || !fullScreen {
		return
	}
	a.restoredFullScreen()
}

// restoredFullScreen comes back to the screen a window state remembered in
// full screen. The song it was left playing comes back with the session,
// later than the window state: settleFullscreen takes the screen to it.
func (a *app) restoredFullScreen() {
	a.fullscreen, a.pendingFullScreen = true, true
	if a.pl != nil && a.pl.Current() != nil {
		// A player that already has its song needs no waiting.
		a.pendingFullScreen, a.nowPlaying = false, true
	}
	// The screen is the player: the island stays away, as it does when the
	// window goes there.
	if a.notch != nil {
		a.notch.setAside(true)
	}
	a.redraw()
}

// settleFullscreen takes a screen the window state remembered to the song the
// session brought back, and gives the window its page again when nothing
// plays: there was no player to come back to.
func (a *app) settleFullscreen() {
	if !a.pendingFullScreen {
		return
	}
	a.pendingFullScreen = false
	if !a.fullscreen {
		return
	}
	if a.pl == nil || a.pl.Current() == nil {
		a.leaveFullscreen()
		return
	}
	a.nowPlaying = true
	a.redraw()
}
