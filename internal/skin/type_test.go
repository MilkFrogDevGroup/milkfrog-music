package skin_test

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// A step fills the fields it leaves zero from the fallback and keeps the rest.
func TestTextStyleFillsFallback(t *testing.T) {
	got := (skin.TextStyle{Size: 20, Weight: 700}).Or(skin.TextStyle{Size: 14, Weight: 500, LetterSpacing: 0.2, LineHeight: 1.4})
	if got.Size != 20 || got.Weight != 700 || got.LetterSpacing != 0.2 || got.LineHeight != 1.4 {
		t.Fatalf("got %+v", got)
	}
}

// A skin's family becomes the theme's default font, and a zero type leaves
// the platform's alone.
func TestTypeScaleAppliesFamily(t *testing.T) {
	before := ui.LightTheme().Font
	th := ui.LightTheme()
	skin.TypeScale{}.ApplyTheme(th)
	if th.Font != before {
		t.Fatalf("zero type changed the font to %q", th.Font)
	}
	skin.TypeScale{Family: "Inter"}.ApplyTheme(th)
	if th.Font != "Inter" {
		t.Fatalf("font = %q", th.Font)
	}
}

// A role returns the step the skin set, falling back to body for an unknown
// role.
func TestTypeScaleRole(t *testing.T) {
	ts := skin.TypeScale{Title: skin.TextStyle{Size: 18}, Body: skin.TextStyle{Size: 13}}
	if got := ts.Role(skin.TypeTitle); got.Size != 18 {
		t.Fatalf("title = %+v", got)
	}
	if got := ts.Role(skin.TypeRole(99)); got.Size != 13 {
		t.Fatalf("unknown role = %+v", got)
	}
}
