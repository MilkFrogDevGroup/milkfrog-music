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

type sourceGestureKey struct {
	page pageKind
}
type sourceCloseGestureKey struct{}

// sourceGestureState follows a finger through a top-level page's opening
// swipe. MyGo reports a finger as pointer moves and scrolls, so the gesture
// reads the pointer: a candidate does nothing until it passes the slop, and
// only then locks the horizontal axis and draws.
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

// phoneTopPage reports whether page is one of the phone's top-level pages,
// rather than a collection opened over one. The source drawer belongs to the
// top level, where its swipe cannot be mistaken for a detail page's own pan.
func phoneTopPage(page pageKind) bool {
	switch page {
	case pagePlaylist, pageArtist, pageAlbum, pageUser, pagePodcast:
		return false
	}
	return true
}

// sourceDrawerPullable reports whether a swipe may open the source strip:
// there must be another source to choose, no list already covers the page,
// and the strip must not be settling shut.
func (a *app) sourceDrawerPullable(c *ui.Context) bool {
	m := &a.sourceDrawer
	if len(source.DefaultRegistry().EnabledSources()) < 2 || a.sourceChooser {
		return false
	}
	if m.shown && !m.gesture {
		return false
	}
	return m.shown || c.Now().After(m.coolAt)
}

// phoneSourceGesture attaches the right-swipe accelerator to a top-level
// page's content column. Until the gesture locks horizontally, it leaves the
// pan to MyGo's scroll containers; only then does it consume the scroll so
// the page does not move under the strip.
func (a *app) phoneSourceGesture(c *ui.Context, body ui.Element) {
	if !phoneTopPage(a.route.page) {
		return
	}
	st := ui.Local(body, sourceGestureKey{page: a.route.page}, func() sourceGestureState { return sourceGestureState{} })
	if !a.sourceDrawerPullable(c) {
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
	start := func(x, y float32) bool {
		if st.tracking || st.rejected {
			return !st.rejected
		}
		st.tracking = true
		gx, gy := bounds.X+x, bounds.Y+y
		if gx < gestureEdgeInset || gx > width-gestureEdgeInset || gy < top || gy > floor {
			st.rejected = true
			return false
		}
		st.x0, st.y0, st.lastX, st.lastAt = x, y, x, c.Now()
		return true
	}

	x, y, over := body.PointerPosition()
	if !st.tracking {
		if over {
			start(x, y)
		}
	} else {
		if over {
			a.followSourceGesture(c, st, x, y)
		} else {
			canceled := x < -1000 || y < -1000
			if st.locked {
				a.endSourceDrawerGesture(c, st.p, st.vx, canceled)
			}
			*st = sourceGestureState{}
		}
	}

	body.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || ev.Momentum || !phoneTopPage(a.route.page) || !a.sourceDrawerPullable(c) {
			return false
		}
		x, y, over := body.PointerPosition()
		if !over || !start(x, y) {
			return false
		}
		a.followSourceGesture(c, st, x, y)
		return st.locked
	})
}

// followSourceGesture gives way to vertical scrolling, and otherwise locks
// only on a clearly rightward pan. The page's scroll keeps every packet
// before that lock.
func (a *app) followSourceGesture(c *ui.Context, st *sourceGestureState, x, y float32) {
	if st.rejected {
		return
	}
	st.trackVelocity(c, x)
	dx, dy := x-st.x0, y-st.y0
	if st.locked {
		st.p = clamp01(dx / sourceDrawerWidth)
		a.setSourceDrawerGesture(c, st.p)
		return
	}
	if dx >= gestureSlop && abs32(dx) > gestureAxisRatio*abs32(dy) {
		st.locked = true
		st.p = clamp01(dx / sourceDrawerWidth)
		mygo.Haptics.Light()
		a.beginSourceDrawerGesture(c, st.p)
		return
	}
	if abs32(dx) >= gestureSlop || abs32(dy) >= gestureSlop {
		st.rejected = true
	}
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
