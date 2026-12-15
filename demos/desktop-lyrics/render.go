package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"milkfrog-music/internal/island"
	"milkfrog-music/internal/lyrics"
)

type row struct {
	index               int
	active, translation bool
}

// Keep a previewed line on the same baseline when its turn comes. A translation
// is never assigned the next line's clock or the original's word boundaries.
func (d *demo) rows(pos time.Duration) [2]row {
	s := samples[d.sampleIndex]
	i := lyrics.Index(s.lines, pos)
	if i < 0 {
		return [2]row{{index: 0}, {index: -1}}
	}
	current := row{index: i, active: true}
	if d.translated && !s.chinese && strings.TrimSpace(s.lines[i].Translation) != "" {
		return [2]row{current, {index: i, translation: true}}
	}
	// The review samples loop. Their even line counts keep the next cue in place.
	next := row{index: (i + 1) % len(s.lines)}
	if i%2 == 1 {
		return [2]row{next, current}
	}
	return [2]row{current, next}
}

type span struct {
	x, width   float32
	start, end time.Duration
}
type shaped struct {
	text  *ui.TextLayout
	w, h  float32
	words []span
	fill  *shader.Values
}
type layoutCache struct {
	width, size             float32
	originals, translations []shaped
}

func shape(text string, words []island.Word, size, limit float32, weight int) shaped {
	font := ui.Font{Family: island.Family(), Size: size, Weight: weight}
	layout := ui.ShapeText(text, font, 0)
	w, h := layout.Size()
	if w > limit {
		font.Size *= limit / w
		layout = ui.ShapeText(text, font, 0)
		w, h = layout.Size()
	}
	out := shaped{text: layout, w: w, h: h, fill: lyricFace.NewValues()}
	for _, word := range words {
		rects := layout.SelectionRects(ui.TextInputRange{Start: word.From, End: word.To})
		if len(rects) == 0 {
			continue
		}
		left, right := rects[0].X, rects[0].X
		for _, r := range rects {
			left = min(left, r.X)
			right = max(right, r.X+r.W)
		}
		out.words = append(out.words, span{left, right - left, word.Start, word.End})
	}
	return out
}

func (d *demo) prepare(width, height float32) {
	width = max(100, width)
	height = max(60, height)
	// Scale both lanes together before fitting unusually long individual lines.
	size := min(float32(d.size)*height/156, (height-12)/2.82, (width-48)/10)

	if d.karaoke.width == width && d.karaoke.size == size {
		return
	}
	cache := layoutCache{width: width, size: size}
	for _, l := range d.model.Lines {
		cache.originals = append(cache.originals, shape(l.Text, l.Words, size, width-48, 500))
		cache.translations = append(cache.translations, shape(l.Translation, nil, size*.70, width-48, 400))
	}
	d.karaoke = cache
}

// One sweep over a fully shaped line preserves kerning and whitespace. Hold the
// previous edge in gaps, sweep the entire timed word, and never divide by zero.
func (l shaped) sweep(pos time.Duration) (edge, glint float32) {
	var x float32
	for _, w := range l.words {
		if pos < w.start {
			return x, 0
		}
		if pos < w.end {
			fraction := float32(float64(pos-w.start) / float64(w.end-w.start))
			return w.x + w.width*fraction, min(1, min(fraction, 1-fraction)*12)
		}
		x = w.x + w.width
	}
	return l.w + 2, 0
}

