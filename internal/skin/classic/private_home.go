package classic

import (
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

func privateHome(e *skin.Env, h scene.Home) ui.Element {
	c, p, t := e.Context, e.Page, e.Tokens
	mobile := e.Platform == skin.Phone
	pad, top := p.Pad, p.Top+p.Gap
	if mobile {
		pad, top = 20, 10
	}
	scroll := ui.Scroll(c.Key("library-start")).TrackScroll(p.Scroll).FillWidth().Grow(1).MinHeight(0).ScrollbarInsets(p.Top, 0, p.Bottom, 0)
	scroll.Children(func() {
		ui.Column(c).FillWidth().Padding(top, pad, p.Bottom+40, pad).Gap(22).Children(func() {
			if !mobile && p.MarkStart != nil {
				p.MarkStart(c)
				defer p.MarkEnd(c)
			}
			mix := h.Library.Mix
			if len(mix) > 0 {
				first := mix[0]
				size := float32(168)
				if mobile {
					size = 114
				}
				ui.ButtonBase(c.Key("play-mix")).Label("播放随机发现").FillWidth().Radius(22).Background(t.Selected.Alpha(.09).Over(t.BG)).Padding(14).Gap(16).AlignItems(ui.Center).OnClick(func() { do(e, first.Play) }).Children(func() {
					ui.Box(c).Size(size, size).Shrink(0).Radius(16).Background(t.Hover).Children(func() { e.Cover(c, skin.Cover{URL: first.Picture.URL, PX: 400}, 16) })
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, h.Hello+"  ·  随机发现").SingleLine().FontSize(12).FontWeight(600).TextColor(t.Selected)
						ui.Text(c, first.Title).FontSize(22).Bold().SingleLine()
						ui.Text(c, first.Alias).TextColor(t.Muted).FontSize(13).SingleLine()
						ui.Row(c).Margin(6, 0, 0, 0).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Icon(c, e.Icon(skin.IconPlay)).Size(16, 16).TextColor(t.Selected)
							ui.Text(c, "立即播放").FontSize(13).FontWeight(650).TextColor(t.Selected)
						})
					})
				})
			} else {
				e.Style.Heading(e, skin.Heading{Title: h.Hello, Size: p.Heading})
			}
			if h.Error != "" {
				ui.Text(c, h.Error).TextColor(t.Muted)
				ui.Button(c, "重试").OnClick(func() { do(e, h.Retry) })
				return
			}
			ui.Grid(c).Columns(3).Gap(10).Children(func() {
				for i, d := range h.Library.Links {
					b := ui.ButtonBase(c.Key(d.Title)).Label(d.Title).FillWidth().MinWidth(0).Height(66).Radius(16).Background(t.Hover).Center().Gap(5).Disabled(h.Loading).OnClick(func() { do(e, d.Open) })
					if mobile {
						b.Column()
					}
					b.Children(func() {
						ui.Icon(c, e.Icon([]skin.Icon{skin.IconNote, skin.IconHeadset, skin.IconRadio}[i])).Size(19, 19).TextColor(t.Selected)
						ui.Text(c, d.Title).FontSize(13).FontWeight(600).SingleLine()
					})
				}
			})
			if h.Loading && len(h.Blocks) == 0 {
				ui.Text(c, "正在读取音乐库…").TextColor(t.Muted)
				return
			}
			heading := func(title string, act scene.Action) {
				ui.ButtonBase(c.Key(title)).Label(title).FillWidth().AlignItems(ui.Center).Gap(8).OnClick(func() { do(e, act) }).Children(func() {
					e.Style.Section(e, skin.Section{Title: title, Size: p.Section})
					ui.Spacer(c)
					icon := skin.IconForward
					if act.Kind == scene.Retry {
						icon = skin.IconShuffle
					}
					ui.Icon(c, e.Icon(icon)).Size(20, 20).TextColor(t.Muted)
				})
			}
			for _, b := range h.Blocks {
				ui.Column(c.Key(b.Title)).Gap(12).FillWidth().Children(func() {
					heading(b.Title, b.Open)
					cols := min(6, max(2, e.Columns(165)))
					if mobile {
						cols = 2
					}
					if len(b.Cards) == 1 {
						privateMedia(e, b.Cards[0], 92, nil)
						return
					}
					ui.Grid(c).Columns(cols).Gap(14).Children(func() {
						for _, d := range b.Cards[:min(len(b.Cards), cols*2)] {
							pageCard(e, e.Style, d)
						}
					})
				})
			}
			if len(mix) > 0 {
				ui.Column(c.Key("mix")).FillWidth().Gap(10).Children(func() {
					heading("随心听", h.Retry)
					cols := 1
					if !mobile && e.Columns(320) > 1 {
						cols = 2
					}
					ui.Grid(c).Columns(cols).Gap(10).Children(func() {
						for _, song := range mix {
							privateMedia(e, scene.Card{Title: song.Title, Sub: song.Alias, Key: song.ID, Picture: song.Picture, Open: song.Play}, 50, &song.Menu)
						}
					})
				})
			} else {
				ui.Button(c, "刷新曲库").OnClick(func() { do(e, h.Retry) })
			}
		})
	})
	return scroll
}

func privateMedia(e *skin.Env, d scene.Card, size float32, menu *scene.Menu) {
	c, t := e.Context, e.Tokens
	ui.Row(c.Key(d.Key)).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		b := ui.ButtonBase(c.Key("open")).Label(d.Title).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(14).OnClick(func() { do(e, d.Open) })
		b.Children(func() {
			ui.Box(c).Size(size, size).Shrink(0).Radius(12).Background(t.Hover).Children(func() { e.Cover(c, skin.Cover{URL: d.Picture.URL, PX: 240}, 12) })
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, d.Title).FontSize(15).FontWeight(650).SingleLine()
				ui.Text(c, d.Sub).FontSize(12).TextColor(t.Muted).SingleLine()
			})
			if menu == nil {
				ui.Icon(c, e.Icon(skin.IconForward)).Size(18, 18).TextColor(t.Muted)
			}
		})
		if menu != nil {
			items := func(m *ui.Menu) { e.Style.Menu(e, m, *menu) }
			b.ContextMenu(items)
			playlistMoreButton(e, t.Muted).Menu(items)
		}
	})
}
