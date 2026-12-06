package skin_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// A zero Motion keeps every classic animation, and a set one replaces just
// that part.
func TestMotionFallsBack(t *testing.T) {
	fallback := ui.Animation{Duration: 10 * time.Millisecond}
	var zero skin.Motion
	for name, got := range map[string]ui.Animation{
		"hover":   zero.HoverOr(fallback),
		"press":   zero.PressOr(fallback),
		"overlay": zero.OverlayOr(fallback),
		"page":    zero.PageOr(fallback),
	} {
		if !reflect.DeepEqual(got, fallback) {
			t.Fatalf("%s = %+v, want the fallback", name, got)
		}
	}

	custom := ui.Animation{Duration: 40 * time.Millisecond}
	m := skin.Motion{Hover: &custom, Press: &custom, Overlay: &custom, Page: &custom}
	for name, got := range map[string]ui.Animation{
		"hover":   m.HoverOr(fallback),
		"press":   m.PressOr(fallback),
		"overlay": m.OverlayOr(fallback),
		"page":    m.PageOr(fallback),
	} {
		if !reflect.DeepEqual(got, custom) {
			t.Fatalf("%s = %+v, want the skin's animation", name, got)
		}
	}
}
