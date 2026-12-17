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

// Reveal the incoming page on the swept side of the same beam as the desktop picker.
func (tr *transition) reveal(c *ui.Context, d *demo, w, h, t float32) {
	mask := sourceflags.BeamMask(w, h, t, true)
	ui.Box(c.Key("incoming")).Absolute().Size(w, h).IgnoreInput(true).Cache().Background(bg).MaskLinearGradient(mask).Children(func() {
		d.page(c, tr.at, w, h, true)
	})
	ink := d.Sources[tr.next].Ink
	ui.Box(c.Key("beam")).Absolute().Size(w, h).IgnoreInput(true).Draw(func(p *ui.Painter, r ui.Rect) {
		sourceflags.DrawBeam(p, r, t, ink)
	})
}
