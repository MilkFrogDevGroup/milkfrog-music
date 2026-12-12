package app

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/analysis"
	"milkfrog-music/internal/netease"
)

// TestAnalysisTab checks that ⌘3 shows a song's analysis in Now Playing,
// and that the pane reads what was heard of it.
func TestAnalysisTab(t *testing.T) {
	a := phoneApp()
	a.settings.ProMode = true
	a.nowPlaying = true
	tt := ui.NewTesterWith(a.view, 1200, 800, ui.TesterOptions{Dark: true})
	tt.Advance(time.Second)
	tt.Key(ui.Cmd, ui.Key3)
	tt.Frame()
	if a.npPane != paneAnalysis {
		t.Fatalf("⌘3 chose pane %d, want the analysis", a.npPane)
	}

	id := a.pl.Current().ID
	a.pl.Analyses = analysis.NewStore(t.TempDir())
	heard := analysis.Analysis{
		ID: id, BPM: 128, Period: 0.469, Confidence: 0.9,
		Key: "A minor", Mode: "minor", Tonic: 9, Camelot: 8,
		Energy: []float32{0.2, 0.5, 0.8, 0.4}, Duration: 240, Loudness: -9.2,
	}
	if err := a.pl.Analyses.Put(heard); err != nil {
		t.Fatal(err)
	}
	a.analysis = analysisView{}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.analysis.ok || a.analysis.heard.BPM != 128 {
		t.Fatalf("the pane read %+v", a.analysis.heard)
	}
}

// The key the pane shows is the one of the song playing: the wheel
// follows the song as it changes.
func TestAnalysisFollowsTheSong(t *testing.T) {
	a := phoneApp()
	a.settings.ProMode = true
	a.settings.DesktopTheme = "milk"
	a.pl.Analyses = analysis.NewStore(t.TempDir())
	first, next := a.pl.Current(), netease.Track{ID: 77, Name: "第二首", Duration: 200000}
	for _, tc := range []struct {
		id      int64
		camelot int
		mode    string
	}{
		{first.ID, 8, "minor"},
		{next.ID, 3, "major"},
	} {
		heard := analysis.Analysis{
			ID: tc.id, Camelot: tc.camelot, Mode: tc.mode, Key: "A " + tc.mode,
			Downbeats: []float64{0, 2}, Energy: []float32{0.2, 0.6},
		}
		if err := a.pl.Analyses.Put(heard); err != nil {
			t.Fatal(err)
		}
	}
	a.nowPlaying, a.npPane = true, paneAnalysis
	tt := ui.NewTesterWith(a.view, 1200, 800, ui.TesterOptions{Dark: true})
	tt.Advance(time.Second)
	tt.Frame()
	if got := a.analysis.heard.Camelot; got != 8 {
		t.Fatalf("the first song is in %d", got)
	}
	a.pl.Cue([]netease.Track{next})
	tt.Frame()
	tt.Frame()
	if got := a.analysis.heard.Camelot; got != 3 {
		t.Fatalf("the wheel still shows %d after the song changed", got)
	}
}

// TestKeyName names the keys a song is heard in as a listener says them.
func TestKeyName(t *testing.T) {
	for _, tc := range []struct {
		key, mode, want string
	}{
		{"A minor", "minor", "A 小调"},
		{"C major", "major", "C 大调"},
		{"C# minor", "minor", "C# 小调"},
	} {
		got := keyName(analysis.Analysis{Key: tc.key, Mode: tc.mode})
		if got != tc.want {
			t.Errorf("%s is named %q, want %q", tc.key, got, tc.want)
		}
	}
	if got := camelotSide("major"); got != "B" {
		t.Errorf("a major key's Camelot side is %q", got)
	}
	if got := camelotSide("minor"); got != "A" {
		t.Errorf("a minor key's Camelot side is %q", got)
	}
}

