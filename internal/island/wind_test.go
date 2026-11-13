package island

import (
	"math"
	"testing"
	"time"

	"netease-music-mygo/internal/lyrics"
)

func windFixture(now time.Time) *Model {
	m := NewModel(now)
	m.SetLines([]lyrics.Line{{Text: "fast slow", End: 3 * time.Second, Timed: true, Words: []lyrics.Word{
		{Text: "fast", Start: 0, End: time.Second}, {Text: "slow", Start: time.Second, End: 3 * time.Second},
	}}}, 0, true, now)
	m.SetWordWidths([][]float32{{100, 100}})
	return m
}

// Wind uses the current word's scan rate and smooths identically across different frame intervals.
func TestWordWindSmoothing(t *testing.T) {
	now := time.Unix(1000, 0)
	m := windFixture(now)
	if fast, slow := m.targetWind(0, 0), m.targetWind(0, 1); fast != 45 || slow != 22.5 {
		t.Fatalf("not following word speed: %v %v", fast, slow)
	}
	for _, test := range []struct{ width, want float32 }{{1, 14}, {10000, 70}, {0, 45}, {float32(math.NaN()), 45}, {float32(math.Inf(1)), 45}} {
		m.SetWordWidths([][]float32{{test.width}})
		if got := m.targetWind(0, 0); got != test.want {
			t.Fatalf("width %v: got %v want %v", test.width, got, test.want)
		}
	}
	m.SetWordWidths(nil)
	if m.targetWind(0, 0) != 45 {
		t.Fatal("missing geometry lost fallback")
	}
	var a, b wordWind
	a.sample(14, now)
	b.sample(14, now)
	for i := 1; i <= 10; i++ {
		a.sample(70, now.Add(time.Duration(i)*16*time.Millisecond))
	}
	got := b.sample(70, now.Add(160*time.Millisecond))
	expected := 70 - 56/math.E
	if math.Abs(float64(got)-expected) > .0001 || math.Abs(float64(got-a.speed)) > .0001 {
		t.Fatalf("frame-dependent smoothing: %v %v", got, a.speed)
	}
	if got <= 14 || got >= 70 {
		t.Fatal("word switch jumped straight to new wind")
	}
	if got := b.sample(14, now.Add(411*time.Millisecond)); got != 14 {
		t.Fatal("inactive gap did not reinitialize wind")
	}
}

// Changing horizontal wind cannot change lifetime, fade, size, vertical motion or an older particle's path.
func TestWordParticleFrozenWind(t *testing.T) {
	now := time.Unix(1000, 0)
	for serial := uint32(0); serial < 100; serial++ {
		slow := newWordParticle(0, 0, .2, 1, now, serial, 14)
		fast := newWordParticle(0, 0, .2, 1, now, serial, 70)
		for _, s := range []wordParticle{slow, fast} {
			mean := -s.dx / float32(s.life.Seconds())
			if s.dx >= 0 || mean < 12-.0001 || mean > 80+.0001 {
				t.Fatalf("invalid leftward wind: %v", mean)
			}
			if _, ok := s.pose(now.Add(s.life)); ok {
				t.Fatal("particle outlived its lifecycle")
			}
		}
		if fast.dx >= slow.dx || fast.life != slow.life {
			t.Fatal("speed/lifecycle not independent")
		}
		at := now.Add(slow.life / 2)
		a, _ := slow.pose(at)
		b, _ := fast.pose(at)
		if a.Alpha != b.Alpha || a.DY != b.DY || a.Size != b.Size || a.Frame != b.Frame || a.Angle != b.Angle {
			t.Fatal("wind changed other particle properties")
		}
	}
	m := windFixture(now)
	m.Update(900*time.Millisecond, true, false, now.Add(100*time.Millisecond))
	old := m.trails[0]
	oldPose, _ := old.pose(now.Add(200 * time.Millisecond))
	m.Update(1050*time.Millisecond, true, false, now.Add(200*time.Millisecond))
	if m.trails[0] != old {
		t.Fatal("new word accelerated an old particle")
	}
	if pose, _ := m.trails[0].pose(now.Add(200 * time.Millisecond)); pose != oldPose {
		t.Fatal("old trajectory changed")
	}
	if m.wind.speed <= 22.5 || m.wind.speed >= 45 {
		t.Fatal("new word was not smoothed")
	}
}

