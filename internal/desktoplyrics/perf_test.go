package desktoplyrics

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// Only an active timed word needs continuous frames, not pauses, gaps or hidden lyrics.
func TestDesktopLyricsFrameBudget(t *testing.T) {
	d, f := testOverlay()
	tt := ui.NewTester(d.view, 640, 156)
	check := func(active bool) {
		t.Helper()
		tt.Frame()
		tt.Advance(time.Second / 60)
		tt.Frame()
		tt.Advance(time.Second / 60)
		if tt.FramePending() != active {
			t.Fatalf("unexpected frame request with playing=%v, position=%v, hidden=%v", f.Playing, f.Position, d.hidden)
		}
	}
	check(false)
	f.Playing = true
	check(true)
	f.Position = 3500 * time.Millisecond
	check(false)
	f.Position = time.Second
	d.Hide()
	check(false)
}
