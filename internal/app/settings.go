package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// settings are the listener's choices, kept in settings.json in the user
// data directory.
type lyricSourceSetting struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

type settings struct {
	// Notch shows the quick player around the notch: the listener turns
	// it on.
	Notch bool `json:"notch"`
	// NotchLyrics replaces compact activity with synchronized lyrics in the same housing.
	NotchLyrics bool `json:"notchLyrics,omitempty"`
	// NotchActivity shows the cover and the music's levels beside the
	// notch while music plays, which hides the menu bar there.
	NotchActivity bool `json:"notchActivity"`
	// NotchVirtual keeps a notch of the app's own showing at the top of a
	// display without one; else it shows only while the pointer asks.
	NotchVirtual bool `json:"notchVirtual"`
	// NotchGreeted says the notch showed itself, once, as the first song
	// played (greet).
	NotchGreeted bool `json:"notchGreeted"`
	// IslandFont overrides the global font: empty follows it, "system" uses
	// the platform font, and "wenkai" uses the downloaded one.
	IslandFont string `json:"islandFont,omitempty"`
	// Quality is the level of the streams: standard, higher, exhigh,
	// lossless or hires.
	Quality string `json:"quality"`
	// Unlock plays songs NetEase locks to VIP or a paid album from
	// another platform, which may have them.
	Unlock bool `json:"unlock"`
	// YouTube searches YouTube with yt-dlp when the other platforms have
	// no song, and makes an mp3 of it.
	YouTube bool `json:"youtube"`
	// ToolDir supplies missing source tools after system detection, before
	// the private online-install directory; empty uses automatic discovery.
	ToolDir string `json:"toolDir,omitempty"`
	// Appearance is light, dark, or system to follow the system.
	Appearance string `json:"appearance"`
	// MobileTheme changes phone styling independently of light/dark appearance.
	MobileTheme string `json:"mobileTheme,omitempty"`
	// DesktopTheme selects the desktop skin independently of the phone and appearance.
	DesktopTheme string `json:"desktopTheme,omitempty"`
	// FontFamily replaces the font in every app window; empty follows the system.
	FontFamily string `json:"fontFamily,omitempty"`
	// Smoke makes the progress bars comets trailing smoke as music plays,
	// for a few percent of a core: the listener turns it on.
	Smoke bool `json:"smoke"`
	// LyricsStage shows lyrics on the stage, Folia's style, in Now
	// Playing, rather than scrolling.
	LyricsStage bool `json:"lyricsStage"`
	// StageStyle is how the stage sets its lyrics (stageStyles): empty for
	// Folia's classic, or the id of another of its visualizers.
	StageStyle string `json:"stageStyle,omitempty"`
	// StageSparks throws sparks off each word on the stage as it is sung,
	// whatever its style.
	StageSparks bool `json:"stageSparks,omitempty"`
	// Volume is where the volume was left, from 0 to 1.
	Volume float64 `json:"volume"`
	// Normalize evens out the loudness of tracks, by what NetEase
	// measured of each.
	Normalize bool `json:"normalize"`
	// AutoMix mixes one song into the next at a bar line, as a DJ would:
	// the listener turns it on.
	AutoMix bool `json:"autoMix"`
	// HotComments shows a song's hot comments in its quiet parts, in
	// place of the lyrics (quietComment): the listener turns it on.
	HotComments bool `json:"hotComments"`
	// Fog fills Now Playing's backdrop with fog of the cover's color,
	// rising and swelling with the bass: an experiment the listener turns
	// on.
	Fog bool `json:"fog"`
	// AppIcon is where the app's icon shows on macOS (appIcons); elsewhere
	// it is always in the notification area.
	AppIcon string `json:"appIcon"`
	// Captions writes down episodes as they play, for their captions,
	// once the listener has downloaded the model.
	Captions bool `json:"captions"`
	// CacheMB is how many megabytes the songs kept on disk may take; 0
	// keeps none.
	CacheMB int `json:"cacheMB"`
	// LyricsSources is ordered by priority; disabling a provider keeps its position.
	LyricsSources []lyricSourceSetting `json:"lyricsSources,omitempty"`
	// SearchHistory keeps submitted keywords, most recent first.
	SearchHistory []string `json:"searchHistory,omitempty"`

	path string // where they were loaded from, and are saved to
}

