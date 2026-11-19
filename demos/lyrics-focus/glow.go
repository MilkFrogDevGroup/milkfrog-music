package main

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Advance from actual elapsed active time. A slow frame must not slow the
// animation clock, and resuming after a pause must not jump ahead.
type glowState struct {
	drift  float64
	last   time.Time
	moving bool
}

func (f *glowState) tick(now time.Time, moving bool) float64 {
	if f.moving && !f.last.IsZero() {
		f.drift = f.at(now)
	}
	f.last, f.moving = now, moving
	return f.drift
}
func (f *glowState) at(now time.Time) float64 {
	if f.moving && !f.last.IsZero() {
		return f.drift + max(0, now.Sub(f.last).Seconds())
	}
	return f.drift
}

// Blur a translucent white disc once before entering the UI loop. A separable
// Gaussian has the same soft edge as a layer blur, without a screen-sized
// offscreen pass on every animation frame. The transparent margin is 3 sigma.
func blurredOrb() *ui.Bitmap {
	const n, sigma, radius = 192, 19.0, 57
	src, tmp, dst := make([]float64, n*n), make([]float64, n*n), make([]float64, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if math.Hypot(float64(x)-95.5, float64(y)-95.5) < 36 {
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
	return ui.NewBitmap(img)
}
func (a *demo) background(c *ui.Context, moving bool) {
	base, light := glowPalette(a.current().tint)
	moving = moving && !c.Preferences().ReduceMotion
	// Record the transition during builds too, so a resume doesn't count the
	// time for which the previous Draw callback was not running.
	a.glow.tick(c.Now(), moving)
	ui.Box(c.Key("glow-base")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Background(base)
	ui.Box(c.Key("glow-orbs")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		t := a.glow.at(p.Now())
		orb := func(x, y, size float64, tint ui.Color) {
			d := float32(size) * r.H
			p.ImageRegion(a.orb, ui.Rect{}, ui.Rect{X: r.X + float32(x)*r.W - d/2, Y: r.Y + float32(y)*r.H - d/2, W: d, H: d}, ui.ImageOptions{Tint: tint})
		}
		orb(.15+.45*math.Sin(t*.29), .20+.22*math.Cos(t*.23), 1.40, light.Alpha(.85))
		orb(.84+.36*math.Cos(t*.22+1.2), .48+.24*math.Sin(t*.28), 1.55, light.Alpha(.72))
		orb(.37+.48*math.Sin(t*.20+2.4), .77+.20*math.Cos(t*.31), 1.30, light.Alpha(.68))
		orb(.76+.36*math.Cos(t*.25), .82+.16*math.Sin(t*.21+1.7), 1.15, base.Alpha(.64))
		if moving {
			p.AnimationFrameRate(60)
		}
	})
}
func glowPalette(tint ui.Color) (ui.Color, ui.Color) {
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
