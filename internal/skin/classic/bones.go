package classic

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// bones stand in for what is loading: gray blocks in its shape, over which a
// lighter band sweeps, all the blocks of a view in step. This is the skin's
// copy of what the app draws on its pages, over Now Playing's backdrop.
type bones struct {
	base, sheen ui.Color
	span        float32
	still       bool
}

const (
	bonesPeriod = 1600 * time.Millisecond
	bonesSweep  = 1100 * time.Millisecond
	bonesBand   = 260
)

func newBones(c *ui.Context) bones {
	b := bones{base: white.Alpha(0.1), sheen: white.Alpha(0.2)}
	b.span, _ = c.Size()
	b.still = c.Preferences().ReduceMotion
	return b
}

func (b bones) paint(p *ui.Painter, r ui.Rect, radius float32) {
	if b.still || r.W <= 0 {
		p.Fill(r, b.base, radius)
		return
	}
	at := time.Duration(p.Now().UnixNano() % int64(bonesPeriod))
	if at >= bonesSweep {
		p.Fill(r, b.base, radius)
		p.After(bonesPeriod - at)
		return
	}
	p.AnimationFrameRate(60)
	t := float32(at) / float32(bonesSweep)
	x := -bonesBand/2 + t*(b.span+bonesBand)
	if x+bonesBand/2 < r.X || x-bonesBand/2 > r.X+r.W {
		p.Fill(r, b.base, radius)
		return
	}
	along := func(x float32) float32 { return (x - r.X) / r.W }
	p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: b.base, At: along(x - bonesBand/2)},
		{Color: b.sheen, At: along(x)},
		{Color: b.base, At: along(x + bonesBand/2)},
	}}, radius)
}

func (b bones) bone(c *ui.Context, radius float32) ui.Element {
	return ui.Box(c).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { b.paint(p, r, radius) })
}

func (b bones) text(c *ui.Context, size, lineHeight float32) ui.Element {
	return ui.Box(c).Shrink(0).Height(size * lineHeight).Draw(func(p *ui.Painter, r ui.Rect) {
		h := size * 0.78
		b.paint(p, ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}, h*0.32)
	})
}

var boneWidths = [...]float32{62, 44, 78, 53, 70, 38, 66, 49, 82, 57, 41, 73}

func boneWidth(i int) float32 { return boneWidths[i%len(boneWidths)] }
