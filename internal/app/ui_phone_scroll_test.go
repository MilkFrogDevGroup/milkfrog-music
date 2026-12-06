package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A pull at either end should move the content, then settle back instead of snapping on release.
func TestPhoneElasticScrollEdges(t *testing.T) {
	for _, bottom := range []bool{false, true} {
		name, dir := "top", float32(1)
		if bottom {
			name, dir = "bottom", -1
		}
		t.Run(name, func(t *testing.T) {
			var scroll ui.ScrollState
			if bottom {
				scroll.Y = 750
			}
			var cy float32
			tt := ui.NewTester(func(c *ui.Context) {
				phoneElasticScroll(c, "test-scroll", &scroll, func() {
					ui.Scroll(c).Fill().TrackScroll(&scroll).Children(func() {
						cy = ui.Box(c).Height(1000).Shrink(0).Bounds().Y
					})
				})
			}, 300, 250)
			tt.Frame()
			edge, rest := scroll.Y, cy
			tt.FingerDown(150, 125)
			tt.Advance(time.Millisecond)
			for _, y := range []float32{125 + dir*12, 125 + dir*67} {
				tt.FingerMove(150, y)
				tt.Advance(20 * time.Millisecond)
			}
			// Let the finger come to rest so this checks the edge rebound, not a fling.
			tt.Advance(150 * time.Millisecond)
			tt.Frame()
			pulled := dir * (cy - rest)
			if pulled <= 4 || pulled >= 52 || scroll.Y != edge {
				t.Fatalf("edge pull = %v, scroll went from %v to %v", pulled, edge, scroll.Y)
			}
			tt.FingerUp(150, 125+dir*67)
			tt.Advance(100 * time.Millisecond)
			tt.Frame()
			tt.Frame()
			if between := dir * (cy - rest); between <= .5 || between >= pulled {
				t.Fatalf("during rebound = %v, want between rest and %v", between, pulled)
			}
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			tt.Frame()
			if cy != rest || scroll.Y != edge {
				t.Fatalf("did not settle: content y=%v, scroll=%v, want %v/%v", cy, scroll.Y, rest, edge)
			}
		})
	}
}
