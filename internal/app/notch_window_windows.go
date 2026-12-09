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

// A screen-anchored island is not a flyout: MyGo repositions every flyout
// during its parent's WM_MOVE, even after its native owner has been cleared.
// A transparent native panel has its own composition surface and display
// coordinates; only newNotch's display-change listener needs to reposition it.
func newNotchWindow(_ *app, opts mygo.WindowOptions) *mygo.Window {
	w := mygo.NewWindow(opts)
	const exStyle = ^uintptr(19) // GWL_EXSTYLE
	style, _, _ := notchGetWindowLong.Call(w.NativeHandle(), exStyle)
	notchUser32.NewProc("SetWindowLongPtrW").Call(w.NativeHandle(), exStyle, style|0x08000000) // WS_EX_NOACTIVATE
	// Keep native z-order independent of lyric animation frames and focus.
	guard := &notchTopmostGuard{hwnd: w.NativeHandle()}
	w.OnShow(guard.start)
	w.OnHide(guard.stop)
	w.OnClosed(guard.close)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { guard.close() })
	return w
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
