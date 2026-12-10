package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/analysis"
	"milkfrog-music/internal/artcolor"
	"milkfrog-music/internal/player"
)

// The analysis pane shows what the song playing is, as it was heard: its
// tempo, its key and how loud it is, an equalizer of the moment, and the
// shape of its energy across the song. It is the analysis the auto mix
// plans with, asked for when the pane is open a song that has not been
// heard yet, rather than only when a mix needs it.

// analysisView is the pane's own: the song whose analysis it last read,
// what was heard of it, and the spectrum as it rises and falls between
// frames.
type analysisView struct {
	song    int64
	heard   analysis.Analysis
	ok      bool
	read    time.Time // when it last read what was heard of the song
	asked   time.Time // when it last asked for the song to be heard
	bands   barState  // the spectrum, smoothed between frames
	level   float32   // the meter, rising at once and falling slowly
	levelAt time.Time
	scrub   scrubState
	ruler   barRulerState
	scroll  ui.ScrollState
}

// barRulerState is the bar ruler's own: where the pointer is along it,
// and the bar it has caught.
type barRulerState struct {
	v    float64 // where it is, in seconds
	at   float64 // the start of the bar it catches
	bar  int     // which bar that is, from 1
	held bool
}

// analysisPane draws the pane of the song playing, in the room the tabs
// leave: a card of what it was heard to be, the spectrum of the moment,
// and its energy across the song. A song not heard yet is heard as the
// pane opens on it, in the background.
func (a *app) analysisPane(c *ui.Context, tr *catalogTrack, h float32) {
	now := c.Now()
	heard, ok := a.heardOf(tr.ID, now)
	a.askAnalysis(tr.ID, now, ok)
	// The cover's own color lights the meter, kept light enough to read
	// on the pane; a song without one takes the skin's accent.
	accent := white.Alpha(0.9)
	switch {
	case a.npArt != nil && !a.npArt.failed:
		accent = artcolor.ClampLightness(a.npArt.tint, 0.72, 0.95)
	case a.skinOf().PaintsSurfaces():
		accent = a.skinOf().Tokens(ui.DarkTheme()).Accent
	}
	if a.pl.Playing() {
		c.After(33 * time.Millisecond) // the spectrum and the meter move
	} else {
		c.After(120 * time.Millisecond) // and settle away as it pauses
	}
	lv, live := a.pl.Levels()
	level := a.analysis.stepLevel(now, lv, live)
	scroll := ui.Scroll(c.Key("analysis")).Grow(1).TrackScroll(&a.analysis.scroll).Padding(4, 8, 48, 0)
	scroll.Children(func() {
		a.analysisCard(c, heard, ok, level, accent)
		a.spectrumCard(c, accent, now, min(260, max(150, h*0.28)), lv, live)
		a.energyCard(c, heard, ok, accent)
	})
}

// heardOf returns what was heard of the song, asking the player again now
// and then while it is not there yet, so that a song heard in the
// background shows up without a frame that reads the disk.
func (a *app) heardOf(id int64, now time.Time) (analysis.Analysis, bool) {
	v := &a.analysis
	if v.song != id {
		*v = analysisView{song: id}
	}
	if !v.ok && (v.read.IsZero() || now.Sub(v.read) >= 500*time.Millisecond) {
		v.read = now
		v.heard, v.ok = a.pl.Analysis(id)
	}
	return v.heard, v.ok
}

// askAnalysis has the player hear the song when the pane is open on one
// that was not heard yet. What is heard is kept, so once is enough: it is
// asked again only while the answer is missing.
func (a *app) askAnalysis(id int64, now time.Time, ok bool) {
	v := &a.analysis
	if ok || v.song != id {
		return
	}
	if !v.asked.IsZero() && now.Sub(v.asked) < 1500*time.Millisecond {
		return
	}
	v.asked = now
	a.pl.HearNow()
}

