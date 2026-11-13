package island

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

var glowAtlasOnce sync.Once
var glowAtlasBitmap *ui.Bitmap

const trailInterval = 42 * time.Millisecond
const trailLimit = 24
const trailFrameCount = 21

type wordParticle struct {
	line, word          int
	fraction, lift      float32
	born                time.Time
	life                time.Duration
	dx, vy, size, angle float32
}
type trailPose struct {
	Line, Word, Frame                          int
	Fraction, Lift, DX, DY, Size, Angle, Alpha float32
}

func newWordParticle(line, word int, fraction, lift float32, born time.Time, serial uint32, speed float32) wordParticle {
	state := (serial + 1) * 2654435761
	rnd := func() float32 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return float32(state>>8) / 16777216
	}
	life := 450*time.Millisecond + time.Duration(rnd()*float32(180*time.Millisecond))
	// speed is mean DIP/s; dx is the frozen total displacement of the decelerating path.
	dx := -max(12, min(80, speed*(.85+.30*rnd()))) * float32(life.Seconds())
	return wordParticle{line: line, word: word, fraction: fraction, lift: lift, born: born,
		life: life,
		dx:   dx, vy: -(5 + 11*rnd()),
		size: 80 + 20*rnd(), angle: 360 * rnd()}
}
func (s wordParticle) pose(now time.Time) (trailPose, bool) {
	age := now.Sub(s.born)
	if age < 0 || age >= s.life {
		return trailPose{}, false
	}
	u := float32(age) / float32(s.life)
	drift := u * (2 - u)
	return trailPose{Line: s.line, Word: s.word, Frame: min(20, int(u*trailFrameCount)), Fraction: s.fraction, Lift: s.lift,
		DX: s.dx * drift, DY: s.vy * drift, Size: s.size * (1 + .15*u), Angle: s.angle,
		Alpha: .94 * ease(float32(age)/float32(30*time.Millisecond)) * (1 - u) * (1 - u)}, true
}
func trailFrame(u float32) ui.Rect {
	f := min(trailFrameCount-1, int(clamp(u)*trailFrameCount))
	return ui.Rect{X: float32(f % 7 * 128), Y: float32((4 + f/7) * 128), W: 128, H: 128}
}
func (m *Model) clearTrails() { m.trails = nil; m.trailAt = time.Time{}; m.wind = wordWind{} }
func (m *Model) updateTrails(now, previous time.Time, pos time.Duration, next int) {
	if !m.Particles || m.hoverTarget || m.Hidden(now) > .01 {
		m.clearTrails()
		return
	}
	alive := m.trails[:0]
	for _, s := range m.trails {
		if _, ok := s.pose(now); ok {
			alive = append(alive, s)
		}
	}
	m.trails = alive
	if !m.Playing {
		m.wind = wordWind{}
	} else if !m.wind.at.IsZero() && now.Sub(m.wind.at) > 250*time.Millisecond {
		// A lyric pause or a discontinuity between timed units breaks the
		// smoothing history; the next active word starts at its own target.
		m.wind = wordWind{}
	}
	motion := m.Motion(now)
	// Begin the first-word trail while the new sentence is still expanding.
	// trailOrigin uses the current frame/text geometry, so its emitter follows
	// the expanding line instead of waiting for the inertial settle to finish.
	if !m.Playing || !m.Shine || next < 0 || next != m.Index ||
		(motion.Phase != motionSteady && motion.Phase != motionExpand) {
		return
	}
	gap := now.Sub(previous)
	if gap < 0 || gap > 250*time.Millisecond {
		m.wind = wordWind{}
		return
	}
	active := false
	for i, w := range m.Lines[next].Words {
		if pos < w.Start || pos >= w.End {
			continue
		}
		active = true
		speed := m.wind.sample(m.targetWind(next, i), now)
		if gap == 0 || (!m.trailAt.IsZero() && now.Sub(m.trailAt) < trailInterval) {
			return
		}
		lift := float32(0)
		if m.Lift {
			lift = m.waveOffset(next, i, now)
		}
		if len(m.trails) < trailLimit {
			m.trailSerial++
			m.trails = append(m.trails, newWordParticle(next, i, progress(pos, w.Start, w.End), lift, now, m.trailSerial, speed))
		}
		m.trailAt = now
		return // At most one emission per tick. Never catch up a stalled UI.
	}
	if !active && !m.wind.at.IsZero() && now.Sub(m.wind.at) > 250*time.Millisecond {
		m.wind = wordWind{}
	}
}

