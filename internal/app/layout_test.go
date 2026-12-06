package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A narrow window folds a page to one column and marks it narrow.
func TestNarrowWindowFoldsToAColumn(t *testing.T) {
	a := newTestApp()
	for _, tc := range []struct {
		width  int
		narrow bool
	}{
		{1200, false},
		{600, true},
	} {
		ui.NewTester(func(c *ui.Context) {
			cols := a.columns(c, 150)
			if tc.narrow && cols != 1 {
				t.Fatalf("width %v: columns = %d, want 1", tc.width, cols)
			}
			if !tc.narrow && cols < 2 {
				t.Fatalf("width %v: columns = %d, want at least 2", tc.width, cols)
			}
			if got := a.narrow(c); got != tc.narrow {
				t.Fatalf("width %v: narrow = %v, want %v", tc.width, got, tc.narrow)
			}
		}, tc.width, 720)
	}
}
