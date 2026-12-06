package skin

import (
	"math"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// Surface is a material a skin paints a box with: a backdrop blur, a fill
// over it, a grain, a border and shadows. Apply composes the parts an
// element owns; the material paints the parts a painter does.
//
// A skin declares what it can draw through Capabilities, and resolves it
// through Abilities. A Surface is the drawing itself: a skin that only
// gets Solid paints its fill without a blur.
type Surface struct {
	// Fill is painted over the blur, or in place of it when the platform
	// reduces transparency. A transparent Fill leaves the blur alone.
	Fill ui.Color
	// Blur is the backdrop blur, in DIPs. Zero paints no blur.
	Blur float32
	// Mask, with Blur, fades the blur along a gradient, as glass.Blur does.
	Mask *ui.LinearGradient
	// Grain is how much a deterministic grain shows, from 0 to 1. The
	// grain is drawn over Fill, inside the surface's corners.
	Grain float32
	// GrainColor is the grain's colour; transparent uses black in light
	// mode and white in dark mode, at a low alpha.
	GrainColor ui.Color
	// Border and BorderWidth draw a border inside the box.
	Border      ui.Color
	BorderWidth float32
	// Shadow is cast outside the box.
	Shadow Shadow
	// Inner is cast inside the box.
	Inner Shadow
}

// Shadow is a box shadow on a Surface, as Element.Shadow and
// Element.InsetShadow take it.
type Shadow struct {
	Color        ui.Color
	X, Y         float32
	Blur, Spread float32
}

// PaintMaterial paints the surface's blur and fill over box, rounded by
// radii, in place of the element's background.
func (s Surface) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	if s.Blur > 0 {
		glass.Blur{Radius: s.Blur, Mask: s.Mask}.PaintMaterial(p, box, radii)
	}
	if s.Fill.A > 0 {
		p.FillRadii(box, radii, s.Fill)
	}
	if s.Grain > 0 {
		s.paintGrain(p, box, radii)
	}
}

// Apply paints s on el and returns el, with the border and shadows an
// element owns. The element's own Radius shapes the material, the grain
// and the border; set it before Apply.
func (s Surface) Apply(el ui.Element) ui.Element {
	el = el.Material(s)
	if s.BorderWidth > 0 && s.Border.A > 0 {
		el = el.Border(s.BorderWidth, s.Border)
	}
	if s.Shadow.Color.A > 0 && (s.Shadow.Blur > 0 || s.Shadow.Spread > 0 || s.Shadow.X != 0 || s.Shadow.Y != 0) {
		el = el.Shadow(s.Shadow.X, s.Shadow.Y, s.Shadow.Blur, s.Shadow.Spread, s.Shadow.Color)
	}
	if s.Inner.Color.A > 0 && (s.Inner.Blur > 0 || s.Inner.Spread > 0 || s.Inner.X != 0 || s.Inner.Y != 0) {
		el = el.InsetShadow(s.Inner.X, s.Inner.Y, s.Inner.Blur, s.Inner.Spread, s.Inner.Color)
	}
	return el
}

// paintGrain draws a stable pattern of dots over box, a step apart, so
// that two frames of the same surface have the same grain.
func (s Surface) paintGrain(p *ui.Painter, box ui.Rect, radii [4]float32) {
	c := s.GrainColor
	if c.A == 0 {
		if p.Theme().Dark {
			c = ui.RGBA(255, 255, 255, 0.06)
		} else {
			c = ui.RGBA(0, 0, 0, 0.045)
		}
	}
	c = c.Alpha(float32(c.A) / 255 * s.Grain)
	radius := radii[0]
	for i := 1; i < 4; i++ {
		if radii[i] != radius {
			radius = 0
			break
		}
	}
	p.Clip(box, radius, func() {
		for y := box.Y; y < box.Y+box.H; y += grainStep {
			for x := box.X; x < box.X+box.W; x += grainStep {
				if grainHash(x, y)%100 >= grainPercent {
					continue
				}
				p.Fill(ui.Rect{X: x, Y: y, W: 1, H: 1}, c, 0)
			}
		}
	})
}

// grainStep and grainPercent are how far apart the grain's dots are and
// how many cells in a hundred carry one: about one dot per 70 square DIPs.
const (
	grainStep    = 4
	grainPercent = 18
)

// grainHash returns a stable number for a point, so grain does not move
// between frames.
func grainHash(x, y float32) uint32 {
	h := uint32(int32(math.Floor(float64(x))))*374761393 + uint32(int32(math.Floor(float64(y))))*668265263
	h = (h ^ (h >> 13)) * 1274126177
	return h ^ (h >> 16)
}
