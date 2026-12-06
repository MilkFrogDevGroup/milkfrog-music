package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyrics"
)

// Choosing a style from the stage's menu sets its lyrics in it, and
// choosing 流光 goes back to the classic.
func TestStageStyleMenu(t *testing.T) {
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	a.pl.Seek(2 * time.Second)
	tt.Frame()
	for _, c := range []struct{ item, want string }{{"云阶", "partita"}, {"倾诉", "tilt"}, {"流光", ""}} {
		if err := tt.Click("律动效果"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(c.item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
		if a.settings.StageStyle != c.want {
			t.Errorf("chose %s: style %q, want %q", c.item, a.settings.StageStyle, c.want)
		}
	}
}

// 火花 in the stage's menu turns the sparks on, and again off, whatever
// the style.
func TestStageSparksMenu(t *testing.T) {
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.StageStyle = "tilt"
	tt.Frame()
	for _, want := range []bool{true, false} {
		if err := tt.Click("律动效果"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("火花"); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
		if a.settings.StageSparks != want || a.settings.StageStyle != "tilt" {
			t.Errorf("sparks %v in %q, want %v in tilt", a.settings.StageSparks, a.settings.StageStyle, want)
		}
	}
}

// A caption, a line with no words to space out, is shown whole in every
// stage style rather than split into parts.
func TestStageCaptionLine(t *testing.T) {
	const caption = "一段没有分词的字幕"
	for _, style := range []string{"", "partita", "tilt"} {
		a, tt, _ := playingApp()
		a.nowPlaying, a.npPane = true, paneStage
		a.settings.StageStyle = style
		a.pl.SetLyrics([]lyrics.Line{{At: 0, End: 10 * time.Second, Text: caption}})
		a.pl.Seek(3 * time.Second)
		tt.Frame()
		if !tt.HasText(caption) {
			t.Errorf("%q: the caption is not shown whole", style)
		}
	}
}

// The stage lights its words with the cover's own color, brightened to
// glow over the backdrop, and with the theme's while there is no cover.
func TestStageLightFollowsCover(t *testing.T) {
	accent := ui.RGB(242, 207, 88)
	if got := stageLight(nil, accent); got != accent {
		t.Fatalf("no cover: light %v, want the accent", got)
	}
	if got := stageLight(&artwork{failed: true}, accent); got != accent {
		t.Fatalf("a cover that failed: light %v, want the accent", got)
	}
	gray := stageLight(&artwork{tint: ui.RGB(150, 150, 158)}, accent)
	if max(gray.R, gray.G, gray.B)-min(gray.R, gray.G, gray.B) > 12 || min(gray.R, gray.G, gray.B) < 180 {
		t.Fatalf("a gray cover lights %v, not a bright gray", gray)
	}
	blue := stageLight(&artwork{tint: ui.RGB(30, 70, 150)}, accent)
	if blue.B <= blue.R || blue.B < 200 {
		t.Fatalf("a blue cover lights %v, not a bright blue", blue)
	}
}
