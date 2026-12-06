package skin_test

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
	_ "milkfrog-music/internal/skin/milk"
)

// An unknown skin, and the values older settings hold, read as native so a
// settings file outlives the skins it names.
func TestLookupFallsBackToNative(t *testing.T) {
	for _, id := range []string{"", "system", "gone"} {
		if got := skin.Lookup(id); got.ID != skin.Native {
			t.Fatalf("%q read as %q, want native", id, got.ID)
		}
	}
	if got := skin.Lookup("milk"); got.ID != "milk" || got.KeepsMaterial {
		t.Fatalf("milk read as %+v", got)
	}
}

// A skin answers with its own colours in each appearance, native keeping the
// platform's surfaces.
func TestTokensFollowAppearance(t *testing.T) {
	milk := skin.Lookup("milk")
	if got := milk.Tokens(ui.LightTheme()); got.Dark || got.BG != ui.Hex("#faf6e9") {
		t.Fatalf("light milk = %+v", got)
	}
	if got := milk.Tokens(ui.DarkTheme()); !got.Dark || got.BG != ui.Hex("#1f1c13") {
		t.Fatalf("dark milk = %+v", got)
	}
	if !skin.Lookup(skin.Native).KeepsMaterial {
		t.Fatal("native no longer keeps the platform's surfaces")
	}
}

// Applying tokens reaches every theme field a skin is responsible for, so a
// new role cannot be added to Tokens and silently left unpainted.
func TestTokensApplyPaintsTheme(t *testing.T) {
	p := skin.Tokens{
		BG: ui.Hex("#010101"), Sidebar: ui.Hex("#020202"), Text: ui.Hex("#030303"),
		Muted: ui.Hex("#040404"), Hairline: ui.Hex("#050505"), Hover: ui.Hex("#060606"),
		Press: ui.Hex("#070707"), Accent: ui.Hex("#080808"), OnAccent: ui.Hex("#090909"),
		Danger: ui.Hex("#0a0a0a"), Warning: ui.Hex("#0b0b0b"), Success: ui.Hex("#0c0c0c"),
		Inverse: ui.Hex("#0d0d0d"), InverseText: ui.Hex("#0e0e0e"), Scrollbar: ui.Hex("#0f0f0f"),
		Radius: 9, Spacing: 5, FocusRingWidth: 3, FocusRingOffset: 2, ScrollbarWidth: 8,
	}
	var th ui.Theme
	p.Apply(&th)
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"Background", th.Background, p.BG},
		{"Surface", th.Surface, p.Sidebar},
		{"Text", th.Text, p.Text},
		{"TextMuted", th.TextMuted, p.Muted},
		{"SurfaceHover", th.SurfaceHover, p.Hover},
		{"SurfacePressed", th.SurfacePressed, p.Press},
		{"Border", th.Border, p.Hairline},
		{"Accent", th.Accent, p.Accent},
		{"AccentText", th.AccentText, p.OnAccent},
		{"AccentHover", th.AccentHover, p.Accent},
		{"AccentPressed", th.AccentPressed, p.Accent},
		{"InactiveAccent", th.InactiveAccent, p.Accent},
		{"Focus", th.Focus, p.Muted},
		{"Selection", th.Selection, p.Accent.Alpha(.3)},
		{"Danger", th.Danger, p.Danger},
		{"Warning", th.Warning, p.Warning},
		{"Success", th.Success, p.Success},
		{"Inverse", th.Inverse, p.Inverse},
		{"InverseText", th.InverseText, p.InverseText},
		{"Scrollbar", th.Scrollbar, p.Scrollbar},
		{"Radius", th.Radius, p.Radius},
		{"Spacing", th.Spacing, p.Spacing},
		{"FocusRingWidth", th.FocusRingWidth, p.FocusRingWidth},
		{"FocusRingOffset", th.FocusRingOffset, p.FocusRingOffset},
		{"ScrollbarWidth", th.ScrollbarWidth, p.ScrollbarWidth},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}
