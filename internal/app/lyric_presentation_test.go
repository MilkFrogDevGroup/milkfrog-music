package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
)

// The source is pinned outside the lyric scroller and follows an actual settings-triggered reselection.
func TestNowPlayingSourcePinnedAndReselected(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	posts := make(chan func(), 10)
	calls := make(chan string, 10)
	a.pl = player.New(func(fn func()) { posts <- fn })
	a.pl.Cue([]netease.Track{{ID: 1, Name: "Track", Duration: 180000}})
	a.pl.SetLyricsResult(lyricsource.Result{Source: lyricsource.NetEase, Lines: lyrics.Build("[00:00.00]first\n[00:10.00]second\n[00:20.00]third\n[00:30.00]fourth\n[00:40.00]fifth\n[00:50.00]sixth", "", "")})
	a.pl.Hold(time.Second)
	a.lyricsResolver = &lyricsource.Resolver{Providers: map[string]lyricsource.Provider{
		lyricsource.NetEase: appLyricProvider{"netease", calls}, lyricsource.QQMusic: appLyricProvider{"qqmusic", calls},
	}}
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	beforeLabel := a.lyricSourceLabel()
	before, ok := tt.Find(beforeLabel)
	if !ok {
		t.Fatal("source indicator missing from the player")
	}
	tt.Scroll(900, 400, 0, 300)
	tt.Frame()
	after, ok := tt.Find(beforeLabel)
	if !ok || before.X != after.X || before.Y != after.Y {
		t.Fatal("source scrolled with lyric lines")
	}
	load, seek := a.pl.TimelineVersion()
	pos := a.pl.Position()
	prefs := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { lyricSourcesView(a, c) }) }, 560, 400)
	if err := prefs.Click("提高QQ 音乐优先级"); err != nil {
		t.Fatal(err)
	}
	(<-posts)()
	tt.Frame()
	if a.pl.LyricsSource() != lyricsource.QQMusic || a.lyricSourceLabel() == beforeLabel {
		t.Fatal("indicator did not follow the selected result")
	}
	if _, ok := tt.Find(a.lyricSourceLabel()); !ok {
		t.Fatal("source changed in state but not on the page")
	}
	l, s := a.pl.TimelineVersion()
	if l != load || s != seek || a.pl.Position() != pos {
		t.Fatal("changing the indicator reloaded audio")
	}
}

// A line without word timing animates on the times spread over it, as a
// timed one does, in every stage style.
func TestUntimedStageAnimates(t *testing.T) {
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	for _, style := range stageStyles {
		a.settings.StageStyle = style.id
		if n := framesAt(a, tt, 12*time.Second); n <= 3 {
			t.Fatalf("untimed stage %s requested %d frames while its line is sung", style.id, n)
		}
	}
}

// Review images show the fixed source label and the active LRC line lit word
// by word, without desktop automation.
func TestLyricPresentationFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "RETAKE", Artists: []netease.Artist{{Name: "野田愛実"}}, Album: netease.Album{Name: "RETAKE"}, Duration: 180000}})
	lines := lyrics.Build("[00:01.00]作词：野田愛実\n[00:02.00]作曲：野田愛実\n[00:10.00]奈落の底だって 少しくらいは\n[00:20.00]花道の歓声が 漏れ聞こえるものでしょ\n[00:30.00]なのに 今の自分は何だ", "[00:10.00]就算身处奈落之底 总该还能隐约听见", "")
	lines[2].Romanization = "naraku no soko datte sukoshi kurai wa"
	a.pl.SetLyricsResult(lyricsource.Result{Source: lyricsource.NetEase, Lines: lines})
	a.pl.Hold(15 * time.Second)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1480, 935)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, "now-playing-source-plain-lrc.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// Switching subtitles in Now Playing updates both overlays without restarting the word clock.
func TestNowPlayingSubtitles(t *testing.T) {
	a, n := lyricNotch()
	a.chooseOverlay(overlayPair)
	a.chooseOverlay(overlayIsland)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.pl.Cue([]netease.Track{{ID: 1, Name: "Track", Duration: 180000}})
	lines := lyrics.BuildWithRomanization("", "[00:01.00]风", "[1000,3000](1000,3000,0)かぜ", "[00:01.00]kaze")
	a.pl.SetLyricsResult(lyricsource.Result{Source: lyricsource.NetEase, Lines: lines})
	a.pl.Hold(2 * time.Second)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	gen, seek := a.pl.TimelineVersion()
	pair := a.settings.Pair
	now := time.Unix(1000, 0)
	n.syncLyrics(now)
	model := n.lyrics.model
	check := func(button, want string) {
		t.Helper()
		if err := tt.Click(button); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		current, loaded := a.pl.Lyrics()
		if !loaded || len(current) != 1 || &current[0] != &lines[0] {
			t.Fatal("reloaded lyrics")
		}
		row := a.lyricsScene(current, loaded, 1, a.pl.Position(), 0, 24, false, 500).Lines[0]
		if row.Translation != want || len(row.Words) != 1 || row.Words[0].Start != time.Second || row.Words[0].End != 4*time.Second {
			t.Fatalf("wrong subtitle or timing: %+v", row)
		}
		if g, s := a.pl.TimelineVersion(); g != gen || s != seek || a.pl.Position() != 2*time.Second {
			t.Fatal("playback changed")
		}
		n.syncLyrics(now)
		if n.lyrics.model != model || model.Lines[0].Translation != want || model.Translation != (want != "") || a.desktop.Subtitles.Text(lines[0]) != want || lines[0].Translation != "风" {
			t.Fatal("subtitle switch reset the island or left an overlay on the previous track")
		}
		saved := loadSettingsFile(a.settings.path)
		if saved.LyricSubtitles.Text(lines[0]) != want || saved.Pair != pair {
			t.Fatal("global subtitle choice or overlay style lost")
		}
	}
	check("切换音译", "kaze")
	check("切换音译", "")
	check("切换翻译", "风")
	check("切换翻译", "")
}

// Hiding a long song's subtitles must keep the active line in view as earlier rows shrink.
func TestNowPlayingSubtitlesReflow(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "Track", Duration: 180000}})
	lines := make([]lyrics.Line, 48)
	for i := range lines {
		lines[i] = lyrics.Line{At: time.Duration(i) * 3 * time.Second, End: time.Duration(i+1) * 3 * time.Second, Text: string(rune('一' + i)), Translation: "translated line"}
	}
	a.pl.SetLyricsResult(lyricsource.Result{Source: lyricsource.NetEase, Lines: lines})
	a.pl.Hold(73 * time.Second)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	settle := func() float32 {
		t.Helper()
		for range 5 {
			tt.Frame()
			tt.Advance(time.Second)
		}
		b, ok := tt.Find(lines[24].Text)
		if !ok || b.Y < 0 || b.Y > 800 {
			t.Fatalf("active line scrolled out of view: %v", b)
		}
		return b.Y
	}
	before := settle()
	if err := tt.Click("切换翻译"); err != nil {
		t.Fatal(err)
	}
	if after := settle(); after < before-8 || after > before+8 {
		t.Fatalf("active line moved from %v to %v", before, after)
	}
}
