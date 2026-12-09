package app

import (
	"strings"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

func (a *app) phoneLyricsPage(c *ui.Context, tr *catalogTrack, art *artwork, moving, visible bool) {
	e := a.env(c)
	e.Do = a.do
	a.pages().PhoneLyrics(e, a.phoneLyricsScene(tr, art, moving, visible))
}

// phoneLyricsScene is the lyrics page of a phone's Now Playing: the song
// above the lyrics, and the controls under them. The lyrics themselves stay
// here because they hold the list's scroll, its follow and its word sweep.
func (a *app) phoneLyricsScene(tr *catalogTrack, art *artwork, moving, visible bool) skin.PhoneLyrics {
	return skin.PhoneLyrics{
		Title:   tr.Name,
		Artists: phoneCoverLinks(tr),
		Playing: a.pl.Playing(),
		Moving:  moving,
		Artwork: func(c *ui.Context, size, radius float32) ui.Element {
			return phonePlayerArtwork(c, art, size, radius)
		},
		Like:        a.askLikeOf(tr),
		Lyrics:      func(c *ui.Context) { a.phoneLyrics(c, moving, visible) },
		Progress:    func(c *ui.Context, moving bool) { a.phoneProgress(c.Key("progress"), &a.phoneNow.lyricsScrub, moving) },
		Mode:        func(c *ui.Context) ui.Element { return a.phoneMode(c.Key("mode")) },
		Translation: func(c *ui.Context) ui.Element { return a.phoneTranslation(c.Key("translation")) },
		Icons:       skin.PhoneCoverIcons{Play: phoneNPPlay, Pause: phoneNPPause, Prev: phoneNPPrev, Next: phoneNPNext},
		TogglePlay:  scene.Action{Kind: scene.TogglePlay},
		Previous:    scene.Action{Kind: scene.Previous},
		Next:        scene.Action{Kind: scene.Next},
	}
}

func (a *app) phoneTranslation(c *ui.Context) ui.Element {
	on := !a.phoneNow.hideTranslation
	col, bg := white.Alpha(.45), white.Alpha(.05)
	if on {
		col, bg = white.Alpha(.95), white.Alpha(.15)
	}
	return ui.ButtonBase(c).Size(44, 44).Radius(14).Label("翻译").Checked(on).Background(bg).TextColor(col).Center().Children(func() {
		ui.Text(c, "译").FontSize(17).FontWeight(550)
		if on {
			ui.Box(c).Absolute().Top(6).Right(6).Size(3, 3).Radius(2).Background(white.Alpha(.9))
		}
	}).OnClick(func() {
		a.phoneNow.hideTranslation = on
		a.phoneNow.follow = -2
	})
}

const phoneLyricsBrowseDelay = 2 * time.Second

func (a *app) phoneLyrics(c *ui.Context, moving, visible bool) {
	lines, loaded := a.pl.Lyrics()
	s := &a.phoneNow
	if len(lines) == 0 {
		if s.first != nil {
			s.resetLyrics(nil)
		}
		ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
			if loaded {
				ui.Text(c, "纯音乐，请欣赏").FontSize(24).FontWeight(700).TextColor(white.Alpha(.4))
			} else {
				ui.Text(c, "正在获取歌词…").FontSize(16).TextColor(white.Alpha(.5))
			}
		})
		return
	}
	if s.first != &lines[0] {
		s.resetLyrics(&lines[0])
	}
	pos := a.pl.Position()
	active := lyrics.Index(lines, pos)
	if moving && active+1 < len(lines) {
		c.After(lines[active+1].At - pos)
	}
	width, _ := c.Size()
	_, right, _, left := c.SafeArea()
	width = max(1, width-40-left-right)
	if s.browseHeld && s.scroll.Scrolling() {
		// A drag interrupts an in-flight follow even if its first packet
		// doesn't move the list (the pan just locked or hit a boundary).
		s.scroll.ScrollTo(s.scroll.X, s.scroll.Y, ui.Animation{})
	}
	var list, current ui.Element
	over := phoneElasticScroll(c, "lyrics-edges", &s.scroll, func() {
		list = ui.List(c.Key("lyrics"), &s.lines, len(lines)).TrackScroll(&s.scroll).
			Grow(1).FillWidth().MinHeight(0).Scrollbars(false).Gap(24).Padding(70, 0, 300, 0).
			MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.Transparent, At: 0}, {Color: white, At: .08}, {Color: white, At: .80}, {Color: ui.Transparent, At: 1},
			}}).HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputScroll || ev.Momentum {
				return false
			}
			// Native pan sends a zero delta on crossing the drag threshold.
			// Yield then, before a subsequent packet actually moves the list.
			if phone && ev.Precise && (ev.DY != 0 || ev.DX == 0) {
				s.browseHeld = true
			} else if ev.DY != 0 {
				s.browseUntil = ev.Time.Add(phoneLyricsBrowseDelay)
			} else {
				return false
			}
			s.follow, s.reveal = -2, -2
			return false
		})
		list.Rows(func(row ui.ListRow) {
			c, i := row.Context, row.Index
			l := &lines[i]
			color := white.Alpha(.36)
			if i == active {
				color = white
			}
			button := ui.ButtonBase(c.Key("line")).FillWidth().Column().AlignItems(ui.Start).Gap(6).TextColor(color).Label(l.Text).
				OnClick(func() {
					a.pl.Seek(l.At)
					s.browseHeld, s.browseUntil = false, time.Time{}
					s.follow, s.reveal = -2, -2
				})
			button.Children(func() {
				if i == active && l.Timed && len(l.Words) != 0 {
					a.phoneTimedText(c.Key("sweep"), l, width, moving)
				} else {
					ui.Text(c, l.Text).FillWidth().FontSize(24).FontWeight(750).LineHeight(1.22).TextColor(color)
				}
				if !s.hideTranslation && l.Translation != "" {
					ui.Text(c, l.Translation).FontSize(17).FontWeight(600).LineHeight(1.35).TextColor(color.Alpha(.78))
				}
			})
			if i == active {
				current = button
			}
		})
	})
	if source := a.lyricSourceLabel(); source != "" {
		ui.Text(c, source).FontSize(10).SingleLine().TextColor(white.Alpha(.55)).Shrink(0)
	}
	// Preposition lyrics whenever they are inactive, including while their
	// page slides in. Waiting until the slide finishes would start a second
	// scroll for a seek or newly loaded lyrics. Keep manual browsing intact.
	warm := !visible
	if warm && (s.browseHeld || !s.browseUntil.IsZero()) {
		return
	}
	if s.browseHeld {
		// Mobile keeps the pointer in the viewport during a native pan,
		// and sends PointerLeave on lift or cancel (even with no fling).
		if over && c.WindowActive() {
			// A quiet release need not redraw, particularly when paused.
			c.After(time.Second / 30)
			return
		}
		s.browseHeld = false
		s.browseUntil = c.Now().Add(phoneLyricsBrowseDelay)
	}
	if !s.browseUntil.IsZero() {
		if !moving {
			return // keep the browsed position until playback resumes
		}
		if wait := s.browseUntil.Sub(c.Now()); wait > 0 {
			c.After(wait)
			return
		}
	}
	if a.queueSheet || a.commentsSheet || active < 0 || active == s.follow {
		return
	}
	if !current.Valid() {
		// A big seek can land outside the virtualized rows. Bring the
		// destination into range once, then use the same alignment as for
		// ordinary line changes.
		if s.reveal != active {
			s.lines.ScrollTo(max(0, active-1), ui.Start)
			s.reveal = active
			c.AnimationFrame()
		}
		return
	}
	box, line := list.LayoutBounds(), current.LayoutBounds()
	if box.H > 0 && line.H > 0 {
		target := max(0, line.Y-box.Y+s.scroll.Y-box.H*.20)
		if warm {
			// The zero Animation is a spring, not an immediate jump. Replace
			// only the scroll state, retaining its handle and the list's rows.
			s.scroll = ui.ScrollState{Handle: s.scroll.Handle, Y: target}
		} else {
			s.scroll.ScrollTo(0, target, ui.Animation{Duration: 360 * time.Millisecond})
		}
		s.follow, s.reveal = active, -2
		s.browseUntil = time.Time{}
		c.AnimationFrame()
	} else {
		c.AnimationFrame()
	}
}

