package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"rookie-music/internal/lyrics"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func demoFrame(a *demo) *ui.Tester {
	t := ui.NewTester(a.view, 360, 792)
	t.SetInsets(28, 0, 24, 0)
	t.SetPreferences(ui.Preferences{ReduceMotion: true})
	t.Frame()
	return t
}
func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

// Playback, language controls, likes and closing the page change demo state.
func TestControls(t *testing.T) {
	a := newDemo()
	a.playing = false
	tt := demoFrame(a)
	click(t, tt, "播放/暂停")
	if !a.playing {
		t.Fatal("play did not start")
	}
	tt.Key(0, ui.KeySpace)
	if a.playing {
		t.Fatal("Space did not pause")
	}
	click(t, tt, "翻译")
	if a.translated {
		t.Fatal("translation stayed enabled")
	}
	click(t, tt, "喜欢歌曲")
	if a.saved["demo-0"][0] {
		t.Fatal("like did not toggle")
	}
	old := a.current().tint
	click(t, tt, "下一首")
	if a.song != 1 || a.position != 0 || a.current().tint == old {
		t.Fatal("next did not reset position and change artwork palette")
	}
	click(t, tt, "罗马音")
	if !a.romanized {
		t.Fatal("romanization stayed disabled")
	}
	click(t, tt, "关闭歌词")
	if !a.closed {
		t.Fatal("close did not leave lyrics")
	}
	click(t, tt, "打开播放页面")
	click(t, tt, "切换到歌词")
	if a.closed {
		t.Fatal("reopen did not restore lyrics")
	}
	click(t, tt, "下一首")
	if _, ok := tt.Find("罗马音"); ok {
		t.Fatal("romaji control available for a track without romaji")
	}
	if a.saved["demo-0"][0] {
		t.Fatal("track like was lost when returning")
	}
}

// Releasing the progress bar seeks once, and tapping a lyric seeks to its timestamp.
func TestSeeking(t *testing.T) {
	a := newDemo()
	a.playing = false
	tt := demoFrame(a)
	r, ok := tt.Find("播放进度")
	if !ok {
		t.Fatal("missing progress input")
	}
	tt.Press(r.X+r.W*.4, r.Y+r.H/2)
	tt.Move(r.X+r.W*.6, r.Y+r.H/2)
	if a.position != 52 {
		t.Fatalf("seek committed while dragging: %v", a.position)
	}
	tt.Release(r.X+r.W*.6, r.Y+r.H/2)
	if a.position < 110 || a.position > 118 {
		t.Fatalf("release did not seek to 60%%: %v", a.position)
	}
	tt.Advance(time.Second)
	click(t, tt, a.current().lines[4].text)
	if a.position != 96 {
		t.Fatalf("lyric tap did not seek: %v", a.position)
	}
}

// The simulated clock holds its position paused and clamps seeking to the track.
func TestClock(t *testing.T) {
	a := newDemo()
	a.anchor = time.Unix(1000, 0)
	if got := a.at(a.anchor.Add(3 * time.Second)); got != 55 {
		t.Fatalf("playing: %v", got)
	}
	a.toggle(a.anchor.Add(3 * time.Second))
	if got := a.at(a.anchor.Add(time.Hour)); got != 55 {
		t.Fatalf("paused: %v", got)
	}
	a.seek(-5, a.anchor)
	if a.position != 0 {
		t.Fatal("negative seek")
	}
	a.seek(1e6, a.anchor)
	if a.position != a.current().duration {
		t.Fatal("seek past end")
	}
}

