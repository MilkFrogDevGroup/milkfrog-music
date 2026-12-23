package skin

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// WithOpacity lets the page and sidebar through, keeps their role aliases in
// step, and leaves every other surface and colour opaque.
func TestWithOpacityTouchesOnlyPageAndSidebar(t *testing.T) {
	base := Tokens{
		Dark:    true,
		BG:      ui.Hex("#14161c"),
		Sidebar: ui.Hex("#1e2028"),
		Text:    ui.Hex("#f0f0f0"),
		Accent:  ui.Hex("#78b4fa"),
	}.Resolve()
	got := base.WithOpacity(0.5, 0.25)
	if got.BG.A != 128 || got.Roles.Surface != got.BG {
		t.Fatalf("BG = %v, role = %v; want alpha 128 in both", got.BG, got.Roles.Surface)
	}
	if got.Sidebar.A != 64 || got.Roles.SurfaceVariant != got.Sidebar {
		t.Fatalf("Sidebar = %v, role = %v; want alpha 64 in both", got.Sidebar, got.Roles.SurfaceVariant)
	}
	if got.Sheet.A != 255 {
		t.Fatalf("Sheet alpha = %d, want 255: panels over the page must stay opaque", got.Sheet.A)
	}
	if got.Text != base.Text || got.Accent != base.Accent || got.OnAccent != base.OnAccent {
		t.Fatalf("text and accent changed: %v %v %v", got.Text, got.Accent, got.OnAccent)
	}
	if again := got.Resolve(); again.BG != got.BG || again.Roles.Surface != got.Roles.Surface {
		t.Fatalf("Resolve undid the alpha: BG = %v, role = %v", again.BG, again.Roles.Surface)
	}
	if same := got.WithOpacity(1, 1); same.BG != got.BG || same.Sidebar != got.Sidebar {
		t.Fatalf("opacity 1 changed surfaces: %v %v", same.BG, same.Sidebar)
	}
}

// OpaqueSurfaces brings the translucent surfaces back for a window that
// cannot show the desktop through.
func TestOpaqueSurfacesRestoresAlpha(t *testing.T) {
	base := Tokens{
		Dark:    true,
		BG:      ui.Hex("#14161c"),
		Sidebar: ui.Hex("#1e2028"),
		Text:    ui.Hex("#f0f0f0"),
		Accent:  ui.Hex("#78b4fa"),
	}.Resolve()
	opaque := base.WithOpacity(0.5, 0.25).OpaqueSurfaces()
	for name, c := range map[string]ui.Color{"BG": opaque.BG, "Sidebar": opaque.Sidebar, "Sheet": opaque.Sheet} {
		if c.A != 255 {
			t.Fatalf("%s alpha = %d, want 255", name, c.A)
		}
	}
	if opaque.Roles.Surface != opaque.BG || opaque.Roles.SurfaceVariant != opaque.Sidebar {
		t.Fatalf("roles out of step: %v/%v, %v/%v", opaque.Roles.Surface, opaque.BG, opaque.Roles.SurfaceVariant, opaque.Sidebar)
	}
	if opaque.BG.R != base.BG.R || opaque.BG.G != base.BG.G || opaque.BG.B != base.BG.B {
		t.Fatalf("BG colour changed: %v, want %v", opaque.BG, base.BG)
	}
}
