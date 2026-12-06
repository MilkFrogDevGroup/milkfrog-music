package classic

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

var white = ui.RGB(255, 255, 255)

// stageLead is how long before its first word 倾诉 shows a part of a line.
const stageLead = 250 * time.Millisecond

// stageView draws a stage: the words of what plays and the bar under them.
type stageView struct {
	e      *skin.Env
	accent ui.Color
	style  string
	sparks bool
}

// stagePane is the stage as the whole of what shows, its bar along the foot.
func stagePane(e *skin.Env, s scene.Stage) ui.Element {
	v := stageView{e: e, accent: s.Light, style: s.Style, sparks: s.Sparks}
	return ui.Column(e.Context).Grow(1).MinHeight(0).Children(func() {
		v.stage(s)
		v.stageBar(s.Player)
	})
}

// stage shows the lyrics of what plays on the whole stage.
func (v *stageView) stage(s scene.Stage) {
	e, c := v.e, v.e.Context
	w, h := c.Size()
	f := s.Size
	box := ui.Box(c.Key("stage")).Grow(1)
	hs, dim := quietDim(c, box, s.Track, s.Quiet)
	if len(s.Lines) == 0 {
		box.Children(func() {
			inner := ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center()
			if dim > 0.98 {
				inner.Invisible()
			} else if dim > 0.01 {
				inner.Opacity(1 - (1-quietFaded)*dim)
			}
			inner.Children(func() {
				if !s.Loaded {
					stageSkeleton(c, f, w)
					return
				}
				ui.Text(c, "纯音乐，请欣赏").FontSize(28).FontWeight(800).TextColor(white.Alpha(0.4))
			})
			stageQuiet(e, hs, dim, f, w)
		})
		return
	}
	pos := s.Position
	cur := s.Active
	// Under a hot comment there is nothing to move: the quiet asks for
	// the frame where it ends.
	if s.Player.Playing && !(s.Quiet != nil && dim > 0.98) {
		// 倾诉 shows a part of a line a little before it is sung.
		lead := 80 * time.Millisecond
		if s.Style == "tilt" {
			lead = stageLead
		}
		// Word timing is the source's when it has it; otherwise it is
		// spread over the line (lyrics.SpreadWords), and the stage moves
		// on that estimate the same way.
		stageNextFrame(c, s.Lines, cur, pos, lead)
	}

	box.Children(func() {
		inner := ui.Box(c.Key("sung")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough()
		if dim > 0.98 {
			inner.Invisible()
		} else if dim > 0.01 {
			inner.Opacity(1 - (1-quietFaded)*dim)
		}
		inner.Children(func() {
			// The line before goes as the new one comes.
			if cur > 0 {
				gone := float32((pos - s.Lines[cur].At).Seconds()) / 0.4
				if gone < 1 {
					v.stageLine(&s.Lines[cur-1], pos, f, w, h, 1-easeOutCubic(gone))
				}
			}
			switch {
			case cur < 0:
				interlude(c, pos, 0, s.Lines[0].At)
			case cur+1 < len(s.Lines) && pos > s.Lines[cur].End+time.Second && s.Lines[cur+1].At-s.Lines[cur].End > 4*time.Second:
				// A long break before the next line.
				interlude(c, pos, s.Lines[cur].End, s.Lines[cur+1].At)
			default:
				v.stageLine(&s.Lines[cur], pos, f, w, h, 1)
			}

			// The translation, and the line coming next, along the foot.
			ui.Column(c).Absolute().Left(0).Right(0).Bottom(24).AlignItems(ui.Center).Gap(8).PassThrough().Children(func() {
				if cur >= 0 && s.Lines[cur].Translation != "" {
					ui.Text(c.Key("translation"), s.Lines[cur].Translation).FontSize(18).FontWeight(600).TextColor(white.Alpha(0.72)).TextAlign(ui.Center)
				}
				if cur+1 < len(s.Lines) {
					ui.Text(c.Key("next"), s.Lines[cur+1].Text).FontSize(14).TextColor(white.Alpha(0.32)).TextAlign(ui.Center).SingleLine()
				}
			})
		})
	})
	stageQuiet(e, hs, dim, f, w)
}

// stageSkeleton is stageLine's words while the lyrics load.
func stageSkeleton(c *ui.Context, f, w float32) {
	s := newBones(c)
	ui.Row(c).Wrap().Justify(ui.Center).AlignItems(ui.Center).Padding(0, w*0.1).Gap(f * 0.35).Children(func() {
		for i, n := range []float32{2.2, 1.3, 3.1, 1.8} {
			s.bone(c.Key(i), f*0.22).Size(f*n, f*0.85)
		}
	})
}

// stageBar is the controls along the foot of the stage.
func (v *stageView) stageBar(p scene.Player) {
	e, c := v.e, v.e.Context
	ui.Column(c).Padding(0, 48, 28, 48).Gap(10).Children(func() {
		if e.Style.Scrubber != nil {
			e.Style.Scrubber(e, skin.Scrubber{Key: "stage-scrub", Height: 14, Track: white.Alpha(0.18), Fill: white.Alpha(0.9), Smoke: v.accent.Mix(white, 0.35), Progress: p.Progress})
		}
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
				if p.Picture.URL != "" {
					e.Thumb(c.Key("stage-cover"), skin.Cover{URL: p.Picture.URL, PX: p.Picture.PX}, 44, 8)
				}
				ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, p.Title).FontSize(14).FontWeight(700).SingleLine()
					stageArtists(e, p.Artists, white.Alpha(0.55), white)
				})
				if p.Like.Valid() {
					e.Style.Like(e, skin.Like{On: p.Like.On, Enabled: p.Like.Enabled, Size: 17, Color: white.Alpha(0.6), Toggle: p.Like.Toggle})
				}
				if len(p.Menu.Items) > 0 {
					moreButton(e, 17, white.Alpha(0.6), p.Menu).Margin(0, 0, 0, -10)
				}
			})
			playerControls(e, p, white, white.Alpha(0.45), white, 22)
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).Children(func() {
				ui.Text(c, p.Position+" / "+p.Duration).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			})
		})
	})
}

