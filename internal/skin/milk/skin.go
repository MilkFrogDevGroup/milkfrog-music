// Package milk is the MilkFrog skin: warm cream, a yellow accent and moss
// green for what the accent cannot say.
package milk

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// ID is the value the settings hold for this skin.
const ID = "milk"

// Mark shows the character as a yellow oval and two dots.
var Mark = ui.MustParseSVG([]byte(`<svg viewBox="0 0 124 84">
<ellipse cx="62" cy="42" rx="62" ry="42" fill="#ffce49"/>
<circle cx="50" cy="42" r="4.5" fill="#353017"/><circle cx="74" cy="42" r="4.5" fill="#353017"/>
</svg>`))

// Both platforms share the same MilkFrog tokens in light and dark mode.
var (
	light = skin.Tokens{
		BG:        ui.Hex("#faf6e9"),
		Sidebar:   ui.Hex("#fffcf3"),
		Sheet:     ui.Hex("#fffcf3"),
		Text:      ui.Hex("#423520"),
		Muted:     ui.Hex("#817254"),
		Hover:     ui.Hex("#f4ebd0"),
		Press:     ui.Hex("#ebdfb9"),
		Accent:    ui.Hex("#f2cc48"),
		OnAccent:  ui.Hex("#483608"),
		CardShade: ui.RGBA(0, 0, 0, 0.16),
		Selected:  ui.Hex("#526c3c"),

		Danger:      ui.Hex("#b4432f"),
		Warning:     ui.Hex("#a86b12"),
		Success:     ui.Hex("#526c3c"),
		Inverse:     ui.Hex("#423520"),
		InverseText: ui.Hex("#faf6e9"),
		Scrim:       ui.RGBA(26, 20, 8, 0.45),
		HoverAlpha:  0.06,
		PressAlpha:  0.1,

		Radius:          6,
		Spacing:         4,
		FocusRingWidth:  2,
		FocusRingOffset: 1,
		ScrollbarWidth:  6,
	}
	dark = skin.Tokens{
		Dark:      true,
		BG:        ui.Hex("#1f1c13"),
		Sidebar:   ui.Hex("#2b271c"),
		Sheet:     ui.Hex("#2b271c"),
		Text:      ui.Hex("#f5ecd7"),
		Muted:     ui.Hex("#c2b699"),
		Hover:     ui.Hex("#393222"),
		Press:     ui.Hex("#49402a"),
		Accent:    ui.Hex("#f2cf58"),
		OnAccent:  ui.Hex("#382b05"),
		CardShade: ui.RGBA(0, 0, 0, 0.45),
		Selected:  ui.Hex("#b6cf91"),

		Danger:      ui.Hex("#e4775f"),
		Warning:     ui.Hex("#d9a441"),
		Success:     ui.Hex("#b6cf91"),
		Inverse:     ui.Hex("#f5ecd7"),
		InverseText: ui.Hex("#1f1c13"),
		Scrim:       ui.RGBA(0, 0, 0, 0.6),
		HoverAlpha:  0.08,
		PressAlpha:  0.14,

		Radius:          6,
		Spacing:         4,
		FocusRingWidth:  2,
		FocusRingOffset: 1,
		ScrollbarWidth:  6,
	}
)

func init() {
	for _, p := range []*skin.Tokens{&light, &dark} {
		p.Faint, p.Hairline = p.Muted.Alpha(.72), p.Muted.Alpha(.18)
		p.Scrollbar = p.Muted.Alpha(.32)
	}
	skin.Register(skin.Skin{
		ID:      ID,
		Name:    "奶蛙",
		Hint:    "暖黄 · 奶油 · 苔绿",
		Icon:    Mark,
		Artwork: Mascot,
		Style:   style(),
		Pages:   skin.Pages{Phone: phone, PhoneHome: phoneHome},
		// The window behind the cream page is cream too, so its edges and
		// the moment a page loads do not flash the system's gray.
		Shell: skin.Shell{Window: "light-dark(#faf6e9, #1f1c13)", SettingsWindow: "light-dark(#faf6e9, #1f1c13)"},
		Light: light,
		Dark:  dark,
	})
}
