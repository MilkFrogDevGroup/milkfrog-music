package classic

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// settingsPage is the phone's settings: the sections as a list, or the one
// opened as a page of its own, sliding in over the list and back the way it
// came.
func settingsPage(e *skin.Env, d scene.Settings) ui.Element {
	from := float32(20)
	if d.Back {
		from = -from
	}
	tr := ui.ElementTransition{
		Duration: 240 * time.Millisecond,
		Enter:    &ui.Motion{X: from, Opacity: 0},
		Exit:     &ui.Motion{X: -from, Opacity: 0},
	}
	if e.Motion.Page != nil {
		tr.Animation = e.Motion.Page
	}
	return ui.Box(e.Key("settings-page-" + strconv.FormatInt(d.Section, 10))).Fill().
		Transition(tr).
		Children(func() {
			if d.Section == 0 {
				settingsList(e, d)
				return
			}
			settingsDetail(e, d)
		})
}

// settingsList is the sections as rows of a list, the one picked opening
// over it.
func settingsList(e *skin.Env, d scene.Settings) {
	s := e.Style
	if s.SettingsLink == nil {
		s = Default()
	}
	p := e.Page
	scroll := ui.Scroll(e.Context).TrackScroll(p.Scroll).Fill().Padding(6, 14, 30+p.Bottom, 14)
	scroll.Scrollbars(false)
	scroll.Children(func() {
		for _, group := range d.Groups {
			g := group
			ui.Column(e.Context).Margin(0, 0, 22, 0).Gap(6).Children(func() {
				if g.Title != "" {
					ui.Text(e.Context, g.Title).FontSize(12.5).TextColor(e.Tokens.Muted).PaddingX(4)
				}
				ui.Column(e.Context).FillWidth().Radius(12).Background(e.Tokens.Sidebar).Dividers(1, e.Tokens.Hairline).Children(func() {
					for _, link := range g.Links {
						l := link
						e.Key("link-" + strconv.FormatInt(l.ID, 10))
						if s.SettingsLink(e, skin.SettingsLink{Title: l.Title, Value: l.Value}).Clicked() {
							do(e, l.Open)
						}
					}
				})
			})
		}
	})
}

// settingsDetail is one section of the settings, opened over the list; its
// rows come from the scene and the skin draws them.
func settingsDetail(e *skin.Env, d scene.Settings) {
	p := e.Page
	scroll := ui.Scroll(e.Context).TrackScroll(p.Scroll).Fill().Padding(6, 14, 28+p.Bottom, 14)
	scroll.Scrollbars(false)
	scroll.Children(func() {
		e.Style.SettingsBody(e, d.Body)
	})
}

// settingsGroup builds a group of rows: a card with a title above it, in
// the window; rounded rows with a label above them, on the phone.
func settingsGroup(e *skin.Env, d skin.SettingsGroup) ui.Element {
	p := e.Tokens
	if d.Mobile {
		col := ui.Column(e.Context).FillWidth().Gap(6).Margin(0, 0, 16, 0)
		col.Children(func() {
			if d.Title != "" {
				ui.Text(e.Context, d.Title).FontSize(12.5).TextColor(p.Muted).PaddingX(4)
			}
			rows := ui.Column(e.Context).FillWidth().Radius(12).Background(p.Sidebar).Dividers(1, p.Hairline)
			rows.Children(func() { d.Rows(e.Context) })
		})
		return col
	}
	top := float32(22)
	if d.Title != "" {
		ui.Text(e.Context, d.Title).FontSize(12).FontWeight(600).TextColor(p.Muted).Margin(top, 2, 7, 2)
		rows := ui.Column(e.Context).Radius(12).Background(p.BG).Border(1, p.Hairline).Dividers(1, p.Hairline)
		rows.Children(func() { d.Rows(e.Context) })
		return rows
	}
	col := ui.Column(e.Context).Margin(top, 0, 0, 0).Radius(12).Background(p.BG).Border(1, p.Hairline).Dividers(1, p.Hairline)
	col.Children(func() { d.Rows(e.Context) })
	return col
}

// settingsRow is a setting: what it is, what it does, and the control that
// changes it.
func settingsRow(e *skin.Env, d skin.SettingsRow) ui.Element {
	p := e.Tokens
	height := float32(48)
	size := float32(13.5)
	descSize := float32(12)
	if d.Mobile {
		height = 50
		size = 15
		descSize = 12.5
	}
	row := ui.Row(e.Context).Padding(12, 15).Gap(12).AlignItems(ui.Center).MinHeight(height)
	row.Children(func() {
		ui.Column(e.Context).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(e.Context, d.Label).FontSize(size).FontWeight(500)
			if d.Desc != "" {
				desc := ui.Text(e.Context, d.Desc).FontSize(descSize).TextColor(p.Muted).LineHeight(1.4)
				if d.Short {
					desc.SingleLine()
				}
			}
		})
		if d.Control != nil {
			d.Control(e.Context)
		}
	})
	return row
}

// settingsLink is a section in the phone's list, with what it holds now.
func settingsLink(e *skin.Env, d skin.SettingsLink) ui.Element {
	p := e.Tokens
	b := ui.ButtonBase(e.Context).FillWidth().Height(47).PaddingX(14).Gap(8).AlignItems(ui.Center).Label(d.Title)
	b.Children(func() {
		ui.Text(e.Context, d.Title).FontSize(15).Grow(1)
		if d.Value != "" {
			ui.Text(e.Context, d.Value).FontSize(14).TextColor(p.Muted)
		}
		ui.Icon(e.Context, e.Icon(skin.IconForward)).Size(15, 15).TextColor(p.Faint)
	})
	return b
}
