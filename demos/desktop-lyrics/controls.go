package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/island"
)

const panelW, panelH = 476, 456

var (
	gold  = ui.Hex("#ffdc60")
	dark  = ui.Hex("#191a1f")
	paper = ui.Hex("#f8f6ed")
	muted = ui.Hex("#b3b5c1")
	tile  = ui.Hex("#26282f")
)

var palettes = []struct {
	name                    string
	sung, pending, subtitle ui.Color
}{
	{"奶黄", gold, ui.Hex("#fffdf6"), ui.Hex("#cbe7ed")},
	{"薄荷", ui.Hex("#78f1d6"), ui.Hex("#f5fcff"), ui.Hex("#c5e6de")},
	{"樱粉", ui.Hex("#ff99bf"), ui.Hex("#fff5f9"), ui.Hex("#f2d2ef")},
	{"晴空", ui.Hex("#83caff"), ui.Hex("#eef2ff"), ui.Hex("#ced3ff")},
}

func chip(c *ui.Context, label string, selected bool, action func()) {
	b := ui.ButtonBase(c.Key(label)).Label(label).Height(34).Basis(0).Grow(1).Radius(10).Center().OnClick(action)
	bg, fg := tile, paper
	if b.Hovered() {
		bg = ui.Hex("#373a44")
	}
	if selected {
		bg, fg = gold, dark
	}
	if b.Pressed() {
		bg = bg.Alpha(.74)
	}
	b.Background(bg).Children(func() { ui.Text(c, label).FontSize(13).TextColor(fg) })
}

func strip(c *ui.Context, build func()) {
	ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(build)
}

func frog(p *ui.Painter, r ui.Rect) {
	p.Fill(ui.Rect{X: r.X, Y: r.Y + 4, W: 40, H: 28}, gold, 14)
	for _, x := range []float32{12, 24} {
		p.Fill(ui.Rect{X: r.X + x, Y: r.Y + 12, W: 4, H: 10}, dark, 2)
	}
}

func (d *demo) controls(c *ui.Context) {
	t := *ui.DarkTheme()
	t.Background = dark
	t.Surface = tile
	t.Accent = gold
	t.InactiveAccent = gold
	t.AccentText = dark
	t.Font = island.SystemFamily()
	c.SetTheme(&t)
	now := c.Now()
	pause := func() { d.toggle(now) }
	c.OnShortcut(0, ui.KeySpace, pause)
	ui.Column(c).Fill().Background(dark).Padding(22, 24).Gap(14).Children(func() {
		strip(c, func() {
			ui.Box(c).Size(40, 36).Draw(frog)
			ui.Text(c, "歌词预览").FontSize(21).Bold().TextColor(paper)
			ui.Box(c).Grow(1)
			ui.Text(c, "奶蛙音乐  /  桌面").FontSize(12).TextColor(muted)
		})
		strip(c, func() {
			chip(c, "双排歌词", !d.islandMode, func() { d.setMode(false, now) })
			chip(c, "灵动词岛", d.islandMode, func() { d.setMode(true, now) })
		})
		ui.Box(c).FillWidth().Height(1).Background(ui.Hex("#393b44"))
		strip(c, func() {
			for i, s := range samples {
				chip(c, s.title, i == d.sampleIndex, func() { d.load(i, now) })
			}
		})
		strip(c, func() {
			label := "暂停"
			if d.paused {
				label = "继续"
			}
			chip(c, label, false, pause)
			chip(c, "下一句", false, func() { d.next(now) })
			chip(c, "显示翻译", d.translated, func() { d.translated = !d.translated; d.refresh() })
			if !d.islandMode {
				if d.hidden {
					chip(c, "显示歌词", false, d.showLyrics)
				} else {
					chip(c, "锁定位置", d.locked, func() { d.lock(!d.locked) })
				}
			}
		})
		if d.islandMode {
			ui.Box(c).FillWidth().Grow(1).Center().Children(func() {
				ui.Text(c, "词岛位于屏幕顶部，切回双排时保留原来的位置。").FontSize(14).TextColor(muted)
			})
			return
		}
		ui.Column(c).FillWidth().Background(tile).Radius(16).Padding(15, 16).Gap(12).Children(func() {
			slider := func(label string, v *float64, lo, hi float64, unit string) {
				strip(c, func() {
					ui.Text(c, label).Width(72).FontSize(13).TextColor(paper)
					ui.Slider(c.Key(label), v, lo, hi).Label(label).Step(1).Grow(1).Basis(0).OnChange(func() { d.updateInput(); d.refresh() })
					ui.Text(c, fmt.Sprintf("%.0f%s", *v, unit)).Width(46).FontSize(13).TextColor(muted)
				})
			}
			slider("基准字号", &d.size, 24, 52, " px")
			slider("底色浓度", &d.backdrop, 0, 90, "%")
			strip(c, func() {
				for _, style := range palettes {
					chip(c, style.name, d.sung == style.sung && d.pending == style.pending && d.subtitle == style.subtitle, func() {
						d.sung, d.pending, d.subtitle = style.sung, style.pending, style.subtitle
						d.refresh()
					})
				}
			})
			strip(c, func() {
				for _, item := range []struct {
					label string
					value *ui.Color
				}{{"已唱", &d.sung}, {"未唱", &d.pending}, {"译文", &d.subtitle}} {
					ui.Row(c.Key(item.label)).Basis(0).Grow(1).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, item.label).FontSize(13).TextColor(paper)
						ui.ColorWell(c, item.value).Label(item.label + "颜色").OnChange(d.refresh)
					})
				}
			})

		})
		hint := "单击歌词可调整位置、大小和颜色，锁定后鼠标穿透。"
		switch {
		case d.hidden:
			hint = "点击「显示歌词」重新打开浮窗。"
		case d.locked:
			hint = "鼠标已穿透，取消锁定后可单击歌词编辑。"
		case d.editing:
			hint = "拖动歌词移动，拖动窗口边缘缩放，点 ✓ 完成。"
		}
		ui.Text(c, hint).FontSize(12).TextColor(muted)
	})
}
