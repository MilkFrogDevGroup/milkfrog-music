package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
)

const (
	gestureEdgeInset = 48
	gestureTopGap    = 24
	gestureBottomGap = 16
	gestureSlop      = 12
	gestureAxisRatio = 1.8
	gestureDonePart  = .42
	gestureThrow     = .6
	gestureBack      = -.3
)

type sourceGestureKey struct{}
type sourceCloseGestureKey struct{}

// sourceGestureState follows a finger through the home's opening swipe.
// MyGo's mobile surface reports a finger as pointer moves and leaves, so the
// gesture reads the pointer each frame: a candidate does nothing until it
// passes the slop, and only then locks the horizontal axis and draws.
type sourceGestureState struct {
	tracking bool
	rejected bool
	locked   bool
	x0, y0   float32
	lastX    float32
	lastAt   time.Time
	vx       float32
	p        float32
}

// sourceCloseGestureState follows a leftward swipe that puts an open drawer
// away again.
type sourceCloseGestureState struct {
	active   bool
	rejected bool
	x0, y0   float32
	lastX    float32
	lastAt   time.Time
	vx       float32
	p        float32
}

// phoneSourceGesture attaches the right-swipe accelerator to the home's
// content column. The finger still scrolls and clicks as it would: the
// pointer is observed rather than consumed, and MyGo's touch pan cancels the
// press once the finger moves past its slop.
func (a *app) phoneSourceGesture(c *ui.Context, body ui.Element) {
	if a.route.page != pageHome {
		return
	}
	st := ui.Local(body, sourceGestureKey{}, func() sourceGestureState { return sourceGestureState{} })
	m := &a.sourceDrawer
	if len(source.DefaultRegistry().EnabledSources()) < 2 ||
		a.sourceChooser || m.shown && !m.gesture || !m.shown && !c.Now().After(m.coolAt) {
		*st = sourceGestureState{}
		return
	}
	bounds := body.Bounds()
	if bounds.W <= gestureEdgeInset*2 || bounds.H <= 0 {
		return
	}
	width, _ := c.Size()
	floor := bounds.Y + bounds.H - phoneMiniClearance - gestureBottomGap
	top := bounds.Y + gestureTopGap
	x, y, over := body.PointerPosition()
	if !st.tracking {
		if !over {
			return
		}
		st.tracking = true
		gx, gy := bounds.X+x, bounds.Y+y
		if gx < gestureEdgeInset || gx > width-gestureEdgeInset || gy < top || gy > floor {
			st.rejected = true
			return
		}
		st.x0, st.y0, st.lastX, st.lastAt = x, y, x, c.Now()
		return
	}
	st.trackVelocity(c, x)
	dx, dy := x-st.x0, y-st.y0
	if st.locked {
		st.p = clamp01(dx / sourceDrawerWidth)
		a.setSourceDrawerGesture(c, st.p)
	}
	if !st.rejected && !st.locked {
		if abs32(dy) >= gestureSlop && abs32(dy) >= abs32(dx) {
			st.rejected = true
		} else if dx >= gestureSlop && abs32(dx) > gestureAxisRatio*abs32(dy) {
			st.locked = true
			st.p = clamp01(dx / sourceDrawerWidth)
			mygo.Haptics.Light()
			a.beginSourceDrawerGesture(c, st.p)
		}
	}
	if over {
		return
	}
	canceled := x < -1000 || y < -1000
	if st.locked {
		a.endSourceDrawerGesture(c, st.p, st.vx, canceled)
	}
	*st = sourceGestureState{}
}

// sourceDrawerCloseGesture follows a leftward swipe over an open drawer. It
// lives on the layer above the page so it can start anywhere clear of the
// system's right-edge gesture, not only on the 56-wide strip. Like the
// opening gesture, it reads the pointer that MyGo's touch pan reports.
func (a *app) sourceDrawerCloseGesture(c *ui.Context, layer ui.Element) {
	m := &a.sourceDrawer
	if !m.open || m.pending != "" {
		return
	}
	st := ui.Local(layer, sourceCloseGestureKey{}, func() sourceCloseGestureState { return sourceCloseGestureState{} })
	bounds := layer.Bounds()
	width, _ := c.Size()
	x, y, over := layer.PointerPosition()
	if !st.active {
		if !over {
			return
		}
		st.active = true
		gx := bounds.X + x
		// A leftward swipe from the strip itself is fine: the system's
		// back gesture on the left edge goes the other way. The right
		// edge is still left alone.
		if gx > width-gestureEdgeInset {
			st.rejected = true
			return
		}
		st.x0, st.y0, st.lastX, st.lastAt, st.p = x, y, x, c.Now(), 1
		return
	}
	st.trackVelocity(c, x)
	dx, dy := x-st.x0, y-st.y0
	if m.gesture {
		st.p = clamp01(1 + dx/sourceDrawerWidth)
		m.progress = st.p
		c.AnimationFrame()
	}
	if !st.rejected && !m.gesture {
		if abs32(dy) >= gestureSlop && abs32(dy) >= abs32(dx) {
			st.rejected = true
		} else if dx <= -gestureSlop && abs32(dx) > gestureAxisRatio*abs32(dy) {
			st.p = clamp01(1 + dx/sourceDrawerWidth)
			m.gesture = true
			m.progress = st.p
			c.AnimationFrame()
		}
	}
	if over {
		return
	}
	canceled := x < -1000 || y < -1000
	if m.gesture {
		a.endSourceDrawerCloseGesture(c, st.p, st.vx, canceled)
	}
	*st = sourceCloseGestureState{}
}

func (a *app) endSourceDrawerCloseGesture(c *ui.Context, p, vx float32, canceled bool) {
	m := &a.sourceDrawer
	if !m.gesture {
		return
	}
	m.gesture, m.suppress = false, true
	closed := !canceled && vx <= -sourceDrawerBack && (p <= 1-sourceDrawerDonePart || vx <= -sourceDrawerThrow)
	if closed {
		m.open = false
		a.settleSourceDrawer(c, -sourceDrawerWidth, time.Duration(float64(p)*float64(sourceDrawerExit)), sourceDrawerExitEase)
	} else {
		m.open = true
		a.settleSourceDrawer(c, 0, time.Duration(float64(1-p)*float64(sourceDrawerEnter)), sourceDrawerEnterEase)
	}
}

func (st *sourceGestureState) trackVelocity(c *ui.Context, x float32) {
	now := c.Now()
	if st.lastX != x && now.After(st.lastAt) {
		if ms := float32(now.Sub(st.lastAt).Microseconds()) / 1000; ms > 0 {
			st.vx = (x - st.lastX) / ms
		}
	}
	st.lastX, st.lastAt = x, now
}

func (st *sourceCloseGestureState) trackVelocity(c *ui.Context, x float32) {
	now := c.Now()
	if st.lastX != x && now.After(st.lastAt) {
		if ms := float32(now.Sub(st.lastAt).Microseconds()) / 1000; ms > 0 {
			st.vx = (x - st.lastX) / ms
		}
	}
	st.lastX, st.lastAt = x, now
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