func (d *demo) paint(p *ui.Painter, r ui.Rect, rows [2]row, pos time.Duration) {
	pair := rows[1].translation
	center := r.X + r.W/2
	size := d.karaoke.size
	gap := size * 1.34
	if pair {
		gap *= .86
	}
	var lines [2]shaped
	var middle [2]float32
	var extent float32
	for i, row := range rows {
		if row.index < 0 {
			continue
		}
		line := d.karaoke.originals[row.index]
		if row.translation {
			line = d.karaoke.translations[row.index]
		}
		lines[i] = line
		middle[i] = center
		if !pair {
			middle[i] += float32(2*i-1) * min(72, (r.W-line.w-40)/2)
		}
		extent = max(extent, line.w/2+max(center-middle[i], middle[i]-center))
	}
	opacity := float32(d.backdrop / 100)
	if d.editing {
		opacity = 0
	}
	if opacity > 0 {
		h := min(r.H, gap+size*1.36+18)
		p.Fill(ui.Rect{X: center - extent - 18, Y: r.Y + (r.H-h)/2, W: 2*extent + 36, H: h}, ui.Hex("#11141b").Alpha(opacity), 20)
	}
	for i, row := range rows {
		if row.index < 0 {
			continue
		}
		l := lines[i]
		x := middle[i] - l.w/2
		y := r.Y + (r.H-l.h)/2 + (float32(i)-.5)*gap
		if pair {
			y += size * .075
		}
		base := d.pending
		if row.translation {
			base = d.subtitle
		}
		edge, shine := float32(-10), float32(0)
		if row.active {
			edge, shine = l.sweep(pos)
		}
		l.draw(p, x, y, base, d.sung, edge, shine)
	}
}

// Keep the vertical tint soft and continuous. Only the timed sweep adds
// a bright reflection, clipped to the shape of the glyphs.
var lyricFace = shader.MustCompile(`package main
var Pending vec4
var Sung vec4
var Axis float
var Shine float
func Fragment(dst vec4, pos vec2) vec4 {
 h:=rectSize().y
 t:=clamp(pos.y/h,0,1)
 dx:=pos.x-Axis+(t-.5)*h*.14*Shine
 soft:=max(.5,h*.06*Shine)
 played:=1-smoothstep(-soft,soft,dx)
 base:=mix(Pending,Sung,played)
 top:=1-smoothstep(.10,.66,t)
 foot:=smoothstep(.32,.92,t)
 warm:=smoothstep(.0,.36,Sung.r-Sung.b)
 tint:=mix(vec3(.91,.95,1),mix(vec3(.81,.94,1),vec3(1,.84,.66),warm),played)
 face:=mix(base.rgb,vec3(1),.32*top)
 face*=mix(vec3(1),tint,foot)
 band:=1-smoothstep(.008,.12,abs(dx)/h)
 rim:=1-smoothstep(.045,.22,abs(dx)/h)
 face=mix(face,Sung.rgb,.43*rim*Shine)
 face=mix(face,vec3(1),.96*band*Shine)
 return vec4(face*base.a,base.a)
}`)
var (
	pendingUniform = lyricFace.Uniform("Pending")
	sungUniform    = lyricFace.Uniform("Sung")
	axisUniform    = lyricFace.Uniform("Axis")
	shineUniform   = lyricFace.Uniform("Shine")
)

func (l shaped) draw(p *ui.Painter, x, y float32, base, sung ui.Color, edge, shine float32) {
	if l.w <= 0 || l.h <= 0 {
		return
	}
	// A fine keyline keeps the lighter strokes readable on bright wallpaper
	// without adding a second, extruded face below the baseline.
	ink := ui.Hex("#10131d")
	radius := min(1.25, max(.65, l.h*.018))
	p.TextLayout(l.text, x, y+radius*1.7, ink.Alpha(.40))
	for _, dir := range [][2]float32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		p.TextLayout(l.text, x+radius*dir[0], y+radius*dir[1], ink.Alpha(.55))
	}
	values := l.fill.Color(pendingUniform, base).Color(sungUniform, sung).Float(axisUniform, edge).Float(shineUniform, shine)
	lyricFace.Fill(p, ui.Rect{X: x, Y: y, W: l.w, H: l.h}, shader.Options{Values: values}, func() { p.TextLayout(l.text, x, y, ui.RGB(255, 255, 255)) })
}