// Wind updates at every active tick, not only on emission frames. Each particle
// snapshots the result; a later word cannot bend a particle already in flight.
type wordWind struct {
	speed float32
	at    time.Time
}

func (w *wordWind) sample(target float32, now time.Time) float32 {
	dt := now.Sub(w.at)
	if w.at.IsZero() || dt < 0 || dt > 250*time.Millisecond {
		w.speed = target
	} else {
		amount := float32(-math.Expm1(-dt.Seconds() / .160))
		w.speed = lerp(w.speed, target, amount)
	}
	w.at = now
	return w.speed
}
func (m *Model) targetWind(line, word int) float32 {
	if line < 0 || line >= len(m.wordWidths) || word < 0 || word >= len(m.wordWidths[line]) {
		return 45
	}
	width := m.wordWidths[line][word]
	duration := (m.Lines[line].Words[word].End - m.Lines[line].Words[word].Start).Seconds()
	if width <= 0 || math.IsNaN(float64(width)) || math.IsInf(float64(width), 0) || duration <= 0 {
		return 45
	}
	return max(14, min(70, .45*width/float32(duration)))
}
func (m *Model) trailPoses(now time.Time) []trailPose {
	out := make([]trailPose, 0, len(m.trails))
	for _, s := range m.trails {
		if p, ok := s.pose(now); ok {
			out = append(out, p)
		}
	}
	return out
}

// The emitter location is frozen in the originating word's retained geometry.
// It does not follow a new word/line, or change when Draw runs in another window.
func (r *Renderer) trailOrigin(s trailPose, v Visual, area ui.Rect) (float32, float32, bool) {
	if s.Line < 0 || s.Line >= len(r.lines) {
		return 0, 0, false
	}
	ll := r.lines[s.Line]
	if s.Word < 0 || s.Word >= len(ll.words) || len(ll.words[s.Word].rects) == 0 {
		return 0, 0, false
	}
	tx, ty, th := lineTextOrigin(ll, frameRect(v, area), v.Translation)
	return tx + ll.words[s.Word].axis(s.Fraction), ty + th*.46 + s.Lift, true
}

func (r *Renderer) drawTrails(p *ui.Painter, area ui.Rect, v Visual) {
	if len(v.TrailPoses) == 0 {
		return
	}
	p.Clip(ui.Rect{X: area.X, Y: area.Y, W: area.W, H: min(area.H, float32(overlayHeight))}, 0, func() {
		for _, s := range v.TrailPoses {
			if s.Alpha < .002 {
				continue
			}
			x, y, ok := r.trailOrigin(s, v, area)
			if !ok {
				continue
			}
			x += s.DX
			y += s.DY
			p.ImageRegion(r.halo, ui.Rect{W: spriteSide, H: spriteSide}, ui.Rect{X: x - 11, Y: y - 11, W: 22, H: 22}, ui.ImageOptions{Tint: r.particleTint.Alpha(.13 * s.Alpha * v.Alpha)})
			// Initial frame alpha centroid is the emitter pivot; later frames keep
			// this pivot so outward diffusion is not recentered each frame.
			dst := ui.Rect{X: x - s.Size*(58.55/128), Y: y - s.Size*(45.88/128), W: s.Size, H: s.Size}
			p.Transform(ui.Rotation(s.Angle), x, y, func() {
				p.ImageRegion(r.glowSprites, trailFrame(float32(s.Frame)/trailFrameCount), dst,
					ui.ImageOptions{Tint: r.particleTint.Alpha(s.Alpha * v.Alpha)})
			})
		}
	})
}
