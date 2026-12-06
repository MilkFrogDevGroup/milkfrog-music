package skin

import "github.com/egoist/mygo/ui"

// Flow is how a collection of cards is laid out: a grid of covers, a shelf
// of fixed-width cards in one row, or a column of rows. A skin picks the
// flow itself; the app never guesses from the page or the platform.
type Flow uint8

const (
	// FlowGrid wraps cards into as many columns as the page has room for.
	FlowGrid Flow = iota
	// FlowShelf keeps cards in one row, clipped at the page's edge; the
	// caller sizes each card so the row asks for its own width.
	FlowShelf
	// FlowList stacks cards in one column, each filling the page.
	FlowList
)

// Arrangement describes one collection to Env.Arrange: its flow, the room
// between cards, and the minimum card width a grid derives its columns
// from. Columns overrides that derivation when a page wants a fixed count.
type Arrangement struct {
	Flow    Flow
	Min     float32
	Columns int
	GapX    float32
	GapY    float32
}

// Arrange makes the container a collection's flow draws in. The caller adds
// the cards as its children, so the same cards can be a grid, a shelf or a
// list without knowing which.
func (e *Env) Arrange(a Arrangement) ui.Element {
	switch a.Flow {
	case FlowShelf:
		return ui.Row(e.Context).Gap(a.GapX).ClipX()
	case FlowList:
		return ui.Column(e.Context).Gap(a.GapY).FillWidth()
	}
	cols := a.Columns
	if cols <= 0 {
		cols = e.Columns(a.Min)
	}
	return ui.Grid(e.Context).Columns(cols).GapX(a.GapX).GapY(a.GapY)
}
