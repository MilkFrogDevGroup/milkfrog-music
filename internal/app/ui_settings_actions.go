package app

import (
	"strconv"
	"strings"

	"milkfrog-music/internal/source"
)

// setSetting applies the value a settings control chose. The key says which
// setting; the value is the switch's 0 or 1, or the index of the choice.
func (a *app) setSetting(key string, v float64) {
	s := &a.settings
	switch key {
	case "appearance":
		s.Appearance = []string{"system", "light", "dark"}[clampIndex(int(v), 3)]
		a.appearanceChanged()
	case "app-icon":
		i := clampIndex(int(v), len(appIcons))
		s.AppIcon = appIcons[i].id
		a.changed()
		a.changeAppIcon()
	case "app-font":
		options := []string{"跟随系统字体"}
		for _, f := range availableFontFamilies() {
			options = append(options, f.Name)
		}
		i := clampIndex(int(v), len(options))
		if i == 0 {
			s.FontFamily = ""
		} else {
			s.FontFamily = options[i]
		}
		s.save()
		a.redraw()
		a.invalidateSettings()
	case "app-font-size":
		_, values, _ := fontScaleOptions(s.FontScale)
		s.FontScale = values[clampIndex(int(v), len(values))]
		s.save()
		a.redraw()
		a.invalidateSettings()
	case "start-page":
		s.StartPage = []string{startPageHome, startPagePlayer}[clampIndex(int(v), 2)]
		a.changed()
		a.invalidateSettings()
	case "quality":
		s.Quality = qualityLevels[clampIndex(int(v), len(qualityLevels))].level
		a.pl.PlaybackSettingsChanged()
		a.changed()
	case "hot-comments":
		s.HotComments = v != 0
		a.changed()
	case "normalize":
		s.Normalize = v != 0
		a.pl.PlaybackSettingsChanged()
		a.changed()
	case "automix":
		s.AutoMix = v != 0
		a.pl.PlaybackSettingsChanged()
		a.changed()
	case "music-default":
		s.MusicDefaultOff = v == 0
		a.musicDirsChanged()
	case "cache":
		s.CacheMB = cacheLimits[clampIndex(int(v), len(cacheLimits))].mb
		a.changed()
		a.applyCacheLimit()
	case "overlay-mode":
		a.chooseOverlay(clampIndex(int(v), len(overlayNames)))
	case "lyrics-translation":
		if s.LyricSubtitles.Translation != (v != 0) {
			s.LyricSubtitles.ToggleTranslation()
			a.subtitlesChanged()
		}
	case "lyrics-romanization":
		if s.LyricSubtitles.Romanization != (v != 0) {
			s.LyricSubtitles.ToggleRomanization()
			a.subtitlesChanged()
		}
	case "pair-lock":
		if a.desktop != nil {
			a.desktop.Lock(v != 0)
		}
	case "island-font":
		s.IslandFont = []string{"", "system", "wenkai"}[clampIndex(int(v), 3)]
		// Not a.changed: the font changes nothing the windows are themed by.
		s.save()
		a.applyIslandFont()
		a.redraw()
	case "activity":
		s.NotchActivity = v != 0
		a.changed()
	case "virtual":
		s.NotchVirtual = v != 0
		a.changed()
	case "captions":
		s.Captions = v != 0
		a.changed()
		a.syncCaptions()
	case "smoke":
		s.Smoke = v != 0
		a.changed()
	case "fog":
		s.Fog = v != 0
		a.changed()
	case "pro-mode":
		s.ProMode = v != 0
		if !s.ProMode {
			if a.npPane == paneAnalysis {
				a.npPane = a.lyricsPaneChosen()
			}
			a.resetEffectsPage()
		}
		a.changed()
	case "stems":
		s.StemsOff = v == 0
		if s.StemsOff {
			if a.npPane == paneStems {
				a.npPane = a.lyricsPaneChosen()
			}
			a.cancelStems()
			a.dropStems()
			a.stems.err = ""
		}
		a.changed()
	case "stems-gpu":
		changed := s.StemsGPU != (v == 1)
		s.StemsGPU = v == 1
		if changed {
			// A worker already running keeps its old runtime until it finishes.
			// Stop it so the next separation follows the switch instead of
			// carrying on with the GPU after the listener turned it off.
			a.cancelStems()
		}
		a.stems.err = ""
		a.changed()
	case "update-alpha":
		s.AlphaUpdates = v != 0
		a.applyUpdateChannel()
		s.save()
		if s.AlphaUpdates {
			// Answer the choice now rather than at the next check.
			checkForUpdates()
		}
	case "update-checks":
		setUpdateChecks(v != 0)
	case "update-downloads":
		setUpdateDownloads(v != 0)
	case "phone-auto-check":
		s.CheckUpdates = v != 0
		s.save()
	case "phone-alpha":
		s.AlphaUpdates = v != 0
		s.save()
		// Answer the choice now rather than at the next start.
		a.startReleaseCheck(false)
	default:
		if id, ok := strings.CutPrefix(key, "shortcut-on:"); ok {
			a.setShortcutEnabled(id, v != 0)
			return
		}
		if id, ok := strings.CutPrefix(key, "lyric-source:"); ok {
			for i := range s.LyricsSources {
				if s.LyricsSources[i].ID == id {
					s.LyricsSources[i].Enabled = v != 0
					a.lyricSourcesChanged()
					return
				}
			}
		}
		if id, ok := strings.CutPrefix(key, "music-source:"); ok {
			a.setMusicSourceEnabled(source.SourceID(id), v != 0)
			return
		}
		if rest, ok := strings.CutPrefix(key, "music-dir-on:"); ok {
			if i, err := strconv.Atoi(rest); err == nil {
				a.setMusicDirectoryOn(i, v != 0)
			}
		}
	}
}

