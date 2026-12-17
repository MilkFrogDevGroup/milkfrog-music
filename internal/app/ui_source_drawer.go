package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
	"milkfrog-music/internal/sourceflags"
)

const (
	sourceDrawerWidth    = 164
	sourceDrawerItem     = 48
	sourceDrawerLogo     = 28
	sourceDrawerPlate    = 28
	sourceDrawerEnter    = 260 * time.Millisecond
	sourceDrawerExit     = 200 * time.Millisecond
	sourceDrawerCooldown = 300 * time.Millisecond
	sourceDrawerDonePart = .42
	sourceDrawerThrow    = .6
	sourceDrawerBack     = -.3
)

var (
	sourceDrawerEnterEase = ui.CubicBezier(.22, 1, .36, 1)
	sourceDrawerExitEase  = ui.CubicBezier(.4, 0, 1, 1)
)

type phoneSourceWipeState struct {
	source     source.SourceID
	background ui.Color
	start      time.Time
}

// sourceDrawerMotion is the phone's source strip as it slides in from the
// left. offset is the strip's own x: zero is open, -width is off the edge.
type sourceDrawerMotion struct {
	shown    bool
	open     bool
	offset   float32
	from, to float32
	at       time.Time
	dur      time.Duration
	ease     ui.Easing
	gesture  bool
	progress float32
	pending  source.SourceID
	coolAt   time.Time
	scroll   ui.ScrollState
	suppress bool // the gesture's lifting touch is not a tap on the scrim
}

// Advance once before building either layer so blur and bookmark share the same pose.
func (a *app) advanceSourceDrawer(c *ui.Context) {
	m := &a.sourceDrawer
	if !m.shown {
		return
	}
	now := c.Now()
	if m.gesture {
		m.progress = clamp01(m.progress)
		m.offset = -sourceDrawerWidth * (1 - m.progress)
	} else if !m.at.IsZero() {
		t := float32(now.Sub(m.at)) / float32(m.dur)
		if t >= 1 {
			m.offset = m.to
			m.at = time.Time{}
			a.sourceDrawerSettled(c)
			if !m.shown {
				return
			}
		} else {
			ease := m.ease
			if ease == nil {
				ease = ui.EaseOut
			}
			m.offset = m.from + (m.to-m.from)*ease(t)
			c.AnimationFrame()
		}
	}

}

// phoneSourceDrawer draws the strip of source logos at the left edge. It is
// only in the tree while a swipe, its settle or an open drawer is showing.
func (a *app) phoneSourceDrawer(c *ui.Context) {
	m := &a.sourceDrawer
	if !m.shown {
		return
	}
	infos := source.DefaultRegistry().EnabledSources()
	if len(infos) < 2 {
		a.resetSourceDrawer()
		return
	}
	tok := a.palette(c)
	top, _, bottom, _ := c.SafeArea()
	active := source.DefaultRegistry().ActiveID()
	if m.pending != "" {
		active = m.pending
	}
	alpha := clamp01(1 + m.offset/sourceDrawerWidth)
	_, height := c.Size()
	panelH := min(max(0, height-top-bottom), float32(len(infos)*sourceDrawerItem+52))

	ui.Overlay(c, func() {
		layer := ui.Box(c.Key("source-drawer-layer")).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		a.sourceDrawerCloseGesture(c, layer)
		layer.Children(func() {
			back := ui.Box(c.Key("source-drawer-scrim")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Modal().Background(tok.Scrim.Alpha(alpha * .20))
			if back.Clicked() && !m.suppress || back.OverlayShortcut(0, ui.KeyEscape) {
				a.closeSourceDrawer(c, "")
			}
			m.suppress = false
			back.Children(func() {
				panel := ui.Column(c.Key("source-drawer")).Absolute().Left(0).Top(top+(height-top-bottom-panelH)*.38).
					Width(sourceDrawerWidth).Height(panelH).Padding(10, 8, 8, 8).Radius(0, 20, 20, 0).Background(tok.Sheet).
					Shadow(4, 2, 16, 0, tok.CardShade).Role(ui.RoleRadioGroup).Label("音源").FocusGroup(ui.Vertical).Translate(m.offset, 0)
				panel.Clicked()
				panel.Children(func() {
					ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).PaddingX(6).Gap(8).Children(func() {
						ui.Box(c).Size(3, 13).Radius(2).Background(tok.Accent)
						ui.Text(c, "音乐来源").FontSize(13).FontWeight(650).TextColor(tok.Muted)
					})
					list := ui.Scroll(c.Key("source-drawer-list")).Grow(1).MinHeight(0).TrackScroll(&m.scroll)
					list.Children(func() {
						for _, info := range infos {
							a.sourceDrawerItem(c, info, active)
						}
						ui.Box(c).Height(4)
					})
				})
			})
		})
	})
}

