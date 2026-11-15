package island

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/lyrics"
)

// Review frames expose the English onset and fast/slow wind without desktop control.
func TestWordSweepReviewFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to save review images")
	}
	for _, tint := range []struct {
		name  string
		color ui.Color
	}{
		{"dark-blue", ui.RGB(9, 20, 48)}, {"bright", ui.RGB(180, 200, 220)},
	} {
		now := time.Unix(1000, 0)
		m := NewModel(now)
		m.SetLines([]lyrics.Line{{At: 0, End: 5 * time.Second, Text: "Extraordinary light 流れる", Translation: "英文整词从左到右，粒子独立淡出", Timed: true,
			Words: []lyrics.Word{{Text: "Extraordinary", Start: 0, End: 800 * time.Millisecond},
				{Text: "light", Start: 800 * time.Millisecond, End: 3800 * time.Millisecond},
				{Text: "流", Start: 3800 * time.Millisecond, End: 4100 * time.Millisecond},
				{Text: "れ", Start: 4100 * time.Millisecond, End: 4400 * time.Millisecond},
				{Text: "る", Start: 4400 * time.Millisecond, End: 5 * time.Second}}}}, 0, true, now)
		r := NewRenderer(m.Lines)
		m.SetWordWidths(r.WordWidths())
		r.SetArtwork(nil, tint.color)
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, area ui.Rect) {
				p.Fill(area, ui.RGB(25, 28, 34), 0)
				v := r.Visual(m, m.Now)
				p.Fill(frameRect(v, area), ui.RGB(0, 0, 0), 20)
				r.Draw(p, area, v, m.Lines)
			})
		}, 800, 140)
		samples := map[int]string{0: "onset", 16: "first-frame", 80: "early", 200: "quarter", 400: "half", 799: "word-end", 800: "next-onset", 1050: "slow-word", 3990: "fast-word"}
		// Include exact boundaries while otherwise sampling at 10 ms, with no catch-up emissions.
		for ms := 0; ms <= 4000; ms++ {
			if ms%10 != 0 && samples[ms] == "" {
				continue
			}
			m.Update(time.Duration(ms)*time.Millisecond, true, false, now.Add(time.Duration(ms)*time.Millisecond))
			if name := samples[ms]; name != "" {
				tt.Frame()
				f, err := os.Create(filepath.Join(dir, tint.name+"-"+name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// Plain LRC renders one complete bright line with no synthetic word sweep or lift.
func TestUntimedIslandReviewFrame(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to save review images")
	}
	now := time.Unix(1000, 0)
	m := NewModel(now)
	m.SetLines(lyrics.Build("[00:01.00]Extraordinary 光の歌\n[00:06.00]下一句", "[00:01.00]非逐字歌词整句展示", ""), time.Second, true, now)
	r := NewRenderer(m.Lines)
	m.SetWordWidths(r.WordWidths())
	m.Update(2200*time.Millisecond, true, false, now.Add(1200*time.Millisecond))
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, area ui.Rect) {
			p.Fill(area, ui.RGB(25, 28, 34), 0)
			v := r.Visual(m, m.Now)
			p.Fill(frameRect(v, area), ui.RGB(0, 0, 0), 20)
			r.Draw(p, area, v, m.Lines)
		})
	}, 800, 140)
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, "island-plain-lrc.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
