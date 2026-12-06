package skin_test

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// A cut shape leaves its corners unpainted while its middle stays filled.
func TestShapeChamfersCorners(t *testing.T) {
	shape := skin.Shape{Cut: 0.25}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Size(40, 40).Draw(func(p *ui.Painter, r ui.Rect) {
			shape.Fill(p, r, [4]float32{0, 0, 0, 0}, ui.RGB(51, 102, 204))
		})
	}, 40, 40)
	img := tt.Image()
	fill := img.RGBAAt(20, 20)
	if fill.R != 51 || fill.G != 102 || fill.B != 204 || fill.A == 0 {
		t.Fatalf("center = %v, want the fill", fill)
	}
	if c := img.RGBAAt(1, 1); c == fill {
		t.Fatalf("corner = %v, want it outside the cut", c)
	}
	if c := img.RGBAAt(20, 1); c != fill {
		t.Fatalf("top edge = %v, want the fill", c)
	}
}

// A zero shape keeps the part's radius, and a set radius replaces it.
func TestShapeRadiusFallbacks(t *testing.T) {
	var zero skin.Shape
	if got := zero.RadiusOr(7); got != 7 {
		t.Fatalf("RadiusOr = %v, want 7", got)
	}
	if got := (skin.Shape{Radius: 12}).RadiusOr(7); got != 12 {
		t.Fatalf("RadiusOr = %v, want 12", got)
	}
	if got := zero.Corners([4]float32{1, 2, 3, 4}); got != [4]float32{1, 2, 3, 4} {
		t.Fatalf("Corners = %v, want the fallback", got)
	}
	if got := (skin.Shape{Radius: 8}).Corners([4]float32{1, 2, 3, 4}); got != [4]float32{8, 8, 8, 8} {
		t.Fatalf("Corners = %v, want 8s", got)
	}
}
