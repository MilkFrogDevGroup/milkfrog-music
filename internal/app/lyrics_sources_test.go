package app

import (
	"context"
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Reordering lyrics sources moves the selected provider without losing its enabled state.
func TestMoveLyricSource(t *testing.T) {
	s := []lyricSourceSetting{{ID: "netease", Enabled: false}, {ID: "qqmusic", Enabled: true}}
	moveLyricSource(s, 1, 0)
	if s[0].ID != "qqmusic" || !s[0].Enabled || s[1].ID != "netease" || s[1].Enabled {
		t.Fatalf("order/state changed incorrectly: %#v", s)
	}
}

// Migrating an older or malformed source list removes unknown duplicates and fills supported providers.
func TestNormalizeLyricSources(t *testing.T) {
	got := normalizeLyricSources([]lyricSourceSetting{{ID: "bad", Enabled: false}, {ID: "qqmusic", Enabled: false}, {ID: "qqmusic", Enabled: true}})
	if len(got) != 2 || got[0] != (lyricSourceSetting{ID: "qqmusic", Enabled: false}) || got[1] != (lyricSourceSetting{ID: "netease", Enabled: true}) {
		t.Fatalf("normalized sources: %#v", got)
	}
}

// Buttons and dragging change the persisted source order without losing disabled state; canceled drags do nothing.
func TestLyricSourcesSettingsInteractions(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.LyricsSources[0].Enabled = false
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { lyricSourcesView(a, c) }) }, 560, 400)
	check := func(first string) {
		t.Helper()
		if a.settings.LyricsSources[0].ID != first {
			t.Fatalf("wrong order: %+v", a.settings.LyricsSources)
		}
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		var saved settings
		if err := json.Unmarshal(b, &saved); err != nil {
			t.Fatal(err)
		}
		if len(saved.LyricsSources) != 2 || saved.LyricsSources[0].ID != first {
			t.Fatalf("order not persisted: %+v", saved.LyricsSources)
		}
	}
	if err := tt.Click("提高QQ 音乐优先级"); err != nil {
		t.Fatal(err)
	}
	check("qqmusic")
	if a.settings.LyricsSources[1].Enabled {
		t.Fatal("reorder enabled a disabled source")
	}
	if err := tt.Click("降低QQ 音乐优先级"); err != nil {
		t.Fatal(err)
	}
	check("netease")
	drag := func(source, target string, after, cancel bool) {
		t.Helper()
		src, ok := tt.Find("拖动调整" + source + "优先级")
		if !ok {
			t.Fatal("missing drag handle")
		}
		dst, ok := tt.Find("歌词来源" + target)
		if !ok {
			t.Fatal("missing target row")
		}
		x, y := src.X+src.W/2, src.Y+src.H/2
		end := dst.Y + 4
		if after {
			end = dst.Y + dst.H - 4
		}
		tt.Press(x, y)
		tt.Move(x+8, y)
		tt.Move(x, end)
		tt.Frame()
		if cancel {
			tt.Key(0, ui.KeyEscape)
		}
		tt.Release(x, end)
		tt.Frame()
	}
	drag("QQ 音乐", "网易云音乐", false, false)
	check("qqmusic")
	drag("QQ 音乐", "网易云音乐", true, false)
	check("netease")
	drag("QQ 音乐", "网易云音乐", false, true)
	check("netease")
	if err := tt.Click("启用网易云音乐歌词"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.LyricsSources[0].Enabled {
		t.Fatal("switch failed to enable source")
	}
	check("netease")
}

// lyricSourcesView draws the lyric source list as the settings page does.
func lyricSourcesView(a *app, c *ui.Context) {
	a.styleOf().SettingsBody(a.pageEnv(c), a.settingsBody(settingsLyrics, false))
}

type appLyricProvider struct {
	text  string
	calls chan string
}

func (p appLyricProvider) Name() string { return p.text }
func (p appLyricProvider) Lookup(context.Context, lyricsource.Metadata) (lyricsource.Result, error) {
	p.calls <- p.text
	return lyricsource.Result{Lines: lyrics.Build("[00:00.00]"+p.text, "", "")}, nil
}

// Changing sources in the settings view reselects the current lyrics without changing audio or transport time.
func TestLyricSourcesSettingsRefreshCurrent(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	posts := make(chan func(), 10)
	calls := make(chan string, 10)
	a.pl = player.New(func(fn func()) { posts <- fn })
	a.pl.Cue([]netease.Track{{ID: 1, Name: "song", Duration: 180000}})
	a.pl.Hold(31 * time.Second)
	a.lyricsResolver = &lyricsource.Resolver{Providers: map[string]lyricsource.Provider{
		lyricsource.NetEase: appLyricProvider{"netease", calls}, lyricsource.QQMusic: appLyricProvider{"qqmusic", calls},
	}}
	a.pl.SetLyrics(lyrics.Build("[00:00.00]original", "", ""))
	load, seek := a.pl.TimelineVersion()
	pos := a.pl.Position()
	track := a.pl.Current()
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { lyricSourcesView(a, c) }) }, 560, 400)
	if err := tt.Click("提高QQ 音乐优先级"); err != nil {
		t.Fatal(err)
	}
	if name := <-calls; name != "qqmusic" {
		t.Fatalf("selected %s", name)
	}
	fn := <-posts
	fn()
	lines, _ := a.pl.Lyrics()
	if len(lines) != 1 || lines[0].Text != "qqmusic" || a.pl.LyricsSource() != lyricsource.QQMusic {
		t.Fatalf("lyrics not replaced: %+v", lines)
	}
	if err := tt.Click("启用QQ 音乐歌词"); err != nil {
		t.Fatal(err)
	}
	if name := <-calls; name != "netease" {
		t.Fatalf("disabled source still selected: %s", name)
	}
	fn = <-posts
	fn()
	if a.pl.LyricsSource() != lyricsource.NetEase {
		t.Fatal("source label retained disabled QQ provider")
	}
	if err := tt.Click("启用网易云音乐歌词"); err != nil {
		t.Fatal(err)
	}
	fn = <-posts
	fn()
	lines, loaded := a.pl.Lyrics()
	if len(lines) != 0 || !loaded || a.pl.LyricsSource() != "" {
		t.Fatal("disabling all sources did not clear lyrics")
	}
	select {
	case name := <-calls:
		t.Fatalf("all off requested %s", name)
	default:
	}
	l, s := a.pl.TimelineVersion()
	if l != load || s != seek || a.pl.Position() != pos || a.pl.Current() != track || !a.pl.Playing() {
		t.Fatal("lyric selection changed audio transport")
	}
}
