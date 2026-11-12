package island

import (
	"netease-music-mygo/internal/lyrics"
	"testing"
	"time"
)

func testLines() []lyrics.Line {
	return []lyrics.Line{
		{At: 70 * time.Second, End: 74 * time.Second, Text: "一二", Words: []lyrics.Word{{Text: "一", Start: 70 * time.Second, End: 71 * time.Second}, {Text: "二", Start: 71 * time.Second, End: 74 * time.Second}}},
		{At: 75 * time.Second, End: 80 * time.Second, Text: "次の句"},
	}
}

// Real songs past the former demo's 36s boundary follow only the audio position.
func TestAuthoritativeTimeline(t *testing.T) {
	now := time.Unix(1000, 0)
	m := NewModel(now)
	m.SetLines(testLines(), 70*time.Second, true, now)
	m.Tick(now.Add(20 * time.Second))
	if m.Position(now.Add(time.Hour)) != 70*time.Second || m.Index != 0 {
		t.Fatal("UI clock advanced transport or ended real lyrics")
	}
	m.Update(75*time.Second, true, false, now.Add(21*time.Second))
	if m.Index != 1 {
		t.Fatal("did not follow player's real line")
	}
	m.Update(81*time.Second, true, false, now.Add(22*time.Second))
	if m.Index != 1 {
		t.Fatal("outro discarded the last lyric")
	}
}

// Emoji, spaces and repeated syllables must map to MyGo's UTF-16 selections.
func TestWordRangesAndMalformedFallback(t *testing.T) {
	now := time.Unix(1000, 0)
	m := NewModel(now)
	m.SetLines([]lyrics.Line{{At: 0, End: 5 * time.Second, Text: "A 😀 日 日", Words: []lyrics.Word{{Text: " A "}, {Text: "😀 "}, {Text: "日 "}, {Text: "日"}}}}, 0, false, now)
	want := [][2]int{{0, 1}, {2, 4}, {5, 6}, {7, 8}}
	for i, w := range m.Lines[0].Words {
		if [2]int{w.From, w.To} != want[i] {
			t.Fatalf("word %d: %+v", i, w)
		}
	}
	if len(m.Lines[0].Words) != len(want) {
		t.Fatal("lost glyphs")
	}
	m.SetLines([]lyrics.Line{{At: 0, End: 5 * time.Second, Text: "完整歌词", Words: []lyrics.Word{{Text: "错误数据"}}}}, 0, false, now)
	if len(m.Lines[0].Words) != 4 {
		t.Fatal("malformed YRC silently omitted visible text")
	}
}

// Every seek, even 1ms forward, clears old emission and folding immediately.
func TestSeekClearsOldEffects(t *testing.T) {
	now := time.Unix(1000, 0)
	m := NewModel(now)
	m.SetLines(testLines(), 70*time.Second, true, now)
	if m.waveOffset(0, 0, now) != wordSinkDepth {
		t.Fatal("first rendered onset was already lifted")
	}
	m.Update(70100*time.Millisecond, true, false, now.Add(100*time.Millisecond))
	if len(m.trails) == 0 {
		t.Fatal("fixture did not emit")
	}
	m.Update(70101*time.Millisecond, true, true, now.Add(101*time.Millisecond))
	if len(m.trails) != 0 || m.particles != nil || len(m.waves) != 0 || m.transition {
		t.Fatal("seek retained old effects")
	}
	m.Update(76*time.Second, true, true, now.Add(102*time.Millisecond))
	if m.Index != 1 || m.Motion(m.Now).Index != 1 {
		t.Fatal("seek animated old lyric instead of showing target")
	}
}

// Pausing freezes audio progress while existing short visual tails finish on UI time.
func TestPausedTailsSettle(t *testing.T) {
	now := time.Unix(1000, 0)
	m := NewModel(now)
	m.SetLines(testLines(), 70*time.Second, true, now)
	m.Update(70100*time.Millisecond, true, false, now.Add(100*time.Millisecond))
	m.Update(70100*time.Millisecond, false, false, now.Add(110*time.Millisecond))
	if !m.Animating(m.Now) {
		t.Fatal("pause cut off existing visual tail")
	}
	m.Update(70100*time.Millisecond, false, false, now.Add(3*time.Second))
	if m.Animating(m.Now) || m.Position(m.Now) != 70100*time.Millisecond {
		t.Fatal("paused island did not settle or advanced audio")
	}
	// A stalled UI never replays hundreds of missed syllables/particle emissions.
	m.Update(77*time.Second, true, false, now.Add(6*time.Second))
	if m.particles != nil || len(m.trails) != 0 {
		t.Fatal("stalled frame replayed missed particles")
	}
}

// Hover clears emitters but retains the hit width until the pointer truly leaves.
func TestHoverRetainsHitArea(t *testing.T) {
	now := time.Unix(1000, 0)
	m := NewModel(now)
	m.SetLines(testLines(), 70*time.Second, true, now)
	r := NewRenderer(m.Lines)
	width, height := r.HitSize(m, now)
	m.Pointer(true, now)
	m.Tick(now.Add(time.Second))
	w, h := r.HitSize(m, m.Now)
	if w != width || h != height || m.Hidden(m.Now) != 1 {
		t.Fatal("hidden housing changed hit region")
	}
	m.Pointer(false, m.Now)
	m.Pointer(false, m.Now.Add(hoverDelay))
	m.Tick(m.Now.Add(hoverFade))
	if m.Hidden(m.Now) != 0 {
		t.Fatal("lyrics did not restore after stable exit")
	}
}

// Gaps used to replace a completed lyric with idle text and trigger an extra fold.
func TestIslandRetainsLineThroughGap(t *testing.T) {
	now := time.Unix(1000, 0)
	lines := testLines()
	lines[1].At, lines[1].End = 85*time.Second, 90*time.Second
	m := NewModel(now)
	m.SetLines(lines, 70*time.Second, true, now)
	for i, pos := range []time.Duration{74 * time.Second, 80 * time.Second, 85*time.Second - time.Millisecond} {
		m.Update(pos, true, false, now.Add(time.Duration(i+1)*time.Second))
		if m.Index != 0 || m.Motion(m.Now).Phase != motionSteady || m.CurrentText() != lines[0].Text {
			t.Fatalf("gap replaced or folded completed line at %v", pos)
		}
		if len(m.trails) != 0 || m.particles != nil {
			t.Fatal("gap emitted particles without an active word or line change")
		}
	}
	m.Update(85*time.Second, true, false, m.Now.Add(16*time.Millisecond))
	motion := m.Motion(m.Now)
	if m.Index != 1 || motion.From != 0 || motion.To != 1 || motion.Phase != motionCollapse {
		t.Fatal("next onset did not transition directly from retained line")
	}
	m.Update(100*time.Second, true, false, m.Now.Add(3*time.Second))
	if m.Index != 1 || m.transition {
		t.Fatal("outro hid the last lyric")
	}
	m.Update(82*time.Second, false, true, m.Now.Add(time.Second))
	if m.Index != 0 || m.transition || len(m.trails) != 0 {
		t.Fatal("seeking into a gap failed to retain its preceding lyric cleanly")
	}
	m.Update(69*time.Second, false, true, m.Now.Add(time.Second))
	if m.Index != -1 {
		t.Fatal("intro displayed a line before its onset")
	}
	m.SetLines(nil, 82*time.Second, false, m.Now)
	if m.Index != -1 {
		t.Fatal("empty replacement retained a previous song's lyric")
	}
}
