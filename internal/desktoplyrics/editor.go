package desktoplyrics

import (
	"math"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	toolsHeight = 46
	minWidth    = 360
	minHeight   = 92
)

// The toolbar grows above the lyrics. Save only the lyric rectangle.
func (d *Overlay) edit(on bool) {
	if d.editing == on || on && (d.hidden || d.Locked) {
		return
	}
	d.editing, d.paletteOpen = on, false
	d.resize.active = false
	if w := d.overlay; w != nil {
		b := w.ContentBounds()
		if on {
			b.Y = max(mygo.Screen.DisplayMatching(b).WorkArea.Y, b.Y-toolsHeight)
			b.Height += toolsHeight
			w.SetMinimumSize(minWidth, minHeight+toolsHeight)
		} else {
			b.Y += toolsHeight
			b.Height = max(minHeight, b.Height-toolsHeight)
			w.SetMinimumSize(0, 0)
			d.Bounds = b
		}
		// On Windows a native resize border turns the transparent popup into
		// a DWM-framed panel, painting a second rim outside our rounded corners.
		if runtime.GOOS != "windows" {
			w.SetResizable(on)
		}
		w.SetContentBounds(b)
		d.updateInput()
	}
	d.changed()
}

// Restrict pointer handling to the visible pair. Empty desktop space and
// periods without lyrics never swallow clicks.
func (d *Overlay) updateInput() {
	d.stopUnlock()
	if d.overlay == nil {
		return
	}
	if d.editing || d.Locked {
		d.overlay.SetInputRegion(nil)
		d.overlay.SetIgnoreMouseEvents(d.Locked)
		d.watchUnlock()
		d.region = mygo.Rectangle{}
		return
	}
	d.region = mygo.Rectangle{}
	d.overlay.SetIgnoreMouseEvents(true)
	d.overlay.SetInputRegion(nil)
}

func (d *Overlay) hitArea(width, height float32) {
	if d.overlay == nil || d.editing || d.Locked {
		return
	}
	cache := &d.karaoke
	w := max(cache.lines[0].w, cache.lines[1].w)
	if w <= 0 {
		if d.region.Width != 0 {
			d.updateInput()
		}
		return
	}
	if cache.rows[1].subtitle == "" {
		w += 144
	}
	w = min(width, w+40)
	h := min(height, cache.size*2.8+20)
	region := mygo.Rectangle{X: int((width - w) / 2), Y: int((height - h) / 2), Width: int(math.Ceil(float64(w))), Height: int(math.Ceil(float64(h)))}
	if region != d.region {
		d.overlay.SetInputRegion([]mygo.Rectangle{region})
		if d.region.Width == 0 {
			d.overlay.SetIgnoreMouseEvents(false)
		}
		d.region = region
	}
}

func (d *Overlay) Lock(on bool) {
	d.edit(false)
	d.Locked = on
	d.updateInput()
	d.changed()
}

func toolIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

var (
	prevIcon    = toolIcon(`<path fill="currentColor" d="M18 5 8 12l10 7Z"/><path stroke-width="2.6" d="M5 5v14"/>`)
	playIcon    = toolIcon(`<path fill="currentColor" d="M7 4v16l12-8Z"/>`)
	pauseIcon   = toolIcon(`<path stroke-width="4" d="M8 5.5v13M16 5.5v13"/>`)
	nextIcon    = toolIcon(`<path fill="currentColor" d="M6 5v14l10-7Z"/><path stroke-width="2.6" d="M19 5v14"/>`)
	paletteIcon = toolIcon(`<path d="M12 3a9 9 0 1 0 0 18c2 0 3-1.7 2-3.2-1.1-1.7-.4-3.3 1.6-3.3H18c2 0 3-1.5 3-3.3C21 6.7 17 3 12 3Z"/><circle cx="7.5" cy="12" r=".65"/><circle cx="10" cy="8" r=".65"/><circle cx="15" cy="8" r=".65"/>`)
	lockIcon    = toolIcon(`<rect x="5" y="10" width="14" height="11" rx="3"/><path d="M8 10V7a4 4 0 0 1 8 0v3M12 14v3"/>`)
	doneIcon    = toolIcon(`<path d="m4 12 5 5L20 6"/>`)
	closeIcon   = toolIcon(`<path d="M6 6l12 12M6 18 18 6"/>`)
)

