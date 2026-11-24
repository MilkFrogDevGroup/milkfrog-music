package island

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

// Artwork replacement updates shared particle tint without editing the original cover palette.
func TestParticleTintArtwork(t *testing.T) {
	r := NewRenderer(nil)
	fallback := r.particleTint
	if fallback != ui.RGB(205, 212, 222) {
		t.Fatal("no-artwork fallback changed")
	}
	dark := ui.RGB(10, 20, 45)
	r.SetArtwork(nil, dark)
	want := particleColor(dark)
	if r.particleTint != want || r.artworkTint != dark {
		t.Fatal("particle tint did not use separate corrected color")
	}
	r.SetArtwork(nil, dark)
	if r.particleTint != want {
		t.Fatal("unchanged artwork changed particle tint")
	}
	bright := ui.RGB(190, 220, 240)
	r.SetArtwork(nil, bright)
	if r.particleTint != bright {
		t.Fatal("new bright artwork retained old correction")
	}
}
