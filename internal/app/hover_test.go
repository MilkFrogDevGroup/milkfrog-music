package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Scrolling used to leave the hover and pointer at touchdown instead of following the finger.
func TestTouchScrollFeedbackFollowsFinger(t *testing.T) {
	asPhone(t)
	for _, tc := range []struct {
		name            string
		delayed, cancel bool
	}{
		{name: "quick"},
		{name: "after-press", delayed: true},
		{name: "cancel", cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var scroll ui.ScrollState
			var x, y float32
			var over bool
			var hot [3]bool
			headerClicks := 0
			clicks := 0
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() {
					ui.Row(c).FillWidth().Height(70).Shrink(0).Children(func() {
						for i := range hot {
							b := ui.ButtonBase(c.Key(i)).Label(fmt.Sprintf("顶部按钮%d", i)).Width(100).Height(70).OnClick(func() { headerClicks++ })
							hot[i] = b.Hovered()
						}
					})
					box := ui.Scroll(c).Fill().TrackScroll(&scroll)
					x, y, over = box.PointerPosition()
					box.Children(func() {
						ui.ButtonBase(c).Label("触摸歌曲").FillWidth().Height(1200).Shrink(0).OnClick(func() { clicks++ })
					})
				})
			}, 414, 896)
			tt.Frame()
			tt.FingerDown(30, 400)
			tt.FingerMove(34, 398)
			if tc.delayed {
				tt.Advance(150 * time.Millisecond)
			}
			if x != 34 || y != 328 {
				t.Fatalf("pointer moved back during press delay: (%v,%v)", x, y)
			}
			tt.FingerMove(130, 300)
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(230, 200)
			if x != 230 || y != 130 || !over {
				t.Fatalf("pointer did not follow finger: (%v,%v), over=%v", x, y, over)
			}
			// Leave the scroll viewport while still panning: the actual hit target must change too.
			tt.FingerMove(230, 30)
			if !hot[2] || hot[0] || hot[1] {
				t.Fatalf("hover did not follow finger out of scroller: %v", hot)
			}
			if tc.cancel {
				tt.FingerCancel()
			} else {
				tt.FingerUp(230, 30)
			}
			tt.Frame()
			if hot != [3]bool{} || over || clicks != 0 || headerClicks != 0 || scroll.Y <= 0 {
				t.Fatalf("release: hover=%v over=%v clicks=%d/%d scroll=%v", hot, over, clicks, headerClicks, scroll.Y)
			}
			tt.Advance(10 * time.Second)
			if err := tt.Click("顶部按钮2"); err != nil {
				t.Fatal(err)
			}
			if headerClicks != 1 {
				t.Fatalf("tap after scroll: %d clicks", headerClicks)
			}
		})
	}
}

// Desktop hover still follows the pointer rather than being disabled with touch feedback.
func TestDesktopHoverFeedbackFollowsPointer(t *testing.T) {
	old := phone
	phone = false
	t.Cleanup(func() { phone = old })
	var hot bool
	tt := ui.NewTester(func(c *ui.Context) {
		row := ui.ButtonBase(c).Label("桌面歌曲").Width(100).Height(50)
		hot = row.Hovered()
	}, 400, 300)
	tt.Frame()
	tt.Move(20, 20)
	if !hot {
		t.Fatal("mouse no longer lights the row")
	}
	tt.Move(200, 200)
	if hot {
		t.Fatal("hover did not leave with the pointer")
	}
}

// A finger stopping inertia used to be swallowed until lift, so continuing the same drag did nothing.
func TestTouchContinuesAfterStoppingFling(t *testing.T) {
	asPhone(t)
	for _, end := range []string{"drag", "tap", "cancel"} {
		t.Run(end, func(t *testing.T) {
			var scroll ui.ScrollState
			clicks := 0
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Scroll(c).Fill().TrackScroll(&scroll).Children(func() {
					ui.ButtonBase(c).Label("可滚动歌曲").Height(8000).Shrink(0).
						OnClick(func() { clicks++ })
				})
			}, 414, 896)
			tt.Frame()
			tt.FingerDown(100, 700)
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(100, 600)
			tt.Advance(16 * time.Millisecond)
			tt.FingerUp(100, 450)
			before := scroll.Y
			tt.Advance(3 * (time.Second / 60))
			if scroll.Y <= before {
				t.Fatal("setup did not start inertia")
			}
			tt.FingerDown(100, 600)
			stopped := scroll.Y
			tt.Advance(200 * time.Millisecond)
			if scroll.Y != stopped {
				t.Fatal("holding a finger did not stop inertia")
			}
			tt.FingerMove(100, 596)
			if scroll.Y != stopped {
				t.Fatal("movement within slop restarted scrolling")
			}
			switch end {
			case "drag":
				// Crossing the slop claims the pan; subsequent movement scrolls.
				tt.FingerMove(100, 590)
				tt.Advance(16 * time.Millisecond)
				tt.FingerMove(100, 500)
				if scroll.Y <= stopped {
					t.Fatal("the finger that stopped inertia could not resume scrolling without lifting")
				}
				tt.Advance(16 * time.Millisecond)
				tt.FingerUp(100, 400)
				before = scroll.Y
				tt.Advance(3 * (time.Second / 60))
				if scroll.Y <= before {
					t.Fatal("continued drag did not start a second fling")
				}
			case "tap":
				tt.FingerUp(100, 596)
				tt.Advance(time.Second)
				if scroll.Y != stopped {
					t.Fatal("a tap that stops inertia must not restart it")
				}
			case "cancel":
				tt.FingerCancel()
				tt.Advance(time.Second)
				if scroll.Y != stopped {
					t.Fatal("cancelling the held finger restarted inertia")
				}
			}
			if clicks != 0 {
				t.Fatal("stopping inertia or resuming a drag clicked a song")
			}
			tt.Advance(10 * time.Second)
			if err := tt.Click("可滚动歌曲"); err != nil {
				t.Fatal(err)
			}
			if clicks != 1 {
				t.Fatal("a fresh tap after stopping inertia no longer works")
			}
		})
	}
}
