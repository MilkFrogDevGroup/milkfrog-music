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
