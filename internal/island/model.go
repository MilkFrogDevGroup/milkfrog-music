package island

import (
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"milkfrog-music/internal/lyrics"
)

// Lyrics use absolute song time. Text ranges are UTF-16, as MyGo TextLayout requires.
type Word struct {
	Text       string
	Start, End time.Duration
	From, To   int
}
type Line struct {
	At, End           time.Duration
	Text, Translation string
	Words             []Word
}

const foldWidthRatio float32 = .5
const collapseTime = 160 * time.Millisecond
const holdTime = 20 * time.Millisecond
const expandTime = 440 * time.Millisecond
const transitionTime = collapseTime + holdTime + expandTime
const hoverDelay = 170 * time.Millisecond
const hoverFade = 120 * time.Millisecond

func lineAt(lines []Line, pos time.Duration) int {
	i := sort.Search(len(lines), func(i int) bool { return lines[i].At > pos }) - 1
	if i < 0 {
		return -1
	}
	// A finished line stays visible through instrumental gaps and the outro.
	// Only the next line's start changes the displayed text.
	return i
}
func progress(pos, start, end time.Duration) float32 {
	if end <= start {
		if pos >= end {
			return 1
		}
		return 0
	}
	return clamp(float32(float64(pos-start) / float64(end-start)))
}
func clamp(v float32) float32      { return max(0, min(1, v)) }
func ease(v float32) float32       { v = clamp(v); return v * v * (3 - 2*v) }
func lerp(a, b, t float32) float32 { return a + (b-a)*t }

// Model has no framework pointers, timers or goroutines; the caller supplies the clock.
// Position is supplied by the audio player; it never advances on a synthetic clock.
type Model struct {
	Lines                                                   []Line
	Playing                                                 bool
	base                                                    time.Duration
	Now                                                     time.Time
	Index                                                   int
	Old                                                     int
	changeAt                                                time.Time
	transition                                              bool
	Collapse, HoverHide, Lift, Shine, Translation, Floating bool
	hoverTarget                                             bool
	hoverFrom                                               float32
	hoverAt                                                 time.Time
	leavingAt                                               time.Time
	Particles                                               bool
	particles                                               *particleBurst
	trails                                                  []wordParticle
	trailAt                                                 time.Time
	trailSerial                                             uint32
	wordWidths                                              [][]float32
	wind                                                    wordWind
	waves                                                   map[wordID]time.Time
	wavePosition                                            time.Duration
}

func NewModel(now time.Time) *Model {
	return &Model{Now: now, Index: -1, Old: -1, Particles: true, Collapse: true,
		HoverHide: true, Lift: true, Shine: true, Translation: true,
		waves: make(map[wordID]time.Time), wavePosition: -1}
}

// SetLines snapshots the player's lyrics once per load. Ranges use actual text
// offsets, including whitespace and surrogate pairs, rather than rune indices.
func (m *Model) SetLines(source []lyrics.Line, pos time.Duration, playing bool, now time.Time) {
	m.wordWidths = nil // New lyrics must not reuse the preceding layout.
	m.Lines = MapLines(source)
	m.Playing = playing
	m.Seek(pos, now)
}