func tool(c *ui.Context, label string, icon *ui.SVG, selected bool, fn func()) {
	key := label
	if icon == playIcon || icon == pauseIcon {
		key = "play-pause"
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(32, 32).Center().Radius(10)
	if fn != nil {
		b.Cursor(ui.CursorPointer).OnClick(fn)
	} else {
		b.Disabled(true).Opacity(.45)
	}
	bg, fg := paper.Alpha(.07), paper
	if selected {
		bg, fg = gold, dark
	} else if b.Hovered() {
		bg = paper.Alpha(.19)
		if icon == closeIcon {
			bg = ui.Hex("#da5164")
		}
	}
	b.Background(bg).Children(func() { ui.Icon(c, icon).Size(19, 19).TextColor(fg) })
}

func (d *Overlay) subtitleButton(c *ui.Context, text, name string, on, available bool, toggle func()) {
	hint := "切换" + name
	if !available {
		hint = "本曲暂无" + name
	}
	b := ui.ButtonBase(c.Key(name)).Label("切换"+name).Tooltip(hint).Checked(on).Size(32, 32).Center().Radius(10)
	bg, fg := paper.Alpha(.07), paper
	if on {
		bg, fg = gold, dark
	} else if b.Hovered() {
		bg = paper.Alpha(.19)
	}
	if !available {
		b.Opacity(.45)
	}
	if available || on {
		b.Cursor(ui.CursorPointer).OnClick(func() {
			toggle()
			if d.SubtitlesChanged != nil {
				d.SubtitlesChanged()
			}
		})
	} else {
		b.Disabled(true)
	}
	b.Background(bg).Children(func() { ui.Text(c, text).FontSize(15).FontWeight(600).TextColor(fg) })
}

func (d *Overlay) toolbar(c *ui.Context, playing bool) {
	width, _ := c.Size()
	gap := float32(6)
	if width < 400 {
		gap = 4
	}
	ui.Box(c).Absolute().Left(0).Top(toolsHeight).Bottom(0).Right(0).DragWindow()
	ui.Row(c).Absolute().Top(0).Left(10).Right(10).Height(toolsHeight).Gap(gap).AlignItems(ui.Center).Children(func() {
		if d.paletteOpen {
			for _, style := range palettes {
				b := ui.ButtonBase(c.Key(style.name)).Label(style.name).Tooltip(style.name).Size(26, 26).Radius(13).Center().Cursor(ui.CursorPointer).OnClick(func() {
					d.Sung, d.Pending, d.Subtitle = style.sung, style.pending, style.subtitle
					d.changed()
				})
				if d.Sung == style.sung || b.Hovered() {
					b.Border(1.5, paper)
				}
				b.Children(func() { ui.Box(c).Size(18, 18).Radius(9).Background(style.sung) })
			}
			if width >= 440 {
				ui.ButtonBase(c.Key("custom")).Label("自定义颜色").Padding(5, 10).Radius(9).Background(paper.Alpha(.1)).Cursor(ui.CursorPointer).OnClick(d.Customize).Children(func() { ui.Text(c, "自定义").FontSize(13).TextColor(paper) })
			}
		}
		if !d.paletteOpen {
			if width >= 420 {
				ui.Row(c).Height(36).DragWindow().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(40, 36).Draw(frog)
					if width >= 500 {
						ui.Text(c, "桌面歌词").Bold().FontSize(14).TextColor(paper).MarginRight(8)
					}
				})
			}
			tool(c, "上一首", prevIcon, false, d.Previous)
			if playing {
				tool(c, "暂停", pauseIcon, false, d.TogglePlay)
			} else {
				tool(c, "播放", playIcon, false, d.TogglePlay)
			}
			tool(c, "下一首", nextIcon, false, d.Next)
		}
		ui.Box(c).Grow(1).Height(36).DragWindow()
		if !d.paletteOpen {
			d.subtitleButton(c, "译", "翻译", d.Translation, d.available.Translation, d.ToggleTranslation)
			d.subtitleButton(c, "音", "音译", d.Romanization, d.available.Romanization, d.ToggleRomanization)
		}
		tool(c, "调色板", paletteIcon, d.paletteOpen, func() { d.paletteOpen = !d.paletteOpen; d.Invalidate() })
		tool(c, "锁定并穿透", lockIcon, false, func() { d.Lock(true) })
		tool(c, "完成编辑", doneIcon, true, func() { d.edit(false) })
		tool(c, "关闭歌词", closeIcon, false, d.Close)
	})
	d.resize.handles(c)
}

// Measure from the press in screen coordinates: resizing from the left or
// top moves the window under the pointer, invalidating local drag deltas.
type editorResize struct {
	bounds func() mygo.Rectangle
	cursor func() mygo.Point
	apply  func(mygo.Rectangle)
	active bool
	start  mygo.Rectangle
	origin mygo.Point
}

func (r *editorResize) handles(c *ui.Context) {
	held := false
	handle := func(e ui.Element, x, y int) {
		_, _, down := e.Dragged()
		if !down || r.apply == nil {
			return
		}
		held = true
		pt := r.cursor()
		if !r.active {
			r.start, r.origin, r.active = r.bounds(), pt, true
			return
		}
		b := r.start
		b.Width = max(minWidth, b.Width+x*(pt.X-r.origin.X))
		b.Height = max(minHeight+toolsHeight, b.Height+y*(pt.Y-r.origin.Y))
		if x < 0 {
			b.X += r.start.Width - b.Width
		}
		if y < 0 {
			b.Y += r.start.Height - b.Height
		}
		if b != r.bounds() {
			r.apply(b)
		}
	}
	if runtime.GOOS == "windows" {
		const edge = 6
		handle(ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(edge).Cursor(ui.CursorResizeNS), 0, -1)
		handle(ui.Box(c).Absolute().Bottom(0).Left(0).Right(0).Height(edge).Cursor(ui.CursorResizeNS), 0, 1)
		handle(ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(edge).Cursor(ui.CursorResizeEW), -1, 0)
		handle(ui.Box(c).Absolute().Right(0).Top(0).Bottom(0).Width(edge).Cursor(ui.CursorResizeEW), 1, 0)
		handle(ui.Box(c).Absolute().Left(0).Top(0).Size(12, 12).Cursor(ui.CursorResizeNWSE), -1, -1)
		handle(ui.Box(c).Absolute().Right(0).Top(0).Size(12, 12).Cursor(ui.CursorResizeNESW), 1, -1)
		handle(ui.Box(c).Absolute().Left(0).Bottom(0).Size(16, 16).Cursor(ui.CursorResizeNESW), -1, 1)
	}
	handle(ui.Box(c).Absolute().Bottom(0).Right(0).Size(24, 24).Label("缩放歌词").Cursor(ui.CursorResizeNWSE), 1, 1)
	r.active = held
}

func drawGrip(p *ui.Painter, r ui.Rect) {
	x, y := r.X+r.W-8, r.Y+r.H-8
	for _, n := range []float32{5, 10} {
		p.StrokePolyline([][2]float32{{x - n, y}, {x, y - n}}, 1.6, muted)
	}
}
