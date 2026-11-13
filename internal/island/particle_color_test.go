package island

import (
	"github.com/egoist/mygo/ui"
	"math"
	"testing"
)

// Dark covers keep their hue while particle-only lightness gets a perceptual floor.
func TestParticleColorFloor(t *testing.T) {
	for _, c := range []ui.Color{ui.RGB(5, 12, 40), ui.RGB(50, 4, 9), ui.RGB(35, 5, 42), ui.RGB(0, 0, 0), ui.RGB(50, 50, 50), ui.RGB(190, 210, 235), ui.RGB(255, 255, 255), ui.RGB(190, 0, 0), ui.RGB(0, 0, 255)} {
		original := c
		l, a, b := colorOKLab(c)
		out := particleColor(c)
		got, oa, ob := colorOKLab(out)
		if l >= particleLightness && out != c {
			t.Fatalf("bright color changed: %v -> %v", c, out)
		}
		if got < particleLightness-.01 {
			t.Fatalf("too dark: %v -> %v L=%v", c, out, got)
		}
		if l < particleLightness && math.Abs(got-particleLightness) > .01 {
			t.Fatalf("not near floor: %v", got)
		}
		if math.Hypot(a, b) > .02 {
			diff := math.Remainder(math.Atan2(ob, oa)-math.Atan2(b, a), 2*math.Pi)
			if math.Abs(diff) > .06 {
				t.Fatalf("hue shifted: %v -> %v", c, out)
			}
			if math.Hypot(oa, ob) > math.Hypot(a, b)+.005 {
				t.Fatal("invented extra chroma")
			}
		} else if c.R == c.G && c.G == c.B && (out.R != out.G || out.G != out.B) {
			t.Fatal("neutral color acquired a hue")
		}
		if c != original {
			t.Fatal("source color changed")
		}
	}
	c := ui.RGB(10, 20, 50).Alpha(.4)
	if particleColor(c).A != c.A {
		t.Fatal("brightness changed alpha")
	}
}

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
