package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

var (
	phoneEdgeFollow = ui.Animation{Duration: 16 * time.Millisecond, Ease: ui.Linear}
	phoneEdgeReturn = ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.CubicBezier(.16, .30, .26, 1)}
)

type phoneEdgePull struct {
	raw              float32 // distance beyond the scroll boundary, before resistance
	stopOutwardFling float32
}

// phoneElasticScroll leaves normal panning and fling to MyGo. Only the part
// of a live finger's drag beyond an edge uses our small, clipped rubber band.
// The result reports whether the pointer is still over the fixed viewport.
func phoneElasticScroll(c *ui.Context, key any, scroll *ui.ScrollState, content func()) bool {
	viewport := ui.Box(c.Key(key)).FillWidth().Grow(1).MinHeight(0).Clip()
	pull := ui.Local(viewport, "edge-pull", func() phoneEdgePull { return phoneEdgePull{} })
	// The mobile surface sends precise pan deltas and sends PointerLeave
	// on lift or cancellation. It doesn't expose raw contacts to Touches.
	_, _, over := viewport.PointerPosition()
	motionAllowed := !c.Preferences().ReduceMotion && c.WindowActive()
	if !over || !motionAllowed {
		pull.raw = 0
	}
	viewport.HandleInput(func(ev ui.InputEvent) bool {
		if !motionAllowed || ev.Kind != ui.InputScroll || !ev.Precise || ev.DY == 0 || scroll.MaxY <= 0 {
			return false
		}
		if ev.Momentum {
			// MyGo still calculates release velocity. Don't run its stretch
			// and our return in parallel for an outward fling at this edge.
			return pull.stopOutwardFling*ev.DY > 0 && (ev.DY < 0 && scroll.Y <= 0 || ev.DY > 0 && scroll.Y >= scroll.MaxY)
		}
		if scroll.Scrolling() || (pull.raw == 0 && max(ev.DX, -ev.DX) > max(ev.DY, -ev.DY)) {
			return false
		}
		// A packet can cross the edge in either direction. Consume just
		// the crossing packet so its remainder isn't dropped or stretched twice.
		y := scroll.Y + pull.raw + ev.DY
		bounded := max(0, min(scroll.MaxY, y))
		if y == bounded && pull.raw == 0 {
			pull.stopOutwardFling = 0
			return false
		}
		scroll.Y, pull.raw = bounded, y-bounded
		pull.stopOutwardFling = pull.raw
		return true
	})
	motion := phoneEdgeReturn
	if pull.raw != 0 {
		motion = phoneEdgeFollow
	}
	viewport.Children(func() {
		// Moving one clipped layer avoids scaling its text.
		ui.Column(c.Key("edge-content")).Fill().MinHeight(0).
			AnimatePose(ui.Pose{Y: -ui.Rubberband(pull.raw, 0, 0, 52)}, motion).Children(content)
	})
	return over
}
