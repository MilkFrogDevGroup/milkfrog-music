// Package artcolor adjusts artwork-derived colors without changing their hue.
package artcolor

import (
	"github.com/egoist/mygo/ui"
	"math"
)

// sRGB transfer functions and OKLab matrices follow CSS Color 4:
// https://www.w3.org/TR/css-color-4/#color-conversion-code
func colorOKLab(c ui.Color) (l, a, b float64) {
	decode := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= .04045 {
			return s / 12.92
		}
		return math.Pow((s+.055)/1.055, 2.4)
	}
	r, g, bl := decode(c.R), decode(c.G), decode(c.B)
	x := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*bl)
	y := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*bl)
	z := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*bl)
	return .2104542553*x + .793617785*y - .0040720468*z,
		1.9779984951*x - 2.428592205*y + .4505937099*z,
		.0259040371*x + .7827717662*y - .808675766*z
}
func labLinearRGB(l, a, b float64) (r, g, bl float64) {
	x := l + .3963377774*a + .2158037573*b
	y := l - .1055613458*a - .0638541728*b
	z := l - .0894841775*a - 1.291485548*b
	x, y, z = x*x*x, y*y*y, z*z*z
	return 4.0767416621*x - 3.3077115913*y + .2309699292*z,
		-1.2684380046*x + 2.6097574011*y - .3413193965*z,
		-.0041960863*x - .7034186147*y + 1.707614701*z
}

// ClampLightness confines perceptual OKLab lightness to [low, high], preserving
// alpha and hue. Out-of-gamut colors lose only as much chroma as necessary.
// Callers must provide 0 <= low <= high <= 1.
func ClampLightness(c ui.Color, low, high float64) ui.Color {
	l, a, b := colorOKLab(c)
	if l >= low && l <= high {
		return c
	}
	l = max(low, min(high, l))
	// Numerical noise in neutral colors must not invent a hue.
	if math.Hypot(a, b) < .00001 {
		a, b = 0, 0
	}
	inGamut := func(scale float64) bool {
		r, g, bl := labLinearRGB(l, a*scale, b*scale)
		return r >= 0 && r <= 1 && g >= 0 && g <= 1 && bl >= 0 && bl <= 1
	}
	scale := 1.0
	if !inGamut(scale) {
		lo, hi := 0.0, 1.0
		for range 24 {
			mid := (lo + hi) / 2
			if inGamut(mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
		scale = lo
	}
	r, g, bl := labLinearRGB(l, a*scale, b*scale)
	encode := func(v float64) uint8 {
		if v <= .0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - .055
		}
		// Only guard floating-point/byte rounding; gamut was handled in OKLCH.
		return uint8(math.Round(max(0, min(1, v)) * 255))
	}
	out := ui.RGB(encode(r), encode(g), encode(bl))
	out.A = c.A
	return out
}
