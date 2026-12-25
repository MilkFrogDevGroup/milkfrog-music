package app

import (
	"encoding/json"
	"milkfrog-music/internal/source/subsonic"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"milkfrog-music/internal/desktoplyrics"
	"milkfrog-music/internal/effects"
	"milkfrog-music/internal/lyrics"
)

// legacyVolume is the volume every platform used to default to, before full
// became the default: the player plays the square of it, four decibels down.
// A settings file still holding it never chose it, so it rises to full once.
const legacyVolume = 0.8

// The pages the app may open into, as StartPage keeps them.
const (
	startPageHome   = "home"
	startPagePlayer = "player"
)

// startPage is the page the app opens into: home unless the listener chose
// the player.
func (s settings) startPage() string {
	if s.StartPage == startPagePlayer {
		return startPagePlayer
	}
	return startPageHome
}

// settings are the listener's choices, kept in settings.json in the user
// data directory.
type lyricSourceSetting struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

// sourceSetting is one music source in the listener's order, and whether it is
// enabled. The order of the slice is the order sources are offered in.
type sourceSetting struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

// MusicDir is a folder the library scans, with the name it is shown by; a
// folder without one goes by its last part.
type MusicDir struct {
	Path string `json:"path"`
	Name string `json:"name,omitempty"`
}

// UnmarshalJSON reads the folders saved before they had names, as bare paths.
func (d *MusicDir) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var path string
		if err := json.Unmarshal(b, &path); err != nil {
			return err
		}
		d.Path = path
		return nil
	}
	type saved MusicDir
	var s saved
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	*d = MusicDir(s)
	return nil
}

// Display is the folder's name: the one chosen, or its last part.
func (d MusicDir) Display() string {
	if d.Name != "" {
		return d.Name
	}
	return filepath.Base(d.Path)
}

type settings struct {
	Private     []subsonic.Config `json:"privateLibraries,omitempty"`
	PrivateCopy string            `json:"privateCopy,omitempty"`
	// MusicDirs are the folders the library scans beside the system's music
	// folder. MusicOff holds the ones switched off, and MusicDefaultOff the
	// system folder itself.
	MusicDirs        []MusicDir `json:"music_dirs,omitempty"`
	MusicOff         []string   `json:"music_off,omitempty"`
	MusicDefaultOff  bool       `json:"music_default_off,omitempty"`
	MusicDefaultName string     `json:"music_default_name,omitempty"`
	DownloadDir      string     `json:"download_dir,omitempty"`
	// Notch shows the quick player around the notch: the listener turns
	// it on.
	Notch bool `json:"notch"`
	// NotchLyrics replaces compact activity with synchronized lyrics in the same housing.
	NotchLyrics   bool                  `json:"notchLyrics,omitempty"`
	DesktopLyrics bool                  `json:"desktopLyrics,omitempty"`
	Pair          desktoplyrics.Options `json:"desktopLyricsStyle"`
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
	// Only the two stream-only providers lack registry preferences.
	YouTube     bool `json:"youtube"`
	KuwoOff     bool `json:"kuwoOff,omitempty"`
	BilibiliOff bool `json:"bilibiliOff,omitempty"` // migrated into Sources on startup
	// SourceOrder includes stream-only providers as well as catalogues.
	SourceOrder string `json:"sourceOrder,omitempty"`
	// Appearance is light, dark, or system to follow the system.
	Appearance string `json:"appearance"`
	// StartPage is the page the app opens into: startPageHome, or
	// startPagePlayer for Now Playing. Empty is home.
	StartPage string `json:"startPage,omitempty"`
	// MobileTheme changes phone styling independently of light/dark appearance.
	MobileTheme string `json:"mobileTheme,omitempty"`
	// DesktopTheme selects the desktop skin independently of the phone and appearance.
	DesktopTheme string `json:"desktopTheme,omitempty"`
	// SkinDirs are extra folders scanned for external skin files beside the
	// default one. Paths are stored as cleaned absolute paths.
	SkinDirs []string `json:"skinDirs,omitempty"`
	// FontFamily replaces the font in every app window; empty follows the system.
	FontFamily string `json:"fontFamily,omitempty"`
	// FontScale scales UI typography across app windows; 0 follows the system text size.
	FontScale float64 `json:"fontScale,omitempty"`
	// Smoke makes the progress bars comets trailing smoke as music plays,
	// for a few percent of a core: the listener turns it on.
	Smoke bool `json:"smoke"`
	// LyricsStage shows lyrics on the stage, Folia's style, in Now
	// Playing, rather than scrolling.
	LyricsStage    bool             `json:"lyricsStage"`
	LyricSubtitles lyrics.Subtitles `json:"lyricSubtitles"`
	// StageStyle is how the stage sets its lyrics (stageStyles): empty for
	// Folia's classic, or the id of another of its visualizers.
	StageStyle string `json:"stageStyle,omitempty"`
	// StageSparks throws sparks off each word on the stage as it is sung,
	// whatever its style.
	StageSparks bool `json:"stageSparks,omitempty"`
	// Volume is where the volume was left, from 0 to 1.
	Volume float64 `json:"volume"`
	// Normalize opts in to a fixed loudness adjustment at track start.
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
	// ProMode shows the song analysis, the stems and the effects chain in Now
	// Playing: an experiment the listener turns on.
	ProMode bool `json:"pro_mode"`
	// StemsMode separates a song into four tracks, or six: 0 and six are
	// the six htdemucs makes, and four its four.
	StemsMode int `json:"stemsMode,omitempty"`
	// StemsOff takes the stems out of Pro mode, for a listener who has no
	// room for the separation or does not want it; absent means on.
	StemsOff bool `json:"stemsOff,omitempty"`
	// StemsGPU runs a separation on the GPU, through the CUDA runtime: a
	// bigger download, and only where the platform has one.
	StemsGPU bool `json:"stemsGpu,omitempty"`
	// EffectsOn is the whole effect chain's power switch. Off hands the
	// player an empty chain, while the pane keeps every node's parameters.
	EffectsOn bool `json:"effectsOn"`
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
	// SkippedVersion is the release the listener skipped: the check stops
	// asking about it.
	SkippedVersion string `json:"skippedVersion,omitempty"`
	// UpdateRemindAt is when to ask about a new release again, in Unix
	// seconds, after the listener put it off; 0 asks as the app starts.
	UpdateRemindAt int64 `json:"updateRemindAt,omitempty"`
	// VolumeMigrated marks that the volume has already been moved off the
	// default older releases wrote, so a volume the listener sets later —
	// including one back at the old default — is never moved again.
	VolumeMigrated bool `json:"volumeMigrated,omitempty"`
	// CheckUpdates looks for a new release as the app starts.
	CheckUpdates bool `json:"checkUpdates"`
	// ActiveSource is the source the catalog pages and playback name, by the
	// id the source registry knows it by. Empty is NetEase.
	ActiveSource string `json:"activeSource,omitempty"`
	// Sources is the listener's source order and enabled set; the array order
	// is the order. A source missing here is new and enabled at the end.
	Sources []sourceSetting `json:"sources,omitempty"`
	// AlphaUpdates follows the alpha channel, the builds of main that are
	// released as prereleases. Turning it off leaves the app on the alpha it
	// runs until a release newer than it comes.
	AlphaUpdates bool `json:"alphaUpdates,omitempty"`
	// EffectsChain is the whole channel-strip chain, in processing order. A
	// missing or broken value falls back to the bypassed defaults.
	EffectsChain *effects.Chain `json:"effectsChain,omitempty"`
	// Shortcuts are the system-wide shortcuts and which of them are on; a
	// missing action starts off on its default keys.
	Shortcuts []shortcutSetting `json:"shortcuts,omitempty"`

	path string // where they were loaded from, and are saved to
}