// analysisCard is the card of what the song was heard to be.
func (a *app) analysisCard(c *ui.Context, heard analysis.Analysis, ok bool, level float32, accent ui.Color) {
	card := ui.Column(c.Key("heard")).FillWidth().Padding(16, 20, 16, 20).Radius(16).Background(white.Alpha(0.055))
	card.Children(func() {
		ui.Row(c).Height(22).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "歌曲分析").FontSize(12).FontWeight(600).LetterSpacing(0.5).TextColor(white.Alpha(0.42))
			ui.Spacer(c)
			switch {
			case a.pl.Hearing():
				ui.Text(c, "正在听…").FontSize(11).TextColor(white.Alpha(0.4))
			default:
				// Heard again, or for the first time, if it could not be.
				label := "重新分析"
				if !ok {
					label = "开始分析"
				}
				if iconButtonIn(c, iconReload, 13, 24, white.Alpha(0.55), label).Clicked() {
					a.pl.HearAgain(a.analysis.song)
					a.analysis = analysisView{song: a.analysis.song}
				}
			}
		})
		ui.Box(c).Height(12)
		if !ok {
			if a.pl.Hearing() {
				analysisBones(c)
				return
			}
			ui.Box(c).FillWidth().Height(64).Center().Children(func() {
				ui.Text(c, "首次分析要几秒").FontSize(11.5).TextColor(white.Alpha(0.28))
			})
			return
		}
		ui.Row(c).AlignItems(ui.End).Children(func() {
			analysisMetric(c, "速度", fmt.Sprintf("%.0f", math.Round(heard.BPM)),
				fmt.Sprintf("BPM · 置信度 %.0f%%", heard.Confidence*100))
			analysisRule(c)
			analysisMetric(c, "调性", keyName(heard),
				fmt.Sprintf("Camelot %d%s", heard.Camelot, camelotSide(heard.Mode)))
			analysisRule(c)
			analysisMetric(c, "响度", fmt.Sprintf("%.1f", heard.Loudness), "LUFS · 整曲")
		})
		ui.Box(c).Height(8)
		// The level of the moment, under the song's own, as a meter.
		ui.Row(c).Height(12).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "电平").FontSize(9.5).TextColor(white.Alpha(0.32))
			ui.Box(c).Grow(1).Height(3).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, white.Alpha(0.1), 1.5)
				w := r.W * clamp01(level)
				if w > 1.5 {
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, accent.Alpha(0.9), 1.5)
				}
			})
		})
		ui.Box(c).Height(8)
		ui.Text(c, fmt.Sprintf("每拍 %.2f 秒 · 小节 %d · 乐句 %d",
			heard.Period, len(heard.Downbeats), len(heard.Phrases))).
			FontSize(10.5).TextColor(white.Alpha(0.32)).SingleLine()
	})
}

// analysisMetric is one figure of the card: what it is, what it was heard
// to be, and what that means.
func analysisMetric(c *ui.Context, label, value, sub string) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(600).LetterSpacing(0.5).TextColor(white.Alpha(0.4)).SingleLine()
		ui.Text(c, value).FontSize(28).FontWeight(700).LetterSpacing(-0.6).FontFeatures("tnum").
			TextColor(white).SingleLine()
		ui.Text(c, sub).FontSize(10.5).TextColor(white.Alpha(0.36)).SingleLine()
	})
}

// analysisRule divides the figures of the card, as the tabs divide.
func analysisRule(c *ui.Context) {
	ui.Box(c).Width(1).Height(46).Background(white.Alpha(0.08)).Margin(0, 14, 0, 14)
}

// analysisBones stand in for the figures while the song is heard.
func analysisBones(c *ui.Context) {
	s := npShimmer(c)
	ui.Row(c).Gap(26).Children(func() {
		for range 3 {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(7).Children(func() {
				s.text(c, 9, 1.2).Width(30)
				s.text(c, 22, 1.1).Width(62)
				s.text(c, 9, 1.2).Width(48)
			})
		}
	})
}

// keyName names the key as a listener says it: "A minor" is A 小调.
func keyName(heard analysis.Analysis) string {
	tonic := strings.TrimSpace(strings.TrimSuffix(heard.Key, " "+heard.Mode))
	if tonic == "" {
		return heard.Key
	}
	if heard.Mode == "major" {
		return tonic + " 大调"
	}
	return tonic + " 小调"
}

// camelotSide is the letter of the key's Camelot code: A for a minor key,
// B for a major one.
func camelotSide(mode string) string {
	if mode == "major" {
		return "B"
	}
	return "A"
}

