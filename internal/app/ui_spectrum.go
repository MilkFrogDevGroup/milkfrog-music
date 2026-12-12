package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/player"
)

// spectrumFeed is the part of the player the analyzer needs. The real player
// satisfies it; tests can inject a frame and count the capture lifecycle.
type spectrumFeed interface {
	Spectrum() player.Spectrum
	SetSpectrumEnabled(on bool)
	Playing() bool
}

const (
	// spectrumPoints is the upsampled curve resolution. The player reports 64
	// log-spaced bands; the panel draws a continuous curve between them.
	spectrumPoints = 256

	// spectrumSourceFloorDB is where player.Spectrum's 0..1 values bottom out.
	spectrumSourceFloorDB = -90.0
	// spectrumDisplayFloorDB is the lower edge of the drawn curve. A little
	// above the source floor keeps quiet music visible without a compressor.
	spectrumDisplayFloorDB = -78.0

	// spectrumRiseTau and spectrumFallTau are the time constants of the
	// frame-rate-independent follower: quick to follow a lift, slow to fall.
	spectrumRiseTau = 60 * time.Millisecond
	spectrumFallTau = 260 * time.Millisecond

	// spectrumFrame is the repaint interval while the analyzer is live. The
	// player only refreshes its bands every 40ms, so the follower has to
	// interpolate on the display's frames.
	spectrumFrame = time.Second / 60

	// spectrumDTMin and spectrumDTMax clamp the measured frame interval so a
	// stalled frame does not make the curve jump.
	spectrumDTMin = 8 * time.Millisecond
	spectrumDTMax = 50 * time.Millisecond

	// spectrumRest is the value below which a point counts as settled.
	spectrumRest = 0.0005
)

// spectrumState is the EQ page's analyzer: the upsampled target, the smoothed
// curve, the optional SPEC switch, and whether capture is currently on. The
// zero value is the default: SPEC on, capture off until an EQ page is visible.
type spectrumState struct {
	target    [spectrumPoints]float32
	points    [spectrumPoints]float32
	last      time.Time
	off       bool
	capturing bool
	feed      spectrumFeed // tests inject a feed; nil reads app.pl
}

// clear drops the curve, for closing the page or switching SPEC off.
func (s *spectrumState) clear() {
	s.target = [spectrumPoints]float32{}
	s.points = [spectrumPoints]float32{}
	s.last = time.Time{}
}

// moving reports whether the curve still has something to animate. A silent
// curve that has settled stops asking for frames.
func (s *spectrumState) moving() bool {
	for _, v := range s.points {
		if v > spectrumRest {
			return true
		}
	}
	return false
}

// upsampleSpectrum turns the player's 64 bands into a 256-point curve with
// monotone cubic interpolation (Fritsch–Carlson). Monotone slopes keep a
// narrow peak from ringing into its neighbours, and the result stays in
// [0,1]. The first and last points are copied exactly.
func upsampleSpectrum(bands [player.SpectrumBands]float32) [spectrumPoints]float32 {
	n := len(bands)
	y := make([]float64, n)
	for i := range bands {
		y[i] = float64(clamp(bands[i], 0, 1))
	}
	delta := make([]float64, n-1)
	for i := range delta {
		delta[i] = y[i+1] - y[i]
	}
	m := make([]float64, n)
	m[0] = delta[0]
	m[n-1] = delta[n-2]
	for i := 1; i < n-1; i++ {
		if delta[i-1]*delta[i] <= 0 {
			m[i] = 0
		} else {
			m[i] = (delta[i-1] + delta[i]) / 2
		}
	}
	// Fritsch–Carlson: shrink tangents that would overshoot their segment.
	for i := 0; i < n-1; i++ {
		if delta[i] == 0 {
			m[i], m[i+1] = 0, 0
			continue
		}
		alpha := m[i] / delta[i]
		beta := m[i+1] / delta[i]
		if alpha < 0 {
			alpha, m[i] = 0, 0
		}
		if beta < 0 {
			beta, m[i+1] = 0, 0
		}
		if s := alpha*alpha + beta*beta; s > 9 {
			tau := 3 / math.Sqrt(s)
			m[i] = tau * alpha * delta[i]
			m[i+1] = tau * beta * delta[i]
		}
	}

	var out [spectrumPoints]float32
	last := float64(spectrumPoints - 1)
	for i := 0; i < spectrumPoints; i++ {
		pos := float64(i) * float64(n-1) / last
		k := int(math.Floor(pos))
		if k >= n-1 {
			k, pos = n-2, float64(n-1)
		}
		t := pos - float64(k)
		t2 := t * t
		t3 := t2 * t
		h00 := 2*t3 - 3*t2 + 1
		h10 := t3 - 2*t2 + t
		h01 := -2*t3 + 3*t2
		h11 := t3 - t2
		v := h00*y[k] + h10*m[k] + h01*y[k+1] + h11*m[k+1]
		out[i] = clamp(float32(v), 0, 1)
	}
	return out
}

// smoothSpectrum advances the curve by dt. Rising points use the quick tau,
// falling points the slow one, so a hit snaps in and a tail glides down. The
// exponential form makes the result independent of the frame rate: the same
// elapsed time gives the same value at 60fps or 30fps.
func smoothSpectrum(prev, target [spectrumPoints]float32, dt time.Duration) [spectrumPoints]float32 {
	dt = min(max(dt, spectrumDTMin), spectrumDTMax)
	seconds := dt.Seconds()
	var out [spectrumPoints]float32
	for i := range prev {
		tau := spectrumRiseTau
		if target[i] < prev[i] {
			tau = spectrumFallTau
		}
		alpha := 1 - math.Exp(-seconds/tau.Seconds())
		out[i] = prev[i] + (target[i]-prev[i])*float32(alpha)
	}
	return out
}

