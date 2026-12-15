package app

import "milkfrog-music/internal/desktoplyrics"

// Read the old notch switches in place, so upgrading keeps the chosen mode.
const (
	overlayOff = iota
	overlayMini
	overlayIsland
	overlayPair
)

var overlayNames = []string{"关闭", "迷你播放器", "灵动词岛", "双排歌词"}

func (s *settings) overlayMode() int {
	switch {
	case s.DesktopLyrics:
		return overlayPair
	case !s.Notch:
		return overlayOff
	case s.NotchLyrics:
		return overlayIsland
	default:
		return overlayMini
	}
}

func (a *app) chooseOverlay(mode int) {
	s := &a.settings
	s.Notch = mode == overlayMini || mode == overlayIsland
	s.NotchLyrics = mode == overlayIsland
	s.DesktopLyrics = mode == overlayPair
	s.NotchGreeted = true
	if mode == overlayIsland && a.notch != nil && !a.notch.real {
		s.NotchVirtual = true
	}
	if a.notch != nil {
		a.notch.hello = false
		if !s.Notch {
			a.notch.setEnabled(false)
		}
	}
	a.syncDesktopLyrics()
	if a.notch != nil && s.Notch {
		a.notch.setEnabled(true)
	}
	a.overlayChanged()
	a.redraw()
}

// Changing the secondary track affects layout, never playback or lyric fetching.
func (a *app) subtitlesChanged() {
	a.lyricsView.Reflow()
	a.overlayChanged()
	a.redraw()
}

func (a *app) overlayChanged() {
	if a.quitting {
		return
	}
	a.settings.save()
	a.invalidateSettings()
}

func (a *app) desktopFrame() desktoplyrics.Frame {
	pl := a.pl
	f := desktoplyrics.Frame{Family: a.islandFamily()}
	if pl.Current() != nil {
		f.Lines, _ = pl.Lyrics()
		f.Position = pl.Position()
		f.Playing, f.Loading = pl.Playing(), pl.Loading()
	}
	return f
}

func (a *app) syncDesktopLyrics() {
	if !a.settings.DesktopLyrics {
		if a.desktop != nil {
			a.desktop.Hide()
		}
		return
	}
	if a.desktop == nil {
		a.desktop = &desktoplyrics.Overlay{
			Subtitles: &a.settings.LyricSubtitles, SubtitlesChanged: a.subtitlesChanged,
			Options: &a.settings.Pair, Playback: a.desktopFrame, Changed: a.overlayChanged,
			Previous: a.pl.Prev, TogglePlay: a.pl.TogglePlay, Next: a.pl.Next,
			Close: func() {
				if !a.quitting && a.settings.DesktopLyrics {
					a.chooseOverlay(overlayOff)
				}
			},
		}
	}
	if a.fullscreen || (a.notch != nil && a.notch.aside) {
		a.desktop.Hide()
	} else if a.win != nil {
		a.desktop.Show()
	}
}