// spectrumCard is the equalizer of the moment, under the figures.
func (a *app) spectrumCard(c *ui.Context, accent ui.Color, now time.Time, height float32, lv [player.Bands]float32, live bool) {
	card := ui.Column(c.Key("spectrum")).FillWidth().Margin(12, 0, 0, 0).Radius(16).
		Background(white.Alpha(0.055)).Padding(14, 20, 12, 20)
	card.Children(func() {
		ui.Row(c).Height(16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "实时频谱").FontSize(12).FontWeight(600).LetterSpacing(0.5).TextColor(white.Alpha(0.42))
			ui.Spacer(c)
		})
		ui.Box(c).Height(10)
		if !live && a.analysis.quiet() {
			// Nothing to hear: the spectrum waits for the music to come in.
			ui.Box(c).FillWidth().Height(height).Center().Children(func() {
				ui.Text(c, "播放时显示实时频谱").FontSize(11.5).TextColor(white.Alpha(0.28))
			})
			return
		}
		ui.Box(c).FillWidth().Height(height).Draw(func(p *ui.Painter, r ui.Rect) {
			a.analysis.drawEQ(p, r, now, lv, live, accent)
		})
		ui.Box(c).Height(2)
		ui.Box(c).FillWidth().Height(14).Draw(func(p *ui.Painter, r ui.Rect) {
			drawFrequencyAxis(p, r)
		})
	})
}

// quiet reports whether the spectrum is at rest: nothing playing, and
// what played gone from its bands.
func (v *analysisView) quiet() bool {
	for _, h := range v.bands.h {
		if h > 0.01 {
			return false
		}
	}
	return true
}

// analysisBars is how many bars the equalizer draws: the bands are read
// again between themselves, 24 being too few to read as a meter, and 48
// too many for their cells to read as segments.
const analysisBars = 32

// drawEQ draws the bands as an equalizer's meter: each bar a column of
// cells, lit from the floor up to what the band holds. It draws what
// plays; it sets nothing.
func (v *analysisView) drawEQ(p *ui.Painter, r ui.Rect, now time.Time, lv [player.Bands]float32, live bool, accent ui.Color) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	v.bands.step(now, lv, live)

	const pitch = 9 // a cell and the gap over it
	cells := max(1, int(r.H/pitch))
	cell := float32(pitch) - 2.4
	n := analysisBars
	col := r.W / float32(n)
	bar := min(13, col*0.72)
	base := r.Y + r.H
	for j := range n {
		// The band, read between two of them.
		f := float32(j) * float32(player.Bands-1) / float32(n-1)
		i := int(f)
		t := f - float32(i)
		v0 := v.bands.h[i]
		if i+1 < player.Bands {
			v0 = v0*(1-t) + v.bands.h[i+1]*t
		}
		lit := int(clamp01(v0)*float32(cells) + 0.5)
		x := r.X + col*float32(j) + (col-bar)/2
		for c := range cells {
			a := accent.Alpha(0.06) // a cell the band has not reached
			if c < lit {
				a = accent.Alpha(0.92)
			}
			p.Fill(ui.Rect{X: x, Y: base - float32(c+1)*pitch + 1.2, W: bar, H: cell}, a, 1.4)
		}
	}
}

// drawFrequencyAxis names the decades under the bars, where each falls on
// the log scale the bands are spaced in.
func drawFrequencyAxis(p *ui.Painter, r ui.Rect) {
	const lo, hi = 40, 14000
	marks := []struct {
		hz    float32
		label string
	}{
		{40, "40"}, {100, "100"}, {300, "300"}, {1000, "1k"}, {3000, "3k"}, {14000, "14k"},
	}
	y := r.Y + (r.H-11)/2
	for i, m := range marks {
		x := r.X + r.W*float32(math.Log(float64(m.hz/lo))/math.Log(float64(hi/lo)))
		// Names sit over their frequency, the ends inside the bars.
		w := float32(len(m.label)) * 5.2
		switch i {
		case 0:
		case len(marks) - 1:
			x -= w
		default:
			x -= w / 2
		}
		p.Text(x, y, m.label, 9.5, white.Alpha(0.28))
	}
}

// curveThrough follows the points with one smooth curve, their slopes from
// their neighbours, so that a band's change flows into the next.
func curveThrough(p *ui.Path, xs, ys []float32) {
	n := len(xs)
	if n < 2 {
		return
	}
	p.MoveTo(xs[0], ys[0])
	for i := 0; i < n-1; i++ {
		dx := (xs[i+1] - xs[i]) / 3
		var s0, s1 float32
		if i > 0 {
			s0 = (ys[i+1] - ys[i-1]) / (xs[i+1] - xs[i-1])
		} else {
			s0 = (ys[i+1] - ys[i]) / (xs[i+1] - xs[i])
		}
		if i+2 < n {
			s1 = (ys[i+2] - ys[i]) / (xs[i+2] - xs[i])
		} else {
			s1 = (ys[i+1] - ys[i]) / (xs[i+1] - xs[i])
		}
		p.CubeTo(xs[i]+dx, ys[i]+s0*dx, xs[i+1]-dx, ys[i+1]-s1*dx, xs[i+1], ys[i+1])
	}
}