// Match the Demo's in-glyph reveal. Only the active, genuinely word-timed
// line needs its glyph ranges shaped and only an in-flight word needs a mask.
var phoneWordSweep = shader.MustCompile(`package main
var Axis float
var Feather float
func Fragment(dst vec4, pos vec2) vec4 {
 v := 1-smoothstep(Axis-Feather, Axis+Feather, pos.x)
 return vec4(v,v,v,v)
}`)
var phoneSweepAxis = phoneWordSweep.Uniform("Axis")
var phoneSweepFeather = phoneWordSweep.Uniform("Feather")

type phoneLyricWord struct {
	timing lyrics.Word
	rects  []ui.Rect
	width  float32
}

type phoneLyricLayout struct {
	line   *lyrics.Line
	font   string
	width  float32
	height float32
	text   *ui.TextLayout
	words  []phoneLyricWord
	values *shader.Values
}

func shapePhoneLyric(line *lyrics.Line, family string, width float32) phoneLyricLayout {
	layout := ui.ShapeText(line.Text, ui.Font{Family: family, Size: 24, Weight: 750, LineHeight: 1.22}, width)
	_, h := layout.Size()
	result := phoneLyricLayout{line: line, width: width, font: family, height: h, text: layout, values: phoneWordSweep.NewValues()}
	offset, units := 0, 0
	for _, word := range line.Words {
		text := strings.TrimSpace(word.Text)
		if text == "" {
			continue
		}
		i := strings.Index(line.Text[offset:], text)
		if i < 0 {
			continue
		}
		start := offset + i
		from := units + len(utf16.Encode([]rune(line.Text[offset:start])))
		to := from + len(utf16.Encode([]rune(text)))
		w := phoneLyricWord{timing: word, rects: layout.SelectionRects(ui.TextInputRange{Start: from, End: to})}
		for _, rect := range w.rects {
			w.width += rect.W
		}
		result.words = append(result.words, w)
		offset, units = start+len(text), to
	}
	return result
}

