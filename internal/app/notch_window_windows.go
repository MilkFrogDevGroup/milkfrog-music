//go:build windows

package app

import (
	"github.com/egoist/mygo"
	"syscall"
	"unsafe"
)

var notchUser32 = syscall.NewLazyDLL("user32.dll")
var notchGetCursorPos = notchUser32.NewProc("GetCursorPos")
var notchGetWindowRect = notchUser32.NewProc("GetWindowRect")

// Native flyouts support per-pixel composition on Windows. The shared notch
// view and lifecycle stay unchanged; detaching the HWND owner keeps lyrics
// visible when the main window is hidden or minimized to the notification area.
func newNotchWindow(a *app, opts mygo.WindowOptions) *mygo.Window {
	w := mygo.NewFlyout(mygo.FlyoutOptions{Parent: a.win, Width: opts.Width, Height: opts.Height, Hidden: true, Focusable: false, Content: opts.Content})
	notchUser32.NewProc("SetWindowLongPtrW").Call(w.NativeHandle(), ^uintptr(7), 0) // GWLP_HWNDPARENT (-8)
	a.win.OnMove(func() {
		if !a.quitting {
			nudgeNotch(w, opts.Width, opts.Height)
		}
	})
	a.win.OnResize(func() {
		if !a.quitting {
			nudgeNotch(w, opts.Width, opts.Height)
		}
	})
	// Keep native z-order independent of lyric animation frames and focus.
	guard := &notchTopmostGuard{hwnd: w.NativeHandle()}
	w.OnShow(guard.start)
	w.OnHide(guard.stop)
	w.OnClosed(guard.close)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { guard.close() })
	return w
}
func nudgeNotch(w *mygo.Window, width, height int) {
	d := mygo.Screen.PrimaryDisplay()
	w.SetBounds(mygo.Rectangle{X: d.Bounds.X + (d.Bounds.Width-width)/2, Y: d.Bounds.Y, Width: width, Height: height})
}
func notchCursorPoint(n *notch) mygo.Point {
	if n.win == nil {
		return cursorPoint()
	}
	var pt struct{ X, Y int32 }
	var rect struct{ L, T, R, B int32 }
	a, _, _ := notchGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	b, _, _ := notchGetWindowRect.Call(n.win.NativeHandle(), uintptr(unsafe.Pointer(&rect)))
	if a == 0 || b == 0 || rect.R <= rect.L || rect.B <= rect.T {
		return cursorPoint()
	}
	return mygo.Point{X: int(n.screenX + float32(pt.X-rect.L)*n.winW/float32(rect.R-rect.L)), Y: int(n.screenY + float32(pt.Y-rect.T)*n.winH/float32(rect.B-rect.T))}
}
