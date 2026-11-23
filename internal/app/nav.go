package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// navigator is how the window keeps the pages gone through, which differs
// by platform: a desktop has a history and a forward, its back and forward
// buttons reading them, while a phone keeps a stack of pages over each tab
// and the system's back key pops it.
type navigator interface {
	// open records r as the page opened from the one showing.
	open(a *app, r route)
	// back goes to the page before, if there is one.
	back(a *app)
	// forward goes to the page back left, where the platform has one.
	forward(a *app)
	// shortcuts claims the keys that go back and forward.
	shortcuts(a *app, c *ui.Context)
	// forget drops the ways back to the pages gone says are gone.
	forget(a *app, gone func(route) bool)
}

// nav is the navigator of the platform this build shows. It is read each
// time rather than kept: tests lay the view out as a phone's without
// rebuilding it.
func (a *app) nav() navigator {
	if phone {
		return stackNav{}
	}
	return historyNav{}
}

// historyNav is a desktop's: the pages gone through in order, and those
// gone back from, which the forward button goes to again.
type historyNav struct{}

func (historyNav) open(a *app, r route) {
	a.history, a.forward = append(a.history, a.route), nil
	a.show(r)
}

func (historyNav) back(a *app) {
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.show(r)
}

func (historyNav) forward(a *app) {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route)
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.show(r)
}

func (historyNav) shortcuts(a *app, c *ui.Context) {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
}

func (historyNav) forget(a *app, gone func(route) bool) {
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route) {
		r := route{page: pageHome}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		}
		a.show(r)
	}
}

// stackNav is a phone's: the pages opened over each tab, which a tab keeps
// its own of, so going to another one and back returns where it was.
type stackNav struct{}

func (stackNav) open(a *app, r route) {
	// A page that is a tab starts that tab over.
	if tab, ok := tabOfPage(r.page); !a.milkTheme() && ok && tab != a.tab {
		a.tab = tab
		*a.stack() = nil
		a.show(r)
		return
	}
	s := a.stack()
	*s = append(*s, a.route)
	a.show(r)
}

func (stackNav) back(a *app) {
	// What the tab opened closes, back to its own page, and no further:
	// the system closes the app from there.
	if s := a.stack(); len(*s) > 0 {
		r := (*s)[len(*s)-1]
		*s = (*s)[:len(*s)-1]
		a.show(r)
	}
}

// forward does nothing on a phone, which has no forward button.
func (stackNav) forward(*app) {}

func (stackNav) shortcuts(a *app, c *ui.Context) {
	// Back leaves the app when nothing is over the tab showing: the
	// system takes the key, and the app goes to the background.
	if a.canBack() {
		c.OnShortcut(0, ui.KeyBack, a.back)
	}
}

func (stackNav) forget(a *app, gone func(route) bool) {
	for i := range a.stacks {
		a.stacks[i] = slices.DeleteFunc(a.stacks[i], gone)
	}
	if !gone(a.route) {
		return
	}
	r := route{page: phoneTabs[min(max(a.tab, 0), len(phoneTabs)-1)].page}
	if s := a.stack(); len(*s) > 0 {
		r = (*s)[len(*s)-1]
		*s = (*s)[:len(*s)-1]
	}
	a.show(r)
}