// energyCard is the song's energy across it, the part played lit: a click
// or a drag on it goes there, as on the scrubber.
func (a *app) energyCard(c *ui.Context, heard analysis.Analysis, ok bool, accent ui.Color) {
	pos, dur := a.pl.Position().Seconds(), a.pl.Duration().Seconds()
	card := ui.Column(c.Key("energy")).FillWidth().Margin(12, 0, 0, 0).Radius(16).
		Background(white.Alpha(0.055)).Padding(14, 20, 16, 20)
	card.Children(func() {
		ui.Row(c).Height(16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "能量曲线").FontSize(12).FontWeight(600).LetterSpacing(0.5).TextColor(white.Alpha(0.42))
			ui.Spacer(c)
			if n := len(heard.Downbeats); ok && n > 0 {
				// The bar it plays, or the one the ruler is on.
				bar, tint := barsAt(heard, pos), white.Alpha(0.3)
				label := fmt.Sprintf("%d / %d 小节", bar, n)
				if a.analysis.ruler.held {
					bar, tint = a.analysis.ruler.bar, accent.Alpha(0.9)
					label = fmt.Sprintf("→ %d / %d 小节", bar, n)
				}
				ui.Text(c, label).FontSize(10).FontFeatures("tnum").TextColor(tint)
				ui.Box(c).Width(10)
			}
			ui.Text(c, clock(a.pl.Position())+" / "+clock(a.pl.Duration())).FontSize(10).
				FontFeatures("tnum").TextColor(white.Alpha(0.3))
		})
		ui.Box(c).Height(10)
		if !ok || len(heard.Energy) < 2 {
			// Nothing heard yet: say why the curve is not there.
			text := "还没有这首歌的分析"
			if a.pl.Hearing() {
				text = "正在听这首歌…"
			}
			ui.Box(c).FillWidth().Height(64).Center().Children(func() {
				ui.Text(c, text).FontSize(11.5).TextColor(white.Alpha(0.28))
			})
			return
		}
		s := a.seekSlider(c, &a.analysis.scrub, max(dur, 1), 64)
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			drawEnergy(p, r, heard, dur, pos, accent)
		})
		ui.Box(c).Height(6)
		a.barRuler(c, heard, dur, pos, accent)
	})
}

// drawEnergy draws the song's energy as an area, lit up to where it
// plays, with its playhead.
func drawEnergy(p *ui.Painter, r ui.Rect, heard analysis.Analysis, dur, pos float64, accent ui.Color) {
	base := r.Y + r.H - 1
	p.Fill(ui.Rect{X: r.X, Y: base, W: r.W, H: 1}, white.Alpha(0.1), 0)
	if dur <= 0 {
		return
	}
	// Fewer points than the song has: a long song's curve is read, not
	// counted, and the path stays small.
	e := heard.Energy
	step := max(1, len(e)/180)
	n := len(e) / step
	if n < 2 {
		return
	}
	xs := make([]float32, n)
	ys := make([]float32, n)
	for i := range n {
		xs[i] = r.X + r.W*float32(i)/float32(n-1)
		ys[i] = base - (r.H-4)*clamp01(e[i*step])
	}
	curve := &ui.Path{}
	curveThrough(curve, xs, ys)
	area := &ui.Path{}
	area.MoveTo(xs[0], base)
	area.LineTo(xs[0], ys[0])
	curveThrough(area, xs, ys)
	area.LineTo(xs[n-1], base)
	area.Close()
	p.FillPathGradient(area, ui.LinearGradient{Angle: 180, Oklab: true,
		From: white.Alpha(0.1), To: white.Alpha(0.01)})
	p.StrokePath(curve, 1.1, white.Alpha(0.26))

	at := float32(min(1, max(0, pos/dur)))
	head := r.X + r.W*at
	if head > r.X {
		p.Clip(ui.Rect{X: r.X, Y: r.Y, W: head - r.X, H: r.H}, 0, func() {
			p.FillPathGradient(area, ui.LinearGradient{Angle: 180, Oklab: true,
				From: accent.Alpha(0.42), To: accent.Alpha(0.02)})
			p.StrokePath(curve, 1.4, accent.Alpha(0.9))
		})
		p.Fill(ui.Rect{X: head - 1, Y: r.Y - 3, W: 2, H: r.H + 6}, white.Alpha(0.7), 1)
		p.Fill(ui.Rect{X: head - 2.5, Y: r.Y - 4, W: 5, H: 5}, white, 2.5)
	}
}

