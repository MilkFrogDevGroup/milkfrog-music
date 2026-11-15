package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/island"
)

var availableFontFamilies = ui.FontFamilies

func (a *app) applyAppFont(c *ui.Context) {
	// A downloaded WenKai registered by the island is also available globally;
	// restore its registration after restarting, without downloading anything.
	if a.settings.FontFamily == island.ExtendedFamily() {
		a.useIslandFont()
	}
	t := *c.Theme()
	t.Font = strings.TrimSpace(a.settings.FontFamily)
	c.SetTheme(&t)
}

// appFontPicker uses installed (and app-registered) families; unavailable glyphs
// keep the text system's fallback. No font files are copied or downloaded.
func (a *app) appFontPicker(c *ui.Context) {
	const system = "跟随系统字体"
	options := []string{system}
	chosen := a.settings.FontFamily
	if chosen == "" {
		chosen = system
	}
	found := chosen == system
	for _, f := range availableFontFamilies() {
		options = append(options, f.Name)
		found = found || f.Name == chosen
	}
	// A font installed on a different computer remains a recoverable preference.
	if !found {
		options = append(options, chosen)
	}
	if ui.Select(c.Key("app-font"), &chosen, options).Label("全局字体").Width(200).Changed() {
		a.settings.FontFamily = chosen
		if chosen == system {
			a.settings.FontFamily = ""
		}
		a.settings.save()
		a.redraw()
		a.invalidateSettings()
	}
}