// Seek, resume, hiding and track changes discard wind history and never catch up stalled emissions.
func TestWordWindLifecycle(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, action := range []string{"seek", "resume", "hide", "track", "pause"} {
		t.Run(action, func(t *testing.T) {
			m := windFixture(now)
			m.Update(100*time.Millisecond, true, false, now.Add(100*time.Millisecond))
			if m.wind.at.IsZero() || len(m.trails) != 1 {
				t.Fatal("fixture did not start wind")
			}
			at := now.Add(150 * time.Millisecond)
			switch action {
			case "seek":
				m.Seek(1200*time.Millisecond, at)
			case "resume":
				m.Resume(1200*time.Millisecond, at)
			case "hide":
				m.Pointer(true, at)
				m.Tick(at)
			case "track":
				m.SetLines(nil, 0, true, at)
			case "pause":
				m.Update(100*time.Millisecond, false, false, at)
			}
			if !m.wind.at.IsZero() {
				t.Fatal("old wind survived lifecycle change")
			}
		})
	}
	m := windFixture(now)
	m.Update(100*time.Millisecond, true, false, now.Add(100*time.Millisecond))
	m.Update(1500*time.Millisecond, true, false, now.Add(2*time.Second))
	if len(m.trails) != 0 || !m.wind.at.IsZero() {
		t.Fatal("stalled UI caught up emissions")
	}
	m.Update(1516*time.Millisecond, true, false, now.Add(2016*time.Millisecond))
	if len(m.trails) != 1 || m.wind.speed != 22.5 {
		t.Fatal("wind failed to initialize after stall")
	}
	// Word.End is exclusive, including zero-duration units.
	m.Lines[0].Words[1].Start = m.Lines[0].Words[1].End
	m.clearTrails()
	m.Update(3*time.Second, true, false, now.Add(2060*time.Millisecond))
	if len(m.trails) != 0 {
		t.Fatal("zero-duration/end boundary emitted particles")
	}
}

// Widths are snapshots, so rebuilding a renderer or editing its copy cannot corrupt an active model.
func TestWordWidthSnapshot(t *testing.T) {
	now := time.Unix(1000, 0)
	m := windFixture(now)
	widths := [][]float32{{100, 100}}
	m.SetWordWidths(widths)
	widths[0][0] = 200
	if m.targetWind(0, 0) != 45 {
		t.Fatal("model retained mutable layout slice")
	}
	m.SetLines([]lyrics.Line{{Text: "new", End: time.Second}}, 0, true, now)
	if m.targetWind(0, 0) != 45 {
		t.Fatal("new lyric reused old width")
	}
}

// A genuinely inactive interval longer than 250 ms drops smoothing history even while UI frames continue.
func TestWordWindResetsAfterInactiveInterval(t *testing.T) {
	now := time.Unix(1000, 0)
	m := NewModel(now)
	m.SetLines([]lyrics.Line{{Text: "first next", End: 2 * time.Second, Timed: true, Words: []lyrics.Word{
		{Text: "first", Start: 0, End: 200 * time.Millisecond},
		{Text: "next", Start: 800 * time.Millisecond, End: time.Second},
	}}}, 0, true, now)
	m.SetWordWidths([][]float32{{6, 6}})
	m.Update(100*time.Millisecond, true, false, now.Add(100*time.Millisecond))
	if m.wind.at.IsZero() {
		t.Fatal("active word failed to initialize wind")
	}
	m.Update(300*time.Millisecond, true, false, now.Add(200*time.Millisecond))
	if m.wind.at.IsZero() {
		t.Fatal("short pause cleared wind too early")
	}
	m.Update(500*time.Millisecond, true, false, now.Add(400*time.Millisecond))
	if !m.wind.at.IsZero() {
		t.Fatal("inactive interval did not clear wind after 250 ms")
	}
	m.Update(850*time.Millisecond, true, false, now.Add(416*time.Millisecond))
	if m.wind.at.IsZero() || m.wind.speed != 14 {
		t.Fatalf("next word did not reinitialize from its own speed: %v", m.wind.speed)
	}
}

func TestWordTrailStartsDuringSentenceExpandAndFollowsTargetGeometry(t *testing.T) {
	start := time.Unix(400, 0)
	m := NewModel(start)
	m.Lines = []Line{
		{At: 0, End: time.Second, Text: "old", Words: []Word{{Text: "old", Start: 0, End: time.Second, From: 0, To: 3}}},
		{At: time.Second, End: 3 * time.Second, Text: "new", Words: []Word{{Text: "new", Start: time.Second, End: 2 * time.Second, From: 0, To: 3}}},
	}
	m.wordWidths = [][]float32{{30}, {60}}
	m.Index, m.Old, m.base = 1, 0, time.Second+250*time.Millisecond
	m.Playing, m.transition, m.changeAt = true, true, start
	m.updateTrails(start.Add(250*time.Millisecond), start.Add(230*time.Millisecond), m.base, 1)
	if phase := m.Motion(start.Add(250 * time.Millisecond)).Phase; phase != motionExpand {
		t.Fatalf("phase=%v want expansion", phase)
	}
	if len(m.trails) != 1 {
		t.Fatalf("expected first-word particle during expansion, got %d", len(m.trails))
	}
	pose, ok := m.trails[0].pose(start.Add(260 * time.Millisecond))
	if !ok || pose.Line != 1 || pose.Word != 0 {
		t.Fatalf("particle not attached to incoming first word: pose=%+v ok=%v", pose, ok)
	}
}
