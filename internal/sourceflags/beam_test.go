package sourceflags

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

// The source wipe's diagonal runs from the top-right corner to the bottom-left corner.
func TestBeamRunsTopRightToBottomLeft(t *testing.T) {
	r := ui.Rect{X: 10, Y: 20, W: 200, H: 100}
	x, y := onBeam(r, 0, .5)
	if x != 210 || y != 20 {
		t.Fatalf("beam start=(%v,%v), want top-right", x, y)
	}
	x, y = onBeam(r, 1, .5)
	if x != 10 || y != 120 {
		t.Fatalf("beam end=(%v,%v), want bottom-left", x, y)
	}
}

// The page mask once crossed the light at right angles, exposing the new page on the wrong side.
func TestBeamMaskCoversOnlyUnsweptArea(t *testing.T) {
	for _, size := range [][2]int{{320, 180}, {160, 240}} {
		for _, phase := range []float32{.2, .5, .8} {
			tt := ui.NewTester(func(c *ui.Context) {
				w, h := c.Size()
				c.Root().Background(ui.Hex("#0000ff"))
				ui.Box(c).Fill().Background(ui.Hex("#ff0000")).MaskLinearGradient(BeamMask(w, h, phase, false))
			}, size[0], size[1])
			tt.Frame()
			img := tt.Image()
			for _, u := range []float32{.2, .5, .8} {
				x, y := onBeam(ui.Rect{W: float32(size[0]), H: float32(size[1])}, phase, u)
				for _, dx := range []int{-3, 3} {
					r, _, b, _ := img.At(int(x)+dx, int(y)).RGBA()
					if dx < 0 && r <= b || dx > 0 && b <= r {
						t.Fatalf("size=%v phase=%v: incorrect coverage %dpx from beam at (%v, %v)", size, phase, dx, x, y)
					}
				}
			}
		}
	}
}
