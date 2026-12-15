package skin

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// LyricsState is where the lyrics pane keeps its scroll and the glide to the
// line sung, from one frame to the next.
type LyricsState struct {
	Scroll  ui.ScrollState
	Track   int64
	At      int
	glide   lyricGlide
	reflow  bool
	anchorY float32
}

// Frame starts the state over for a new song, and returns how far the lines
// are held back while they glide to the line sung.
func (s *LyricsState) Frame(c *ui.Context, track int64) float32 {
	if s.Track != track {
		s.Scroll, s.Track, s.At, s.glide = ui.ScrollState{}, track, -2, lyricGlide{}
		s.reflow, s.anchorY = false, 0
	}
	return s.glide.step(c, &s.Scroll)
}

// Reflow waits for fresh row bounds before following the same active line.
func (s *LyricsState) Reflow() { s.reflow = true }

// Reveal brings the line sung to a third of the way down, once it changed.
func (s *LyricsState) Reveal(c *ui.Context, cur int, active ui.Element, box ui.Rect) {
	if s.reflow {
		s.reflow, s.At, s.anchorY = false, -2, 0
		// These are the previous layout's bounds. Pin a visible line to its
		// existing position instead of gliding through all the resized rows.
		if active.Valid() && box.H > 0 {
			if y := active.LayoutBounds().Y; y > box.Y && y < box.Y+box.H {
				s.anchorY = y
			}
		}
		c.AnimationFrame()
		return
	}
	if cur == s.At {
		return
	}
	target := float32(0)
	if active.Valid() {
		// Where the glide is going, without where it still is.
		if lb := active.LayoutBounds(); lb.H > 0 && box.H > 0 {
			target = lb.Y - box.Y + s.Scroll.Y - box.H*0.3
			if s.anchorY > 0 {
				target = lb.Y + s.Scroll.Y - s.anchorY
			}
		} else {
			return // not laid out yet: the next frame scrolls
		}
	}
	s.At = cur
	target = min(max(0, target), s.Scroll.MaxY)
	if s.anchorY > 0 {
		s.anchorY = 0
		s.glide = lyricGlide{pending: true, target: target}
		c.AnimationFrame()
		return
	}
	s.glide.to(c, &s.Scroll, target)
}

// lyricGlide scrolls the lyrics to the line sung, as a critically damped
// spring, as ScrollTo's would. ScrollTo moves the offset in every frame,
// and MyGo builds the view again in the frame after each that moved it,
// and its spring creeps over the last pixel for half a second: with a line
// following another every second or two, most of a song. So the offset
// goes to the line at once, in one frame, and the lines are held back by
// what the glide has still to go, its lag, which settles to nothing within
// half a pixel.
type lyricGlide struct {
	on bool
	// The lag t after start: (a + b·t)·e^(−ωt), in DIPs.
	a, b  float64
	start time.Time
	// The offset it goes to, set in the next frame (pending), with the lag
	// that holds the lines back from it: the layout of the frame that
	// chose it takes the offset too, the lines built without the lag.
	target  float32
	pending bool
	set     float32 // the offset it set
}

// lyricOmega is the spring's ω: a line or two away, it comes within half a
// pixel in about 800 ms.
const lyricOmega = 10

// at returns the lag at now, and how fast it changes, in DIPs a second.
func (g *lyricGlide) at(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	t := now.Sub(g.start).Seconds()
	e := math.Exp(-lyricOmega * t)
	return (g.a + g.b*t) * e, (g.b - lyricOmega*(g.a+g.b*t)) * e
}

// to scrolls s to target from the next frame, gliding from where it
// shows, at the speed it went if it was on its way.
func (g *lyricGlide) to(c *ui.Context, s *ui.ScrollState, target float32) {
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y) + lag
	g.target, g.pending = target, true
	g.on = !c.Preferences().ReduceMotion
	g.start, g.a = now, shown-float64(target)
	g.b = v + lyricOmega*g.a
	c.AnimationFrame()
}

// step returns the lag of the lines in this frame, and asks for the next
// while there is one. The listener scrolling stops the glide where it
// shows.
func (g *lyricGlide) step(c *ui.Context, s *ui.ScrollState) float32 {
	if g.pending {
		s.Y, g.set, g.pending = g.target, g.target, false
	}
	if !g.on {
		return 0
	}
	lag, v := g.at(c.Now())
	if s.Y != g.set {
		// The listener took over: the offset takes what showed.
		s.Y, g.on = max(0, min(s.Y+float32(lag), s.MaxY)), false
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	c.AnimationFrame()
	return float32(lag)
}