// stageArtists is a track's credits on the stage, each opening its page.
func stageArtists(e *skin.Env, artists []scene.Link, color, hover ui.Color) {
	ui.RichText(e.Context).TextColor(color).FontSize(12).SingleLine().Children(func() {
		for i, ar := range artists {
			if i > 0 {
				ui.Text(e.Context, ", ")
			}
			if ar.Page == "" || ar.ID == 0 {
				ui.Text(e.Context, ar.Name)
				continue
			}
			link := ui.Link(e.Context, ar.Name, "").TextColor(color)
			if link.Hovered() {
				link.TextColor(hover)
			}
			a := ar
			link.OnClick(func() { e.Do(scene.Action{Kind: scene.Open, Target: scene.Target{Page: a.Page, ID: a.ID}}) })
		}
	})
}

// wordShape is where a word sits and leans, the same for a line each time;
// last says it ends its line.
type wordShape struct {
	x, y, rotate, scale, drift float32
	margin                     float32
	last                       bool
}

// lineRandom is a small random number generator seeded by a line and a word,
// so a line is laid out the same way every time it shows.
func lineRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return float32(x - math.Floor(x))
}

// springStep is how far a critically-ish damped spring (stiffness 200,
// damping 20, Folia's) has gone towards its target t seconds after it set
// off: it overshoots a little and settles in about half a second.
func springStep(t float32) float32 {
	if t <= 0 {
		return 0
	}
	e := float32(math.Exp(-10 * float64(t)))
	return 1 - e*(float32(math.Cos(10*float64(t)))+float32(math.Sin(10*float64(t))))
}

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

