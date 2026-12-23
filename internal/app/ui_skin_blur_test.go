package app

import (
	"testing"

	"github.com/egoist/mygo"
)

// Auto picks the platform's own window blur and leaves platforms without a
// material alone.
func TestWindowBlurFor(t *testing.T) {
	cases := []struct {
		blur, goos string
		want       mygo.Vibrancy
	}{
		{"", "darwin", mygo.VibrancyNone},
		{"none", "darwin", mygo.VibrancyNone},
		{"auto", "darwin", mygo.VibrancyUnderWindow},
		{"auto", "windows", mygo.VibrancyAcrylic},
		{"auto", "linux", mygo.VibrancyNone},
		{"sidebar", "darwin", mygo.VibrancySidebar},
		{"acrylic", "windows", mygo.VibrancyAcrylic},
		{"glass", "linux", mygo.VibrancyNone},
	}
	for _, c := range cases {
		if got := windowBlurFor(c.blur, c.goos); got != c.want {
			t.Errorf("windowBlurFor(%q, %q) = %q, want %q", c.blur, c.goos, got, c.want)
		}
	}
}
