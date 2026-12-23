package skin

import "math"

// WithOpacity returns the resolved palette with the page background and the
// sidebar translucent by bg and sidebar, each between 0 and 1. Only those
// two surfaces let anything through: panels, controls and text stay opaque.
// A value of 1 keeps the surface as it is.
func (p Tokens) WithOpacity(bg, sidebar float32) Tokens {
	p = p.Resolve()
	if bg < 1 {
		p.BG.A = opacityByte(bg)
		p.Roles.Surface = p.BG
	}
	if sidebar < 1 {
		p.Sidebar.A = opacityByte(sidebar)
		p.Roles.SurfaceVariant = p.Sidebar
	}
	return p
}

// OpaqueSurfaces returns the palette with every surface fully opaque, for a
// window without an alpha channel or a desktop that asks to reduce
// transparency. Text and controls are already opaque; the colour stays the
// same, only what shows through it goes.
func (p Tokens) OpaqueSurfaces() Tokens {
	p = p.Resolve()
	p.BG.A = 255
	p.Sidebar.A = 255
	p.Sheet.A = 255
	p.Roles.Surface = p.BG
	p.Roles.SurfaceVariant = p.Sidebar
	return p
}

func opacityByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(float64(v) * 255))
}
