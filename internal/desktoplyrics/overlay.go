// Package desktoplyrics draws a movable two-line overlay. The player supplies
// the lyric snapshot, the clock and the transport actions.
package desktoplyrics

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/island"
	"milkfrog-music/internal/lyrics"
)

type Options struct {
	Locked   bool           `json:"locked"`
	Size     float64        `json:"size"`
	Backdrop float64        `json:"backdrop"`
	Sung     ui.Color       `json:"sung"`
	Pending  ui.Color       `json:"pending"`
	Subtitle ui.Color       `json:"subtitle"`
	Bounds   mygo.Rectangle `json:"bounds"`
}

func Defaults() Options {
	p := palettes[0]
	return Options{Size: 44, Sung: p.sung, Pending: p.pending, Subtitle: p.subtitle}
}

type Frame struct {
	Lines    []lyrics.Line
	Position time.Duration
	Playing  bool
	Loading  bool
	Family   string
}

type Overlay struct {
	watch       *time.Timer
	unlockUntil time.Time
	*Options
	*lyrics.Subtitles
	SubtitlesChanged             func()
	Playback                     func() Frame
	Changed, Close               func()
	Previous, TogglePlay, Next   func()
	overlay, panel               *mygo.Window
	resize                       editorResize
	hidden, editing, paletteOpen bool
	region                       mygo.Rectangle
	source                       []lyrics.Line
	lines                        []island.Line
	isChinese                    bool
	available                    lyrics.Subtitles
	karaoke                      layoutCache
}

func (d *Overlay) Invalidate() {
	if d.overlay != nil && !d.hidden {
		d.overlay.Invalidate()
	}
}

func (d *Overlay) changed() {
	d.Invalidate()
	if d.panel != nil {
		d.panel.Invalidate()
	}
	if d.Changed != nil {
		d.Changed()
	}
}

// Keep the editor reachable when a saved monitor is disconnected.
func fit(bounds, area mygo.Rectangle) mygo.Rectangle {
	if bounds.Width < minWidth || bounds.Height < minHeight {
		w := min(940, area.Width-24)
		bounds = mygo.Rectangle{X: area.X + (area.Width-w)/2, Y: area.Y + area.Height - 182, Width: w, Height: 156}
	}
	bounds.Width = min(bounds.Width, area.Width)
	bounds.Height = min(bounds.Height, max(minHeight, area.Height-toolsHeight))
	bounds.X = max(area.X, min(area.X+area.Width-bounds.Width, bounds.X))
	bounds.Y = max(area.Y+toolsHeight, min(area.Y+area.Height-bounds.Height, bounds.Y))
	return bounds
}

func (d *Overlay) place() {
	area := mygo.Screen.PrimaryDisplay().WorkArea
	if d.Bounds.Width > 0 {
		area = mygo.Screen.DisplayMatching(d.Bounds).WorkArea
	}
	d.Bounds = fit(d.Bounds, area)
	d.overlay.SetContentBounds(d.Bounds)
	d.updateInput()
	d.Invalidate()
}

func (d *Overlay) Reset() {
	d.edit(false)
	d.Bounds = mygo.Rectangle{}
	if d.overlay != nil {
		d.place()
	}
	d.changed()
}

func (d *Overlay) Show() {
	if d.overlay != nil && !d.hidden {
		return
	}
	if d.overlay == nil {
		d.Size = max(24, min(52, d.Size))
		d.Backdrop = max(0, min(90, d.Backdrop))
		w := mygo.NewWindow(mygo.WindowOptions{Title: "奶蛙音乐 · 双排歌词", Panel: true, Hidden: true, Frameless: true, Transparent: true, DisableShadow: true, DisableResize: true, Width: 940, Height: 156, Content: ui.View(d.view)})
		d.overlay = w
		d.resize = editorResize{bounds: w.ContentBounds, cursor: mygo.Screen.CursorScreenPoint, apply: w.SetContentBounds}
		w.SetAlwaysOnTop(true)
		off := mygo.Screen.OnDisplaysChanged(func() {
			if d.overlay == w && !d.hidden {
				d.edit(false)
				d.place()
			}
		})
		w.OnClosed(func() {
			d.stopUnlock()
			off()
			d.overlay, d.resize = nil, editorResize{}
			d.editing, d.paletteOpen = false, false
			d.Close()
		})
	}
	d.hidden = false
	d.place()
	d.overlay.ShowInactive()
}

