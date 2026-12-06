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

// A transparent Focus takes the muted text color, so a skin that only
// writes the old palette still draws a visible ring.
func TestFocusFallsBackToMuted(t *testing.T) {
	p := skin.Tokens{Muted: ui.Hex("#040404")}.Resolve()
	if p.Focus != p.Muted {
		t.Fatalf("Focus = %v, want Muted %v", p.Focus, p.Muted)
	}
	own := skin.Tokens{Muted: ui.Hex("#040404"), Focus: ui.Hex("#101010")}.Resolve()
	if own.Focus != ui.Hex("#101010") {
		t.Fatalf("Focus = %v, want its own color", own.Focus)
	}
}

// Applying tokens reaches every theme field a skin is responsible for, so a
// new role cannot be added to Tokens and silently left unpainted.
func TestTokensApplyPaintsTheme(t *testing.T) {
	p := skin.Tokens{
		BG: ui.Hex("#010101"), Sidebar: ui.Hex("#020202"), Text: ui.Hex("#030303"),
		Muted: ui.Hex("#040404"), Focus: ui.Hex("#101010"), Hairline: ui.Hex("#050505"), Hover: ui.Hex("#060606"),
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
		{"Focus", th.Focus, p.Focus},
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

// A skin that writes only the legacy palette still gets every role, so a
// style can read the semantic names before a skin has adopted them.
func TestRolesResolveFromLegacy(t *testing.T) {
	for _, s := range skin.All() {
		for _, appearance := range []*ui.Theme{{}, {Dark: true}} {
			tok := s.Tokens(appearance)
			checks := []struct {
				name string
				got  ui.Color
				want ui.Color
			}{
				{"Primary", tok.Roles.Primary, tok.Accent},
				{"OnPrimary", tok.Roles.OnPrimary, tok.OnAccent},
				{"Surface", tok.Roles.Surface, tok.BG},
				{"OnSurface", tok.Roles.OnSurface, tok.Text},
				{"SurfaceVariant", tok.Roles.SurfaceVariant, tok.Sidebar},
				{"OnSurfaceVariant", tok.Roles.OnSurfaceVariant, tok.Muted},
				{"Outline", tok.Roles.Outline, tok.Hairline},
				{"Error", tok.Roles.Error, tok.Danger},
				{"InverseSurface", tok.Roles.InverseSurface, tok.Inverse},
				{"InverseOnSurface", tok.Roles.InverseOnSurface, tok.InverseText},
				{"Scrim", tok.Roles.Scrim, tok.Scrim},
				{"SurfaceTint", tok.Roles.SurfaceTint, tok.Roles.Primary},
			}
			for _, c := range checks {
				if c.got != c.want {
					t.Errorf("%s: %s = %v, want %v", s.ID, c.name, c.got, c.want)
				}
			}
			if tok.Roles.PrimaryContainer == ui.Transparent || tok.Roles.ErrorContainer == ui.Transparent {
				t.Errorf("%s: container roles did not resolve: %+v", s.ID, tok.Roles)
			}
		}
	}
}

// A skin may write only roles; Resolve fills the legacy palette and Apply
// paints the theme from it, so neither side can be left empty.
func TestRolesFillLegacyTokens(t *testing.T) {
	p := skin.Tokens{Roles: skin.Roles{
		Primary: ui.Hex("#112233"), OnPrimary: ui.Hex("#f0f0f0"),
		Surface: ui.Hex("#445566"), OnSurface: ui.Hex("#eeeeee"),
		SurfaceVariant: ui.Hex("#556677"), OnSurfaceVariant: ui.Hex("#dddddd"),
		Outline: ui.Hex("#778899"), Error: ui.Hex("#aa0000"), OnError: ui.Hex("#ffffff"),
		InverseSurface: ui.Hex("#000000"), InverseOnSurface: ui.Hex("#ffffff"),
		Scrim: ui.RGBA(0, 0, 0, .4),
	}}
	p = p.Resolve()
	checks := []struct {
		name string
		got  ui.Color
		want ui.Color
	}{
		{"Accent", p.Accent, p.Roles.Primary},
		{"OnAccent", p.OnAccent, p.Roles.OnPrimary},
		{"BG", p.BG, p.Roles.Surface},
		{"Text", p.Text, p.Roles.OnSurface},
		{"Sidebar", p.Sidebar, p.Roles.SurfaceVariant},
		{"Muted", p.Muted, p.Roles.OnSurfaceVariant},
		{"Hairline", p.Hairline, p.Roles.Outline},
		{"Danger", p.Danger, p.Roles.Error},
		{"Inverse", p.Inverse, p.Roles.InverseSurface},
		{"InverseText", p.InverseText, p.Roles.InverseOnSurface},
		{"Scrim", p.Scrim, p.Roles.Scrim},
		{"Selected", p.Selected, p.Accent},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	var th ui.Theme
	p.Apply(&th)
	if th.Background != p.Roles.Surface || th.Accent != p.Roles.Primary || th.Text != p.Roles.OnSurface {
		t.Errorf("theme did not take the role colours: %+v", th)
	}
}

// A role set explicitly wins over its legacy alias, so a skin can keep the old
// fields for classic and move one role at a time.
func TestRoleOverridesLegacyAlias(t *testing.T) {
	p := skin.Tokens{Accent: ui.Hex("#111111"), Roles: skin.Roles{Primary: ui.Hex("#222222")}}
	if got := p.Resolve().Accent; got != ui.Hex("#222222") {
		t.Fatalf("Accent = %v, want the role", got)
	}
}

// A skin takes the first material it can draw, and a skin that declares no
// preference keeps the platform's own.
func TestAbilitiesFallBackThroughMaterials(t *testing.T) {
	s := skin.Skin{Capabilities: skin.Capabilities{
		Material: []skin.Material{skin.Blurred, skin.Translucent, skin.Solid},
	}}
	for _, c := range []struct {
		have skin.Material
		want skin.Material
	}{
		{skin.Blurred, skin.Blurred},
		{skin.Translucent, skin.Translucent},
		{skin.Solid, skin.Solid},
	} {
		if got := s.Abilities(skin.PlatformCapabilities{Material: c.have}).Material; got != c.want {
			t.Errorf("with %v available, material = %v, want %v", c.have, got, c.want)
		}
	}
	if got := (skin.Skin{}).Abilities(skin.PlatformCapabilities{Material: skin.Translucent}).Material; got != skin.Translucent {
		t.Errorf("undeclared material = %v, want the platform's", got)
	}
}

// A skin takes the desktop's accent only when it asks for it, and the first
// font family the platform has.
func TestAbilitiesTakeAccentAndFont(t *testing.T) {
	accent := ui.Hex("#123456")
	s := skin.Skin{Capabilities: skin.Capabilities{
		DynamicColor: true,
		Fonts:        []string{"Missing", "Inter"},
	}}
	got := s.Abilities(skin.PlatformCapabilities{Accent: accent, Fonts: []string{"inter"}})
	if got.Accent != accent {
		t.Errorf("accent = %v, want %v", got.Accent, accent)
	}
	if got.Font != "Inter" {
		t.Errorf("font = %q, want Inter", got.Font)
	}
	if got := (skin.Skin{}).Abilities(skin.PlatformCapabilities{Accent: accent, Fonts: []string{"Inter"}}); got.Accent.A != 0 || got.Font != "" {
		t.Errorf("undeclared accent or font = %+v, want none", got)
	}
	if got := s.Abilities(skin.PlatformCapabilities{Material: skin.Solid}); got.Accent.A != 0 || got.Font != "" {
		t.Errorf("without an accent or the font = %+v, want none", got)
	}
}

// Elevated surfaces take the surface tint by level, and level 0 stays the page.
func TestSurfaceElevationTints(t *testing.T) {
	p := skin.Tokens{Roles: skin.Roles{Surface: ui.Hex("#202020"), SurfaceTint: ui.Hex("#ff0000")}}
	page := p.SurfaceAt(0)
	if page != ui.Hex("#202020") {
		t.Fatalf("level 0 = %v, want the page", page)
	}
	if p.SurfaceAt(5) == page {
		t.Fatal("level 5 did not take the surface tint")
	}
	if p.SurfaceAt(99) != p.SurfaceAt(5) {
		t.Fatal("a level past the scale did not clamp to its top")
	}
}
