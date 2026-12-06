package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// desktop lays the desktop window out as the app always has: the sidebar
// beside a page, the page between its top strip and its player, and Now
// Playing over all of it.
func desktop(e *skin.Env, d skin.DesktopPage) {
	c := e.Context
	page := ui.Row(c).Fill().AlignItems(ui.Stretch)
	page.Children(func() {
		if d.Covered {
			return
		}
		side := ui.Column(c).Width(e.Shell.SidebarWidth)
		if !c.Vibrancy() || e.PaintsSurfaces {
			side.Background(e.Tokens.Sidebar)
		}
		side.Children(func() { d.Sidebar(c) })
		// Keyed, so that a popover of the sidebar opening or closing
		// keeps what the page and its bars hold, their edges' fades.
		ui.Box(c.Key("main")).Grow(1).Background(e.Tokens.BG).BorderWidth(0, 0, 0, 1).BorderColor(e.Tokens.Hairline).Children(func() {
			d.Content(c)
			// The bars float over the page, which scrolls under them:
			// positioned, they paint over it.
			d.PageTop(c)
			d.Player(c)
		})
	})
	d.NowPlaying(c)
}
