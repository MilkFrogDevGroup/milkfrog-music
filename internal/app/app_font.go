package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/island"
)

var availableFontFamilies = ui.FontFamilies

type fontScalePreset struct {
	scale float64
	label string
}

const (
	minFontScale = 0.75
	maxFontScale = 2.00
)

// baseThemeFontSize is MyGo's unscaled platform default font size.
var baseThemeFontSize = ui.LightTheme().FontSize

// appFontScales lists the font size choices in Settings → 通用 → 字体.
// Zero follows the system's text size preference.
var appFontScales = []fontScalePreset{
	{0, "跟随系统"},
	{0.80, "80%"},
	{0.85, "85%"},
	{0.90, "90%"},
	{0.95, "95%"},
	{1.00, "100%"},
	{1.10, "110%"},
	{1.20, "120%"},
	{1.25, "125%"},
	{1.35, "135%"},
	{1.50, "150%"},
}

func clampFontScale(s float32) float32 {
	if s < minFontScale {
		return minFontScale
	}
	if s > maxFontScale {
		return maxFontScale
	}
	return s
}

// systemFontScale returns the desktop/mobile system's text scale, or 1 when unset.
func systemFontScale(c *ui.Context) float32 {
	if s := c.Preferences().TextScale; s > 0 {
		return clampFontScale(s)
	}
	return 1
}

// effectiveFontScale returns the scale applied to app windows: the explicit
// user override when set, otherwise the system's text scale.
func (a *app) effectiveFontScale(c *ui.Context) float32 {
	if a.settings.FontScale > 0 {
		return clampFontScale(float32(a.settings.FontScale))
	}
	return systemFontScale(c)
}

func fontScaleLabel(scale float64) string {
	if scale <= 0 {
		return appFontScales[0].label
	}
	return fmt.Sprintf("%d%%", int(math.Round(scale*100)))
}

// fontScaleOptions returns the labels, scale values, and selected index for
// the font size picker, preserving any custom scale written in settings.json.
func fontScaleOptions(saved float64) (options []string, values []float64, choice int) {
	options = make([]string, 0, len(appFontScales)+1)
	values = make([]float64, 0, len(appFontScales)+1)
	matched := false
	for i, p := range appFontScales {
		options = append(options, p.label)
		values = append(values, p.scale)
		// Match by the displayed percentage so a custom value never adds a
		// second option with the same label as a preset.
		if !matched && ((saved <= 0 && p.scale == 0) || (saved > 0 && p.scale > 0 && math.Round(saved*100) == math.Round(p.scale*100))) {
			choice = i
			matched = true
		}
	}
	if !matched && saved > 0 {
		clamped := float64(clampFontScale(float32(saved)))
		options = append(options, fontScaleLabel(clamped))
		values = append(values, clamped)
		choice = len(options) - 1
	}
	return options, values, choice
}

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

// applyAppFontScale applies the chosen (or system) text scale via MyGo's
// content zoom, and normalizes Theme.FontSize back to the unscaled platform
// base so built-in widgets (Select, Button, Tooltip) match DIP-sized views
// without double-scaling under Preferences.TextScale.
func (a *app) applyAppFontScale(c *ui.Context) {
	a.systemFontScale = systemFontScale(c)
	scale := a.effectiveFontScale(c)
	t := *c.Theme()
	if baseThemeFontSize > 0 {
		t.FontSize = baseThemeFontSize
	}
	c.SetTheme(&t)
	c.SetZoom(scale)
}

// applyAppTypography applies the app's global font family and text scale.
func (a *app) applyAppTypography(c *ui.Context) {
	a.applyAppFont(c)
	a.applyAppFontScale(c)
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
