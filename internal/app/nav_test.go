package app

import "testing"

// Deleting the playlist a phone is on takes its page out of every tab's
// stack and leaves for the page before: it used to stay there, so back
// returned to the page of a playlist that was gone.
func TestPhoneForgetDropsDeletedPlaylist(t *testing.T) {
	asPhone(t)
	a := phoneApp()
	a.homeLoading = true
	a.tab = 2
	a.route = route{page: pagePlaylist, ref: catalogRef(30)}
	a.stacks = [][]route{
		{},
		{{page: pagePlaylist, ref: catalogRef(30)}},
		{{page: pageHome}, {page: pagePlaylist, ref: catalogRef(30)}},
	}
	gone := func(r route) bool { return r.page == pagePlaylist && routeLegacyID(r) == 30 }
	a.nav().forget(a, gone)
	if len(a.stacks[1]) != 0 {
		t.Errorf("another tab keeps the page: %v", a.stacks[1])
	}
	if len(a.stacks[2]) != 0 {
		t.Errorf("the tab's stack is %v, want it empty", a.stacks[2])
	}
	if a.route != (route{page: pageHome}) {
		t.Errorf("on %+v, want the page before", a.route)
	}
}
