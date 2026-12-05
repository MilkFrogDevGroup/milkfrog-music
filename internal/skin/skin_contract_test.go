package skin_test

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/skin/classic"
	_ "milkfrog-music/internal/skin/milk"
)

// Every skin's words stay legible on its own surfaces, in both appearances:
// a skin that tints a background too close to its text fails here rather
// than in a screenshot nobody compares.
func TestSkinTextContrast(t *testing.T) {
	for _, s := range skin.All() {
		for _, c := range []struct {
			name string
			tok  skin.Tokens
		}{{"light", s.Light}, {"dark", s.Dark}} {
			if r := contrast(c.tok.Text, c.tok.BG); r < 4.5 {
				t.Errorf("%s %s: text on the background is %.1f:1, want at least 4.5", s.ID, c.name, r)
			}
			if r := contrast(c.tok.Muted, c.tok.BG); r < 3 {
				t.Errorf("%s %s: muted text is %.1f:1, want at least 3", s.ID, c.name, r)
			}
			if r := contrast(c.tok.OnAccent, c.tok.Accent); r < 3 {
				t.Errorf("%s %s: text on the accent is %.1f:1, want at least 3", s.ID, c.name, r)
			}
		}
	}
}

// Every skin draws every style part once merged, or a view would call nil.
// The brand row is the exception: a skin without one shows none.
func TestStyleMergesEveryPart(t *testing.T) {
	base := classic.Default()
	for _, s := range skin.All() {
		m := skin.Merge(base, s.Style)
		parts := map[string]any{
			"SearchField": m.SearchField, "NavItem": m.NavItem, "Heading": m.Heading,
			"Section": m.Section, "PlayButton": m.PlayButton,
			"PlaylistCard": m.PlaylistCard, "ChartCard": m.ChartCard,
		}
		for name, part := range parts {
			if part == nil {
				t.Errorf("%s: %s is nil after Merge", s.ID, name)
			}
		}
	}
}

// contrast is the WCAG ratio between two opaque colours.
func contrast(a, b ui.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c ui.Color) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}
