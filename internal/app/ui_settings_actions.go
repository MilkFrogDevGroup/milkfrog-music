package app

import (
	"strconv"
	"strings"

	"milkfrog-music/internal/player"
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
	case "unlock":
		s.Unlock = v != 0
		a.pl.PlaybackSettingsChanged()
		a.changed()
	case "bilibili":
		s.BilibiliOff = v == 0
		a.configurePlaybackCredentials()
		a.pl.PlaybackSettingsChanged()
		a.changed()
	case "youtube":
		s.YouTube = v != 0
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

		if id, ok := strings.CutPrefix(key, "music-source-up:"); ok {
			a.moveMusicSource(source.SourceID(id), -1)
			return
		}
		if id, ok := strings.CutPrefix(key, "music-source-down:"); ok {
			a.moveMusicSource(source.SourceID(id), 1)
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

func (a *app) movePlaybackSource(from, to int) {
	primary := a.playbackSettingsPrimary()
	order := player.PlaybackOrder(a.settings.SourceOrder, primary)[1:]
	if from < 0 || from >= len(order) || to < 0 || to >= len(order) || from == to {
		return
	}
	v := order[from]
	order = append(order[:from], order[from+1:]...)
	order = append(order, "")
	copy(order[to+1:], order[to:])
	order[to] = v
	full := player.PlaybackOrder(a.settings.SourceOrder, "")
	i := 0
	for j, id := range full {
		if id != string(primary) {
			full[j] = order[i]
			i++
		}
	}
	a.settings.SourceOrder = strings.Join(full, ",")
	a.settings.save()
	a.pl.PlaybackSettingsChanged()
	a.invalidateSettings()
	a.redraw()
}

func (a *app) playbackSettingsPrimary() source.SourceID {
	if t := a.pl.Current(); t != nil {
		if t.Ref.Source == source.SourceBilibili {
			return catalogActiveSourceID()
		}
		if t.Ref.Source != "" {
			return t.Ref.Source
		}
		if t.ID < 0 {
			return source.SourceLocal
		}
		return source.SourceNetEase
	}
	return catalogActiveSourceID()
}
