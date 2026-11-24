package main

import "github.com/egoist/mygo/ui"

// A yellow oval and two dots are enough to suggest the character off the playback controls.
var milkMark = ui.MustParseSVG([]byte(`<svg viewBox="0 0 124 84">
<ellipse cx="62" cy="42" rx="62" ry="42" fill="#ffce49"/>
<circle cx="50" cy="42" r="4.5" fill="#353017"/><circle cx="74" cy="42" r="4.5" fill="#353017"/>
</svg>`))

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

func (a *demo) sectionTitle(c *ui.Context, p demoPalette, title string) {
	ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
		if a.settings.theme == themeMilk {
			ui.Box(c).Size(21, 14).Radius(7).Shrink(0).Background(p.primary).Center().Children(func() {
				ui.Icon(c, milkEyes).Size(19, 8).TextColor(p.onPrimary)
			})
		}
		ui.Text(c, title).FontSize(19).FontWeight(700)
	})
}
