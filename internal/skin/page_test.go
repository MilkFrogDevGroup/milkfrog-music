package skin_test

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// A narrow page folds its grid to one column, whatever the cards' width.
func TestColumnsFoldsWhenNarrow(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		e := &skin.Env{Context: c, Page: skin.Page{Pad: 16, Narrow: true}}
		if got := e.Columns(150); got != 1 {
			t.Fatalf("narrow Columns = %d, want 1", got)
		}
		e.Page.Narrow = false
		if got := e.Columns(150); got < 2 {
			t.Fatalf("wide Columns = %d, want at least 2", got)
		}
	}, 400, 300)
	_ = tt
}
