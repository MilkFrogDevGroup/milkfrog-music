package artcolor

import (
	"github.com/egoist/mygo/ui"
	"math"
	"testing"
)

// Theme correction bounds perceived lightness without shifting hue, alpha, or in-range colors.
func TestClampLightness(t *testing.T) {
	for _, bounds := range [][2]float64{{.70, 1}, {.72, 1}, {0, .58}} {
		low, high := bounds[0], bounds[1]
		for _, c := range []ui.Color{ui.RGB(5, 12, 40), ui.RGB(50, 4, 9), ui.RGB(35, 5, 42), ui.RGB(0, 0, 0), ui.RGB(50, 50, 50), ui.RGB(190, 210, 235), ui.RGB(255, 255, 255), ui.RGB(190, 0, 0), ui.RGB(0, 0, 255)} {
			original := c
			l, a, b := colorOKLab(c)
			out := ClampLightness(c, low, high)
			got, oa, ob := colorOKLab(out)
			if l >= low && l <= high && out != c {
				t.Fatalf("in-range color changed: %v -> %v", c, out)
			}
			if got < low-.01 || got > high+.01 {
				t.Fatalf("lightness out of range: %v -> %v L=%v", c, out, got)
			}
			if math.Abs(got-max(low, min(high, l))) > .01 {
				t.Fatalf("incorrect lightness: %v", got)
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
		if ClampLightness(c, low, high).A != c.A {
			t.Fatal("brightness changed alpha")
		}
	}
}
