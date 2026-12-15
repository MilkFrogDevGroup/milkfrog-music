package main

import (
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	toolsHeight = 46
	minWidth    = 360
	minHeight   = 92
)

// The toolbar grows above the lyrics. Only the content rectangle (without
// Windows resize borders or toolbar) survives leaving the editor.
func (d *demo) edit(on bool) {
	if d.editing == on || on && (d.hidden || d.locked || d.islandMode) {
		return
	}
	d.editing, d.paletteOpen = on, false
	if w := d.overlay; w != nil {
		b := w.ContentBounds()
		if on {
			b.Y = max(mygo.Screen.DisplayMatching(b).WorkArea.Y, b.Y-toolsHeight)
			b.Height += toolsHeight
			w.SetMinimumSize(minWidth+16, minHeight+toolsHeight+8)
		} else {
			b.Y += toolsHeight
			b.Height = max(minHeight, b.Height-toolsHeight)
			w.SetMinimumSize(0, 0)
			d.desktopBounds = b
		}
		w.SetResizable(on)
		w.SetContentBounds(b)
		d.updateInput()
	}
	d.refresh()
}

func (d *demo) updateInput() {
	w := d.overlay
	if w == nil {
		return
	}
	w.SetIgnoreMouseEvents(d.islandMode || d.locked)
	if d.editing || d.islandMode || d.locked {
		w.SetInputRegion(nil)
		return
	}
	// Leave the unused sides of a wide, transparent window click-through.
	b := w.ContentBounds()
	d.prepare(float32(b.Width), float32(b.Height))
	var widest float32
	for _, l := range d.karaoke.originals {
		widest = max(widest, l.w+144)
	}
	for _, l := range d.karaoke.translations {
		widest = max(widest, l.w)
	}
	width := min(b.Width, int(math.Ceil(float64(widest)))+40)
	height := min(b.Height, int(d.karaoke.size*2.8)+20)
	w.SetInputRegion([]mygo.Rectangle{{X: (b.Width - width) / 2, Y: (b.Height - height) / 2, Width: width, Height: height}})
}

func (d *demo) lock(on bool) {
	d.edit(false)
	d.locked = on
	d.updateInput()
	d.refresh()
}

func (d *demo) hideLyrics() {
	d.edit(false)
	d.hidden = true
	if d.overlay != nil {
		d.overlay.Hide()
	}
	d.refresh()
}

func (d *demo) showLyrics() {
	d.hidden = false
	if d.overlay != nil {
		d.overlay.ShowInactive()
	}
	d.refresh()
}

func toolIcon(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

var (
	paletteIcon = toolIcon(`<path d="M12 3a9 9 0 1 0 0 18c2 0 3-1.7 2-3.2-1.1-1.7-.4-3.3 1.6-3.3H18c2 0 3-1.5 3-3.3C21 6.7 17 3 12 3Z"/><circle cx="7.5" cy="12" r=".65"/><circle cx="10" cy="8" r=".65"/><circle cx="15" cy="8" r=".65"/>`)
	lockIcon    = toolIcon(`<rect x="5" y="10" width="14" height="11" rx="3"/><path d="M8 10V7a4 4 0 0 1 8 0v3M12 14v3"/>`)
	doneIcon    = toolIcon(`<path d="m4 12 5 5L20 6"/>`)
	closeIcon   = toolIcon(`<path d="M6 6l12 12M6 18 18 6"/>`)
)

func tool(c *ui.Context, label string, icon *ui.SVG, selected bool, fn func()) {
	b := ui.ButtonBase(c.Key(label)).Label(label).Tooltip(label).Size(32, 32).Center().Radius(10).Cursor(ui.CursorPointer).OnClick(fn)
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

func (d *demo) toolbar(c *ui.Context) {
	width, _ := c.Size()
	ui.Box(c).Absolute().Left(0).Top(toolsHeight).Bottom(0).Right(0).DragWindow()
	ui.Row(c).Absolute().Top(0).Left(10).Right(10).Height(toolsHeight).Gap(6).AlignItems(ui.Center).Children(func() {
		if d.paletteOpen {
			for _, style := range palettes {
				b := ui.ButtonBase(c.Key(style.name)).Label(style.name).Tooltip(style.name).Size(26, 26).Radius(13).Center().Cursor(ui.CursorPointer).OnClick(func() {
					d.sung, d.pending, d.subtitle = style.sung, style.pending, style.subtitle
					d.refresh()
				})
				if d.sung == style.sung || b.Hovered() {
					b.Border(1.5, paper)
				}
				b.Children(func() { ui.Box(c).Size(18, 18).Radius(9).Background(style.sung) })
			}
			if width >= 440 {
				ui.ButtonBase(c.Key("custom")).Label("自定义颜色").Padding(5, 10).Radius(9).Background(paper.Alpha(.1)).Cursor(ui.CursorPointer).OnClick(func() {
					if d.panel != nil {
						if d.panel.IsMinimized() {
							d.panel.Restore()
						}
						d.panel.Show()
						d.panel.Focus()
					}
				}).Children(func() { ui.Text(c, "自定义").FontSize(13).TextColor(paper) })
			}
		}
		ui.Row(c).Grow(1).Height(36).DragWindow().Gap(10).AlignItems(ui.Center).Children(func() {
			if !d.paletteOpen {
				ui.Box(c).Size(40, 36).Draw(frog)
				ui.Text(c, "桌面歌词").Bold().FontSize(14).TextColor(paper)
				if width > 520 {
					ui.Text(c, "拖动歌词移动窗口 · 拖动边缘缩放").FontSize(12).TextColor(muted)
				}
			}
		})
		tool(c, "调色板", paletteIcon, d.paletteOpen, func() { d.paletteOpen = !d.paletteOpen; d.refresh() })
		tool(c, "锁定并穿透", lockIcon, false, func() { d.lock(true) })
		tool(c, "完成编辑", doneIcon, true, func() { d.edit(false) })
		tool(c, "关闭歌词", closeIcon, false, d.hideLyrics)
	})
	// Also give the visible corner inside the native resize border a hit target.
	grip := ui.Box(c).Absolute().Bottom(0).Right(0).Size(24, 24).Label("缩放歌词").Cursor(ui.CursorResizeNWSE)
	if dx, dy, moved := grip.Dragged(); moved && (dx != 0 || dy != 0) {
		w, h := c.Size()
		nw, nh := max(minWidth, int(math.Round(float64(w+dx)))), max(minHeight+toolsHeight, int(math.Round(float64(h+dy))))
		if d.resizeContent != nil {
			d.resizeContent(nw, nh)
		}
	}
}

func drawGrip(p *ui.Painter, r ui.Rect) {
	x, y := r.X+r.W-8, r.Y+r.H-8
	for _, n := range []float32{5, 10} {
		p.StrokePolyline([][2]float32{{x - n, y}, {x, y - n}}, 1.6, muted)
	}
}
