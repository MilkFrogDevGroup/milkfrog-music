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
	prefs := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { a.lyricSourcesView(c, a.palette(c)) }) }, 560, 400)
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
