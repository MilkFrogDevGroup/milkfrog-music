package milk

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// The shell is the character's own belly, so the play control reads as the
// mascot rather than a button it sits on.
var playShell = ui.MustParseSVG([]byte(`<svg viewBox="0 0 48 48">
<path d="M10 16C10 7 15 2 24 2s14 5 14 14c0 7 6 11 6 19 0 7-7 11-20 11S4 42 4 35c0-8 6-12 6-19Z" fill="#ffce49" stroke="#bd861a" stroke-width="1.2"/>
<circle cx="17" cy="14" r="2" fill="#353017"/><circle cx="31" cy="14" r="2" fill="#353017"/>
<path d="M23 19h2" stroke="#523e16" stroke-linecap="round"/>
<ellipse cx="24" cy="32" rx="12" ry="11" fill="#fff0be"/>
</svg>`))

// The eyes work as a small motif without turning every section into a full
// mascot.
var eyes = ui.MustParseSVG([]byte(`<svg viewBox="0 0 32 12"><circle cx="9" cy="6" r="2.2" fill="currentColor"/><circle cx="23" cy="6" r="2.2" fill="currentColor"/></svg>`))

// style is what MilkFrog draws itself: the section's face and the belly
// that plays.
func style() skin.Style {
	return skin.Style{Brand: brand, Section: section, PlayButton: playButton}
}

// brand sets the mascot's app at the top of the sidebar, where the native
// skin leaves the title bar to name the app.
func brand(e *skin.Env, d skin.Brand) ui.Element {
	return ui.Row(e.Context.Key("milk-brand")).Height(40).PaddingX(8).Gap(9).AlignItems(ui.Center).Margin(0, 0, 8, 0).Children(func() {
		ui.Image(e.Context, d.Art).Size(32, 32).Fit(ui.Contain).Shrink(0)
		ui.Text(e.Context, d.Name).FontSize(15).FontWeight(700).TextColor(e.Tokens.Text)
	})
}

func section(e *skin.Env, s skin.Section) ui.Element {
	if e.Platform == skin.Phone {
		row := ui.Row(e.Context).AlignItems(ui.Center).Gap(7)
		row.Children(func() {
			pill(e.Context, e.Tokens, 21, 14, 7)
			ui.Text(e.Context, s.Title).FontSize(19).FontWeight(700)
		})
		return row
	}
	row := ui.Row(e.Context).AlignItems(ui.Center).Gap(9)
	row.Children(func() {
		pill(e.Context, e.Tokens, 24, 16, 8)
		ui.Text(e.Context, s.Title).FontSize(s.Size).FontWeight(700).LetterSpacing(-0.3)
	})
	return row
}

func pill(c *ui.Context, tok skin.Tokens, w, h, r float32) {
	ui.Box(c).Size(w, h).Radius(r).Shrink(0).Background(tok.Accent).Center().Children(func() {
		ui.Icon(c, eyes).Size(19, 8).TextColor(tok.OnAccent)
	})
}

func playButton(e *skin.Env, p skin.PlayButton) ui.Element {
	b := ui.ButtonBase(e.Context).Size(p.Box, p.Box).Shrink(0).Center().Label("播放/暂停").FocusRing(false)
	b.Children(func() {
		icon := e.Icon(skin.IconPlay)
		if p.Playing {
			icon = e.Icon(skin.IconPause)
		}
		belly(e.Context, icon, p.Box-2)
	})
	return b
}

func belly(c *ui.Context, icon *ui.SVG, size float32) {
	ui.Box(c).Size(size, size).Shrink(0).Children(func() {
		ui.Image(c, playShell).Size(size, size)
		ui.Icon(c, icon).Absolute().Top(size*0.515).Left(size*0.34).Size(size*0.32, size*0.32).TextColor(ui.Hex("#483608"))
	})
}
