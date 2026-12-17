// Package sourceflags renders the desktop catalog picker and its diagonal reveal.
package sourceflags

import (
	"github.com/egoist/mygo/ui"
	"math/rand/v2"
	"time"
)

type Item struct {
	Name, Sub string
	Ink       ui.Color
	Logo      ui.ImageSource
	RestTint  float32
}

const Limit = 5

var Keys = [Limit]ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5}
var numbers = [Limit]string{"01", "02", "03", "04", "05"}

type flag struct {
	Delay, duration, spun      time.Duration
	start, focusAt, spinAt     time.Time
	from, focusFrom, orbitFrom float32
	Focused                    bool
}

func clamp(t float32) float32  { return min(1, max(0, t)) }
func smooth(t float32) float32 { t = clamp(t); return t * t * (3 - 2*t) }
func Phase(now, start time.Time, span time.Duration) float32 {
	return clamp(float32(now.Sub(start)) / float32(span))
}

func (f flag) drop(now time.Time, open bool) float32 {
	if f.start.IsZero() {
		return 0
	}
	t := Phase(now, f.start.Add(f.Delay), f.duration)
	if !open {
		return f.from * (1 - smooth(t))
	}
	// A short stretch as the fabric reaches its full length, then a soft landing.
	x := t - 1
	return f.from + (1-f.from)*(1+2.32*x*x*x+1.32*x*x)
}
func (f flag) blend(now time.Time, from float32, duration time.Duration) float32 {
	t := smooth(Phase(now, f.focusAt, duration))
	if f.Focused {
		return from + (1-from)*t
	}
	return from * (1 - t)
}

type Picker struct {
	Sources  []Item
	Current  int
	Open     bool
	Since    time.Time
	veilFrom float32
	Flags    [Limit]flag
	rng      *rand.Rand
	Frozen   bool
}

func New(sources []Item, rng *rand.Rand) *Picker {
	return &Picker{Sources: sources[:min(len(sources), Limit)], rng: rng}
}
func (d *Picker) Veil(now time.Time) float32 {
	if d.Since.IsZero() {
		return 0
	}
	t := smooth(Phase(now, d.Since, 280*time.Millisecond))
	if d.Open {
		return d.veilFrom + (1-d.veilFrom)*t
	}
	return d.veilFrom * (1 - t)
}
func (d *Picker) Toggle(now time.Time) {
	if d.Frozen {
		return
	}
	order := d.rng.Perm(len(d.Sources))
	for i := range d.Sources {
		f := &d.Flags[i]
		f.from = f.drop(now, d.Open)
		f.start = now
		if !d.Open {
			f.Delay = time.Duration(order[i]*62+d.rng.IntN(24)) * time.Millisecond
			f.duration = time.Duration(510+d.rng.IntN(155)) * time.Millisecond
		} else {
			f.Delay = time.Duration(i) * 12 * time.Millisecond
			f.duration = 210 * time.Millisecond
		}
	}
	d.veilFrom, d.Since, d.Open = d.Veil(now), now, !d.Open
}

func (d *Picker) Banner(c *ui.Context, now time.Time, top float32, slot, i int, choose func()) {
	src, f := d.Sources[i], &d.Flags[i]
	progress := f.drop(now, d.Open)
	if now.Before(f.start.Add(f.Delay + f.duration)) {
		c.AnimationFrame()
	}
	if progress <= 0 {
		f.focusFrom, f.orbitFrom, f.Focused = 0, 0, false
		return
	}
	focus := f.blend(now, f.focusFrom, 310*time.Millisecond)
	orbit := f.blend(now, f.orbitFrom, 560*time.Millisecond)
	offset := float32(slot) - float32(len(d.Sources)-1)/2
	depth, dx := float32(1), 236*offset
	rest, lift := float32(558), float32(40)
	distance := max(offset, -offset)
	if len(d.Sources) == 5 {
		// Recede by one tier per side. Sum adjacent half-widths so the
		// gutters stay even as the flags, their artwork and hit areas shrink.
		const gap, shrink = 26, .15
		depth = 1 - shrink*distance
		dx = offset * (gap + bannerW*(1+depth)/2)
		rest, lift = 582-106*distance, 22
	} else if distance > .5 {
		rest = 490
	}
	x := 560 + dx - bannerW/2
	bottom := top + (rest+lift*focus-top)*progress
	// Size the cloth once in its own coordinates. Leave enough above the
	// window for the drop overshoot, even on the smallest outer flags.
	height := (rest + 84 - top) / depth
	body := height - bannerH
	b := ui.ButtonBase(c.Key(slot)).Label(src.Name).Role(ui.RoleRadio).Checked(i == d.Current).
		Absolute().Left(x).Top(rest-height).Size(bannerW, height).
		TransformOrigin(.5, 1).Translate(0, bottom-rest).Scale(depth, depth).
		Cursor(ui.CursorPointer).OnClick(choose)
	active := d.Open && (b.Hovered() || b.Focused())
	if d.Frozen {
		active = f.Focused
	}
	if active != f.Focused {
		if active {
			if orbit == 0 {
				f.spun = 0
			}
			f.spinAt = now
		} else {
			f.spun += now.Sub(f.spinAt)
		}
		f.Focused, f.focusFrom, f.orbitFrom, f.focusAt = active, focus, orbit, now
	}
	// Resume each pair of arcs from its last orientation instead of snapping back on exit.
	elapsed := f.spun
	if active {
		elapsed += now.Sub(f.spinAt)
	}
	current := i == d.Current
	if current {
		orbit = 1
		elapsed = now.Sub(d.Since)
	}
	if !d.Frozen && (current || active || orbit > 0 || focus > 0) {
		c.AnimationFrame()
	}
	b.Children(func() {
		// Blend two reusable textures instead of rerasterizing the flag's
		// gradient, notch and borders while the pointer moves between flags.
		fabric := func(key string, tint, opacity float32) {
			ui.Box(c.Key(key)).Absolute().Size(bannerW, height).IgnoreInput(true).Cache().Opacity(opacity).Draw(func(p *ui.Painter, r ui.Rect) {
				paintFabric(p, r, src.Ink, tint, current)
			})
		}
		fabric("cloth", src.RestTint, 1)
		fabric("tint", 1, focus)
		ui.Box(c.Key("detail")).Absolute().Size(bannerW, height).IgnoreInput(true).Draw(func(p *ui.Painter, r ui.Rect) {
			paintFlag(p, r, src.Ink, focus, orbit, float32(elapsed.Seconds()), current)
		})
		Label(c, numbers[slot], 0, body+46, bannerW, 13, 600, paper.Alpha(.7))
		scale := (58 + focus*5) / 63
		ui.Box(c.Key("Logo")).Absolute().Left((bannerW-63)/2.0).Top(body+201-31.5).Size(63, 63).Scale(scale, scale).Center().Children(func() { Logo(c, src, 63) })
		Label(c, src.Name, 0, body+320, bannerW, 24, 600, paper)
		Label(c, src.Sub, 0, body+359, bannerW, 11, 600, paper.Alpha(.66))
		if current {
			Label(c, "使用中", 0, body+403, bannerW, 12, 600, gold)
		}
	})
}

