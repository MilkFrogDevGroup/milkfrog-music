package classic

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// scrubState is a progress bar's own: the value dragged, while it is, and
// the levels of the music its smoke follows.
type scrubState struct {
	v float64
	// held is set while the pointer pressed on the bar is down, wherever
	// it has gone since: Pressed is false off the bar, which is thin.
	held   bool
	active bool // dragged since the last frame, to seek once let go
	level  scrubLevels
}

// scrubLevels smooths the sound between frames, for the smoke.
type scrubLevels struct {
	h    [scene.ScrubberBands]float32
	last time.Time
}

func (st *scrubLevels) step(now time.Time, target [scene.ScrubberBands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

func (st *scrubLevels) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked: the bar thickens under the pointer, and its knob shows. With a
// smoke color, the bar is a comet while music plays: what has played is a
// streak brightening to the playhead, which glows and trails smoke that
// rises and fades, thicker as the music is louder.
func scrubber(e *skin.Env, d skin.Scrubber) ui.Element {
	c := e.Context
	wrap := ui.Box(c).Key(d.Key).Height(d.Height)
	st := ui.Local(wrap, "scrub", func() scrubState { return scrubState{} })
	wrap.Children(func() {
		dur := d.Progress.Duration.Seconds()
		if !st.active && !st.held {
			st.v = d.Progress.Position.Seconds()
		}
		s := ui.SliderBase(c, &st.v, 0, max(dur, 1)).Height(d.Height).FocusRing(false).Label("播放进度").Cursor(ui.CursorPointer)
		// The press and its release come to the bar wherever the pointer is,
		// and go on to the slider, which follows the pointer.
		s.HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				st.held = ev.Button == 0
			case ui.InputPointerUp:
				st.held = false
			}
			return false
		})
		switch {
		case st.held:
			st.active = true
		case st.active:
			// Let go: there, but not right at the end, which would end the
			// song as it begins to play.
			st.active = false
			e.Do(scene.Action{Kind: scene.Seek, At: seconds(min(st.v, max(0, dur-1)))})
		case s.Changed():
			e.Do(scene.Action{Kind: scene.Seek, At: seconds(min(st.v, max(0, dur-1)))})
		}
		drawScrubber(e, d, st, s)
	})
	return wrap
}

func drawScrubber(e *skin.Env, d skin.Scrubber, st *scrubState, s ui.Element) {
	dur := d.Progress.Duration.Seconds()
	hot := s.Hovered() || st.held
	thick := float32(4)
	if hot {
		thick = 6
	}
	thick = s.AnimateTo("thick", thick, ui.Snappy)
	knob := float32(0)
	if hot {
		knob = 1
	}
	knob = s.AnimateTo("knob", knob, ui.Snappy)
	// The smoke settles away as the music pauses, and while dragging.
	smoking := float32(0)
	if d.Smoke.A > 0 && d.Progress.Smoke && d.Progress.Playing && !d.Progress.Loading && !st.active {
		smoking = 1
	}
	smoking = s.AnimateTo("smoke", smoking, ui.Animation{Duration: 600 * time.Millisecond})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		at := st.v
		if !st.active {
			at = d.Progress.Position.Seconds()
		}
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thick)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, d.Track, thick/2)
		// What has downloaded, a shade lighter.
		if d.Progress.HasDownloaded && d.Progress.Downloaded < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(d.Progress.Downloaded), H: thick}, d.Track, thick/2)
		}
		played := ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}
		if smoking > 0.01 {
			// A streak of light, brightest at the head.
			p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
				From: d.Fill.Mix(d.Smoke, smoking).Alpha(0.3), To: d.Fill.Mix(d.Smoke, 0.8*smoking)}, thick/2)
			levels, live := d.Progress.Levels()
			st.level.step(p.Now(), levels, live)
			bass := st.level.group(0, 6)
			drawSmoke(p, head, cy, p.Now(), bass, d.Smoke, smoking)
			// The glow of the head, swelling with the bass, and its core.
			glow := 9 + 8*bass
			p.Shadow(ui.Rect{X: head, Y: cy}, 0, 0, 0, glow, 2.5+2.5*bass, d.Smoke.Alpha(0.95*smoking))
			core := thick * (1 + 0.25*bass)
			p.Fill(ui.Rect{X: head - core/2, Y: cy - core/2, W: core, H: core}, white.Mix(d.Smoke, 0.15).Alpha(smoking), core/2)
		} else {
			p.Fill(played, d.Fill, thick/2)
		}
		if knob > 0.01 {
			k := 12 * knob
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, d.Fill, k/2)
		}
		switch {
		case smoking > 0.01 && (d.Progress.Playing || smoking < 1):
			// The smoke drifts slowly, under a point a frame at 30 frames
			// a second, which show it smooth for a quarter of what a 120 Hz
			// display would draw.
			p.After(time.Second / 30)
		case d.Progress.Playing && !st.active && dur > 0:
			// Again when the fill has moved a pixel of the screen, which
			// takes a good part of a second, rather than every frame.
			perPixel := dur / float64(r.W*p.Scale())
			p.After(max(16*time.Millisecond, seconds(perPixel)))
		}
	})
}

// Smoke from the playhead: wisps shed one after another, each drifting
// back along the bar and rising, growing and fading over its life. Where a
// wisp is follows from the time alone, so nothing is kept between frames.
const (
	smokeLife  = 1.4 // seconds
	smokeWisps = 36  // alive at once, at most
)

// drawSmoke draws the smoke of a playhead at (x, y) at now, thicker as
// loud (0 to 1) is higher, at opacity shown.
func drawSmoke(p *ui.Painter, x, y float32, now time.Time, loud float32, color ui.Color, shown float32) {
	t := float64(now.UnixMilli()) / 1000
	interval := smokeLife / smokeWisps
	first := math.Floor(t / interval)
	for j := range smokeWisps {
		k := first - float64(j)
		age := float32(t - k*interval)
		if age < 0 || age > smokeLife {
			continue
		}
		// A wisp of its own: how fast it drifts and rises, how it curls,
		// how large it grows. Quiet music sheds fewer of them.
		r := func(o float64) float32 { return lineRandom(k, o) }
		if r(5) > 0.6+0.4*loud {
			continue
		}
		f := age / smokeLife
		wx := x - age*(12+22*r(1))
		wy := y - age*(12+18*r(2)) + float32(math.Sin(float64(age)*(2.5+2*float64(r(3)))+float64(r(4))*2*math.Pi))*6*f
		size := 3 + f*(12+10*r(4))
		alpha := 0.5 * float32(math.Pow(float64(1-f), 1.4)) * shown * (0.75 + 0.5*loud)
		p.Shadow(ui.Rect{X: wx, Y: wy}, 0, 0, 0, size, size*0.45, color.Alpha(alpha))
	}
}