func (a *app) phoneTimedText(c *ui.Context, line *lyrics.Line, width float32, moving bool) {
	box := ui.Box(c).FillWidth()
	layout := ui.Local(box, "word-layout", func() phoneLyricLayout { return phoneLyricLayout{} })
	font := c.Theme().Font
	if layout.line != line || layout.font != font || layout.width != width {
		*layout = shapePhoneLyric(line, font, width)
	}
	box.Height(layout.height).Draw(func(p *ui.Painter, r ui.Rect) {
		if len(layout.words) == 0 {
			p.TextLayout(layout.text, r.X, r.Y, white)
			return
		}
		pos := a.pl.Position()
		// The baseline also paints mismatched punctuation and un-timed gaps.
		p.TextLayout(layout.text, r.X, r.Y, white.Alpha(.33))
		animating := false
		for _, w := range layout.words {
			if pos < w.timing.Start || w.width <= 0 {
				continue
			}
			progress := float32(1)
			if pos < w.timing.End {
				progress = float32(float64(pos-w.timing.Start) / float64(w.timing.End-w.timing.Start))
				animating = true
			}
			feather := min(float32(8), w.width*.24)
			distance := (w.width+2*feather)*progress - feather
			var traversed float32
			for _, sel := range w.rects {
				axis := sel.X + distance - traversed
				traversed += sel.W
				if axis+feather <= sel.X {
					continue
				}
				clip := ui.Rect{X: r.X + sel.X, Y: r.Y + sel.Y, W: sel.W, H: sel.H}
				p.Clip(clip, 0, func() {
					if progress >= 1 || axis-feather >= sel.X+sel.W {
						p.TextLayout(layout.text, r.X, r.Y, white)
						return
					}
					values := layout.values.Float(phoneSweepAxis, axis-sel.X).Float(phoneSweepFeather, feather)
					phoneWordSweep.Fill(p, clip, shader.Options{Values: values}, func() { p.TextLayout(layout.text, r.X, r.Y, white) })
				})
			}
		}
		if moving && animating {
			p.AnimationFrameRate(60)
		}
	})
}

func (a *app) phoneProgress(c *ui.Context, st *scrubState, moving bool) {
	pl := a.pl
	dur := pl.Duration().Seconds()
	// SliderBase maps input over the padded content; the painter gets the full box.
	const inset = 13 // maximum pressed halo radius
	bar := a.seekSlider(c, st, dur, 40).FillWidth().PaddingX(inset)
	emphasis := float32(0)
	if st.held || bar.Hovered() {
		emphasis = 1
	}
	emphasis = bar.AnimateTo("scrub-focus", emphasis, ui.Snappy)
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		pos := pl.Position().Seconds()
		if st.held {
			pos = st.v
		}
		frac := float32(min(1, max(0, pos/max(dur, 1))))
		h, cy := 3+3*emphasis, r.Y+r.H/2
		track := ui.Rect{X: r.X + inset, Y: cy - h/2, W: max(0, r.W-2*inset), H: h}
		p.Fill(track, white.Alpha(.18+.10*emphasis), h/2)
		track.W *= frac
		p.Fill(track, white.Alpha(.95), h/2)
		x, k := track.X+track.W, 7+7*emphasis
		if emphasis > 0 {
			halo := k + 12*emphasis
			p.Fill(ui.Rect{X: x - halo/2, Y: cy - halo/2, W: halo, H: halo}, white.Alpha(.14*emphasis), halo/2)
		}
		p.Fill(ui.Rect{X: x - k/2, Y: cy - k/2, W: k, H: k}, white, k/2)
		if moving && !st.held && dur > 0 {
			// Subpixel movement should stay smooth even for long songs. This
			// only repaints the bar; it neither rebuilds the page nor drives
			// the independent mini-player rotation.
			p.AnimationFrameRate(60)
		}
	})
}