// Cover extraction keeps a dominant hue despite white highlights and handles gray art.
func TestDominantColor(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			c := color.NRGBA{220, 220, 220, 255}
			if x < 6 {
				c = color.NRGBA{130, 60, 200, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	got := dominantColor(img)
	if got.B <= got.R || got.R <= got.G {
		t.Fatalf("lost purple hue: %v", got)
	}
	deep, light := glowPalette(got)
	if deep == light {
		t.Fatal("glow palette lost depth")
	}
	if dominantColor(image.NewNRGBA(image.Rect(0, 0, 1, 1))).A != 255 {
		t.Fatal("empty artwork has no fallback")
	}
}

// With NM_FRAMES set, save the player, browsing pages and sheets for visual review.
func TestFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	for _, name := range []string{"battery", "romaji", "artist", "artist-expanded", "album", "cover", "playlists", "queue", "romaji-controls", "home", "settings", "settings-dark", "settings-system", "tools", "home-dark", "home-system", "home-created", "playlist", "playlist-expanded", "playlist-dark", "playlist-system", "playlist-empty", "search-start", "search-results", "search-empty", "radio"} {
		a := newDemo()
		a.playing = false
		if name == "home" || name == "home-dark" || name == "home-system" {
			a.openHome()
		}
		if strings.HasPrefix(name, "search-") {
			a.openHome()
			a.openSearch()
			if name == "search-results" {
				a.search.query = "Bon Iver"
			} else if name == "search-empty" {
				a.search.query = "没有匹配的关键词"
			}
		}
		if name == "radio" {
			a.openHome()
			a.openPage("radio")
		}
		if name == "home-created" {
			a.closed = true
			a.openPlaylist(0)
		}
		if name == "playlist" || name == "playlist-expanded" || name == "playlist-dark" || name == "playlist-system" || name == "playlist-empty" {
			a.closed = true
			a.openPlaylist(1)
			a.expanded = name == "playlist-expanded"
			a.settings.dark = name == "playlist-dark"
			if name == "playlist-system" {
				a.settings.theme = themeSystem
			}
			if name == "playlist-empty" {
				a.saved = nil
				a.openPlaylist(0)
			}
		}
		if name == "settings" || name == "settings-dark" || name == "settings-system" || name == "tools" {
			a.openHome()
			a.openSettings()
			a.settings.toolsOpen = name == "tools"
		}
		if name == "settings-dark" || name == "home-dark" {
			a.settings.dark = true
		}
		if name == "settings-system" || name == "home-system" {
			a.settings.theme = themeSystem
		}
		if name == "romaji" {
			a.song = 1
			a.romanized = true
		}
		if name == "artist" || name == "artist-expanded" || name == "album" {
			a.closed = true
			a.page = "artist"
			if name == "album" {
				a.page = "album"
			}
			a.expanded = name == "artist-expanded"
		}
		if name == "cover" || name == "playlists" {
			a.song = 2
			a.playerPage = "cover"
		}
		if name == "playlists" {
			a.playlistsOpen = true
		}
		if name == "queue" {
			a.closed = true
			a.page = "album"
			a.playCollection(2, time.Time{})
			a.playing = false
			a.queueOpen = true
		}
		if name == "romaji-controls" {
			a.song = 1
			a.romanized = true
		}
		tt := demoFrame(a)
		tt.Advance(time.Second)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "lyrics-"+name+".png"))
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

// Expanding info, following an artist and playing a row preserve navigation and playback state.
func TestBrowseInteractions(t *testing.T) {
	a := newDemo()
	a.playing = false
	tt := demoFrame(a)
	click(t, tt, "关闭歌词")
	click(t, tt, "展开或收起简介")
	if !a.expanded {
		t.Fatal("intro did not expand")
	}
	click(t, tt, "展开或收起简介")
	if a.expanded {
		t.Fatal("intro did not collapse")
	}
	click(t, tt, "关注歌手")
	if !a.following {
		t.Fatal("follow did not persist")
	}
	click(t, tt, "播放歌曲 Holocene")
	if a.current().title != "Holocene" || !a.playing || a.position != 0 {
		t.Fatal("song selection did not start playback")
	}
	click(t, tt, "打开播放队列")
	if !a.queueOpen {
		t.Fatal("bottom queue did not open")
	}
	tt.Advance(time.Second)
	click(t, tt, "队列播放 Skinny Love")
	if a.current().title != "Skinny Love" {
		t.Fatal("queue selection did not play")
	}
	click(t, tt, "关闭播放队列")
	tt.Advance(time.Second)
	click(t, tt, "查看专辑页面")
	if a.page != "album" || a.expanded {
		t.Fatal("album navigation carried expanded info")
	}
	click(t, tt, "播放全部")
	if a.current().title != "Perth" || !a.collectionAlbum {
		t.Fatal("album play did not start first track")
	}
	click(t, tt, "打开播放页面")
	click(t, tt, "切换到歌词")
	if a.closed || a.current().title != "Perth" {
		t.Fatal("lyrics lost selected album track")
	}
	click(t, tt, "关闭歌词")
	click(t, tt, "查看歌手页面")
	if !a.following {
		t.Fatal("navigation lost followed artist")
	}
}

// A slow frame keeps elapsed drift, and a pause/resume excludes all paused time.
func TestGlowClock(t *testing.T) {
	now := time.Unix(1000, 0)
	var f glowState
	f.tick(now, true)
	if got := f.tick(now.Add(500*time.Millisecond), true); got != .5 {
		t.Fatalf("slow frame lost time: %v", got)
	}
	f.tick(now.Add(time.Second), false)
	if got := f.tick(now.Add(time.Hour), true); got != 1 {
		t.Fatalf("resume counted paused time: %v", got)
	}
	if got := f.tick(now.Add(time.Hour+time.Second), true); got != 2 {
		t.Fatalf("resume failed to advance: %v", got)
	}
}

// Word light tracks its own start/end times and responds immediately to pause and seek.
func TestWordTimeline(t *testing.T) {
	w := lyrics.Word{Text: "light", Start: 10 * time.Second, End: 12 * time.Second}
	for _, test := range []struct {
		pos  time.Duration
		want float32
	}{
		{9 * time.Second, 0}, {10 * time.Second, 0}, {10500 * time.Millisecond, .25}, {11 * time.Second, .5}, {12 * time.Second, 1}, {15 * time.Second, 1},
	} {
		if got := wordProgress(w, test.pos); math.Abs(float64(got-test.want)) > 1e-6 {
			t.Fatalf("%v: got %v want %v", test.pos, got, test.want)
		}
	}
	a := newDemo()
	now := time.Unix(1000, 0)
	a.anchor = now
	a.seek(50, now)
	word := a.current().words[2][0]
	before := wordProgress(word, time.Duration(a.at(now)*1e9))
	a.toggle(now)
	if got := wordProgress(word, time.Duration(a.at(now.Add(time.Hour))*1e9)); got != before {
		t.Fatal("paused words continued moving")
	}
	a.seek(word.Start.Seconds(), now)
	if got := wordProgress(word, time.Duration(a.at(now)*1e9)); got != 0 {
		t.Fatal("seek did not reset word light")
	}
	a.seek(word.End.Seconds(), now)
	if got := wordProgress(word, time.Duration(a.at(now)*1e9)); got != 1 {
		t.Fatal("seek did not complete word light")
	}
}