// stageShapes lays out the words of a line at font size f.
func stageShapes(c *ui.Context, l *scene.LyricLine, f float32) []wordShape {
	seed := float64(l.At / time.Millisecond)
	shapes := make([]wordShape, len(l.Words))
	widths := make([]float32, len(l.Words))
	for i, w := range l.Words {
		widths[i], _ = c.MeasureText(0, ui.Span{Text: w.Text, Size: f, Weight: 800})
	}
	for i := range l.Words {
		ws := seed + float64(i)
		shapes[i] = wordShape{
			x:      (lineRandom(ws, 1) - 0.5) * 36,
			y:      (lineRandom(ws, 2) - 0.5) * 36,
			rotate: (lineRandom(ws, 3) - 0.5) * 10,
			scale:  1.1 + lineRandom(ws, 4)*0.2,
			drift:  (lineRandom(ws, 5) - 0.5) * 10,
		}
	}
	spaceWords(shapes, widths, f*0.08)
	if len(shapes) > 0 {
		shapes[len(shapes)-1].last = true
	}
	return shapes
}

// spaceWords leaves room after each word, so that a word swelling as it
// is sung does not run into the next.
func spaceWords(shapes []wordShape, widths []float32, gap float32) {
	for i := range shapes {
		grow := widths[i] * (shapes[i].scale*1.4 - 1) / 2
		next, toward := float32(0), float32(0)
		if i+1 < len(shapes) {
			next = widths[i+1] * (shapes[i+1].scale*1.4 - 1) / 2
			toward = shapes[i].x - shapes[i+1].x
		}
		shapes[i].margin = max(2*gap, grow+next+toward+gap)
	}
}

// stageNextFrame asks for the next frame of the stage as soon as it
// changes: at once while a word springs in or its glow changes, a few
// times a second while words only drift, and else when the next word is
// due, lead before it.
func stageNextFrame(c *ui.Context, lines []scene.LyricLine, cur int, pos, lead time.Duration) {
	if cur < 0 {
		if len(lines) > 0 {
			c.After(min(100*time.Millisecond, lines[0].At-pos))
		}
		return
	}
	next, drifting := time.Duration(-1), false
	if len(lines[cur].Words) == 0 {
		if pos < lines[cur].At+400*time.Millisecond {
			c.AnimationFrame()
		} else if cur+1 < len(lines) {
			c.After(lines[cur+1].At - pos)
		}
		return
	}
	for i := max(cur-1, 0); i <= min(cur+1, len(lines)-1); i++ {
		for _, w := range lines[i].Words {
			start, end := w.Start-lead, max(w.End, w.Start+150*time.Millisecond)
			switch {
			case pos >= start && pos < max(start+700*time.Millisecond, end+900*time.Millisecond):
				c.AnimationFrame()
				return
			case pos >= end && pos < end+5*time.Second:
				drifting = true
			case pos < start && (next < 0 || start-pos < next):
				next = start - pos
			}
		}
	}
	wait := 100 * time.Millisecond
	if !drifting && next > 0 {
		wait = min(next, 250*time.Millisecond)
	}
	c.After(wait)
}

