package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

type phoneSheetKey struct{ key string }

type phoneSheetMotion struct {
	offset                 ui.Point
	height                 float32
	shown, wanted, opening bool
}

// phoneSheet is a drawer rising over Now Playing: it starts closed, can be
// dragged between its detent and the foot, and leaves when it is let go past
// the closed stop. Its content is the app's.
func phoneSheet(e *skin.Env, p skin.PhoneSheet) {
	c := e.Context
	s := ui.Local(c.Root(), phoneSheetKey{p.Key}, func() phoneSheetMotion { return phoneSheetMotion{} })
	if !*p.Open && !s.shown {
		return
	}
	_, h := c.Size()
	height := h * .92
	closed, middle := ui.Point{Y: height}, ui.Point{Y: height - h*p.Detent}
	born := !s.shown
	if born {
		*s = phoneSheetMotion{offset: closed, height: height, shown: true}
		c.AnimationFrame()
	} else {
		if height != s.height && s.height > 0 {
			s.offset.Y *= height / s.height
		}
		s.height = height
		if s.wanted != *p.Open {
			s.wanted, s.opening = *p.Open, *p.Open
			s.offset = closed
			if *p.Open {
				s.offset = middle
			}
		}
	}
	_, _, bottom, _ := c.SafeArea()
	ui.Overlay(c, func() {
		back := ui.Box(c.Key(p.Key)).Absolute().Left(0).Top(0).Right(0).Bottom(0).Modal()
		if back.Clicked() || back.OverlayShortcut(0, ui.KeyEscape) {
			*p.Open = false
			c.AnimationFrame()
		}
		var panel ui.Element
		back.Children(func() {
			panel = ui.Column(c.Key(p.Key+"-panel")).Absolute().Left(0).Right(0).Bottom(0).Height(height).
				Background(p.Background).Radius(24, 24, 0, 0).Shadow(0, -2, 16, 0, ui.RGBA(0, 0, 0, .18)).
				Role(ui.RoleDialog).Label(p.Label)
			panel.Clicked() // Presses inside the panel stay there.
			// A press can catch the rising panel. Until it arrives, releasing
			// that press must not snap it back to the nearby closed stop.
			snap := ui.Nearest(ui.Point{}, middle, closed)
			if s.opening {
				snap = ui.Nearest(ui.Point{}, middle)
			} else if !s.wanted {
				snap = ui.Nearest(closed)
			}
			panel.Draggable(&s.offset, ui.DraggableOptions{Axis: ui.Vertical, Bounds: &ui.Rect{H: height}, Snap: snap})
			panel.Children(func() {
				ui.Box(c).Width(36).Height(5).Radius(2.5).Background(e.Tokens.Muted.Alpha(.35)).AlignSelf(ui.Center).Margin(8, 0, 4, 0)
				// Only the part of the panel above the window's foot shows at
				// this detent or drag offset. Lay the content out in that room:
				// a scroll sized to the whole panel stops with its lower rows
				// still under the foot of the window (#82). 17 is the grabber
				// with its margins above this column.
				shown := max(0, height-panel.DragOffset().Y-17)
				ui.Column(c).Fill().Height(shown).Padding(0, 0, bottom, 0).Children(func() { p.Content(c) })
			})
		})
		y := panel.DragOffset().Y
		back.Background(ui.RGBA(0, 0, 0, .36*max(0, min(1, 1-y/max(height, 1)))))
		if s.opening && y <= middle.Y+.5 && !panel.Dragging() {
			s.opening = false
		} else if s.wanted && !s.opening && s.offset == closed && !panel.Dragging() {
			s.wanted, *p.Open = false, false
		}
		if !born && !*p.Open && y >= height-.5 {
			s.shown = false
			c.AnimationFrame()
		}
	})
}