// sourceDrawerItem is one logo in the strip: a full-width finger target
// with the artwork centred, and the source's press colour when chosen.
func (a *app) sourceDrawerItem(c *ui.Context, info source.SourceInfo, active source.SourceID) {
	tok := a.palette(c)
	name := sourceDisplayName(info)
	on := info.ID == active
	b := ui.ButtonBase(c.Key("source-drawer:" + string(info.ID))).Label(name).Role(ui.RoleRadio).
		Checked(on).FillWidth().Height(sourceDrawerItem).Radius(12).PaddingX(8).Justify(ui.Center)
	if on {
		b.Background(tok.Press)
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(sourceDrawerPlate, sourceDrawerPlate).Center().Children(func() { a.sourceMark(c, info.ID, name, sourceDrawerLogo, tok.Text, 1) })
			if status := a.privateStatus[info.ID]; status != "" {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, name).FontSize(14).FontWeight(600).TextColor(tok.Text).SingleLine()
					ui.Text(c, status).FontSize(10).TextColor(tok.Muted)
				})
			} else {
				ui.Text(c, name).Grow(1).FontSize(14).FontWeight(600).TextColor(tok.Text).SingleLine()
			}
			if on {
				ui.Box(c).Size(5, 5).Radius(3).Background(tok.Accent)
			}
		})
	})
	if b.Clicked() {
		a.chooseSourceFromDrawer(c, info.ID)
	}
}

func (a *app) chooseSourceFromDrawer(c *ui.Context, id source.SourceID) {
	if id == source.DefaultRegistry().ActiveID() {
		a.closeSourceDrawer(c, "")
		return
	}
	a.closeSourceDrawer(c, id)
}

// closeSourceDrawer starts the strip's exit. A pending source is switched
// only once the strip has left the screen, so the page's reload cannot cut
// the closing animation short.
func (a *app) closeSourceDrawer(c *ui.Context, pending source.SourceID) {
	m := &a.sourceDrawer
	if !m.shown {
		return
	}
	m.open = false
	m.gesture = false
	m.pending = pending
	p := clamp01((m.offset + sourceDrawerWidth) / sourceDrawerWidth)
	a.settleSourceDrawer(c, -sourceDrawerWidth, time.Duration(float64(p)*float64(sourceDrawerExit)), sourceDrawerExitEase)
}

func (a *app) beginSourceDrawerGesture(c *ui.Context, p float32) {
	m := &a.sourceDrawer
	m.shown, m.open, m.gesture = true, false, true
	m.progress = clamp01(p)
	m.pending = ""
	m.scroll = ui.ScrollState{}
	m.at = time.Time{}
	c.AnimationFrame()
}

func (a *app) setSourceDrawerGesture(c *ui.Context, p float32) {
	m := &a.sourceDrawer
	if !m.gesture {
		return
	}
	m.progress = clamp01(p)
	c.AnimationFrame()
}

func (a *app) endSourceDrawerGesture(c *ui.Context, p, vx float32, canceled bool) {
	m := &a.sourceDrawer
	if !m.gesture {
		return
	}
	m.gesture, m.suppress = false, true
	opened := !canceled && vx >= sourceDrawerBack && (p >= sourceDrawerDonePart || vx >= sourceDrawerThrow)
	if opened {
		m.open = true
		a.settleSourceDrawer(c, 0, time.Duration(float64(1-p)*float64(sourceDrawerEnter)), sourceDrawerEnterEase)
	} else {
		m.open = false
		a.settleSourceDrawer(c, -sourceDrawerWidth, time.Duration(float64(p)*float64(sourceDrawerExit)), sourceDrawerExitEase)
	}
}

func (a *app) settleSourceDrawer(c *ui.Context, to float32, dur time.Duration, ease ui.Easing) {
	m := &a.sourceDrawer
	m.from, m.to = m.offset, to
	m.at = c.Now()
	m.dur = max(time.Millisecond, dur)
	m.ease = ease
	c.AnimationFrame()
}

func (a *app) sourceDrawerSettled(c *ui.Context) {
	m := &a.sourceDrawer
	m.offset = m.to
	if m.to >= 0 {
		m.open = true
		m.progress = 1
		m.coolAt = c.Now().Add(sourceDrawerCooldown)
		return
	}
	m.open = false
	m.progress = 0
	m.shown = false
	id := m.pending
	m.pending = ""
	if id != "" {
		a.switchPhoneSource(c, id)
	}
	c.AnimationFrame()
}

func (a *app) switchPhoneSource(c *ui.Context, id source.SourceID) bool {
	before := source.DefaultRegistry().ActiveID()
	background := a.palette(c).BG
	a.switchMusicSourceFromUI(id)
	if id == before || source.DefaultRegistry().ActiveID() != id {
		return false
	}
	a.phoneSourceWipe = phoneSourceWipeState{source: id, background: background}
	c.AnimationFrame()
	return true
}

func (a *app) phoneSourceWipeOverlay(c *ui.Context) {
	w := &a.phoneSourceWipe
	if w.source == "" {
		return
	}
	now := c.Now()
	if w.start.IsZero() {
		w.start = now
	}
	const duration = 520 * time.Millisecond
	t := float32(now.Sub(w.start)) / float32(duration)
	if t >= 1 || source.DefaultRegistry().ActiveID() != w.source {
		*w = phoneSourceWipeState{}
		return
	}
	_, ink := sourceflags.Theme(string(w.source))
	sourceflags.RevealPhone(c.Key("phone-source-wipe"), w.background, ink, t)
	c.AnimationFrame()
}

func (a *app) resetSourceDrawer() {
	m := &a.sourceDrawer
	m.shown, m.open, m.gesture = false, false, false
	m.offset, m.from, m.to, m.progress = 0, 0, 0, 0
	m.pending = ""
	m.scroll = ui.ScrollState{}
}