// MapLines converts authoritative word times to the UTF-16 ranges shared by
// the island and desktop lyrics, without starting either animation model.
func MapLines(source []lyrics.Line) []Line {
	lines := make([]Line, 0, len(source))
	for _, l := range source {
		line := Line{At: l.At, End: l.End, Text: l.Text, Translation: l.Translation}
		if l.Timed {
			line.Words = mapWords(l.Text, l.Words)
			// Invalid or missing true word ranges render as a plain whole line.
			// Never manufacture timing to drive waves, sweep or emitters.
			var text strings.Builder
			for _, w := range l.Words {
				text.WriteString(w.Text)
			}
			if strings.Join(strings.Fields(text.String()), "") != strings.Join(strings.Fields(l.Text), "") {
				line.Words = nil
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func mapWords(text string, words []lyrics.Word) []Word {
	var out []Word
	offset := 0
	for _, w := range words {
		part := strings.TrimSpace(w.Text)
		if part == "" {
			continue
		}
		found := strings.Index(text[offset:], part)
		if found < 0 || strings.TrimSpace(text[offset:offset+found]) != "" {
			return nil
		}
		start := offset + found
		from := len(utf16.Encode([]rune(text[:start])))
		to := from + len(utf16.Encode([]rune(part)))
		out = append(out, Word{Text: part, Start: w.Start, End: w.End, From: from, To: to})
		offset = start + len(part)
	}
	if strings.TrimSpace(text[offset:]) != "" {
		return nil
	}
	return out
}

func (m *Model) Position(_ time.Time) time.Duration { return m.base }

// Update follows even tiny seeks exactly; the caller supplies a discontinuity
// token from the player, not a heuristic based on frame-to-frame distances.
func (m *Model) Update(pos time.Duration, playing, discontinuity bool, now time.Time) {
	m.Playing = playing
	if discontinuity || pos < m.base {
		m.Seek(pos, now)
		return
	}
	m.base = max(0, pos)
	m.Tick(now)
}
func (m *Model) Tick(now time.Time) {
	previous := m.Now
	m.Now = now
	pos := m.Position(now)
	m.updateWaves(now, pos)
	idx := lineAt(m.Lines, pos)
	m.updateParticles(now, previous, pos, idx)
	if idx != m.Index {
		visible, _, _ := m.LineVisual(now)
		m.Old = visible
		m.Index = idx
		m.changeAt = now
		m.transition = m.Collapse && visible != idx
	}
	if m.transition && now.Sub(m.changeAt) >= transitionTime {
		m.transition = false
	}
}
func (m *Model) Seek(pos time.Duration, now time.Time) {
	m.base = max(0, pos)
	m.Now = now
	m.Index = lineAt(m.Lines, m.base)
	m.Old = m.Index
	m.particles = nil
	m.clearTrails()
	clear(m.waves) // Seeking does not replay the skipped syllables.
	m.wavePosition = m.base
	if m.Playing {
		m.wavePosition--
		m.updateWaves(now, m.base)
	} // An exact word-start seek starts low on the very first frame.
	m.transition = false // Discontinuities show the authoritative line immediately, not queued old lyrics.
}

// LineMotion separates the housing from the text: the housing never loses height,
// while the outgoing text actually folds horizontally around the line's center.
type LineMotion struct {
	Index, From, To                      int
	Phase                                motionPhase
	Amount, TextScale, TextAlpha, Reveal float32
}
type motionPhase uint8

const (
	motionSteady motionPhase = iota
	motionCollapse
	motionHold
	motionExpand
)

// expandSpring starts at rest, overshoots by ~16.9% of the remaining distance
// (50% * 16.9% = ~8.4% of the target width), then gently settles exactly at 1.
func expandSpring(u float32) float32 {
	u = clamp(u)
	if u == 0 || u == 1 {
		return u
	}
	x := float64(u)
	v := 1 - math.Exp(-6.8*x)*(math.Cos(12*x)+(6.8/12)*math.Sin(12*x))
	// Blend the tiny analytic tail to rest, without an endpoint snap.
	v += float64(ease((u-.8)/.2)) * math.Exp(-6.8) * (math.Cos(12) + (6.8/12)*math.Sin(12))
	return float32(v)
}
func (m *Model) Motion(now time.Time) LineMotion {
	v := LineMotion{Index: m.Index, From: m.Old, To: m.Index, TextScale: 1, TextAlpha: 1, Reveal: 1}
	if !m.transition || !m.Collapse {
		return v
	}
	d := max(time.Duration(0), now.Sub(m.changeAt))
	if d < collapseTime {
		u := float32(d) / float32(collapseTime)
		v.Index, v.Phase, v.Amount = m.Old, motionCollapse, ease(u)
		v.TextScale = 1 - v.Amount
		v.TextAlpha = 1 - ease((u-.35)/.65)
		return v
	}
	if d < collapseTime+holdTime {
		v.Phase, v.TextScale, v.TextAlpha, v.Reveal = motionHold, 0, 0, 0
		return v
	}
	if d < transitionTime {
		u := clamp(float32(d-collapseTime-holdTime) / float32(expandTime))
		v.Phase, v.Amount = motionExpand, expandSpring(u)
		v.TextScale = lerp(foldWidthRatio, 1, v.Amount)
		v.TextAlpha, v.Reveal = ease(u*4), ease(u*3)
	}
	return v
}

// LineVisual remains the model-level visible-text projection, including seek cancellation.
func (m *Model) LineVisual(now time.Time) (index int, scale, alpha float32) {
	v := m.Motion(now)
	return v.Index, v.TextScale, v.TextAlpha
}

// wordRiseProgress eases a wave phase through cubic-bezier(.42, 0, .58, 1).
// Invert the monotonic x coordinate first: the Bezier parameter is not time.
// Keep this separate from ease so housing, hover and color motion are unchanged.
func wordRiseProgress(fraction float32) float32 {
	x := float64(clamp(fraction))
	if x == 0 || x == 1 {
		return float32(x)
	}
	lo, hi := 0.0, 1.0
	for range 24 {
		t := (lo + hi) / 2
		u := 1 - t
		bx := 3*u*u*t*.42 + 3*u*t*t*.58 + t*t*t
		if bx < x {
			lo = t
		} else {
			hi = t
		}
	}
	t := (lo + hi) / 2
	return float32(t * t * (3 - 2*t))
}

func (m *Model) Hidden(now time.Time) float32 {
	target := float32(0)
	if m.hoverTarget && m.HoverHide {
		target = 1
	}
	return lerp(m.hoverFrom, target, ease(float32(now.Sub(m.hoverAt))/float32(hoverFade)))
}
func (m *Model) setHover(hidden bool, now time.Time) {
	if m.hoverTarget == hidden {
		return
	}
	m.hoverFrom = m.Hidden(now)
	m.hoverTarget = hidden
	m.hoverAt = now
}

// Caller retains the last visible hit area while hidden. Restore requires a stable exit.
func (m *Model) Pointer(inside bool, now time.Time) {
	m.Now = now
	if !m.HoverHide {
		m.leavingAt = time.Time{}
		m.setHover(false, now)
		return
	}
	if inside {
		m.particles = nil
		m.clearTrails()
		m.leavingAt = time.Time{}
		m.setHover(true, now)
		return
	}
	if !m.hoverTarget {
		return
	}
	if m.leavingAt.IsZero() {
		m.leavingAt = now
		return
	}
	if now.Sub(m.leavingAt) >= hoverDelay {
		m.setHover(false, now)
		m.leavingAt = time.Time{}
	}
}
func (m *Model) Animating(now time.Time) bool {
	return (m.Playing && len(m.Lines) > 0) || m.particlesAnimating(now) || (m.Lift && m.wavesAnimating(now)) || (m.transition && now.Sub(m.changeAt) < transitionTime) || now.Sub(m.hoverAt) < hoverFade
}
func (m *Model) CurrentText() string {
	if m.Index < 0 {
		return "间奏 · 等待下一句"
	}
	return m.Lines[m.Index].Text
}

// Resume discards suspended effects and shows the authoritative transport time,
// reconstructing only the still-active word wave, never old particle emissions.
func (m *Model) Resume(pos time.Duration, now time.Time) {
	m.Playing = true
	m.Seek(pos, now)
	m.wavePosition = pos - wordWaveTime
	m.updateWaves(now, pos)
}

// InheritHover keeps stationary-pointer hiding across asynchronous lyric replacement.
// Transport and effect state still belong exclusively to the new lyrics.
func (m *Model) InheritHover(previous *Model) {
	m.hoverTarget, m.hoverFrom = previous.hoverTarget, previous.hoverFrom
	m.hoverAt, m.leavingAt = previous.hoverAt, previous.leavingAt
}
