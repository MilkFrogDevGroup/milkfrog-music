package skin_test

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// Cards keep the flow a page asks for: a grid wraps, a shelf keeps one row,
// and a list stacks rows; a narrow page folds a grid to one column.
func TestArrangeFlows(t *testing.T) {
	render := func(a skin.Arrangement, narrow bool) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			e := &skin.Env{Context: c, Page: skin.Page{Narrow: narrow}}
			e.Arrange(a).Children(func() {
				for _, label := range []string{"a", "b", "c"} {
					ui.Text(c, label).Size(60, 30)
				}
			})
		}, 800, 400)
		tt.Frame()
		return tt
	}
	at := func(tt *ui.Tester, label string) ui.Rect {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no card %q", label)
		}
		return r
	}

	grid := render(skin.Arrangement{Flow: skin.FlowGrid, Min: 100, GapX: 10, GapY: 20}, false)
	if a, b := at(grid, "a"), at(grid, "b"); b.X <= a.X || b.Y != a.Y {
		t.Fatalf("grid did not place b beside a: %v %v", a, b)
	}

	shelf := render(skin.Arrangement{Flow: skin.FlowShelf, GapX: 10}, false)
	if a, b := at(shelf, "a"), at(shelf, "b"); b.X <= a.X || b.Y != a.Y {
		t.Fatalf("shelf did not keep one row: %v %v", a, b)
	}

	list := render(skin.Arrangement{Flow: skin.FlowList, GapY: 10}, false)
	if a, b := at(list, "a"), at(list, "b"); b.X != a.X || b.Y <= a.Y {
		t.Fatalf("list did not stack rows: %v %v", a, b)
	}

	folded := render(skin.Arrangement{Flow: skin.FlowGrid, Min: 100, GapX: 10, GapY: 20}, true)
	if a, b := at(folded, "a"), at(folded, "b"); b.X != a.X || b.Y <= a.Y {
		t.Fatalf("narrow grid did not fold: %v %v", a, b)
	}
}