// spectrumLevel maps a player band (0..1 over -90..0 dB) onto the drawn
// range, with -78 dB at the bottom and 0 dB at the 0 dB line.
func spectrumLevel(band float32) float32 {
	db := spectrumSourceFloorDB + float64(clamp(band, 0, 1))*(-spectrumSourceFloorDB)
	return clamp(float32((db-spectrumDisplayFloorDB)/(-spectrumDisplayFloorDB)), 0, 1)
}

// spectrumX is the horizontal position of curve point i in the well.
func spectrumX(i int, w float32) float32 {
	return float32(i) / float32(spectrumPoints-1) * w
}

// spectrumY maps a curve value to the well. The curve bottoms out one pixel
// above the edge so the silent -78 dB line stays visible inside the clip.
func spectrumY(r ui.Rect, value float32) float32 {
	bottom := r.Y + r.H
	zeroY := r.Y + eqGainToY(0, r.H)
	y := bottom - spectrumLevel(value)*(bottom-zeroY)
	return clamp(y, r.Y, bottom-1)
}

// drawEQSpectrum paints the analyzer as one filled, smoothed curve under the
// EQ curve. It is called before the grid so the grid, envelopes, total curve
// and nodes all stay readable on top.
func drawEQSpectrum(p *ui.Painter, r ui.Rect, points [spectrumPoints]float32) {
	top := &ui.Path{}
	fill := &ui.Path{}
	for i, v := range points {
		x := r.X + spectrumX(i, r.W)
		y := spectrumY(r, v)
		if i == 0 {
			top.MoveTo(x, y)
			fill.MoveTo(x, y)
		} else {
			top.LineTo(x, y)
			fill.LineTo(x, y)
		}
	}
	fill.LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
	p.FillPath(fill, eqSecond.Alpha(0.28))
	p.StrokePath(top, 1.5, eqSecond.Alpha(0.55))
}

// spectrumSource returns the feed the analyzer reads. Production uses the
// player; tests replace it with a frame and a capture-call recorder.
func (a *app) spectrumSource() spectrumFeed {
	if a.spectrum.feed != nil {
		return a.spectrum.feed
	}
	if a.pl == nil {
		return nil
	}
	return a.pl
}

// setSpectrumCapture turns capture on or off once per state change, so a
// frame that stays visible does not keep resetting the player's collector.
func (a *app) setSpectrumCapture(on bool) {
	if a.spectrum.capturing == on {
		return
	}
	a.spectrum.capturing = on
	if f := a.spectrumSource(); f != nil {
		f.SetSpectrumEnabled(on)
	}
}

// syncSpectrum advances the analyzer for the effects page and reports whether
// another display frame is needed. Capture is on only while an EQ panel is
// actually visible and playing: not on a channel strip, not while the sheet is
// closing, and not when SPEC is switched off.
func (a *app) syncSpectrum(now time.Time) bool {
	f := a.spectrumSource()
	n := a.effects.selectedNode()
	visible := f != nil && a.effectsOpen && !a.effectsClose && a.nowPlaying &&
		!a.spectrum.off && n != nil && n.Kind == stripDigitalEQ
	if !visible {
		a.setSpectrumCapture(false)
		a.spectrum.clear()
		return false
	}

	playing := f.Playing()
	a.setSpectrumCapture(playing)

	target := [spectrumPoints]float32{}
	if playing {
		if s := f.Spectrum(); s.Valid {
			target = upsampleSpectrum(s.Bands)
		}
	}
	dt := now.Sub(a.spectrum.last)
	if a.spectrum.last.IsZero() {
		dt = spectrumFrame
	}
	a.spectrum.last = now
	a.spectrum.target = target
	a.spectrum.points = smoothSpectrum(a.spectrum.points, target, dt)
	return playing || a.spectrum.moving()
}

// spectrumToggle is the SPEC switch in the EQ top bar: the same quiet outline
// as RESET, in the warm EQ palette. It defaults to on.
func spectrumToggle(c *ui.Context, key string, spec *spectrumState) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(14).Padding(1, 4).Radius(2).
		FocusRing(false).Label("频谱显示").Role(ui.RoleToggleButton).Checked(!spec.off)
	press := b.AnimateTo("spec-press", b2f(b.Pressed()), ui.Animation{Duration: 150 * time.Millisecond})
	border := eqStrong
	if b.Hovered() {
		border = eqMuted
	}
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if press > 0 {
			p.Fill(r, ui.RGBA(10, 12, 13, 0.85*press), 2)
			p.Line(r.X+1, r.Y+1, r.X+r.W-1, r.Y+1, 1, ui.RGBA(0, 0, 0, 0.7*press))
		}
		p.Stroke(r, border, 2, 1)
	})
	b.Children(func() {
		col := eqMuted
		if !spec.off {
			col = eqSecond
		}
		ui.Text(c.Key(key+"-text"), "SPEC").Font(eqDisplayFont).FontSize(9).FontWeight(600).
			LetterSpacing(1.1).TextColor(col).SingleLine()
	})
	if b.Clicked() {
		spec.off = !spec.off
		if spec.off {
			spec.clear()
		}
	}
	return b
}
