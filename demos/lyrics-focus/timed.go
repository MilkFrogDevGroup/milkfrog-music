package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"rookie-music/internal/lyrics"
)

// Like the production island renderer, sweep through native glyph masks using
// word times and UTF-16 selection geometry. Wrapped pieces share one progress.
var wordSweep = shader.MustCompile(`package main
var Axis float
var Feather float
func Fragment(dst vec4, pos vec2) vec4 {
 bright := 1-smoothstep(Axis-Feather, Axis+Feather, pos.x)
 v := .33 + .67*bright
 return vec4(v,v,v,v)
}`)
var sweepAxis = wordSweep.Uniform("Axis")
var sweepFeather = wordSweep.Uniform("Feather")

type timedWord struct {
	timing lyrics.Word
	rects  []ui.Rect
	width  float32
}
type timedLayout struct {
	text   *ui.TextLayout
	words  []timedWord
	height float32
	values *shader.Values
}

func wordProgress(w lyrics.Word, pos time.Duration) float32 {
	if pos < w.Start {
		return 0
	}
	if pos >= w.End {
		return 1
	}
	return float32(float64(pos-w.Start) / float64(max(time.Millisecond, w.End-w.Start)))
}
func (a *demo) lineLayout(index int, width float32) *timedLayout {
	key := fmt.Sprintf("%d/%d/%g/%s", a.song, index, width, a.font)
	if l := a.layouts[key]; l != nil {
		return l
	}
	line := a.current().lines[index]
	layout := ui.ShapeText(line.text, ui.Font{Family: a.font, Size: 24, Weight: 750, LineHeight: 1.22}, width)
	_, h := layout.Size()
	l := &timedLayout{text: layout, height: h, values: wordSweep.NewValues()}
	offset := 0
	for _, w := range a.current().words[index] {
		// Parser tokens may omit inter-character whitespace. Locate each token in
		// the original text, then exclude spaces from the moving-light distance.
		text := strings.TrimSpace(w.Text)
		rel := strings.Index(line.text[offset:], text)
		if rel < 0 {
			continue
		}
		start := offset + rel
		end := start + len(text)
		from := len(utf16.Encode([]rune(line.text[:start])))
		to := from + len(utf16.Encode([]rune(text)))
		tw := timedWord{timing: w, rects: layout.SelectionRects(ui.TextInputRange{Start: from, End: to})}
		for _, r := range tw.rects {
			tw.width += r.W
		}
		l.words = append(l.words, tw)
		offset = end
	}
	// Bound retained geometry across window resizing, rather than accumulating
	// a new copy for every transient width during a drag.
	if len(a.layouts) > 64 {
		clear(a.layouts)
	}
	a.layouts[key] = l
	return l
}
func (a *demo) timedText(c *ui.Context, index int, width float32) {
	l := a.lineLayout(index, width)
	moving := a.playing && c.WindowActive()
	ui.Box(c).FillWidth().Height(l.height).Draw(func(p *ui.Painter, r ui.Rect) {
		pos := a.at(p.Now())
		active := a.lineAt(pos)
		if index != active || len(l.words) == 0 {
			col := white.Alpha(.33)
			if index == active {
				col = white
			}
			p.TextLayout(l.text, r.X, r.Y, col)
			return
		}
		for _, w := range l.words {
			progress := wordProgress(w.timing, time.Duration(pos*1e9))
			traversed := float32(0)
			feather := min(float32(8), w.width*.24)
			distance := (w.width+2*feather)*progress - feather
			for _, sel := range w.rects {
				clip := ui.Rect{X: r.X + sel.X, Y: r.Y + sel.Y, W: sel.W, H: sel.H}
				p.Clip(clip, 0, func() {
					if progress == 0 {
						p.TextLayout(l.text, r.X, r.Y, white.Alpha(.33))
						return
					}
					if progress == 1 {
						p.TextLayout(l.text, r.X, r.Y, white)
						return
					}
					values := l.values.Float(sweepAxis, sel.X+distance-traversed).Float(sweepFeather, feather)
					wordSweep.Fill(p, ui.Rect{X: r.X, Y: r.Y, W: r.W, H: l.height}, shader.Options{Values: values}, func() { p.TextLayout(l.text, r.X, r.Y, white) })
				})
				traversed += sel.W
			}
		}
		if moving {
			p.AnimationFrameRate(60)
		}
	})
}
