package main

import (
	"milkfrog-music/internal/sourceflags"

	"time"

	"github.com/egoist/mygo/ui"
)

type transition struct {
	at   time.Time
	next int
}

// The mask and the light share x - y = t*(w+h) - h, including on window resize.
func (tr *transition) reveal(c *ui.Context, d *demo, w, h, t float32) {
	edge := 1 / (w + h)
	mask := ui.LinearGradient{Angle: 45, From: paper, To: ui.Transparent, Start: t - edge, End: t + edge}
	ui.Box(c.Key("incoming")).Absolute().Size(w, h).IgnoreInput(true).Cache().Background(bg).MaskLinearGradient(mask).Children(func() {
		d.page(c, tr.at, w, h, true)
	})
	ink := d.Sources[tr.next].Ink
	ui.Box(c.Key("beam")).Absolute().Size(w, h).IgnoreInput(true).Draw(func(p *ui.Painter, r ui.Rect) {
		sourceflags.DrawBeam(p, r, t, ink)
	})
}
