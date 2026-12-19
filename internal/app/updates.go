package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"
)

// The update plugin's check and preferences, which tests swap: they don't
// use the plugin, whose functions panic without it.
var (
	checkForUpdates    = updater.CheckForUpdates
	updateChecks       = updater.AutomaticChecks
	setUpdateChecks    = updater.SetAutomaticChecks
	updateDownloads    = updater.AutomaticDownloads
	setUpdateDownloads = updater.SetAutomaticDownloads
	lastUpdateCheck    = updater.LastCheck
	setPrereleases     = mygo.Updater.SetPrereleases
)

// useUpdater checks GitHub's releases for a new version soon after launch
// and then once a day, and offers it in an update window of native UI, in
// Chinese. It must run before App.Run.
func (a *app) useUpdater() {
	if phone {
		// A phone updates through its store.
		return
	}
	opts := updater.Options{Language: "zh-Hans"}
	// Our pinned native frontend hook leaves checks, preference storage and
	// installation to the upstream session. Unpatched SDKs keep their native UI.
	if v, ok := any(&opts).(interface {
		SetNativePresentation(func(*ui.Context), func(*ui.Context, string))
	}); ok {
		v.SetNativePresentation(func(c *ui.Context) {
			a.applyAppFont(c)
			a.applyAppFontScale(c)
			t := *c.Theme()
			p := a.paintTheme(&t)
			a.applyAbilitiesFont(c, &t)
			c.SetTheme(&t)
			c.Root().Background(p.BG)
		}, releaseDocument)
	}
	mygo.Use(native.New(opts))
	a.updates = true
	// The channel the listener chose, before the plugin's first check offers
	// anything: prereleases are off at launch until the app sets them.
	a.applyUpdateChannel()
	// A check or an answer in the update window changes what the settings
	// show.
	updater.OnChange(func() {
		if a.settingsWin != nil {
			a.settingsWin.Invalidate()
		}
	})
}

// applyUpdateChannel tells the updater which channel the settings choose:
// prereleases are the builds of main, which only the listener who turned on
// the alpha channel is offered.
func (a *app) applyUpdateChannel() {
	setPrereleases(a.settings.AlphaUpdates)
}
