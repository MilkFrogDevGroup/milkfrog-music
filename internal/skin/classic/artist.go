package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// artistPage is an artist: their photo and what they are, the tabs of what
// they made, and the songs or albums the chosen tab lists.
func artistPage(e *skin.Env, d scene.Artist) ui.Element {
	if d.AlbumsShown {
		return artistAlbums(e, d)
	}
	return artistSongs(e, d)
}

// artistSongs lists the artist's songs, the header as the list's first row
// so it scrolls with them.
func artistSongs(e *skin.Env, d scene.Artist) ui.Element {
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
	w, _ := e.Context.Size()
	wide := w-p.Side > 820
	list := ui.List(e.Key("artist"), state, rows, func(i int) {
		switch {
		case i == 0:
			ui.Column(e.Context).Children(func() {
				if p.MarkStart != nil {
					p.MarkStart(e.Context)
				}
				artistHeader(e, s, d)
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
				Wide:     wide,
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

// artistAlbums lists the artist's albums as cards, under the same header.
func artistAlbums(e *skin.Env, d scene.Artist) ui.Element {
	s := e.Style
	if s.Collection == nil {
		s = Default()
	}
	if s.AlbumCard == nil {
		s.AlbumCard = Default().AlbumCard
	}
	p := e.Page
	scroll := ui.Scroll(e.Key("artist")).TrackScroll(p.Scroll).Grow(1).
		Padding(p.Top+p.Gap, p.Inset, p.Bottom+32, p.Inset).
		ScrollbarInsets(p.Top, 0, p.Bottom, 0)
	scroll.Children(func() {
		if p.MarkStart != nil {
			p.MarkStart(e.Context)
		}
		defer func() {
			if p.MarkEnd != nil {
				p.MarkEnd(e.Context)
			}
		}()
		artistHeader(e, s, d)
		ui.Grid(e.Context).Columns(e.Columns(156)).GapX(20).GapY(28).Children(func() {
			for _, al := range d.Albums {
				e.Key(al.Key)
				card := skin.AlbumCard{Name: al.Name, Meta: al.Meta, Cover: skin.Cover{URL: al.Picture.URL, PX: al.Picture.PX}}
				if s.AlbumCard(e, card).Clicked() {
					do(e, al.Open)
				}
			}
		})
		if e.Foot != nil {
			e.Foot(e.Context)
		}
		if d.AlbumsEmpty {
			s.Empty(e, "暂无专辑")
		}
	})
	return scroll
}

// artistHeader draws the artist's photo, their name and credits, what can
// be done with them, and the tabs under them.
func artistHeader(e *skin.Env, s skin.Style, d scene.Artist) {
	p := e.Tokens
	s.Collection(e, skin.Collection{
		Kind: d.Kind, Title: d.Title,
		Cover: skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX}, Round: d.Round, Bottom: 8,
		Meta: func(c *ui.Context) {
			ui.Text(c, d.Meta).FontSize(13).TextColor(p.Muted)
		},
		Description: d.Description,
		Actions: func(c *ui.Context) {
			if pillButton(e, "play", skin.IconPlay, "播放", p.Accent, p.OnAccent).Clicked() {
				do(e, d.Play)
			}
			if pillButton(e, "shuffle", skin.IconShuffle, "随机播放", p.Hover.Over(p.BG), p.Text).Clicked() {
				do(e, d.Shuffle)
			}
			icon, label := skin.IconPlus, "关注"
			if d.Followed {
				icon, label = skin.IconCheck, "已关注"
			}
			if pillButton(e, "follow", icon, label, p.Hover.Over(p.BG), p.Text).Clicked() {
				do(e, d.Follow)
			}
		},
		Tail: func(c *ui.Context) {
			artistTabs(e, s, d)
		},
	})
}

// artistTabs is what an artist's page lists, under their name.
func artistTabs(e *skin.Env, s skin.Style, d scene.Artist) {
	if s.Segmented == nil {
		s.Segmented = Default().Segmented
	}
	labels := make([]string, len(d.Tabs))
	for i, tab := range d.Tabs {
		labels[i] = tab.Label
	}
	ui.Row(e.Context).AlignItems(ui.Center).Margin(34, 0, 14, 0).Children(func() {
		ui.Text(e.Context, d.TabTitle).FontSize(19).FontWeight(700).LetterSpacing(-0.3)
		ui.Spacer(e.Context)
		s.Segmented(e, skin.Segmented{Tabs: labels, Active: d.Active, OnPick: func(i int) {
			do(e, d.Tabs[i].Open)
		}})
	})
}
