package app

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Advance from actual elapsed active time. A slow frame must not slow the
// animation clock, and resuming after a pause must not jump ahead.
type phoneGlowState struct {
	drift  float64
	last   time.Time
	moving bool
	still  struct {
		aspect float32
		t      float64
		tint   ui.Color
		image  *ui.Bitmap
	}
}

func (f *phoneGlowState) tick(now time.Time, moving bool) float64 {
	if f.moving && !f.last.IsZero() {
		f.drift = f.at(now)
	}
	f.last, f.moving = now, moving
	return f.drift
}
func (f *phoneGlowState) at(now time.Time) float64 {
	if f.moving && !f.last.IsZero() {
		return f.drift + max(0, now.Sub(f.last).Seconds())
	}
	return f.drift
}

// Blur a translucent white disc once before entering the UI loop. A separable
// Gaussian has the same soft edge as a layer blur, without a screen-sized
// offscreen pass on every animation frame. The transparent margin is 3 sigma.
const phoneOrbSize = 96

func phoneBlurredOrb() *image.NRGBA {
	const n, sigma, radius = phoneOrbSize, 9.5, 29
	src, tmp, dst := make([]float64, n*n), make([]float64, n*n), make([]float64, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if math.Hypot(float64(x)-47.5, float64(y)-47.5) < 18 {
				src[y*n+x] = 1
			}
		}
	}
	kernel := make([]float64, 2*radius+1)
	sum := 0.0
	for i := -radius; i <= radius; i++ {
		v := math.Exp(-float64(i*i) / (2 * sigma * sigma))
		kernel[i+radius] = v
		sum += v
	}
	for i := range kernel {
		kernel[i] /= sum
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			for i := -radius; i <= radius; i++ {
				if xx := x + i; xx >= 0 && xx < n {
					tmp[y*n+x] += src[y*n+xx] * kernel[i+radius]
				}
			}
		}
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			for i := -radius; i <= radius; i++ {
				if yy := y + i; yy >= 0 && yy < n {
					dst[y*n+x] += tmp[yy*n+x] * kernel[i+radius]
				}
			}
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, uint8(math.Round(dst[y*n+x] * 255))})
		}
	}
	return img
}

var phoneOrbMask = phoneBlurredOrb()
var phoneOrbSprite = ui.NewBitmap(phoneOrbMask)

type phoneGlowOrb struct {
	x, y, size float64
	color      ui.Color
}

func phoneGlowOrbs(t float64, base, light ui.Color) [4]phoneGlowOrb {
	return [4]phoneGlowOrb{
		{.15 + .45*math.Sin(t*.29), .20 + .22*math.Cos(t*.23), 1.40, light.Alpha(.85)},
		{.84 + .36*math.Cos(t*.22+1.2), .48 + .24*math.Sin(t*.28), 1.55, light.Alpha(.72)},
		{.37 + .48*math.Sin(t*.20+2.4), .77 + .20*math.Cos(t*.31), 1.30, light.Alpha(.68)},
		{.76 + .36*math.Cos(t*.25), .82 + .16*math.Sin(t*.21+1.7), 1.15, base.Alpha(.64)},
	}
}

// A frozen glow is the same composition, but painted as one opaque image
// instead of blending four large textures on every frame of the slide.
// It is deliberately small: the blurred field has no fine detail to cache.
func (g *phoneGlowState) stillImage(aspect float32, t float64, tint, base, light ui.Color) *ui.Bitmap {
	s := &g.still
	if s.image != nil && s.aspect == aspect && s.t == t && s.tint == tint {
		return s.image
	}
	const h = 96
	w := int(math.Round(float64(h * max(.25, min(2, aspect)))))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	orbs := phoneGlowOrbs(t, base, light)
	for y := range h {
		for x := range w {
			c := base
			for _, orb := range orbs {
				// Match ImageRegion's square sprite in screen coordinates.
				u := .5 + ((float64(x)+.5)/float64(w)-orb.x)*float64(aspect)/orb.size
				v := .5 + ((float64(y)+.5)/h-orb.y)/orb.size
				if u < 0 || u >= 1 || v < 0 || v >= 1 {
					continue
				}
				mask := phoneOrbMask.NRGBAAt(int(u*phoneOrbSize), int(v*phoneOrbSize)).A
				if mask != 0 {
					ink := orb.color
					ink.A = uint8((uint16(ink.A)*uint16(mask) + 127) / 255)
					c = ink.Over(c)
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{c.R, c.G, c.B, 255})
		}
	}
	s.aspect, s.t, s.tint, s.image = aspect, t, tint, ui.NewBitmap(img)
	return s.image
}

func (g *phoneGlowState) background(c *ui.Context, tint ui.Color, moving bool) {
	base, light := phoneGlowPalette(tint)
	moving = moving && !c.Preferences().ReduceMotion
	// Record the transition during builds too, so a resume doesn't count the
	// time for which the previous Draw callback was not running.
	t := g.tick(c.Now(), moving)
	w, h := c.Size()
	field := func(e ui.Element) ui.Element {
		return e.Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough()
	}
	if !moving && w > 0 && h > 0 {
		field(ui.Image(c.Key("glow-still"), g.stillImage(w/h, t, tint, base, light))).Fit(ui.FillBox)
		return
	}
	field(ui.Box(c.Key("glow-base"))).Background(base)
	field(ui.Box(c.Key("glow-orbs"))).Draw(func(p *ui.Painter, r ui.Rect) {
		for _, orb := range phoneGlowOrbs(g.at(p.Now()), base, light) {
			d := float32(orb.size) * r.H
			p.ImageRegion(phoneOrbSprite, ui.Rect{}, ui.Rect{X: r.X + float32(orb.x)*r.W - d/2, Y: r.Y + float32(orb.y)*r.H - d/2, W: d, H: d}, ui.ImageOptions{Tint: orb.color})
		}
		if moving {
			// Slow drift need not set the frame rate for gestures or lyrics.
			p.AnimationFrameRate(24)
		}
	})
}
func phoneGlowPalette(tint ui.Color) (ui.Color, ui.Color) {
	hi := float32(max(tint.R, tint.G, tint.B))
	lo := float32(min(tint.R, tint.G, tint.B))
	if hi-lo < 12 {
		return ui.RGB(87, 91, 109), ui.RGB(183, 189, 209)
	}
	normalize := func(value, saturation float32) ui.Color {
		channel := func(v uint8) uint8 {
			return uint8((value*(1-saturation) + value*saturation*(float32(v)-lo)/(hi-lo)) * 255)
		}
		return ui.RGB(channel(tint.R), channel(tint.G), channel(tint.B))
	}
	return normalize(.57, .40), normalize(.94, .26)
}
