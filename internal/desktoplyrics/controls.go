package desktoplyrics

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/island"
)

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

func (d *Overlay) controls(c *ui.Context) {
	t := *ui.DarkTheme()
	t.Background = dark
	t.Surface = tile
	t.Accent = gold
	t.InactiveAccent = gold
	t.AccentText = dark
	t.Font = island.SystemFamily()
	c.SetTheme(&t)
	ui.Column(c).Fill().Background(dark).Padding(16).Children(func() {
		ui.Column(c).FillWidth().Background(tile).Radius(16).Padding(15, 16).Gap(12).Children(func() {
			slider := func(label string, v *float64, lo, hi float64, unit string) {
				strip(c, func() {
					ui.Text(c, label).Width(72).FontSize(13).TextColor(paper)
					ui.Slider(c.Key(label), v, lo, hi).Label(label).Step(1).Grow(1).Basis(0).OnChange(d.Invalidate)
					ui.Text(c, fmt.Sprintf("%.0f%s", *v, unit)).Width(46).FontSize(13).TextColor(muted)
				})
			}
			slider("基准字号", &d.Size, 24, 52, " px")
			slider("底色浓度", &d.Backdrop, 0, 90, "%")
			strip(c, func() {
				for _, style := range palettes {
					chip(c, style.name, d.Sung == style.sung && d.Pending == style.pending && d.Subtitle == style.subtitle, func() {
						d.Sung, d.Pending, d.Subtitle = style.sung, style.pending, style.subtitle
						d.changed()
					})
				}
			})
			strip(c, func() {
				for _, item := range []struct {
					label string
					value *ui.Color
				}{{"已唱", &d.Sung}, {"未唱", &d.Pending}, {"副行", &d.Subtitle}} {
					ui.Row(c.Key(item.label)).Basis(0).Grow(1).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, item.label).FontSize(13).TextColor(paper)
						ui.ColorWell(c, item.value).Label(item.label + "颜色").OnChange(d.Invalidate)
					})
				}
			})

		})
	})
}