// barsAt counts the bars that have begun by pos.
func barsAt(heard analysis.Analysis, pos float64) int {
	n := 0
	for _, d := range heard.Downbeats {
		if d > pos {
			break
		}
		n++
	}
	return n
}

// snapBar returns where the bar nearest at starts, and which one it is.
func snapBar(bars []float64, at float64) (float64, int) {
	best, which := bars[0], 0
	for i, d := range bars {
		if math.Abs(d-at) < math.Abs(best-at) {
			best, which = d, i
		}
	}
	return best, which + 1
}

// barRuler is the lane of bars under the energy curve: dragged, it follows
// the pointer, catches the bar nearest it, and takes the song there when
// it is let go.
func (a *app) barRuler(c *ui.Context, heard analysis.Analysis, dur, pos float64, accent ui.Color) {
	if len(heard.Downbeats) == 0 || dur <= 0 {
		return
	}
	r := &a.analysis.ruler
	if !r.held {
		r.v = pos
	}
	s := ui.SliderBase(c.Key("bar-ruler"), &r.v, 0, dur).Height(18).FocusRing(false).
		Label("跳转到小节").Cursor(ui.CursorPointer)
	r.at, r.bar = snapBar(heard.Downbeats, r.v)
	s.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			r.held = ev.Button == 0
		case ui.InputPointerUp:
			if r.held && !ev.Canceled {
				a.pl.Seek(secs(r.at))
			}
			r.held = false
		}
		return false
	})
	hot := s.Hovered() || r.held
	s.Draw(func(p *ui.Painter, rect ui.Rect) {
		drawBarRuler(p, rect, heard, dur, r, hot, accent)
	})
}

// drawBarRuler draws the bars as ticks along a lane, the phrases taller,
// and while it is dragged, the bar it has caught.
// with where it plays, or where it would go, marked.
func drawBarRuler(p *ui.Painter, r ui.Rect, heard analysis.Analysis, dur float64, st *barRulerState, hot bool, accent ui.Color) {
	if dur <= 0 {
		return
	}
	// The ticks stand on a baseline, as a ruler's do, rather than float
	// in the middle of the lane.
	base := r.Y + r.H - 3
	bar, phrase := white.Alpha(0.15), white.Alpha(0.3)
	if hot {
		bar, phrase = white.Alpha(0.26), white.Alpha(0.45)
	}
	p.Fill(ui.Rect{X: r.X, Y: base, W: r.W, H: 1}, white.Alpha(0.07), 0)
	for _, d := range heard.Downbeats {
		if d < 0 || d > dur {
			continue
		}
		x := r.X + r.W*float32(d/dur)
		p.Fill(ui.Rect{X: x, Y: base - 4, W: 1, H: 4}, bar, 0)
	}
	for _, d := range heard.Phrases {
		if d < 0 || d > dur {
			continue
		}
		x := r.X + r.W*float32(d/dur)
		p.Fill(ui.Rect{X: x, Y: base - 9, W: 1, H: 9}, phrase, 0)
	}
	if !st.held {
		return // at rest the ruler is only a ruler
	}
	x := r.X + r.W*float32(min(1, max(0, st.at/dur)))
	p.Fill(ui.Rect{X: x - 1, Y: r.Y, W: 2, H: base - r.Y + 1}, accent.Alpha(0.9), 1)
	p.Fill(ui.Rect{X: x - 2.5, Y: r.Y - 1, W: 5, H: 5}, accent, 2.5)
}

// stepLevel smooths the level of what plays for the meter: rising at
// once, falling back slowly, as a meter does.
func (v *analysisView) stepLevel(now time.Time, lv [player.Bands]float32, live bool) float32 {
	dt := float32(now.Sub(v.levelAt).Seconds())
	if v.levelAt.IsZero() || dt <= 0 || dt > 0.25 {
		dt = 1.0 / 30
	}
	v.levelAt = now
	// The middle bands carry what is heard as loud: the low end is loud
	// in any mix, and the top says little of the level.
	var sum float32
	for _, b := range lv[2:18] {
		sum += b
	}
	target := sum / 16
	if !live {
		target = 0
	}
	k := float32(24)
	if target < v.level {
		k = 6
	}
	v.level += (target - v.level) * min(1, k*dt)
	return v.level
}
