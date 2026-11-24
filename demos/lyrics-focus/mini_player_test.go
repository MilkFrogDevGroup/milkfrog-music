package main

import "testing"

// The page scrolls through the side gap beside the floating player, whose controls stay fixed and clickable.
func TestFloatingMiniPlayer(t *testing.T) {
	a := newDemo()
	a.playing = false
	a.openHome()
	tt := demoFrame(a)
	before, ok := tt.Find("打开播放队列")
	if !ok {
		t.Fatal("queue control missing")
	}
	tt.Scroll(4, before.Y+before.H/2, 0, 160)
	if a.homeScroll.Y <= 0 {
		t.Fatal("bottom of the page is blocked by the player layout")
	}
	after, ok := tt.Find("打开播放队列")
	if !ok || after != before {
		t.Fatal("player scrolled away with the page")
	}
	click(t, tt, "打开播放队列")
	if !a.queueOpen {
		t.Fatal("content beneath player intercepted its control")
	}
}
