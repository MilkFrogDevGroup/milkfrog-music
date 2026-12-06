package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// A skin's icon replaces the app's, and an icon it leaves out falls back.
func TestSkinIconsOverrideAndFallBack(t *testing.T) {
	custom := &ui.SVG{}
	s := skin.Skin{Icons: map[skin.Icon]*ui.SVG{skin.IconPlay: custom}}
	if got := iconFor(s, skin.IconPlay); got != custom {
		t.Fatal("the skin's icon did not win")
	}
	if got, want := iconFor(s, skin.IconPause), appIcon(skin.IconPause); got != want {
		t.Fatal("a missing icon did not fall back to the app's")
	}
}
