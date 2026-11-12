package island

import (
	"image"
	"image/color"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const particleCount = 12
const particleTime = collapseTime + holdTime + 180*time.Millisecond + 1900*time.Millisecond
const spriteSide = 32

var burstDotOnce sync.Once
var burstDotBitmap *ui.Bitmap
var haloOnce sync.Once
var haloBitmap *ui.Bitmap

type particleSeed struct {
	x, y, vx, vy, size float32
	life, delay        time.Duration
}
type particleBurst struct {
	line, target  int
	born, started time.Time // authoritative boundary and the actual UI fold start
	folded        bool
	seeds         [particleCount]particleSeed
}
type particlePose struct {
	X, Y, DX, DY, Size, Alpha float32
	WidthFactor               float32 // freeze the housing edge at this particle's emission time
	Target                    int
}

// A bounded burst of scalar seeds. Draw never spawns particles, rerolls seeds,
// advances a clock or moves an old particle along with a changing housing edge.
func newParticleBurst(line int, born time.Time) *particleBurst {
	b := &particleBurst{line: line, target: line + 1, born: born, started: born, folded: true}
	state := uint32(line+1) * 2654435761
	rnd := func() float32 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return float32(state>>8) / 16777216
	}
	for i := range b.seeds {
		side := float32(-.5)
		if i%2 != 0 {
			side = .5
		}
		b.seeds[i] = particleSeed{x: side, y: rnd() - .5, vx: side * 2 * (110 + 70*rnd()), vy: (rnd() - .5) * 34,
			size: 16 + 10*rnd(), life: 1500*time.Millisecond + time.Duration(rnd()*float32(400*time.Millisecond)),
			delay: time.Duration(i/2) * 36 * time.Millisecond}
	}
	return b
}
func (b *particleBurst) poses(now time.Time) []particlePose {
	age := now.Sub(b.started)
	if age < 0 || age >= particleTime {
		return nil
	}
	out := make([]particlePose, 0, particleCount)
	for _, s := range b.seeds {
		delay := s.delay
		factor := float32(1)
		if b.folded {
			delay += collapseTime + holdTime
			factor = lerp(foldWidthRatio, 1, expandSpring(float32(s.delay)/float32(expandTime)))
		}
		elapsed := age - delay
		if elapsed < 0 || elapsed >= s.life {
			continue
		}
		u := float32(elapsed) / float32(s.life)
		seconds := float32(elapsed.Seconds())
		// Exponential drag on X only. Y is strictly linear for the full lifetime.
		dx := s.vx * .28 * (1 - float32(math.Exp(-float64(seconds)/.28)))
		alpha := .9 * ease(float32(elapsed)/float32(40*time.Millisecond)) * (1 - ease((u-.35)/.65))
		out = append(out, particlePose{X: s.x, Y: s.y, DX: dx, DY: s.vy * seconds, Size: s.size * (1 + .08*u),
			Alpha: alpha, WidthFactor: factor, Target: b.target})
	}
	return out
}
func (m *Model) updateParticles(now, previous time.Time, pos time.Duration, next int) {
	m.updateTrails(now, previous, pos, next)
	if !m.Particles || m.hoverTarget || m.Hidden(now) > .01 {
		m.particles = nil
		return
	}
	if m.particles != nil && now.Sub(m.particles.started) >= particleTime {
		m.particles = nil
	}
	if !m.Playing || m.Index < 0 || next == m.Index || (next != m.Index+1 && next != -1) {
		return
	}
	if now.Sub(previous) < 0 || now.Sub(previous) > 250*time.Millisecond {
		return
	}
	boundary := m.Lines[m.Index].End
	if next >= 0 {
		boundary = m.Lines[next].At
	}
	age := pos - boundary
	if age >= 0 && age <= 200*time.Millisecond {
		m.particles = newParticleBurst(m.Index, now.Add(-age))
		m.particles.started = now // match Model.changeAt even when a frame crosses the boundary late
		m.particles.target = next
		m.particles.folded = m.Collapse
	}
}
func (m *Model) particlesAnimating(now time.Time) bool {
	if !m.Particles {
		return false
	}
	for _, s := range m.trails {
		if _, ok := s.pose(now); ok {
			return true
		}
	}
	return m.particles != nil && now.Sub(m.particles.started) >= 0 && now.Sub(m.particles.started) < particleTime
}

func particleAtlas() *ui.Bitmap {
	burstDotOnce.Do(func() { burstDotBitmap = particleHalo() })
	return burstDotBitmap
}

// Original procedural soft mask: no third-party sprite assets.
func particleHalo() *ui.Bitmap {
	haloOnce.Do(func() {
		img := image.NewNRGBA(image.Rect(0, 0, spriteSide, spriteSide))
		for y := 0; y < spriteSide; y++ {
			for x := 0; x < spriteSide; x++ {
				dx, dy := (float64(x)+.5)/16-1, (float64(y)+.5)/16-1
				a := math.Exp(-6*(dx*dx+dy*dy)) * math.Max(0, 1-dx*dx-dy*dy)
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: uint8(255 * a)})
			}
		}
		haloBitmap = ui.NewBitmap(img)
	})
	return haloBitmap
}
func (r *Renderer) drawParticles(p *ui.Painter, area ui.Rect, v Visual) {
	if len(v.ParticlePoses) == 0 {
		return
	}
	y := area.Y + v.Height/2
	if v.Floating {
		y += 16
	}
	p.Clip(ui.Rect{X: area.X, Y: area.Y, W: area.W, H: min(area.H, float32(overlayHeight))}, 0, func() {
		for _, s := range v.ParticlePoses {
			if s.Alpha < .002 {
				continue
			}
			width := r.lineWidth(s.Target) * s.WidthFactor
			if target := r.lineWidth(s.Target); width > target {
				room := float64(overlayWidth - 24 - target)
				width = target + float32(room*math.Tanh(float64(width-target)/room))
			}
			cx, cy := area.X+area.W/2+s.X*width+s.DX, y+s.Y*v.Height*.65+s.DY
			// The single glow already contains its halo; no clustered animation or extra glow pass.
			dst := ui.Rect{X: cx - s.Size/2, Y: cy - s.Size/2, W: s.Size, H: s.Size}
			p.ImageRegion(r.sprites, ui.Rect{W: spriteSide, H: spriteSide}, dst, ui.ImageOptions{Tint: r.particleTint.Alpha(s.Alpha * v.Alpha)})
		}
	})
}
