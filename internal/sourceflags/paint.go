package sourceflags

import (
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

func Backdrop(p *ui.Painter, r ui.Rect) {
	x, y := r.X, r.Y+101
	glow(p, x+560, y, 560, gold.Alpha(.105))
	for _, dx := range []float32{445, 675} {
		for i := 0; i < 9; i++ {
			height := float32(3 + 16*math.Pow(math.Sin(float64(i)*1.24), 2))
			p.Fill(ui.Rect{X: x + dx + float32(i-4)*5, Y: r.Y + 638 - height/2, W: 2, H: height}, gold.Alpha(.65), 1)
		}
	}
}

func flagEdge(ink ui.Color, focus float32, current bool) ui.Color {
	edge := paper.Alpha(.25)
	if current {
		edge = gold.Alpha(.87)
	}
	return edge.Mix(ink.Mix(paper, .42), focus)
}

func paintFabric(p *ui.Painter, r ui.Rect, ink ui.Color, focus float32, current bool) {
	x, y, w, h := r.X, r.Y, r.W, r.H
	cx := x + w/2
	edge := flagEdge(ink, focus, current)
	// Both outlines run offscreen at the top and follow the swallowtail below.
	fabric := func(inset float32) *ui.Path {
		return new(ui.Path).MoveTo(x+inset, y+inset).LineTo(x+w-inset, y+inset).LineTo(x+w-inset, y+h-inset*1.5).LineTo(cx, y+h-48-inset).LineTo(x+inset, y+h-inset*1.5).Close()
	}
	cloth := fabric(0)
	// Long gradient paths may be tiled when the glyph atlas fills. At fractional scale
	// their shared edges can show through. Clip two continuous fills with one silhouette.
	p.ClipPath(cloth, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.Hex("#27251f").Mix(ink.Mix(black, .52), focus)},
			{Color: ui.Hex("#38352e").Mix(ink.Mix(black, .08), focus), At: .40},
			{Color: ui.Hex("#211f1b").Mix(ink.Mix(black, .65), focus), At: .83},
			{Color: ui.Hex("#302c26").Mix(ink.Mix(black, .38), focus), At: 1},
		}}, 0)
		p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: black.Alpha(.33)}, {Color: paper.Alpha(.055), At: .07}, {Color: black.Alpha(.12), At: .21}, {Color: paper.Alpha(.028), At: .42}, {Color: black.Alpha(.08), At: .78}, {Color: paper.Alpha(.06), At: .94}, {Color: black.Alpha(.32), At: 1},
		}}, 0)
	})
	p.StrokePath(cloth, 1.3, edge)
	p.StrokePath(fabric(8), .9, edge.Alpha(.64))
}

func paintFlag(p *ui.Painter, r ui.Rect, ink ui.Color, focus, orbit, age float32, current bool) {
	body := r.Y + r.H - bannerH
	cx, cy := r.X+r.W/2, body+201
	edge := flagEdge(ink, focus, current)
	highlight := ink.Mix(paper, .42)
	for _, side := range []float32{-1, 1} {
		p.Fill(ui.Rect{X: cx + side*43 - 17, Y: body + 55, W: 34, H: 1}, edge, 0)
	}
	if focus > 0 {
		glow(p, cx, cy, 98, highlight.Alpha(.4*focus))
	}
	if orbit > 0 {
		// Do not let incoming sectors cross the gutters or the neighbouring flags.
		p.Clip(ui.Rect{X: r.X + 9, Y: cy - 135, W: r.W - 18, H: 250}, 0, func() {
			ring(p, cx, cy, 0, age, orbit, paper.Alpha(.76+.19*focus))
			ring(p, cx, cy, 1, age, orbit, paper.Mix(highlight, .34).Alpha(.61+.20*focus))
		})
	}
	p.Fill(circle(cx, cy, 44), bg, 44)
	p.Stroke(circle(cx, cy, 44), edge, 44, 1.5)
	if current {
		p.Fill(ui.Rect{X: cx - 36, Y: body + 399, W: 72, H: 26}, black.Alpha(.53), 13)
		p.Stroke(ui.Rect{X: cx - 36, Y: body + 399, W: 72, H: 26}, gold.Alpha(.53), 13, 1)
	} else {
		p.FillPath(new(ui.Path).MoveTo(cx, body+402).LineTo(cx+6, body+411).LineTo(cx, body+420).LineTo(cx-6, body+411).Close(), edge)
	}
}

// The arcs fly in on six separate bearings, alternating between the two
// rings. Each keeps its own offset until it docks; only then is its motion
// exactly the steady rotation of the assembled ring.
func sectorPose(layer, part int, age, orbit float32) (dx, dy, turn, scale float32) {
	start := [...]float32{0, 59, 172}[part]
	span := sectorSpan[part]
	base, speed := float32(-32), float32(360.0/14)
	if layer == 1 {
		base, speed = 56, -360.0/20
	}
	turn = base + start + age*speed
	if orbit >= 1 {
		return 0, 0, turn, 1
	}
	index := 2*part + layer
	delay := float32(index*5%6) * .022
	left := 1 - clamp((orbit-delay)/.89)
	bearing := float32(120*part + 60*layer - 30)
	// The upper and lower sectors travel farther than those at the sides.
	// Come in quickly beyond the cloth, then brake before reaching the logo.
	distance := float32(148)
	if index == 2 || index == 5 {
		distance += 212 * left * left * left * left
	}
	distance *= left * (.40 + .60*left)
	sin, cos := math.Sincos(float64(bearing) * math.Pi / 180)
	// Twist relative to the initial pose, not a wrapped clock angle: reversing
	// a hover after a long spin must never flip the arc across the logo.
	turn += (bearing - span/2 - base - start) * left
	return distance * float32(cos), distance * float32(sin), turn, 1 - .56*left
}

var sectorSpan = [...]float32{36, 90, 165}

// Keep path coordinates fixed in local space: only the GPU transform moves.
// Changing the dash phase or path origin every frame churns the mask atlas.
func ring(p *ui.Painter, x, y float32, layer int, age, orbit float32, ink ui.Color) {
	radius, width := [...]float32{58, 76}[layer], [...]float32{6, 5}[layer]
	var path ui.Path
	for i, span := range sectorSpan {
		dx, dy, turn, scale := sectorPose(layer, i, age, orbit)
		path.Reset().Circle(0, 0, radius).Cap(ui.ButtCap).Trim(0, span/360)
		pose := ui.Scaling(scale, scale).Then(ui.Rotation(turn)).Then(ui.Translation(x+dx, y+dy))
		p.Transform(pose, 0, 0, func() { p.StrokePath(&path, width, ink) })
	}
}
