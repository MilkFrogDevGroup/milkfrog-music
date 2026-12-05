package skin

import "github.com/egoist/mygo/ui"

// native is the app's own look: the platform's surfaces, with the accent the
// desktop has always used.
var native = Skin{
	ID:            Native,
	Name:          "原生",
	Hint:          "简洁 · 中性色",
	KeepsMaterial: true,
	Light: Tokens{
		BG:        ui.Hex("#ffffff"),
		Sidebar:   ui.Hex("#f4f4f6"),
		Sheet:     ui.Hex("#f4f4f6"),
		Text:      ui.Hex("#1d1d1f"),
		Muted:     ui.RGBA(60, 60, 67, 0.62),
		Faint:     ui.RGBA(60, 60, 67, 0.32),
		Hairline:  ui.RGBA(0, 0, 0, 0.07),
		Hover:     ui.RGBA(0, 0, 0, 0.04),
		Press:     ui.RGBA(0, 0, 0, 0.08),
		Accent:    ui.Oklch(0.6, 0.21, 24),
		OnAccent:  ui.Hex("#ffffff"),
		CardShade: ui.RGBA(0, 0, 0, 0.16),
	},
	Dark: Tokens{
		Dark:      true,
		BG:        ui.Hex("#141416"),
		Sidebar:   ui.Hex("#1c1c1f"),
		Sheet:     ui.Hex("#1c1c1f"),
		Text:      ui.Hex("#f5f5f7"),
		Muted:     ui.RGBA(235, 235, 245, 0.56),
		Faint:     ui.RGBA(235, 235, 245, 0.3),
		Hairline:  ui.RGBA(255, 255, 255, 0.07),
		Hover:     ui.RGBA(255, 255, 255, 0.06),
		Press:     ui.RGBA(255, 255, 255, 0.1),
		Accent:    ui.Oklch(0.66, 0.2, 22),
		OnAccent:  ui.Hex("#ffffff"),
		CardShade: ui.RGBA(0, 0, 0, 0.45),
	},
}

func init() {
	native.Light.Selected = native.Light.Accent
	native.Dark.Selected = native.Dark.Accent
	Register(native)
}
