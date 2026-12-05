package app

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin/milk"
)

// The MilkFrog skin draws its own controls instead of tinting the platform's.
// Everything here disappears once controls come from the skin's Style.
var milkPlayShell = ui.MustParseSVG([]byte(`<svg viewBox="0 0 48 48">
<path d="M10 16C10 7 15 2 24 2s14 5 14 14c0 7 6 11 6 19 0 7-7 11-20 11S4 42 4 35c0-8 6-12 6-19Z" fill="#ffce49" stroke="#bd861a" stroke-width="1.2"/>
<circle cx="17" cy="14" r="2" fill="#353017"/><circle cx="31" cy="14" r="2" fill="#353017"/>
<path d="M23 19h2" stroke="#523e16" stroke-linecap="round"/>
<ellipse cx="24" cy="32" rx="12" ry="11" fill="#fff0be"/>
</svg>`))

func milkBellyControl(c *ui.Context, icon *ui.SVG, size float32) {
	ui.Box(c).Size(size, size).Shrink(0).Children(func() {
		ui.Image(c, milkPlayShell).Size(size, size)
		ui.Icon(c, icon).Absolute().Top(size*0.515).Left(size*0.34).Size(size*0.32, size*0.32).TextColor(ui.Hex("#483608"))
	})
}

// The eyes work as a small motif without turning each control into a full mascot.
var milkEyes = ui.MustParseSVG([]byte(`<svg viewBox="0 0 32 12"><circle cx="9" cy="6" r="2.2" fill="currentColor"/><circle cx="23" cy="6" r="2.2" fill="currentColor"/></svg>`))

// milkTheme reports the MilkFrog skin, whose controls carry its artwork.
func (a *app) milkTheme() bool { return a.skinOf().ID == milk.ID }

// Keep the existing play/pause action and accessibility identity on the new shell.
func (a *app) phonePlayButton(c *ui.Context, playing bool) ui.Element {
	return a.themedPlayButton(c, playing, 48)
}

func (a *app) themedPlayButton(c *ui.Context, playing bool, size float32) ui.Element {
	b := ui.ButtonBase(c).Size(size, size).Shrink(0).Center().Label("播放/暂停").FocusRing(false)
	b.Children(func() {
		icon := iconPlay
		if playing {
			icon = iconPause
		}
		if a.milkTheme() {
			milkBellyControl(c, icon, size-2)
		} else {
			ui.Box(c).Size(size-2, size-2).Radius(size / 2).Background(a.pal.Accent).Center().Children(func() { ui.Icon(c, icon).Size(size/2-1, size/2-1).TextColor(a.pal.OnAccent) })
		}
	})
	return b
}

// Keep the section marker's footprint identical when the mascot is absent.
func (a *app) phoneSectionIcon(c *ui.Context) {
	if a.milkTheme() {
		ui.Icon(c, milkEyes).Size(19, 8).TextColor(a.pal.OnAccent)
	} else {
		ui.Icon(c, iconNote).Size(12, 12).TextColor(a.pal.OnAccent)
	}
}