func defaultSettings() settings {
	return settings{LyricsSources: defaultLyricSources(), NotchActivity: true, Quality: "exhigh", Unlock: true, YouTube: true, Appearance: "system", Volume: 0.8, Normalize: true, AppIcon: "dock-and-menubar", CacheMB: 2048, Captions: true}
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// oldNames are what the app was called before it took its bundle's name, and
// kept its data under: its name before the rename, then the name it had
// before that.
var oldNames = []string{"Rookie Music", "MyGo 云音乐", "网易云音乐"}

// moveOldData moves the user data and the song cache kept under an old name
// to the directories of the app's name, unless those hold something
// already: the login, settings and where playback was left go on. It must
// run before anything reads them.
func moveOldData() {
	for _, name := range []mygo.PathName{mygo.PathUserData, mygo.PathCache} {
		dir, err := mygo.App.Path(name)
		if err != nil {
			continue
		}
		for _, old := range oldNames {
			moveDir(filepath.Join(filepath.Dir(dir), old), dir)
		}
	}
}

// moveDir moves the directory old to dir when dir is empty, as Path made
// it, and old exists.
func moveDir(old, dir string) {
	if old == dir {
		return
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
		return
	}
	if _, err := os.Stat(old); err != nil {
		return
	}
	if os.Remove(dir) == nil {
		if err := os.Rename(old, dir); err != nil {
			os.MkdirAll(dir, 0o700)
		}
	}
}

// loadSettings reads the settings, or returns the defaults.
func defaultLyricSources() []lyricSourceSetting {
	return []lyricSourceSetting{{ID: "netease", Enabled: true}, {ID: "qqmusic", Enabled: true}}
}

func normalizeLyricSources(in []lyricSourceSetting) []lyricSourceSetting {
	allowed := map[string]bool{"netease": true, "qqmusic": true}
	seen := map[string]bool{}
	out := make([]lyricSourceSetting, 0, 2)
	for _, x := range in {
		if allowed[x.ID] && !seen[x.ID] {
			out = append(out, x)
			seen[x.ID] = true
		}
	}
	for _, id := range []string{"netease", "qqmusic"} {
		if !seen[id] {
			out = append(out, lyricSourceSetting{ID: id, Enabled: true})
		}
	}
	return out
}

func loadSettings() settings {
	if path, err := settingsPath(); err == nil {
		return loadSettingsFile(path)
	}
	return defaultSettings()
}

func loadSettingsFile(path string) settings {
	s := defaultSettings()
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &s)
	}
	s.path = path
	s.LyricsSources = normalizeLyricSources(s.LyricsSources)
	return s
}

// save keeps the settings where they were loaded from; defaults that were
// never loaded, as in tests, are not saved.
func (s settings) save() error {
	path := s.path
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// Keep the native appearance effect replaceable in headless interaction tests.
var setThemeSource = mygo.Theme.SetSource

// applyAppearance makes the windows light, dark, or follow the system.
func (s settings) applyAppearance() {
	switch s.Appearance {
	case "light":
		setThemeSource(mygo.ThemeLight)
	case "dark":
		setThemeSource(mygo.ThemeDark)
	default:
		setThemeSource(mygo.ThemeSystem)
	}
}

// qualityLevel is the stream level NetEase names a quality by.
var qualityLevels = []struct{ level, label string }{
	{"standard", "标准（128k）"},
	{"higher", "较高（192k）"},
	{"exhigh", "极高（320k）"},
	{"lossless", "无损（FLAC）"},
	{"hires", "Hi-Res"},
}

// cacheLimits are the sizes the song cache may take, in megabytes.
var cacheLimits = []struct {
	mb    int
	label string
}{
	{0, "关闭"},
	{1024, "1 GB"},
	{2048, "2 GB"},
	{5120, "5 GB"},
	{10240, "10 GB"},
}