// stageLine shows the words of l as they are at pos, the whole line at
// opacity fade.
func (v *stageView) stageLine(l *scene.LyricLine, pos time.Duration, f, w, h, fade float32) {
	c, accent := v.e.Context, v.accent
	if len(l.Words) == 0 {
		ui.Column(c.Key(l.At)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(0, w*0.1).Center().Opacity(fade).PassThrough().Children(func() {
			ui.Text(c, l.Text).FontSize(f).FontWeight(700).TextColor(white).TextAlign(ui.Center)
		})
		return
	}
	switch v.style {
	case "partita":
		v.partitaLine(l, pos, f, h, fade, accent)
		return
	case "tilt":
		tiltLine(c, l, pos, w, fade, accent, v.sparks)
		return
	}
	seed := float64(l.At / time.Millisecond)
	shapes := stageShapes(c, l, f)
	justify := []ui.Align{ui.Start, ui.Center, ui.End}[int(seed)%3]
	lift := []float32{-0.14, 0, 0.12}[int(seed*2)%3] * h

	ui.Row(c.Key(l.At)).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(0, w*0.1).
		Wrap().Justify(justify).AlignContent(ui.Center).AlignItems(ui.Center).Translate(0, lift).
		Opacity(fade).PassThrough().Children(func() {
		for i, word := range l.Words {
			v.stageWord(c.Key(i), word, shapes[i], pos, f, accent)
		}
	})
}

// stageWord shows a word as it is at pos: waiting to be sung, being sung,
// or sung.
func (v *stageView) stageWord(c *ui.Context, word scene.LyricWord, s wordShape, pos time.Duration, f float32, accent ui.Color) {
	const lookahead = 80 * time.Millisecond
	start := word.Start - lookahead
	end := max(word.End, word.Start+150*time.Millisecond)
	since := float32((pos - start).Seconds())
	after := float32((pos - end).Seconds())
	singing := float32(max(0.08, (end - word.Start).Seconds()))

	x := s.x + float32(math.Sin(float64(s.y)))*100
	y := s.y + float32(math.Cos(float64(s.x)))*50
	scale, rotate, opacity, blur := float32(0.5), s.rotate+20, float32(0), float32(10)
	color := white.Alpha(0.5)
	glow := float32(0)
	if since > 0 {
		e := springStep(since)
		x, y = lerp(x, s.x, e), lerp(y, s.y, e)
		scale, rotate = lerp(0.5, s.scale*1.4, e), lerp(s.rotate+20, s.rotate, e)
		opacity = clamp01(since / 0.1)
		blur = 10 * (1 - clamp01(since/0.2))
		color = white.Alpha(lerp(0.5, 1, clamp01(since/singing)))
		glow = clamp01(since / max(0.08, 0.3*singing))
	}
	if after > 0 {
		q := easeOutCubic(after / 0.5)
		scale = lerp(s.scale*1.4, s.scale, q)
		opacity = lerp(1, 0.82, q)
		rotate = s.rotate + s.drift*clamp01(after/5)
		color = white.Alpha(lerp(1, 0.5, easeOutCubic(after/0.8)))
		glow = 1 - clamp01(after/0.9)
	}

	box := ui.Box(c).MarginEnd(s.margin).Translate(x, y).Rotate(rotate).Scale(scale, scale).Opacity(opacity)
	box.Children(func() {
		text := ui.Text(c.Key("body"), word.Text).FontSize(f).FontWeight(800).NoWrap().TextColor(color)
		if blur > 0.3 {
			text.Blur(blur)
		}
		if glow > 0.01 {
			ui.Text(c.Key("glow"), word.Text).Absolute().Top(0).Left(0).FontSize(f).FontWeight(800).NoWrap().
				TextColor(accent.Alpha(0.85 * glow)).Blur(f * 0.2).PassThrough()
		}
	})
	if v.sparks {
		stageSparks(box, float32((pos - word.Start).Seconds()), float64(word.Start/time.Millisecond), s.last, accent)
	}
}

// interlude shows three dots breathing through a break, filling as the
// next line nears.
func interlude(c *ui.Context, pos, from, to time.Duration) {
	progress := clamp01(float32((pos - from).Seconds() / max(0.1, (to-from).Seconds())))
	breath := 1 + 0.12*float32(math.Sin(float64(c.Now().UnixMilli())/420))
	ui.Row(c.Key("interlude")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(18).PassThrough().Children(func() {
		for i := range 3 {
			lit := clamp01(progress*3 - float32(i))
			ui.Box(c.Key(i)).Size(16, 16).Radius(8).Background(white.Alpha(0.2+0.7*lit)).Scale(breath, breath)
		}
	})
}