func (d *Overlay) Hide() {
	d.edit(false)
	d.hidden = true
	d.stopUnlock()
	if d.panel != nil {
		d.panel.Close()
	}
	if d.overlay != nil {
		d.overlay.Hide()
	}
	d.setLines(nil)
}

func (d *Overlay) Customize() {
	if d.panel == nil {
		d.panel = mygo.NewWindow(mygo.WindowOptions{Title: "双排歌词 · 字号与配色", Width: 466, Height: 228, DisableResize: true, Content: ui.View(d.controls)})
		d.panel.SetAlwaysOnTop(true)
		// The controls bind to Options directly. Persist on close, not on every slider tick.
		d.panel.OnClosed(func() { d.panel = nil; d.changed() })
	}
	if d.panel.IsMinimized() {
		d.panel.Restore()
	}
	d.panel.Show()
	d.panel.Focus()
}

func (d *Overlay) setLines(lines []lyrics.Line) {
	// The player replaces the immutable slice on a source refresh, even for
	// the same song. Holding the previous slice prevents pointer reuse.
	if len(lines) == len(d.source) && (len(lines) == 0 || &lines[0] == &d.source[0]) {
		return
	}
	d.source = lines
	d.lines = island.MapLines(lines)
	d.isChinese = chinese(lines)
	d.available = lyrics.AvailableSubtitles(lines)
	d.available.Translation = d.available.Translation && !d.isChinese
	d.karaoke = layoutCache{}
}

func (d *Overlay) view(c *ui.Context) {
	c.Root().Background(ui.Transparent)
	if d.hidden {
		return
	}
	f := d.Playback()
	d.setLines(f.Lines)
	width, height := c.Size()
	box := ui.Box(c).Fill()
	if d.editing {
		height -= toolsHeight
		box.Radius(16).Clip().Background(ui.Hex("#171a24").Alpha(.89)).Border(1, ui.Hex("#a8b1ca").Alpha(.5))
	} else if !d.Locked && len(d.lines) > 0 {
		box.Label("编辑桌面歌词").Cursor(ui.CursorPointer).OnClick(func() { d.edit(true) })
	}
	rows := d.rows(f.Position)
	d.prepare(width, height, f.Family, rows)
	d.hitArea(width, height)
	if f.Playing && !f.Loading && len(d.lines) > 0 {
		d.schedule(c, f.Position)
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if d.editing {
			r.Y += toolsHeight
			r.H -= toolsHeight
			drawGrip(p, r)
		}
		if len(d.lines) > 0 {
			d.paint(p, r, rows, f.Position)
		}
	})
	if d.editing {
		box.Children(func() { d.toolbar(c, f.Playing) })
	} else if d.Locked {
		d.unlockButton(c, width)
	}
}

// Only an active sweep needs continuous frames. Wait for the next word or
// line in gaps, and let player notifications wake a paused or finished view.
func (d *Overlay) schedule(c *ui.Context, pos time.Duration) {
	i := lyrics.Index(d.source, pos)
	var next time.Duration
	if i+1 < len(d.lines) {
		next = d.lines[i+1].At - pos
	}
	if i >= 0 {
		for _, word := range d.lines[i].Words {
			if pos >= word.End {
				continue
			}
			if pos >= word.Start {
				c.AnimationFrame()
				return
			}
			if next == 0 || word.Start-pos < next {
				next = word.Start - pos
			}
			break
		}
	}
	if next > 0 {
		c.After(min(250*time.Millisecond, next))
	}
}
