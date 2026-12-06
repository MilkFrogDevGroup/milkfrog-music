package skin

import "github.com/egoist/mygo/ui"

// Shape is how a skin treats the corners of a surface. Radius overrides the
// radius a part asks for; Cut replaces rounded corners with a straight
// chamfer, as a fraction of the shorter side. Cut wins when both are set.
type Shape struct {
	// Radius is the corner radius in DIPs. Zero keeps the part's own.
	Radius float32
	// Cut is the chamfer, from 0 to 0.5 of the shorter side. Zero keeps
	// rounded corners.
	Cut float32
}

// RadiusOr returns s.Radius when set, and fallback otherwise.
func (s Shape) RadiusOr(fallback float32) float32 {
	if s.Radius > 0 {
		return s.Radius
	}
	return fallback
}

// Corners returns the four corner radii, with a set Radius replacing every
// one and zero keeping each fallback.
func (s Shape) Corners(fallback [4]float32) [4]float32 {
	if s.Radius <= 0 {
		return fallback
	}
	return [4]float32{s.Radius, s.Radius, s.Radius, s.Radius}
}

// Path returns the chamfered outline of box, or nil when Cut is zero. The
// cut is clamped so opposite corners never cross.
func (s Shape) Path(box ui.Rect) *ui.Path {
	cut := s.Cut
	if cut <= 0 {
		return nil
	}
	if cut > 0.5 {
		cut = 0.5
	}
	d := cut * min(box.W, box.H)
	if d <= 0 {
		return nil
	}
	p := &ui.Path{}
	p.MoveTo(box.X+d, box.Y)
	p.LineTo(box.X+box.W-d, box.Y)
	p.LineTo(box.X+box.W, box.Y+d)
	p.LineTo(box.X+box.W, box.Y+box.H-d)
	p.LineTo(box.X+box.W-d, box.Y+box.H)
	p.LineTo(box.X+d, box.Y+box.H)
	p.LineTo(box.X, box.Y+box.H-d)
	p.LineTo(box.X, box.Y+d)
	p.Close()
	return p
}

// Fill paints box with c, using the chamfer when Cut is set and the rounded
// corners otherwise.
func (s Shape) Fill(p *ui.Painter, box ui.Rect, fallback [4]float32, c ui.Color) {
	if path := s.Path(box); path != nil {
		p.FillPath(path, c)
		return
	}
	p.FillRadii(box, s.Corners(fallback), c)
}
