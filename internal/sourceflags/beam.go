package sourceflags

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo/ui"
)

const WipeDuration = 2 * time.Second

// Map an emitter on the visible segment from the top-right to bottom-left diagonal.
func onBeam(r ui.Rect, t, u float32) (float32, float32) {
	d := r.W - t*(r.W+r.H)
	lo, hi := max(0, d), min(r.W, r.H+d)
	x := lo + (hi-lo)*u
	return r.X + x, r.Y + x - d
}

func DrawBeam(p *ui.Painter, r ui.Rect, t float32, ink ui.Color) {
	drawBeam(p, r, t, ink, false)
}

func drawBeam(p *ui.Painter, r ui.Rect, t float32, ink ui.Color, phone bool) {
	x, y := onBeam(r, t, .5)
	length := r.W + r.H
	angle, tailAngle := float32(45), float32(-45)
	particles := sparks[:]
	if phone {
		x, y, length = r.X+r.W/2, r.Y+t*r.H, r.W
		angle, tailAngle = 0, 90
		particles = particles[:56]
	}
	intensity := smooth(t/.045) * smooth((1-t)/.065)
	light := ink.Mix(paper, .58)
	p.Transform(ui.Rotation(angle), x, y, func() {
		// The long soft edge trails the bright leading filament onto the revealed side.
		p.FillGradient(ui.Rect{X: x - length/2, Y: y - 38, W: length, H: 100}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ink.Alpha(0)}, {At: .30, Color: ink.Alpha(.20 * intensity)},
			{At: .38, Color: light.Alpha(.86 * intensity)}, {At: .45, Color: ink.Alpha(.30 * intensity)},
			{At: 1, Color: ink.Alpha(0)},
		}}, 0)
		p.Fill(ui.Rect{X: x - length/2, Y: y - 1.5, W: length, H: 3}, paper.Alpha(intensity), 0)
	})
	// Reconstruct each spark from its birth time, not from frame deltas. Skipped frames
	// and resizes never accumulate particles or change an existing spark's trajectory.
	for _, s := range particles {
		born := t - s.life*float32(math.Mod(float64(t/s.life+s.phase), 1))
		if born < 0 {
			continue
		}
		age := (t - born) / s.life
		var px, py float32
		if phone {
			// Fall more slowly than the horizontal edge so sparks stay in its wake.
			px = r.X + s.along*r.W
			py = r.Y + born*r.H + age*min(s.speed*.5, r.H*s.life*.75)
		} else {
			px, py = onBeam(r, born, s.along)
			px += age * (s.speed + s.drift)
			py += age * (s.drift - s.speed)
		}
		a := intensity * (1 - age*age)
		size := s.size * (1 - .54*age)
		if s.size > 1.7 {
			glow(p, px, py, size*4, ink.Alpha(.43*a))
			p.Transform(ui.Rotation(tailAngle), px, py, func() {
				tail := size * 7 * (1 - age)
				p.FillGradient(ui.Rect{X: px - tail, Y: py - size*.32, W: tail, H: size * .64}, ui.LinearGradient{Angle: 90, From: light.Alpha(0), To: light.Alpha(.78 * a)}, size*.32)
			})
		}
		p.Fill(circle(px, py, size), light.Mix(paper, s.phase).Alpha(a), size)
	}
}

type spark struct{ along, phase, life, size, speed, drift float32 }

var sparks = func() [168]spark {
	rng := rand.New(rand.NewPCG(147, 91))
	var pool [168]spark
	for i := range pool {
		pool[i] = spark{along: rng.Float32(), phase: rng.Float32(), life: .045 + .12*rng.Float32(), size: .65 + 2*rng.Float32(), speed: 20 + 90*rng.Float32(), drift: 100*rng.Float32() - 50}
	}
	return pool
}()

// BeamMask runs from top right to bottom left. Its projection (w-x+y)/(w+h)
// reaches t exactly on the line x-y = w-t*(w+h) used by onBeam.
func BeamMask(w, h, t float32, incoming bool) ui.LinearGradient {
	from, to := ui.Transparent, paper
	if incoming {
		from, to = to, from
	}
	edge := 1 / (w + h)
	return ui.LinearGradient{Angle: 225, From: from, To: to, Start: t - edge, End: t + edge}
}

// Draw the outgoing home only on the not-yet-revealed side of the beam.
func Reveal(c *ui.Context, old *ui.Bitmap, background, ink ui.Color, t float32) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	mask := BeamMask(w, h, t, false)
	ui.Box(c.Key("previous-home")).Absolute().Size(w, h).IgnoreInput(true).Background(background).MaskLinearGradient(mask).Children(func() { ui.Image(c, old).Fit(ui.FillBox).Size(w, h) })
	ui.Box(c.Key("beam")).Absolute().Size(w, h).IgnoreInput(true).Draw(func(p *ui.Painter, r ui.Rect) { DrawBeam(p, r, t, ink) })
}

// RevealPhone uses a flat, shrinking cover rather than a masked desktop capture.
func RevealPhone(c *ui.Context, background, ink ui.Color, t float32) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	ui.Box(c.Key("cover")).Absolute().Left(0).Bottom(0).Size(w, h*(1-t)).IgnoreInput(true).Background(background.Alpha(.94))
	ui.Box(c.Key("beam")).Absolute().Left(0).Top(0).Size(w, h).IgnoreInput(true).Draw(func(p *ui.Painter, r ui.Rect) { drawBeam(p, r, t, ink, true) })
}
