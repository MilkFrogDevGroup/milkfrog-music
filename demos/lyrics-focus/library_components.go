package main

import "github.com/egoist/mygo/ui"

// Collections share the same information hierarchy, regardless of their source.
type collectionHeader struct {
	kind, title, meta, summary, details string
	art                                 *ui.Bitmap
	artist, liked                       bool
}

func (a *demo) collectionInfo(c *ui.Context, h collectionHeader) {
	p := a.palette()
	ui.Column(c).FillWidth().Padding(15, 16, 16, 16).Gap(13).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
			size, radius := float32(76), float32(9)
			if h.artist {
				size, radius = 68, 34
			}
			if h.liked {
				ui.Box(c).Size(size, size).Shrink(0).Radius(radius).Background(p.primary).Center().Children(func() {
					ui.Icon(c, iconHeart).Size(32, 32).TextColor(p.onPrimary)
				})
			} else {
				ui.Image(c, h.art).Size(size, size).Fit(ui.Cover).Radius(radius).Shrink(0)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, h.kind).FontSize(9).FontWeight(650).LetterSpacing(2).TextColor(p.muted)
				ui.Text(c, h.title).FontSize(23).FontWeight(750).LineHeight(1.08)
				if h.artist {
					ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, "291 首歌曲").FontSize(11).TextColor(p.muted)
						ui.ButtonBase(c.Key("follow")).Label("关注歌手").Checked(a.following).Padding(5, 10).Radius(12).Background(p.text.Alpha(.08)).OnClick(func() { a.following = !a.following }).Children(func() {
							text := "+ 关注"
							if a.following {
								text = "已关注"
							}
							ui.Text(c, text).FontSize(11)
						})
					})
				}
				ui.Text(c, h.meta).FontSize(11).TextColor(p.muted)
			})
		})
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
			text := h.summary
			if a.expanded {
				text += h.details
			}
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, text).FontSize(12).LineHeight(1.6).TextColor(p.muted)
			})
			ui.ButtonBase(c.Key("expand")).Label("展开或收起简介").Checked(a.expanded).Padding(4, 4).Shrink(0).OnClick(func() { a.expanded = !a.expanded }).Children(func() {
				text := "展开"
				if a.expanded {
					text = "收起"
				}
				ui.Text(c, text).FontSize(11).TextColor(p.green)
			})
		})
	})
}

func (a *demo) collectionPlayButton(c *ui.Context, label string, disabled bool, onClick func()) {
	p := a.palette()
	ui.ButtonBase(c).Label(label).Height(40).PaddingX(16).Radius(22).Background(p.primary).TextColor(p.onPrimary).AlignItems(ui.Center).Gap(6).Disabled(disabled).OnClick(onClick).Children(func() {
		ui.Icon(c, iconPlay).Size(15, 15)
		ui.Text(c, "播放").FontSize(12).FontWeight(650)
	})
}

func (a *demo) librarySongRow(c *ui.Context, label string, s librarySong, art *ui.Bitmap, selected bool, onClick func()) {
	p := a.palette()
	ui.Row(c).FillWidth().Height(65).PaddingX(12).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.ButtonBase(c.Key("song")).Label(label).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(11).OnClick(onClick).Children(func() {
			ui.Image(c, art).Size(43, 43).Fit(ui.Cover).Radius(5).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				color := p.text
				if selected {
					color = p.primary
					if a.settings.theme == themeMilk {
						color = p.green
					}
				}
				ui.Text(c, s.title).FontSize(14).FontWeight(600).TextColor(color).SingleLine()
				ui.Text(c, s.artist).FontSize(10.5).TextColor(p.muted).SingleLine()
			})
			ui.Text(c, s.duration).FontSize(10).TextColor(p.muted).PaddingX(2).Shrink(0)
		})
		ui.Icon(c, iconMore).Size(18, 18).TextColor(p.muted)
	})
}
