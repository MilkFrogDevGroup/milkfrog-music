package main

import (
	"image"
	"image/color"
	"math"

	"github.com/egoist/mygo/ui"
)

var (
	bg    = ui.Hex("#15140f")
	gold  = ui.Hex("#ffda68")
	paper = ui.Hex("#fff9e9")
	muted = ui.Hex("#b4aa93")
	black = ui.Hex("#090907")
)

const bannerW, bannerH = 206, 492

func circle(x, y, r float32) ui.Rect { return ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r} }
func glow(p *ui.Painter, x, y, r float32, ink ui.Color) {
	p.FillRadialGradient(circle(x, y, r), ui.RadialGradient{Radius: r, Stops: []ui.GradientStop{{Color: ink}, {Color: ink.Alpha(0), At: 1}}}, r)
}
func frog(p *ui.Painter, r ui.Rect) {
	p.Fill(r, gold, r.H/2)
	for _, dx := range []float32{.36, .64} {
		p.Fill(ui.Rect{X: r.X + r.W*dx - 1.9, Y: r.Y + r.H*.28, W: 3.8, H: r.H * .39}, bg, 2)
	}
}

// One quadrant at 2x covers all four sides of the vinyl. Reuse this across
// sources instead of shading 62 overlapping disc-sized strokes on first reveal.
var grooves = func() *ui.Bitmap {
	const size = 552
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			dx, dy := float64(x)+.5, float64(y)+.5
			r := math.Sqrt(dx*dx+dy*dy) / 2
			i := int(math.Round((r - 94) / 3))
			if i < 0 || i >= 62 {
				continue
			}
			coverage := min(1, max(0, (.70-math.Abs(r-float64(94+3*i)))*2))
			img.SetNRGBA(x, y, color.NRGBA{255, 249, 233, uint8(coverage * 14 * (1 + float64(i%9)/9))})
		}
	}
	return ui.NewBitmap(img)
}()

func home(c *ui.Context, src source, veil float32) {
	ui.Box(c.Key("record")).Absolute().Size(1120, 720).Clip().IgnoreInput(true).Opacity(1-veil).Scale(1-.06*veil, 1-.06*veil).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+827, r.Y+374
		glow(p, x, y, 490, src.Ink.Alpha(.20))
		p.FillConicGradient(circle(x, y, 275), ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
			{Color: black}, {Color: paper.Mix(black, .74), At: .12}, {Color: black, At: .24}, {Color: bg, At: .42}, {Color: black, At: .5}, {Color: paper.Mix(black, .80), At: .62}, {Color: black, At: .74}, {Color: black, At: 1},
		}}, 275)
		for i := range 4 {
			dst := ui.Rect{X: x - 276*float32(i&1), Y: y - 276*float32(i>>1), W: 276, H: 276}
			p.ImageRegion(grooves, ui.Rect{}, dst, ui.ImageOptions{FlipX: i&1 != 0, FlipY: i >= 2})
		}
		p.Fill(circle(x, y, 90), src.Ink, 90)
		p.Stroke(circle(x, y, 80), black.Alpha(.45), 80, 1)
		p.Fill(circle(x, y, 17), black, 17)
		p.Fill(circle(x, y, 6), paper, 6)
		frog(p, ui.Rect{X: x - 19, Y: y - 60, W: 38, H: 26})
		for i := 0; i < 90; i++ {
			u := float64(i)
			h := float32(3 + math.Abs(31*math.Sin(u*.109)*math.Cos(u*.57)*math.Cos(u*.023)))
			p.Fill(ui.Rect{X: r.X + 88 + float32(i)*4.1, Y: r.Y + 510 - h, W: 2, H: 2 * h}, gold.Alpha(.7), 1)
		}
	}).Children(func() {
		for _, item := range []struct {
			txt     string
			y, size float32
			weight  int
			color   ui.Color
		}{
			{"M I L K F R O G     /     M U S I C", 221, 13, 600, gold},
			{src.Name, 273, 58, 700, paper},
			{"点击右上角的图标，切换音源", 380, 18, 400, muted},
		} {
			ui.Text(c, item.txt).Absolute().Left(88).Top(item.y).FontSize(item.size).FontWeight(item.weight).TextColor(item.color).SingleLine()
		}
	})
}
