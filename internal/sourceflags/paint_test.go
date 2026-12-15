package sourceflags

import (
	"math"
	"testing"
)

// The two rings used to slide in as whole units instead of assembling from six directions.
func TestSectorAssembly(t *testing.T) {
	var seen [6]bool
	for layer := range 2 {
		for part := range 3 {
			x, y, _, _ := sectorPose(layer, part, .2, .35)
			angle := math.Atan2(float64(y), float64(x))
			bin := (int(math.Floor(angle*3/math.Pi)) + 6) % 6
			if seen[bin] {
				t.Fatalf("more than one arc enters from sector %d", bin)
			}
			seen[bin] = true
			ax, ay, _, _ := sectorPose(layer, part, .4, .7)
			if ax*ax+ay*ay >= x*x+y*y {
				t.Fatalf("arc %d/%d did not approach the logo", layer, part)
			}
			dx, dy, _, scale := sectorPose(layer, part, .56, 1)
			if dx != 0 || dy != 0 || scale != 1 {
				t.Fatalf("arc %d/%d didn't dock", layer, part)
			}
		}
	}
}
