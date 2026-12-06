package skin_test

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// A surface fills its box and keeps its border inside the fill.
func TestSurfacePaintsFillAndBorder(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		skin.Surface{
			Fill:        ui.Hex("#3366cc"),
			Border:      ui.Hex("#ffffff"),
			BorderWidth: 2,
		}.Apply(ui.Box(c).FillWidth().Height(40).Radius(8))
	}, 40, 40)
	tt.Frame()
	img := tt.Image()
	if got, want := img.RGBAAt(20, 20), (color.RGBA{0x33, 0x66, 0xcc, 0xff}); got != want {
		t.Fatalf("centre = %v, want the fill %v", got, want)
	}
	if got := img.RGBAAt(1, 20); got.R < 200 || got.G < 200 || got.B < 200 {
		t.Fatalf("edge = %v, want the border", got)
	}
}

// A surface's grain is drawn over its fill, and the same surface draws the
// same grain again.
func TestSurfaceDrawsGrain(t *testing.T) {
	draw := func() *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			skin.Surface{
				Fill:       ui.Hex("#ffffff"),
				Grain:      1,
				GrainColor: ui.Hex("#000000"),
			}.Apply(ui.Box(c).FillWidth().Height(40).Radius(8))
		}, 40, 40)
		tt.Frame()
		return tt
	}
	first, second := draw(), draw()
	one, two := first.Image(), second.Image()
	grain := 0
	for y := 4; y < 36; y++ {
		for x := 4; x < 36; x++ {
			if one.RGBAAt(x, y).R < 250 {
				grain++
			}
			if one.RGBAAt(x, y) != two.RGBAAt(x, y) {
				t.Fatalf("grain moved at %d,%d", x, y)
			}
		}
	}
	if grain == 0 {
		t.Fatal("no grain was drawn")
	}
}
