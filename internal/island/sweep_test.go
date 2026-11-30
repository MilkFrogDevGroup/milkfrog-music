package island

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/lyrics"
)

// Long English words used to light their first half at onset because the radius grew with word width.
func TestWordSweepGeometry(t *testing.T) {
	for _, text := range []string{"a light", "Extraordinary light", "  Extraordinary   light  ", "星 Extraordinary 流", strings.Repeat("Extraordinary", 5) + " light"} {
		t.Run(text, func(t *testing.T) {
			now := time.Unix(1000, 0)
			m := NewModel(now)
			m.SetLines([]lyrics.Line{{Text: text, At: time.Second, End: 9 * time.Second, Timed: true, Words: lyrics.SpreadWords(text, time.Second, 9*time.Second)}}, time.Second, true, now)
			r := NewRenderer(m.Lines)
			m.SetWordWidths(r.WordWidths())
			v := r.Visual(m, now)
			for i, w := range m.Lines[0].Words {
				g := r.lines[0].words[i]
				if g.width <= 0 || g.radius() > g.fontSize*.65+.001 {
					t.Fatalf("unbounded light radius: %+v", g)
				}
				if got := lightAt(w, w.Start-time.Nanosecond); got.active || got.complete {
					t.Fatal("word lit before start")
				}
				prev := g.axis(0)
				for _, fraction := range []float32{0, .25, .5, .999} {
					pos := w.Start + time.Duration(float64(w.End-w.Start)*float64(fraction))
					light := lightAt(w, pos)
					if !light.active || light.complete || math.Abs(float64(light.fraction-fraction)) > .00001 {
						t.Fatalf("incorrect interval progress: %+v", light)
					}
					axis := g.axis(light.fraction)
					if axis < prev || math.Abs(float64(axis-(g.axis(0)+g.width*light.fraction))) > .001 {
						t.Fatalf("axis jumped: %v", axis)
					}
					prev = axis
					x, _, ok := r.trailOrigin(trailPose{Line: 0, Word: i, Fraction: light.fraction}, v, ui.Rect{W: 800, H: 120})
					tx, _, _ := lineTextOrigin(r.lines[0], frameRect(v, ui.Rect{W: 800, H: 120}), v.Translation)
					if !ok || math.Abs(float64(x-tx-axis)) > .001 {
						t.Fatal("particle birth differs from light axis")
					}
				}
				if got := lightAt(w, w.End); !got.complete || got.active {
					t.Fatal("end is not exclusive")
				}
				if g.axis(1) < prev {
					t.Fatal("axis ran backwards at word end")
				}
			}
			// The same timed word alone has no leading/trailing inter-word
			// whitespace. It is shaped at the size this line shaped its
			// words with: a line wider than 560 shrinks its font, and
			// rescaling a width measured at the other size assumes glyph
			// advances scale exactly, which they only do on a shaper that
			// rounds the same way.
			word := m.Lines[0].Words[0]
			g := r.lines[0].words[0]
			alone := ui.ShapeText(word.Text, ui.Font{Family: r.family, Size: g.fontSize, Weight: 400}, 0)
			var expected float32
			for _, part := range alone.SelectionRects(ui.TextInputRange{Start: 0, End: word.To - word.From}) {
				expected += part.W
			}
			if math.Abs(float64(expected-g.width)) > .1 {
				t.Fatalf("spaces included in word speed: %v wide, %v alone", g.width, expected)
			}

		})
	}
}

// True timed words stay whole, including spaces and mixed scripts; neighboring boundaries don't overlap.
func TestWholeTimedWordsKeepTimeline(t *testing.T) {
	now := time.Unix(1000, 0)
	source := []lyrics.Line{{Text: " Extraordinarily   bright 星 ", At: time.Second, End: 5 * time.Second, Timed: true,
		Words: []lyrics.Word{{Text: "Extraordinarily ", Start: time.Second, End: 3 * time.Second}, {Text: "bright ", Start: 3 * time.Second, End: 4 * time.Second}, {Text: "星", Start: 4 * time.Second, End: 5 * time.Second}}}}
	m := NewModel(now)
	m.SetLines(source, time.Second, true, now)
	before := append([]Word(nil), m.Lines[0].Words...)
	if len(before) != 3 {
		t.Fatal("English word was subdivided")
	}
	r := NewRenderer(m.Lines)
	m.SetWordWidths(r.WordWidths())
	for i, w := range before {
		if w.Start != source[0].Words[i].Start || w.End != source[0].Words[i].End {
			t.Fatal("word timestamps rewritten")
		}
	}
	m.Update(3*time.Second, true, true, now.Add(time.Second))
	atBoundary := r.Visual(m, m.Now)
	if !atBoundary.WordLights[0].complete || !atBoundary.WordLights[1].active || atBoundary.WordLights[1].fraction != 0 {
		t.Fatal("neighboring words do not use exclusive ends")
	}
	m.Resume(3500*time.Millisecond, now.Add(10*time.Second))
	if got := r.Visual(m, m.Now).WordLights[1].fraction; got != .5 {
		t.Fatalf("resume restarted the word: %v", got)
	}
	if !reflect.DeepEqual(before, m.Lines[0].Words) {
		t.Fatal("seek/resume changed original timings")
	}
	zero := Word{Start: time.Second, End: time.Second}
	if got := lightAt(zero, time.Second); !got.complete || got.active {
		t.Fatal("zero-duration unit animated")
	}
}
