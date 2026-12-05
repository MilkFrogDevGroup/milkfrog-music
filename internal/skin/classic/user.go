package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// userPage is a user's page: who they are, the playlists they made, and, on
// the listener's own page, the podcasts they subscribe to and the artists
// they follow.
func userPage(e *skin.Env, d scene.User) ui.Element {
	s := e.Style
	if s.UserHeader == nil {
		s = Default()
	}
	p := e.Page
	scroll := ui.Scroll(e.Key("user")).TrackScroll(p.Scroll).Grow(1).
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
		s.UserHeader(e, userHeader(d.Header))
		s.Section(e, skin.Section{Title: "创建的歌单", Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
		switch {
		case d.PlaylistsLoading:
			if e.SkeletonCards != nil {
				e.SkeletonCards(e.Context)
			}
		case len(d.Playlists) == 0:
			s.Empty(e, "暂无公开歌单")
		default:
			ui.Grid(e.Context).Columns(e.Columns(168)).GapX(20).GapY(28).Children(func() {
				for _, c := range d.Playlists {
					pageCard(e, s, c)
				}
			})
		}
		if d.PodcastsShown {
			s.Section(e, skin.Section{Title: "订阅的播客", Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
			if len(d.Podcasts) == 0 {
				s.Empty(e, "还没有订阅播客")
			}
			ui.Grid(e.Context).Columns(e.Columns(340)).GapX(8).GapY(4).Margin(0, -12).Children(func() {
				for _, pod := range d.Podcasts {
					e.Key(pod.Key)
					row := skin.PodcastRow{
						Name: pod.Name, Meta: pod.Meta, Description: pod.Desc,
						Cover: skin.Cover{URL: pod.Picture.URL, PX: pod.Picture.PX},
					}
					if s.PodcastRow(e, row).Clicked() {
						do(e, pod.Open)
					}
				}
			})
		}
		if d.ArtistsShown {
			s.Section(e, skin.Section{Title: "关注的歌手", Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
			if len(d.Artists) == 0 {
				s.Empty(e, "还没有关注歌手")
			}
			ui.Grid(e.Context).Columns(e.Columns(132)).GapX(20).GapY(28).Children(func() {
				for _, ar := range d.Artists {
					e.Key(ar.Key)
					card := skin.ArtistCard{Name: ar.Name, Cover: skin.Cover{URL: ar.Picture.URL, PX: ar.Picture.PX}}
					if s.ArtistCard(e, card).Clicked() {
						do(e, ar.Open)
					}
				}
			})
		}
	})
	return scroll
}

// userHeader is the scene's head as the style draws it.
func userHeader(d scene.UserHeader) skin.UserHeader {
	return skin.UserHeader{
		Kind: d.Kind, Title: d.Title,
		Cover: skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX},
		Meta:  d.Meta, Desc: d.Desc,
	}
}

// userHead is who a user's page shows: their photo over the name on a
// phone, beside it on the desktop.
func userHead(e *skin.Env, d skin.UserHeader) ui.Element {
	p := e.Tokens
	if e.Platform == skin.Phone {
		const size = 104
		return ui.Column(e.Context).Gap(8).Children(func() {
			ui.Box(e.Context).Size(size, size).Radius(size/2).Shadow(0, 18, 40, -10, p.CardShade).Children(func() {
				e.Cover(e.Context, d.Cover, size/2)
			})
			ui.Column(e.Context).Gap(6).Children(func() {
				ui.Text(e.Context, d.Kind).FontSize(11).FontWeight(600).TextColor(p.Selected)
				ui.Text(e.Context, d.Title).FontSize(22).FontWeight(800).LetterSpacing(-0.5).MaxLines(2).LineHeight(1.2)
				ui.Text(e.Context, d.Meta).FontSize(12.5).TextColor(p.Muted)
				if d.Desc != "" {
					ui.Text(e.Context, d.Desc).FontSize(12.5).TextColor(p.Muted).MaxLines(3).LineHeight(1.45)
				}
			})
		})
	}
	const size = 212
	return ui.Row(e.Context).Gap(28).AlignItems(ui.End).Children(func() {
		ui.Box(e.Context).Size(size, size).Radius(size/2).Shadow(0, 18, 40, -10, p.CardShade).Children(func() {
			e.Cover(e.Context, d.Cover, size/2)
		})
		ui.Column(e.Context).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Text(e.Context, d.Kind).FontSize(12).FontWeight(600).TextColor(p.Selected)
			ui.Text(e.Context, d.Title).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.Text(e.Context, d.Meta).FontSize(13).TextColor(p.Muted)
			if d.Desc != "" {
				ui.Text(e.Context, d.Desc).FontSize(12.5).TextColor(p.Muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
			}
		})
	})
}
