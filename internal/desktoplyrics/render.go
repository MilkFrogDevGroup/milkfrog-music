package desktoplyrics

import (
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"milkfrog-music/internal/island"
	"milkfrog-music/internal/lyrics"
)

type row struct {
	index    int
	active   bool
	subtitle string
}

// Classify the original as a whole: a Japanese line may contain only kanji,
// and credits can be in a different language from the rest of a song.
func chinese(lines []lyrics.Line) bool {
	var han, letters, kana int
	for _, l := range lines {
		for _, r := range l.Text {
			if unicode.IsLetter(r) {
				letters++
			}
			switch {
			case unicode.Is(unicode.Han, r):
				han++
			case unicode.In(r, unicode.Hiragana, unicode.Katakana):
				kana++
			}
		}
	}
	return han > 0 && han*2 >= letters && kana*5 < han
}

// Keep previewed lines on the same baseline when their turn comes. Translations
// never inherit word times or cause the first line to reappear during the outro.
func (d *Overlay) rows(pos time.Duration) [2]row {
	pair := [2]row{{index: -1}, {index: -1}}
	if len(d.source) == 0 {
		return pair
	}
	i := lyrics.Index(d.source, pos)
	n := max(0, i)
	current := row{index: n, active: i >= 0}
	if text := strings.TrimSpace(d.Subtitles.Text(d.source[n])); text != "" && (d.Romanization || !d.isChinese) {
		return [2]row{current, {index: n, subtitle: text}}
	}
	pair[n%2] = current
	if n+1 < len(d.source) {
		pair[1-n%2] = row{index: n + 1}
	}
	return pair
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
	width, size float32
	family      string
	rows        [2]row
	lines       [2]shaped
}

func shape(family, text string, words []island.Word, size, limit float32, weight int) shaped {
	font := ui.Font{Family: family, Size: size, Weight: weight}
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

// Shape just the visible pair. Dragging an edge must not reflow the entire song.
func (d *Overlay) prepare(width, height float32, family string, rows [2]row) {
	width = max(100, width)
	height = max(60, height)
	size := min(float32(d.Size)*height/156, (height-12)/2.82, (width-48)/10)
	cache := &d.karaoke
	if cache.width != width || cache.size != size || cache.family != family {
		*cache = layoutCache{width: width, size: size, family: family}
	}
	for i, r := range rows {
		if r.index < 0 {
			cache.lines[i] = shaped{}
			continue
		}
		prev := cache.rows[i]
		if cache.lines[i].text != nil && prev.index == r.index && prev.subtitle == r.subtitle {
			continue
		}
		l := d.lines[r.index]
		if r.subtitle != "" {
			cache.lines[i] = shape(family, r.subtitle, nil, size*.70, width-48, 400)
		} else {
			cache.lines[i] = shape(family, l.Text, l.Words, size, width-48, 500)
		}
	}
	cache.rows = rows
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

func (d *Overlay) paint(p *ui.Painter, r ui.Rect, rows [2]row, pos time.Duration) {
	pair := rows[1].subtitle != ""
	center := r.X + r.W/2
	size := d.karaoke.size
	gap := size * 1.34
	if pair {
		gap *= .86
	}
	lines := d.karaoke.lines
	var middle [2]float32
	var extent float32
	for i, row := range rows {
		if row.index < 0 {
			continue
		}
		line := lines[i]
		middle[i] = center
		if !pair {
			middle[i] += float32(2*i-1) * min(72, (r.W-line.w-40)/2)
		}
		extent = max(extent, line.w/2+max(center-middle[i], middle[i]-center))
	}
	opacity := float32(d.Backdrop / 100)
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
		base := d.Pending
		if row.subtitle != "" {
			base = d.Subtitle
		}
		edge, shine := float32(-10), float32(0)
		if row.active && len(l.words) > 0 {
			edge, shine = l.sweep(pos)
		}
		l.draw(p, x, y, base, d.Sung, edge, shine)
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
