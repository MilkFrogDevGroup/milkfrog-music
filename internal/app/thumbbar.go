package app

import (
	"runtime"

	"github.com/egoist/mygo"

	"milkfrog-music/internal/skin"
)

// The taskbar's preview of the window, which Windows shows as the pointer
// rests on its button, carries the player's own controls: the row of small
// buttons under the preview, which Explorer calls the thumbnail toolbar.

// thumbBarWindows says whether the window has a thumbnail toolbar; only
// Windows has, and tests turn it on to try the wiring elsewhere.
var thumbBarWindows = runtime.GOOS == "windows"

// setThumbBar puts buttons on the window's thumbnail toolbar; tests replace
// it to see what the app asks for.
var setThumbBar = func(w *mygo.Window, buttons []mygo.ThumbButton) error {
	return w.SetThumbBar(buttons)
}

// thumbBarState is what the toolbar shows: whether there is a song to
// control, whether it plays, and whether the listener likes it. Every
// button's icon and state follows from it, so one equal to the last needs
// no work.
type thumbBarState struct {
	track   bool // a song plays, or is paused: there is one to control
	playing bool // the song plays rather than rests
	liked   bool // the song is liked, or the episode
}

// thumbBarState reads the player.
func (a *app) thumbBarState() thumbBarState {
	tr := a.pl.Current()
	if tr == nil {
		return thumbBarState{}
	}
	return thumbBarState{track: true, playing: a.pl.Playing(), liked: a.isLiked(tr)}
}

// markThumbBar records st as what the toolbar shows, and reports whether
// that is news: the first call always is, so that the row of buttons is
// there before the first song, all of them off.
func (a *app) markThumbBar(st thumbBarState) bool {
	changed := !a.thumbSet || st != a.thumbShown
	a.thumbSet, a.thumbShown = true, st
	return changed
}

// syncThumbBar sets the window's thumbnail toolbar, after the player
// changed, the listener liked the song playing, or the window opened.
func (a *app) syncThumbBar() {
	if !thumbBarWindows || a.win == nil {
		return
	}
	st := a.thumbBarState()
	if !a.markThumbBar(st) {
		return
	}
	// A window whose taskbar button Explorer has not created yet keeps the
	// buttons and sends them when it does: see mygo's SetThumbBar.
	_ = setThumbBar(a.win, a.thumbBarButtons(st))
}

// thumbBarButtons are the toolbar's buttons: the same four in the same
// order every time, as the toolbar takes its count from the first call.
func (a *app) thumbBarButtons(st thumbBarState) []mygo.ThumbButton {
	icons := a.thumbBarIcons()
	play, playTip := icons[skin.IconPlay], "播放"
	if st.playing {
		play, playTip = icons[skin.IconPause], "暂停"
	}
	heart, heartTip := icons[skin.IconHeart], "喜欢"
	if st.liked {
		heart, heartTip = icons[skin.IconHeartFill], "取消喜欢"
	}
	return []mygo.ThumbButton{
		{Icon: icons[skin.IconPrev], ToolTip: "上一首", Disabled: !st.track, Click: a.thumbPrev},
		{Icon: play, ToolTip: playTip, Disabled: !st.track, Click: a.thumbToggle},
		{Icon: icons[skin.IconNext], ToolTip: "下一首", Disabled: !st.track, Click: a.thumbNext},
		{Icon: heart, ToolTip: heartTip, Disabled: !st.track, Click: a.thumbLike},
	}
}

// thumbPrev goes back a song, thumbNext on to the next one, and
// thumbToggle plays or pauses: each runs on the main thread, as the shell
// asks, and the player's Changed callback sets the toolbar again.
func (a *app) thumbPrev(*mygo.ThumbButton, *mygo.Window)   { a.pl.Prev() }
func (a *app) thumbNext(*mygo.ThumbButton, *mygo.Window)   { a.pl.Next() }
func (a *app) thumbToggle(*mygo.ThumbButton, *mygo.Window) { a.pl.TogglePlay() }

// thumbLike likes the song playing, or unlikes it, as the heart of the Now
// Playing page does.
func (a *app) thumbLike(*mygo.ThumbButton, *mygo.Window) {
	if tr := a.pl.Current(); tr != nil {
		a.toggleLike(tr)
	}
}
