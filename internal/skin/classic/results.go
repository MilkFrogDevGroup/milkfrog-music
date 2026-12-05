package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// resultsPage is a page of search results: what was looked for, the kinds it
// may look for instead, and what the chosen kind found.
func resultsPage(e *skin.Env, d scene.Results) ui.Element {
	s := e.Style
	if s.Segmented == nil {
		s = Default()
	}
	p := e.Page
	scroll := ui.Scroll(e.Key("search")).TrackScroll(p.Scroll).Grow(1).
		Padding(p.Top+pageGap, p.Inset, p.Bottom+32, p.Inset).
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
		pageHeading(e, s, d.Title, d.Sub)
		labels := make([]string, len(d.Tabs))
		for i, tab := range d.Tabs {
			labels[i] = tab.Label
		}
		ui.Row(e.Context).Margin(0, 0, 18, 0).Children(func() {
			s.Segmented(e, skin.Segmented{Tabs: labels, Active: d.Active, OnPick: func(i int) {
				do(e, d.Tabs[i].Open)
			}})
		})
		switch {
		case len(d.Artists) > 0:
			ui.Grid(e.Context).Columns(e.Columns(132)).GapX(20).GapY(28).Children(func() {
				for _, ar := range d.Artists {
					e.Key(ar.Key)
					card := skin.ArtistCard{Name: ar.Name, Cover: skin.Cover{URL: ar.Picture.URL, PX: ar.Picture.PX}}
					if s.ArtistCard(e, card).Clicked() {
						do(e, ar.Open)
					}
				}
			})
		case len(d.Albums) > 0:
			ui.Grid(e.Context).Columns(e.Columns(156)).GapX(20).GapY(28).Children(func() {
				for _, al := range d.Albums {
					e.Key(al.Key)
					card := skin.AlbumCard{Name: al.Name, Meta: al.Meta, Cover: skin.Cover{URL: al.Picture.URL, PX: al.Picture.PX}}
					if s.AlbumCard(e, card).Clicked() {
						do(e, al.Open)
					}
				}
			})
		case len(d.Playlists) > 0:
			ui.Grid(e.Context).Columns(e.Columns(156)).GapX(20).GapY(28).Children(func() {
				for _, pl := range d.Playlists {
					pageCard(e, s, pl)
				}
			})
		case len(d.Users) > 0:
			for _, u := range d.Users {
				e.Key(u.Key)
				row := skin.UserRow{Name: u.Name, Signature: u.Signature, Cover: skin.Cover{URL: u.Picture.URL, PX: u.Picture.PX}}
				if s.UserRow(e, row).Clicked() {
					do(e, u.Open)
				}
			}
		case len(d.Podcasts) > 0:
			for _, pod := range d.Podcasts {
				e.Key(pod.Key)
				row := skin.PodcastRow{Name: pod.Name, Meta: pod.Meta, Description: pod.Desc, Cover: skin.Cover{URL: pod.Picture.URL, PX: pod.Picture.PX}}
				if s.PodcastRow(e, row).Clicked() {
					do(e, pod.Open)
				}
			}
		}
		if d.Loading {
			if e.SkeletonCards != nil {
				e.SkeletonCards(e.Context)
			}
			return
		}
		if e.Foot != nil {
			e.Foot(e.Context)
		}
		if d.Empty {
			s.Empty(e, "没有找到相关结果")
		}
	})
	return scroll
}
