package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/artcolor"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/skin"
	"milkfrog-music/resources"
)

const phoneMiniEmission = .16

type phoneMiniState struct {
	clock phoneMiniClock
	track int64
}

func (s *phoneMiniState) tick(now time.Time, track int64, moving bool) {
	s.track = track // Only seeds the particles; rotation is independent of the song.
	s.clock.tick(now, moving)
}

// A simple play/pause clock, unrelated to playback position or track changes.
// Only switch transitions update the anchor; paints read elapsed time directly.
type phoneMiniClock struct {
	elapsed float64
	since   time.Time
	moving  bool
}

func (s *phoneMiniClock) tick(now time.Time, moving bool) {
	if s.moving == moving {
		return
	}
	s.elapsed = s.at(now)
	s.since, s.moving = now, moving
}

func (s phoneMiniClock) at(now time.Time) float64 {
	if s.moving {
		return s.elapsed + max(0, now.Sub(s.since).Seconds())
	}
	return s.elapsed
}

// Tick even when the underlying phone page is unmounted, so a closed player
// resumes at its old angle rather than counting time spent hidden behind it.
func (a *app) tickPhoneMini(c *ui.Context, visible bool) {
	_, _, bottom, _ := c.SafeArea()
	tr := a.pl.Current()
	var id int64
	if tr != nil {
		id = tr.ID
	}
	moving := visible && tr != nil && a.pl.Playing() && !a.pl.Loading() &&
		bottom < keyboardTakes && !a.login.open && !a.miniQueueSheet && !a.queueSheet && !a.commentsSheet &&
		c.WindowActive() && !c.Preferences().ReduceMotion
	a.phoneMini.tick(c.Now(), id, moving)
}

type phoneMiniParticle struct {
	x, y, size, angle, progress, alpha float32
}

// A serial fixes each particle's direction and lifetime for all paints. Only
// the last seven emissions can be alive, with at most ten DIPs of travel.
func phoneMiniParticleAt(track, serial int64, seconds float64) (phoneMiniParticle, bool) {
	if serial < 0 {
		return phoneMiniParticle{}, false
	}
	state := uint64(track)*0x9e3779b97f4a7c15 + uint64(serial+1)*0xbf58476d1ce4e5b9
	rnd := func() float64 {
		state ^= state >> 12
		state ^= state << 25
		state ^= state >> 27
		return float64((state*2685821657736338717)>>11) / (1 << 53)
	}
	age := seconds - float64(serial)*phoneMiniEmission
	life, direction, distance := .65+.3*rnd(), rnd()*2*math.Pi, 5+5*rnd()
	if age < 0 || age >= life {
		return phoneMiniParticle{}, false
	}
	u := age / life
	radius := 22 + distance*u*(2-u)
	return phoneMiniParticle{
		x: float32(math.Cos(direction) * radius), y: float32(math.Sin(direction) * radius),
		size: float32(28 + 8*rnd()), angle: float32(rnd() * 360), progress: float32(u),
		alpha: float32(min(1, age/.08) * (1 - u) * .95),
	}, true
}

func (a *app) phoneMiniCover(c *ui.Context, url string) ui.Element {
	tok := a.palette(c)
	art := a.art.get(netease.Sized(url, 120), false)
	bmp := bitmap(art)
	tint := phoneMiniParticleTint(art, tok)
	atlas := resources.GlowAtlas()
	// Capture a scalar snapshot, not an Element or a mutable simulation. Paint
	// can run repeatedly without spawning particles or advancing their state.
	clock, track := a.phoneMini.clock, a.phoneMini.track
	b := ui.Box(c).Size(58, 58).Shrink(0).Center()
	b.Children(func() {
		a.phoneMiniDisc(c.Key("cover"), bmp, tok)
		ui.Box(c.Key("particles")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
			if !clock.moving {
				return
			}
			t := clock.at(p.Now())
			last := int64(math.Floor(t / phoneMiniEmission))
			for i := int64(0); i < 7; i++ {
				s, ok := phoneMiniParticleAt(track, last-i, t)
				if !ok || s.alpha < .002 {
					continue
				}
				x, y := r.X+r.W/2+s.x, r.Y+r.H/2+s.y
				// The atlas's initial alpha centroid is the emission pivot.
				dst := ui.Rect{X: x - s.size*(58.55/128), Y: y - s.size*(45.88/128), W: s.size, H: s.size}
				p.Transform(ui.Rotation(s.angle), x, y, func() {
					p.ImageRegion(atlas, resources.GlowFrame(s.progress), dst, ui.ImageOptions{Tint: tint.Alpha(s.alpha)})
				})
			}
			p.AnimationFrameRate(30)
		})
	})
	return b
}

// The disc requests its own paint frames. A sibling's particle timer cannot
// repaint it: MyGo retains Draw callbacks that did not ask for another frame.
func (a *app) phoneMiniDisc(c *ui.Context, bmp *ui.Bitmap, tok skin.Tokens) {
	clock := a.phoneMini.clock
	disc := ui.Box(c).Size(42, 42).Radius(21).Background(tok.Hover).Center()
	fade := artIn(disc, bmp)
	disc.Children(func() {
		ui.Icon(c.Key("placeholder"), iconNote).Size(15, 15).TextColor(tok.Faint).Opacity(1 - fade)
		if bmp != nil {
			ui.Box(c.Key("art")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Opacity(fade).
				PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
				angle := float32(math.Mod(clock.at(p.Now())*30, 360))
				p.Clip(r, r.W/2, func() {
					p.Transform(ui.Rotation(angle), r.X+r.W/2, r.Y+r.H/2, func() { p.Image(bmp, r, ui.Cover) })
				})
				if clock.moving {
					p.AnimationFrame()
				}
			})
		}
	})
}

// Use the cached cover color, falling back only while artwork is unavailable.
// Theme correction affects the particles, never the source artwork itself.
func phoneMiniParticleTint(art *artwork, p skin.Tokens) ui.Color {
	tint := p.Accent
	if art != nil && art.bmp != nil && !art.failed {
		tint = art.tint
	}
	if p.Dark {
		return artcolor.ClampLightness(tint, .72, 1)
	}
	return artcolor.ClampLightness(tint, 0, .58)
}