func Logo(c *ui.Context, src Item, size float32) {
	ui.Image(c, src.Logo).Size(size, size).TextColor(gold)
}
func Label(c *ui.Context, text string, x, y, w, size float32, weight int, Ink ui.Color) {
	ui.Box(c).Absolute().Left(x).Top(y).Size(w, size*1.5).Center().Children(func() { ui.Text(c, text).SingleLine().FontWeight(weight).FontSize(size).TextColor(Ink) })
}

func (d *Picker) Reset() {
	*d = Picker{Sources: d.Sources, Current: d.Current, rng: d.rng}
}

func Theme(id string) (string, ui.Color) {
	switch id {
	case "netease":
		return "NETEASE CLOUD", ui.Hex("#fa3949")
	case "qqmusic":
		return "QQ MUSIC", ui.Hex("#16d986")
	case "local":
		return "LOCAL LIBRARY", gold
	case "bilibili":
		return "BILIBILI", ui.Hex("#fb7299")
	default:
		return "PRIVATE SERVER", ui.Hex("#398dff")
	}
}

// Overlay uses a fixed design space so the cloth stays attached to the window edge.
func (d *Picker) Overlay(c *ui.Context, choose func(int), dismiss func(), page, pages int, turn func(int)) {
	now := c.Now()
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	v := d.Veil(now)
	if v < 1 {
		c.AnimationFrame()
	}
	scale := min(w/1120, h/720)
	top := (720 - h/scale) / 2
	if d.Open {
		c.OnShortcut(0, ui.KeyEscape, dismiss)
	}
	ui.Box(c.Key("source-stage")).Absolute().Size(w, h).Clip().Background(bg.Alpha(v)).Children(func() {
		ui.Box(c.Key("dismiss")).Absolute().Size(w, h).OnClick(dismiss)
		ui.Box(c.Key("cloth-stage")).Absolute().Size(1120, 720).Left((w-1120)/2).Top((h-720)/2).Scale(scale, scale).Children(func() {
			ui.Box(c.Key("backdrop")).Absolute().Size(1120, 720).IgnoreInput(true).Cache().Opacity(v).Draw(Backdrop).Children(func() {
				Label(c, "选择音源", 0, 620, 1120, 24, 600, paper)
				Label(c, "点击旗帜切换     /     ESC 返回", 0, 661, 1120, 13, 400, muted)
			})
			for i := range d.Sources {
				pick := func() { choose(i) }
				if d.Open {
					c.OnWindowShortcut(0, Keys[i], pick)
				}
				d.Banner(c, now, top, i, i, pick)
			}
			if pages > 1 && d.Open {
				for _, step := range []int{-1, 1} {
					if page+step < 0 || page+step >= pages {
						continue
					}
					txt, key := "上一页", ui.KeyLeft
					if step > 0 {
						txt, key = "下一页", ui.KeyRight
					}
					act := func() { turn(page + step) }
					c.OnWindowShortcut(0, key, act)
					ui.ButtonBase(c.Key(txt)).Label(txt).Absolute().Left(510+float32(step)*265).Top(621).Size(100, 40).Radius(14).Center().Background(paper.Alpha(.12)).Cursor(ui.CursorPointer).OnClick(act).Children(func() { ui.Text(c, txt).TextColor(paper) })
				}
			}
		})
	})
}
