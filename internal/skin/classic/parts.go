package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// heading names a page, its line above saying what it holds.
func heading(e *skin.Env, d skin.Heading) ui.Element {
	p := e.Tokens
	if d.Compact {
		el := ui.Text(e.Context, d.Sub).TextColor(p.Muted)
		el = e.Type.Apply(el, skin.TypeLabel, skin.TextStyle{Size: 12, Weight: 600, LetterSpacing: 0.4})
		return el.Margin(0, 0, 14, 0)
	}
	return ui.Column(e.Context).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		if d.Sub != "" {
			el := ui.Text(e.Context, d.Sub).TextColor(p.Muted)
			e.Type.Apply(el, skin.TypeLabel, skin.TextStyle{Size: 12, Weight: 600, LetterSpacing: 0.4})
		}
		el := ui.Text(e.Context, d.Title)
		e.Type.Apply(el, skin.TypeDisplay, skin.TextStyle{Size: d.Size, Weight: 700, LetterSpacing: -0.6})
	})
}

// navItem is one destination in the sidebar, lit while it is the page shown.
func navItem(e *skin.Env, d skin.Nav) ui.Element {
	p := e.Tokens
	b := ui.ButtonBase(e.Context).Height(34).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(d.Label)
	bg := ui.Transparent
	switch {
	case d.Selected:
		bg = p.Press
	case b.Hovered():
		bg = p.Hover
	}
	b.Background(b.AnimateColor("bg", bg, e.Motion.HoverOr(ui.Animation{Duration: 120 * time.Millisecond})))
	color := p.Text
	if d.Selected {
		color = p.Selected
	}
	b.Children(func() {
		ui.Icon(e.Context, d.Icon).Size(17, 17).TextColor(color)
		ui.Text(e.Context, d.Label).FontSize(13.5).FontWeight(500).TextColor(p.Text)
	})
	return b
}

// searchField is the shallow field atop the sidebar: a fill when it has the
// focus, a hairline when it does not.
func searchField(e *skin.Env, d skin.Search) ui.Element {
	p := e.Tokens
	field := ui.Row(e.Context).Height(32).PaddingX(10).Gap(7).Radius(9).AlignItems(ui.Center).Margin(0, 0, 14, 0)
	if d.Focused {
		field.Background(p.BG).Shadow(0, 0, 0, 3, p.Accent.Alpha(0.25)).Border(1, p.Accent.Alpha(0.6))
	} else {
		field.Background(p.Hover).Border(1, p.Hairline)
	}
	field.Children(func() {
		ui.Icon(e.Context, e.Icon(skin.IconSearch)).Size(14, 14).TextColor(p.Muted)
		d.Input(e.Context, field)
	})
	return field
}
