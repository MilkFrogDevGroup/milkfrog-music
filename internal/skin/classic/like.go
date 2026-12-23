package classic

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// heart turns a scene's like into the style's.
func heart(l scene.Like) skin.Like {
	return skin.Like{On: l.On, Enabled: l.Enabled, Toggle: l.Toggle}
}

// likeHeart is the heart of a song or an episode: the app's round icon
// button, which swells on its spring and throws a burst of confetti when the
// like lands.
func likeHeart(e *skin.Env, l skin.Like) ui.Element {
	size := l.Size
	if size <= 0 {
		size = 15
	}
	icon, color, label := skin.IconHeart, l.Color, "喜欢"
	if color == (ui.Color{}) {
		color = e.Tokens.Muted
	}
	if l.On {
		icon, label = skin.IconHeartFill, "取消喜欢"
		color = l.OnColor
		if color == (ui.Color{}) {
			// A liked heart stays red whatever the skin's accent is.
			color = heartRed
		}
	}
	if l.Toggle.Error != "" {
		color = e.Tokens.Danger
	}
	// The burst goes on a wrapper, which the heart's pop does not scale.
	wrap := ui.Box(e.Context.Key("like")).Center()
	var b ui.Element
	wrap.Children(func() {
		b = ui.ButtonBase(e.Context).Size(size+16, size+16).Center().Radius(999).Label(label).TextColor(color)
		bg := ui.Transparent
		if b.Hovered() {
			bg = ui.RGBA(128, 128, 128, 0.14)
		}
		b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
		pose := ui.Pose{}
		if b.Pressed() {
			pose.Scale = 0.88
		}
		b.AnimatePose(pose, ui.Snappy)
		b.Children(func() { ui.Icon(e.Context, e.Icon(icon)).Size(size, size) })
	})
	if l.Toggle.Pending {
		// The app is still asking: the heart stays pressable, but says so.
		b.Opacity(0.55)
	}
	scale := b.AnimateTo("pop", 1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	b.Scale(scale, scale)
	burst := ui.Local(wrap, "burst", func() time.Time { return time.Time{} })
	if b.Clicked() {
		switch {
		case !l.Enabled:
		case l.On:
			b.Jump("pop", 0.8)
		default:
			b.Jump("pop", 0.2)
			*burst = e.Context.Now()
		}
		e.Do(l.Toggle.Action)
	}
	if !burst.IsZero() {
		start, accent := *burst, heartRed
		wrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if drawBurst(p, r, size, p.Now().Sub(start), accent) {
				p.AnimationFrame()
			}
		})
	}
	return wrap
}

// heartRed is the filled heart's colour under every skin; the confetti and
// ring burst around it in burstColors.
var heartRed = ui.Hex("#ff4d6d")

// burstColors are the confetti's colors, around the heart's red.
var burstColors = []ui.Color{
	ui.Hex("#ff4d6d"), ui.Hex("#ff9f1c"), ui.Hex("#ffd166"),
	ui.Hex("#c77dff"), ui.Hex("#4cc9f0"), ui.Hex("#ff70a6"),
}

const burstTime = 750 * time.Millisecond

// drawBurst draws the burst of a heart of size in r, at elapsed since the
// like, and reports whether it goes on.
func drawBurst(p *ui.Painter, r ui.Rect, size float32, elapsed time.Duration, accent ui.Color) bool {
	t := float32(elapsed) / float32(burstTime)
	if t >= 1 || t < 0 {
		return false
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) } // ease out

	// The ring swells from the heart and thins away, in the first half.
	if rt := t * 2; rt < 1 {
		radius := size * (0.35 + 0.65*out(rt))
		width := size * 0.22 * (1 - rt)
		ring := (&ui.Path{}).Circle(cx, cy, radius)
		p.StrokePath(ring, width, accent.Alpha(0.9*(1-rt)))
	}

	// Two rings of confetti fly out, slowing, shrinking and fading; the
	// inner one a little behind and turned, as if thrown at once.
	for ring := range 2 {
		lag := float32(ring) * 0.08
		pt := (t - 0.12 - lag) / (0.88 - lag)
		if pt <= 0 {
			continue
		}
		pt = min(pt, 1)
		const n = 7
		dist := size * (0.55 + (1.15-0.25*float32(ring))*out(pt))
		dot := size * (0.16 - 0.04*float32(ring)) * (1 - pt*pt)
		alpha := 1 - pt*pt
		for i := range n {
			angle := (float64(i)/n + float64(ring)*0.5/n - 0.25) * 2 * math.Pi
			x := cx + dist*float32(math.Cos(angle))
			y := cy + dist*float32(math.Sin(angle))
			color := burstColors[(i+ring*3)%len(burstColors)].Alpha(alpha)
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, color, dot)
		}
	}
	return true
}
