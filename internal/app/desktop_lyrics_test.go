package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/lyrics"
)

// Choosing an overlay from settings must preserve the same playing track and clock across modes.
func TestDesktopLyricsMode(t *testing.T) {
	a, n := lyricNotch()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsSection = settingsNotch
	original := lyrics.Build("[00:00.00]first\n[00:10.00]next", "", "")
	a.pl.SetLyrics(original)
	a.pl.Hold(7 * time.Second)
	gen, seek := a.pl.TimelineVersion()
	tt := ui.NewTester(a.settingsView, 700, 720)
	tt.Frame()
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	click("双排歌词")
	if n.lyricsMode() || a.settings.Notch || !a.settings.DesktopLyrics || a.desktop == nil {
		t.Fatal("the two overlays were not switched exclusively")
	}
	f := a.desktop.Playback()
	if len(f.Lines) != len(original) || &f.Lines[0] != &original[0] || f.Position != 7*time.Second {
		t.Fatal("desktop overlay detached from player")
	}
	click("切换：显示音译")
	click("切换：锁定位置")
	saved := loadSettingsFile(a.settings.path)
	if saved.overlayMode() != overlayPair || saved.LyricSubtitles.Translation || !saved.LyricSubtitles.Romanization || a.desktop.Subtitles != &a.settings.LyricSubtitles || !saved.Pair.Locked || saved.Pair != *a.desktop.Options {
		t.Fatalf("lost overlay choices: %+v", saved.Pair)
	}
	click("灵动词岛")
	if !n.lyricsMode() || a.settings.DesktopLyrics {
		t.Fatal("island didn't take over")
	}
	click("切换：显示翻译")
	if !a.desktop.Translation || a.desktop.Romanization || !loadSettingsFile(a.settings.path).LyricSubtitles.Translation {
		t.Fatal("island settings did not update the shared subtitle choice")
	}
	click("迷你播放器")
	if n.lyricsMode() || !a.settings.Notch || a.settings.DesktopLyrics {
		t.Fatal("mini didn't take over")
	}
	click("双排歌词")
	a.desktop.Close()
	saved = loadSettingsFile(a.settings.path)
	if saved.overlayMode() != overlayOff || saved.Notch {
		t.Fatal("closing lyrics did not keep overlays off")
	}
	if g, s := a.pl.TimelineVersion(); g != gen || s != seek || !a.pl.Playing() || a.pl.Position() != 7*time.Second {
		t.Fatal("mode switch changed playback")
	}
}

// Review the actual segmented selector and customization rows at the minimum settings width.
func TestDesktopLyricsSettingsFrame(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	a, _ := lyricNotch()
	a.settingsSection = settingsNotch
	a.chooseOverlay(overlayPair)
	tt := ui.NewTester(a.settingsView, 700, 720)
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, "pair-settings.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// A legacy overlay choice should migrate only when the main view had no saved preference.
func TestDesktopLyricsLegacySubtitles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, tc := range []struct {
		data string
		want lyrics.Subtitles
	}{
		{`{"desktopLyricsStyle":{"romanization":true}}`, lyrics.Subtitles{Romanization: true}},
		{`{"desktopLyricsStyle":{"translation":false}}`, lyrics.Subtitles{}},
		{`{"lyricSubtitles":{"translation":false},"desktopLyricsStyle":{"romanization":true}}`, lyrics.Subtitles{}},
	} {
		if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		if got := loadSettingsFile(path).LyricSubtitles; got != tc.want {
			t.Fatalf("%s: got %+v", tc.data, got)
		}
	}
}
