package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// trackRow is one song of a list: its number, its cover, its name, who
// wrote it and how long it is. Its click and its menu are the app's; the
// heart and the bars dancing beside a playing song come from it too.
func trackRow(e *skin.Env, d skin.Track) ui.Element {
	p := e.Tokens
	height := float32(54)
	if e.Platform == skin.Phone {
		height = 65
	}
	row := ui.ButtonBase(e.Context).Height(height).PaddingX(12).Gap(14).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(d.Title)
	hovered := row.Hovered()
	bg := ui.Transparent
	switch {
	case d.Playing:
		bg = p.Accent.Alpha(0.09)
	case row.Pressed():
		bg = p.Press
	case hovered:
		bg = p.Hover
	}
	row.Background(row.AnimateColor("bg", bg, e.Motion.HoverOr(ui.Animation{Duration: 100 * time.Millisecond})))
	if !d.Playable {
		row.Opacity(0.42)
	}
	row.Children(func() {
		if e.Platform != skin.Phone || !d.Covers {
			ui.Box(e.Context).Width(26).Center().Children(func() {
				switch {
				case d.Playing && e.Bars != nil:
					e.Bars(e.Context)
				case hovered && d.Playable:
					ui.Icon(e.Context, e.Icon(skin.IconPlay)).Size(13, 13).TextColor(p.Text)
				default:
					e.Type.Apply(ui.Textf(e.Context, "%d", d.Number).FontFeatures("tnum").TextColor(p.Faint), skin.TypeCaption, skin.TextStyle{Size: 13})
				}
			})
		}
		if d.Covers {
			size := float32(38)
			if e.Platform == skin.Phone {
				size = 43
			}
			e.Thumb(e.Context, d.Cover, size, 6).Shrink(0)
		}
		ui.Column(e.Context).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
			name := p.Text
			if d.Playing {
				name = p.Selected
			}
			spans := []ui.Span{{Text: d.Title, Weight: 500, Color: name}}
			if d.Alias != "" {
				spans = append(spans, ui.Span{Text: "（" + d.Alias + "）", Color: p.Faint})
			}
			e.Type.Apply(ui.RichText(e.Context, spans...), skin.TypeBody, skin.TextStyle{Size: 14}).SingleLine()
			ui.Row(e.Context).Gap(6).AlignItems(ui.Center).Children(func() {
				if !d.Playable {
					e.Type.Apply(ui.Text(e.Context, "VIP").TextColor(p.Selected).Padding(0, 4).Radius(3).
						Border(1, p.Selected.Alpha(0.6)), skin.TypeCaption, skin.TextStyle{Size: 9, Weight: 800})
				}
				e.Type.Apply(trackArtists(e, d.Artists), skin.TypeLabel, skin.TextStyle{Size: 12.5}).SingleLine().Shrink(1).MinWidth(0)
				if d.Reason != "" {
					e.Type.Apply(ui.Text(e.Context, d.Reason).TextColor(p.Selected).Padding(1, 6).
						Radius(999).Background(p.Accent.Alpha(0.1)).SingleLine(), skin.TypeCaption, skin.TextStyle{Size: 10.5, Weight: 600})
				}
			})
		})
		if d.Wide {
			album := e.Type.Apply(ui.RichText(e.Context).Grow(2).Basis(0).MinWidth(0).TextColor(p.Muted).SingleLine(), skin.TypeLabel, skin.TextStyle{Size: 12.5})
			album.Children(func() {
				if d.Album.ID == 0 || d.Album.Page == "" {
					ui.Text(e.Context, d.Album.Name)
				} else {
					trackLink(e, "album", d.Album, p.Muted, p.Text)
				}
			})
		}
		// Keep hearts directly available on phones without requiring a touch first.
		ui.Box(e.Context).Size(32, 32).Center().Children(func() {
			if d.Like.Valid() && (e.Platform == skin.Phone || d.Like.On || hovered) {
				e.Style.Like(e, skin.Like{On: d.Like.On, Enabled: d.Like.Enabled, Size: 15, Color: p.Muted, Toggle: d.Like.Toggle})
			}
		})
		e.Type.Apply(ui.Text(e.Context, d.Length).FontFeatures("tnum").TextColor(p.Faint).Width(44).TextAlign(ui.End), skin.TypeCaption, skin.TextStyle{Size: 12.5})
	})
	return row
}

// trackArtists writes a song's artists as its credits read, each a link to
// their page, and one NetEase has no page for as plain text.
func trackArtists(e *skin.Env, artists []skin.Link) ui.Element {
	return ui.RichText(e.Context).TextColor(e.Tokens.Muted).Children(func() {
		for i, ar := range artists {
			if i > 0 {
				ui.Text(e.Context, ", ")
			}
			if ar.ID != 0 && ar.Page != "" {
				trackLink(e, i, ar, e.Tokens.Muted, e.Tokens.Text)
			} else {
				ui.Text(e.Context, ar.Name)
			}
		}
	})
}

// trackLink is text that opens the page of what it names.
func trackLink(e *skin.Env, key any, l skin.Link, color, hover ui.Color) {
	link := ui.Link(e.Context.Key(key), l.Name, "").TextColor(color)
	if link.Hovered() {
		link.TextColor(hover)
	}
	link.OnClick(func() { e.Do(scene.Action{Kind: scene.Open, Target: scene.Target{Page: l.Page, ID: l.ID}}) })
}
