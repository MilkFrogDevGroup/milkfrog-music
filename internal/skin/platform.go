package skin

import "github.com/egoist/mygo/ui"

// PlatformTraits is what the windowing system gives the app, rather than
// what the app assumes about it. The app works them out once, where it makes
// the window, and the styles read them instead of testing the OS.
type PlatformTraits struct {
	// SystemTitleBar means the platform draws the title bar and its window
	// buttons, as macOS does with its traffic lights.
	SystemTitleBar bool
	// WindowButtons means the app draws minimize, maximize and close itself.
	WindowButtons bool
	// TitleBarEdge means a page leaves extra room below the title bar for the
	// platform's own strip, as the traffic lights need.
	TitleBarEdge bool
	// SafeArea means the window runs under the system bars, and pages pad
	// themselves by Context.SafeArea.
	SafeArea bool
	// CommandKey means the platform's shortcut key is Command, not Control.
	CommandKey bool
}

// SafeArea is the room the system's bars take when the platform has them,
// and nothing elsewhere. A style asks this rather than the context, so a
// desktop window that never has bars does not need a phone branch.
func (e *Env) SafeArea() (top, right, bottom, left float32) {
	if e == nil || !e.Traits.SafeArea || e.Context == nil {
		return 0, 0, 0, 0
	}
	return e.Context.SafeArea()
}

// Fill pads e by the edges.
func (p Edges) Fill(e ui.Element) ui.Element {
	return e.Padding(p.Top, p.Right, p.Bottom, p.Left)
}
