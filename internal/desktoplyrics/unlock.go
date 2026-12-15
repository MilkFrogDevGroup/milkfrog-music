package desktoplyrics

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"time"
)

// A click-through window receives no native double-click events. Observe only
// the primary button inside its bounds, without grabbing input or drawing frames.
var primaryDown func() bool

type unlockGesture struct {
	down  bool
	first time.Time
	at    mygo.Point
}

func (g *unlockGesture) sample(now time.Time, pt mygo.Point, down bool) bool {
	if down == g.down {
		return false
	}
	g.down = down
	if !down {
		return false
	}
	dx, dy := pt.X-g.at.X, pt.Y-g.at.Y
	if !g.first.IsZero() && now.Sub(g.first) <= 500*time.Millisecond && dx*dx+dy*dy <= 36 {
		g.first = time.Time{}
		return true
	}
	g.first, g.at = now, pt
	return false
}

func (d *Overlay) stopUnlock() {
	if d.watch != nil {
		d.watch.Stop()
		d.watch = nil
	}
	d.unlockUntil = time.Time{}
}

func (d *Overlay) watchUnlock() {
	if d.hidden || !d.Locked || d.overlay == nil || primaryDown == nil || d.watch != nil {
		return
	}
	var gesture unlockGesture
	var timer *time.Timer
	timer = time.AfterFunc(16*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if d.watch != timer {
				return
			}
			b := d.Bounds
			pt := mygo.Screen.CursorScreenPoint()
			if pt.X < b.X || pt.Y < b.Y || pt.X >= b.X+b.Width || pt.Y >= b.Y+b.Height {
				gesture = unlockGesture{}
				timer.Reset(50 * time.Millisecond)
				return
			}
			if gesture.sample(time.Now(), pt, primaryDown()) {
				d.showUnlock(time.Now())
				return
			}
			timer.Reset(12 * time.Millisecond)
		})
	})
	d.watch = timer
}

func (d *Overlay) showUnlock(now time.Time) {
	if !d.Locked || d.hidden {
		return
	}
	d.stopUnlock()
	d.unlockUntil = now.Add(4 * time.Second)
	d.Invalidate()
}

var unlockIcon = toolIcon(`<rect x="5" y="10" width="14" height="11" rx="3"/><path d="M8 10V7a4 4 0 0 1 8 0M12 14v3"/>`)

func (d *Overlay) unlockButton(c *ui.Context, width float32) {
	if d.unlockUntil.IsZero() {
		return
	}
	if left := d.unlockUntil.Sub(c.Now()); left > 0 {
		c.After(left)
	} else {
		d.stopUnlock()
		d.updateInput()
		return
	}
	// Only the small chip becomes interactive; the rest stays click-through.
	r := mygo.Rectangle{X: (int(width) - 92) / 2, Y: 6, Width: 92, Height: 34}
	if d.overlay != nil && d.region != r {
		d.overlay.SetInputRegion([]mygo.Rectangle{r})
		d.overlay.SetIgnoreMouseEvents(false)
		d.region = r
	}
	b := ui.ButtonBase(c.Key("unlock")).Label("解锁歌词").Absolute().Left(float32(r.X)).Top(float32(r.Y)).Size(92, 34).Radius(17).Center().Cursor(ui.CursorPointer).Background(dark.Alpha(.94)).Border(1, gold.Alpha(.6)).OnClick(func() { d.Lock(false); d.edit(true) })
	if b.Hovered() {
		b.Background(ui.Hex("#40382a"))
	}
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, unlockIcon).Size(17, 17).TextColor(gold)
			ui.Text(c, "解锁").FontSize(14).TextColor(paper)
		})
	})
}