// pressSetting runs the action behind a settings button.
func (a *app) pressSetting(key string) {
	switch key {
	case "pair-style":
		if a.desktop != nil {
			a.desktop.Customize()
		}
	case "pair-reset":
		if a.desktop != nil {
			a.desktop.Reset()
		}
	case "private-copy-reset":
		a.settings.PrivateCopy = ""
		a.settings.save()
		a.invalidateSettings()
	case "private-add":
		a.editPrivate("")
	case "download-dir":
		a.pickDownloadDirectory()
	case "music-dir-add":
		a.pickMusicDirectory()
	case "skin-dir-add":
		a.pickSkinDirectory()
	case "skin-paste":
		a.openSkinPaste()
	case "download-default":
		a.setDownloadDirectory("")
	case "clear-cache":
		a.clearCache()
	case "bili-login":
		a.showMain()
		a.openBiliLogin()
		a.redraw()
	case "bili-logout":
		a.logoutBili()
	case "login", "qq-login":
		a.showMain()
		if key == "qq-login" {
			a.openQQLogin()
		} else {
			a.openLogin()
		}
		a.redraw()
	case "qq-reload":
		a.loadQQAccount()
	case "qq-logout":
		a.logoutQQ()
	case "logout":
		a.signOut()
	case "check-updates":
		checkForUpdates()
	case "island-font-cancel":
		a.cancelIslandFontDownload()
	case "island-font-delete":
		a.deleteIslandFont()
	case "island-font-retry":
		a.startIslandFontDownload()
	case "model":
		switch {
		case a.captions.model.downloading:
			a.cancelModelDownload()
		case a.modelReady():
			a.deleteModel()
		default:
			a.startModelDownload()
		}
	case "phone-download":
		a.showReleasePrompt()
	case "phone-check-update":
		a.startReleaseCheck(false)
	default:
		if id, ok := strings.CutPrefix(key, "shortcut-record:"); ok {
			a.openShortcutRecorder(id)
			return
		}
		if id, ok := strings.CutPrefix(key, "shortcut-reset:"); ok {
			a.resetShortcut(id)
			return
		}
		if id, ok := strings.CutPrefix(key, "source-config:"); ok {
			a.openSourceSettings(id)
			return
		}
		if rest, ok := strings.CutPrefix(key, "music-dir-rename:"); ok {
			if i, err := strconv.Atoi(rest); err == nil {
				a.openDirName(i)
			}
			return
		}
		if key == "music-default-rename" {
			a.openDirName(-1)
			return
		}
		if rest, ok := strings.CutPrefix(key, "music-dir-remove:"); ok {
			if i, err := strconv.Atoi(rest); err == nil {
				a.removeMusicDirectory(i)
			}
			return
		}
		if rest, ok := strings.CutPrefix(key, "skin-dir-remove:"); ok {
			if i, err := strconv.Atoi(rest); err == nil {
				a.removeSkinDirectory(i)
			}
			return
		}
		if id, ok := strings.CutPrefix(key, "skin-delete:"); ok {
			a.askDeleteSkin(id)
			return
		}

	}
}

// moveSetting moves a lyric source to another place in the order.
func (a *app) moveSetting(from, to int) {
	if from == to {
		return
	}
	moveLyricSource(a.settings.LyricsSources, from, to)
	a.lyricSourcesChanged()
}

// clampIndex keeps a choice inside a list.
func clampIndex(i, n int) int {
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}