// Dragging the bar ruler seeks once it is let go, to the bar it caught
// rather than where the pointer was: 86.9 s comes to the bar at 86.
func TestBarRulerSnapsToBar(t *testing.T) {
	a := phoneApp()
	a.settings.ProMode = true
	a.settings.DesktopTheme = "milk"
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()
	a.pl.Analyses = analysis.NewStore(t.TempDir())
	bars := make([]float64, 100)
	for i := range bars {
		bars[i] = float64(i) * 2 // a bar every two seconds
	}
	heard := analysis.Analysis{
		ID: a.pl.Current().ID, BPM: 120, Period: 0.5, Key: "A minor", Mode: "minor",
		Camelot: 8, Downbeats: bars, Energy: []float32{0.2, 0.5, 0.8, 0.4}, Duration: 200,
	}
	if err := a.pl.Analyses.Put(heard); err != nil {
		t.Fatal(err)
	}
	a.nowPlaying, a.npPane = true, paneAnalysis
	tt := ui.NewTesterWith(a.view, 1200, 800, ui.TesterOptions{Dark: true})
	tt.Advance(time.Second)
	tt.Frame()

	ruler, ok := tt.Find("跳转到小节")
	if !ok {
		t.Fatal("no bar ruler")
	}
	y := ruler.Y + ruler.H/2
	at := func(f float32) float32 { return ruler.X + ruler.W*f }
	// A bar every two seconds: 86.9 is nearer 86 than 88.
	dur := a.pl.Duration().Seconds()
	if dur < 120 {
		t.Fatalf("the song is %v long", a.pl.Duration())
	}
	f := float32(86.9 / dur)
	tt.Press(at(f), y)
	tt.Frame()
	tt.Move(at(f), y)
	tt.Frame()
	if pos := a.pl.Position(); pos > 5*time.Second {
		t.Fatalf("seeked to %v while dragging", pos)
	}
	tt.Release(at(f), y)
	tt.Frame()
	tt.Frame()
	if pos := a.pl.Position(); pos < 85600*time.Millisecond || pos > 86700*time.Millisecond {
		t.Fatalf("let go at 86.9 s, went to %v", pos)
	}
}

// With NM_FRAMES set, saves the analysis pane as it looks, heard and not
// heard yet, for review of it.
func TestAnalysisFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	for _, dark := range []bool{false, true} {
		a := phoneArtwork()
		a.settings.ProMode = true
		a.settings.DesktopTheme = "milk"
		a.pl.Analyses = analysis.NewStore(t.TempDir())
		energy := make([]float32, 480)
		for i := range energy {
			f := float64(i) / float64(len(energy)-1)
			energy[i] = float32(min(1, max(0, 0.25+0.55*math.Pow(math.Sin(f*math.Pi*1.1), 2)+0.08*math.Sin(f*40))))
		}
		bars := make([]float64, 84)
		for i := range bars {
			bars[i] = 0.4 + float64(i)*1.875 // 128 BPM, four to the bar
		}
		phrases := make([]float64, 21)
		for i := range phrases {
			phrases[i] = 0.4 + float64(i)*7.5
		}
		heard := analysis.Analysis{
			ID: a.pl.Current().ID, BPM: 128, Period: 0.469, Confidence: 0.92,
			Downbeats: bars, Phrases: phrases,
			Key: "A minor", Mode: "minor", Tonic: 9, Camelot: 8, Keyness: 0.71,
			Energy: energy, IntroEnd: 14, OutroStart: 214, Duration: 240, Loudness: -9.2,
		}
		if err := a.pl.Analyses.Put(heard); err != nil {
			t.Fatal(err)
		}
		a.pl.Hold(96 * time.Second)
		a.nowPlaying, a.npPane = true, paneAnalysis
		tt := ui.NewTesterWith(a.view, 1200, 800, ui.TesterOptions{Dark: dark})
		tt.Advance(time.Second)
		tt.Frame()
		for i := range a.analysis.bands.h { // a spectrum with something in it
			f := float64(i) / float64(len(a.analysis.bands.h)-1)
			a.analysis.bands.h[i] = float32(max(0.02, 0.85*math.Pow(1-f, 1.6)+0.12*math.Sin(float64(i)*1.7)))
		}
		mode := "light"
		if dark {
			mode = "dark"
		}
		save := func(name string) {
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		save("analysis-" + mode + ".png")
		// The ruler dragged: the bar it catches, and the mark of it.
		if ruler, ok := tt.Find("跳转到小节"); ok {
			at, y := ruler.X+ruler.W*0.62, ruler.Y+ruler.H/2
			tt.Press(at, y)
			tt.Frame()
			save("analysis-drag-" + mode + ".png")
			tt.Release(at, y)
			tt.Frame()
		}
		// The same pane on a song not heard yet.
		a.pl.Analyses = analysis.NewStore(t.TempDir())
		a.analysis = analysisView{}
		save("analysis-empty-" + mode + ".png")
	}
}