func defaultSettings() settings {
	chain := effects.DefaultChain()
	return settings{LyricSubtitles: lyrics.Subtitles{Translation: true}, Pair: desktoplyrics.Defaults(), LyricsSources: defaultLyricSources(), Shortcuts: defaultShortcuts(), NotchActivity: true, Quality: "exhigh", YouTube: true, Appearance: "system", DesktopTheme: defaultSkin, MobileTheme: defaultSkin, Volume: 1, AppIcon: "dock-and-menubar", CacheMB: 2048, Captions: true, CheckUpdates: true, EffectsOn: true, EffectsChain: &chain}
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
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
	// Missing effectsChain means the default chain, or an old file's single
	// `effects` value, rather than the default shadowing that value.
	s.EffectsChain = nil
	loaded := false
	if b, err := os.ReadFile(path); err == nil {
		var file struct {
			*settings
			LegacyEffects *effects.Params   `json:"effects"`
			Subtitles     *lyrics.Subtitles `json:"lyricSubtitles"`
		}
		file.settings = &s
		if err := json.Unmarshal(b, &file); err != nil {
			// A broken effects value must not take the rest of the file or a
			// panic down with it; the audio defaults take its place.
			s.EffectsChain = nil
		} else if s.EffectsChain == nil && file.LegacyEffects != nil {
			// Unreleased builds wrote one selected strip under `effects`.
			c := effects.Chain{Nodes: []effects.Node{{ID: "strip-1", Kind: effects.KindStrip, Params: *file.LegacyEffects}}}
			s.EffectsChain = &c
		}
		// Prefer the global choice, including originals only, to legacy overlay settings.
		if file.Subtitles != nil {
			s.LyricSubtitles = *file.Subtitles
		} else {
			var legacy struct {
				Pair struct {
					Translation  *bool `json:"translation"`
					Romanization bool  `json:"romanization"`
				} `json:"desktopLyricsStyle"`
			}
			if json.Unmarshal(b, &legacy) == nil {
				if legacy.Pair.Translation != nil {
					s.LyricSubtitles.Translation = *legacy.Pair.Translation
				}
				s.LyricSubtitles.Romanization = legacy.Pair.Romanization
			}
		}
		if s.LyricSubtitles.Romanization {
			s.LyricSubtitles.Translation = false
		}
		loaded = true
	}
	if s.DesktopLyrics {
		s.Notch, s.NotchLyrics = false, false
	}
	s.normalizeEffects()
	s.path = path
	for i := range s.Private {
		s.Private[i].Isolated = false
		s.Private[i].Rate = 0
	}
	s.LyricsSources = normalizeLyricSources(s.LyricsSources)
	s.SkinDirs = normalizeSkinDirs(s.SkinDirs)
	s.Shortcuts = normalizeShortcuts(s.Shortcuts)
	// A file that still holds the old default never chose it, so it plays at
	// full from now on. The mark is saved with it, on this launch: the next
	// one must not move a volume the listener sets, even back to 0.8.
	if loaded && !s.VolumeMigrated {
		s.VolumeMigrated = true
		if s.Volume == legacyVolume {
			s.Volume = 1
		}
		_ = s.save()
	}
	return s
}

// normalizeEffects clamps whatever was on disk and fills in a missing or
// null value with the bypassed defaults.
func (s *settings) normalizeEffects() {
	if s.EffectsChain != nil {
		c := s.EffectsChain.Sanitize(0)
		s.EffectsChain = &c
	} else {
		c := effects.DefaultChain()
		s.EffectsChain = &c
	}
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
