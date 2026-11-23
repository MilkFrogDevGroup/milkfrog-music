package main

import "github.com/egoist/mygo/ui"

type themeChoice string

const (
	themeMilk   themeChoice = "milk"
	themeSystem themeChoice = "system"
)

type demoPalette struct {
	background, surface, container, text, muted, primary, onPrimary, green ui.Color
	dark                                                                   bool
}

type systemColors struct {
	Available  bool   `json:"available"`
	Dark       bool   `json:"dark"`
	Background string `json:"background"`
	Surface    string `json:"surface"`
	Container  string `json:"container"`
	Text       string `json:"text"`
	Muted      string `json:"muted"`
	Primary    string `json:"primary"`
	OnPrimary  string `json:"onPrimary"`
	Green      string `json:"green"`
}

func milkPalette(dark bool) demoPalette {
	if dark {
		return demoPalette{ui.Hex("#1f1c13"), ui.Hex("#2b271c"), ui.Hex("#393222"), ui.Hex("#f5ecd7"), ui.Hex("#c2b699"), ui.Hex("#f2cf58"), ui.Hex("#382b05"), ui.Hex("#b6cf91"), true}
	}
	return demoPalette{ui.Hex("#faf6e9"), ui.Hex("#fffcf3"), ui.Hex("#f4ebd0"), ui.Hex("#423520"), ui.Hex("#817254"), ui.Hex("#f2cc48"), ui.Hex("#483608"), ui.Hex("#526c3c"), false}
}
func (a *demo) palette() demoPalette {
	if a.settings.theme != themeSystem {
		return milkPalette(a.settings.dark)
	}
	s := a.systemColors
	if !s.Available {
		if a.settings.dark {
			return demoPalette{ui.Hex("#141218"), ui.Hex("#211f26"), ui.Hex("#36343b"), ui.Hex("#e6e0e9"), ui.Hex("#cac4d0"), ui.Hex("#d0bcff"), ui.Hex("#381e72"), ui.Hex("#b8ccad"), true}
		}
		return demoPalette{ui.Hex("#fef7ff"), ui.Hex("#f7f2fa"), ui.Hex("#eaddff"), ui.Hex("#1d1b20"), ui.Hex("#625b71"), ui.Hex("#6750a4"), ui.Hex("#ffffff"), ui.Hex("#526c3c"), false}
	}
	return demoPalette{ui.Hex(s.Background), ui.Hex(s.Surface), ui.Hex(s.Container), ui.Hex(s.Text), ui.Hex(s.Muted), ui.Hex(s.Primary), ui.Hex(s.OnPrimary), ui.Hex(s.Green), s.Dark}
}
func (p demoPalette) theme(font string) *ui.Theme {
	t := *ui.LightTheme()
	if p.dark {
		t = *ui.DarkTheme()
	}
	t.Font = font
	t.Background = p.background
	t.Surface = p.surface
	t.SurfaceHover = p.container
	t.SurfacePressed = p.container
	t.Text = p.text
	t.TextMuted = p.muted
	t.Accent = p.primary
	t.AccentText = p.onPrimary
	t.InactiveAccent = p.primary
	t.AccentHover = p.primary
	t.AccentPressed = p.primary
	t.Focus = p.green
	t.Selection = p.container
	t.Border = p.muted.Alpha(.2)
	return &t
}
