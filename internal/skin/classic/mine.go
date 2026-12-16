package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// minePage is the listener's own music on a phone: where they may go, then
// the playlists they made and saved.
func minePage(e *skin.Env, d scene.Mine) ui.Element {
	s := e.Style
	if s.MineRow == nil || s.PlaylistRow == nil {
		s = Default()
	}
	p := e.Page
	scroll := ui.Scroll(e.Key("mine")).TrackScroll(p.Scroll).Grow(1).
		Padding(p.Top+p.Gap, p.Pad, p.Bottom+24, p.Pad)
	scroll.Children(func() {
		if p.MarkStart != nil {
			p.MarkStart(e.Context)
		}
		defer func() {
			if p.MarkEnd != nil {
				p.MarkEnd(e.Context)
			}
		}()
		if d.SignedIn {
			ui.Row(e.Context).FillWidth().Padding(0, 4).Gap(12).AlignItems(ui.Center).Margin(0, 0, 14, 0).Children(func() {
				e.Thumb(e.Context, skin.Cover{URL: d.Avatar.URL, PX: 120}, 42, 21)
				ui.Text(e.Context, d.Hello).FontSize(p.Heading).FontWeight(650).Grow(1).MinWidth(0).SingleLine()
			})
		} else {
			pageHeading(e, s, d.Hello, "")
		}
		for i, en := range d.Entries {
			e.Key(i)
			row := skin.MineRow{Label: en.Label, Icon: mineIcon(en.Open)}
			if s.MineRow(e, row).Clicked() {
				do(e, en.Open)
			}
		}
		if len(d.Created) > 0 {
			s.Section(e, skin.Section{Title: "我的歌单", Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
			for _, pl := range d.Created {
				minePlaylistRow(e, s, pl)
			}
		}
		if len(d.Saved) > 0 {
			s.Section(e, skin.Section{Title: "收藏的歌单", Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
			for _, pl := range d.Saved {
				minePlaylistRow(e, s, pl)
			}
		}
		if !d.SignedIn && e.Account != nil {
			e.Account(e.Context)
		}
	})
	return scroll
}

// minePlaylistRow draws one of the listener's playlists and opens it.
func minePlaylistRow(e *skin.Env, s skin.Style, d scene.PlaylistRow) {
	e.Key(d.Key)
	row := skin.PlaylistRow{
		Name: d.Name, Sub: d.Sub,
		Cover: skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX},
	}
	if s.PlaylistRow(e, row).Clicked() {
		do(e, d.Open)
	}
}

// mineIcon is the glyph of a destination: the page it opens says which.
func mineIcon(a scene.Action) skin.Icon {
	switch a.Target.Page {
	case scene.PageLocal:
		return skin.IconDownload
	case scene.PageBili:
		return skin.IconPlay
	case scene.PageDaily:
		return skin.IconDaily
	case scene.PageFM:
		return skin.IconRadio
	case scene.PageCharts:
		return skin.IconCharts
	case scene.PageSettings:
		return skin.IconSettings
	}
	return skin.IconNote
}

// mineRow is a destination on the listener's own page: its glyph in a soft
// tile, then its name.
func mineRow(e *skin.Env, d skin.MineRow) ui.Element {
	p := e.Tokens
	b := ui.ButtonBase(e.Context).Height(48).PaddingX(4).Gap(12).Radius(10).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(d.Label)
	if b.Pressed() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		ui.Box(e.Context).Size(34, 34).Radius(8).Background(p.Hover).Center().Children(func() {
			ui.Icon(e.Context, e.Icon(d.Icon)).Size(18, 18).TextColor(p.Text)
		})
		ui.Column(e.Context).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(e.Context, d.Label).FontSize(14.5).FontWeight(500).SingleLine()
			if d.Sub != "" {
				ui.Text(e.Context, d.Sub).FontSize(12).TextColor(p.Muted).SingleLine()
			}
		})
	})
	return b
}

// playlistRow is a playlist in a list: its cover, its name, and the line
// under it.
func playlistRow(e *skin.Env, d skin.PlaylistRow) ui.Element {
	p := e.Tokens
	b := ui.ButtonBase(e.Context).Height(60).PaddingX(4).Gap(12).Radius(10).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(d.Name)
	if b.Pressed() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		e.Thumb(e.Context, d.Cover, 48, 8)
		ui.Column(e.Context).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(e.Context, d.Name).FontSize(14).FontWeight(500).SingleLine()
			if d.Sub != "" {
				ui.Text(e.Context, d.Sub).FontSize(12).TextColor(p.Muted).SingleLine()
			}
		})
	})
	return b
}
