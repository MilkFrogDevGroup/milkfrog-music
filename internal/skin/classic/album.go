package classic

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// albumPage is an album: its cover and credits, then its songs. Its header is
// the list's first row, so it scrolls with them.
func albumPage(e *skin.Env, d scene.Album) ui.Element {
	s := e.Style
	if s.Collection == nil {
		s = Default()
	}
	if s.TrackRow == nil {
		s.TrackRow = Default().TrackRow
	}
	p := e.Page
	state := p.List
	if state == nil {
		state = &ui.ListState{}
	}
	rows := len(d.Songs) + 2
	if p.UnderBars != nil {
		p.UnderBars()
	}
	list := ui.List(e.Key("album"), state, rows, func(i int) {
		switch {
		case i == 0:
			ui.Column(e.Context).Children(func() {
				if p.MarkStart != nil {
					p.MarkStart(e.Context)
				}
				albumHeader(e, s, d)
			})
		case i == rows-1:
			defer func() {
				if p.MarkEnd != nil {
					p.MarkEnd(e.Context)
				}
			}()
		default:
			at := i - 1
			tr := d.Songs[at]
			rowEnv := *e
			rowEnv.Context = e.Context.Key(at)
			row := s.TrackRow(&rowEnv, skin.Track{
				Number:   tr.Number,
				Title:    tr.Title,
				Alias:    tr.Alias,
				Artists:  trackLinks(tr.Artists),
				Album:    trackLinkOf(tr.Album),
				Cover:    skin.Cover{URL: tr.Picture.URL, PX: tr.Picture.PX},
				Covers:   tr.Covers,
				Length:   tr.Length,
				Playing:  tr.Playing,
				Playable: tr.Playable,
				Like:     heart(tr.Like),
				Reason:   tr.Reason,
				Wide:     false,
			})
			if len(tr.Menu.Items) > 0 {
				row.ContextMenu(func(m *ui.Menu) { e.Style.Menu(e, m, tr.Menu) })
			}
			if row.Clicked() && tr.Playable {
				do(e, tr.Play)
			}
		}
	}).Grow(1).Padding(p.Top+p.Gap, p.Inset, p.Bottom+32, p.Inset).ScrollbarInsets(p.Top, 0, p.Bottom, 0)
	if e.Platform == skin.Phone && p.TrackScroll != nil {
		list.TrackScroll(p.TrackScroll)
	}
	return list
}

// albumHeader draws the album's cover, its kind and name, its artists and
// credits, its blurb, and the button that plays it.
func albumHeader(e *skin.Env, s skin.Style, d scene.Album) {
	p := e.Tokens
	var meta []string
	if d.Meta != "" {
		meta = append(meta, d.Meta)
	}
	s.Collection(e, skin.Collection{
		Kind: "专辑", Title: d.Title, Bottom: 26,
		Cover: skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX},
		Meta: func(c *ui.Context) {
			ui.RichText(c).FontSize(13).TextColor(p.Muted).Children(func() {
				for i, ar := range d.Artists {
					if i > 0 {
						ui.Text(c, ", ")
					}
					trackLink(e, i, trackLinkOf(ar), p.Muted, p.Text)
				}
				if len(meta) > 0 {
					ui.Text(c, strings.Join(meta, " · "))
				}
			})
		},
		Description: strings.TrimSpace(d.Description),
		Actions: func(c *ui.Context) {
			if pillButton(e, "play", skin.IconPlay, "播放", p.Accent, p.OnAccent).Clicked() {
				do(e, d.Play)
			}
			if d.Upload.Valid() {
				playlistMoreButton(e, p.Muted).Menu(func(m *ui.Menu) {
					if m.Item("下载到私人音乐库").Chosen() {
						do(e, d.Upload)
					}
				})
			}
		},
	})
}
