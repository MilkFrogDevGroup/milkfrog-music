//go:build windows

package app

import (
	"syscall"
	"unsafe"
)

var (
	notchSetWindowPos    = notchUser32.NewProc("SetWindowPos")
	notchGetWindow       = notchUser32.NewProc("GetWindow")
	notchGetWindowLong   = notchUser32.NewProc("GetWindowLongPtrW")
	notchIsVisible       = notchUser32.NewProc("IsWindowVisible")
	notchIsIconic        = notchUser32.NewProc("IsIconic")
	notchSetTimer        = notchUser32.NewProc("SetTimer")
	notchKillTimer       = notchUser32.NewProc("KillTimer")
	notchSetWinEventHook = notchUser32.NewProc("SetWinEventHook")
	notchUnhookWinEvent  = notchUser32.NewProc("UnhookWinEvent")
	// WinEvent callbacks and window timers run on the installing UI thread.
	// Allocate callbacks once: syscall callback trampolines cannot be freed.
	notchTopmostEventProc = syscall.NewCallback(notchTopmostEvent)
	notchTopmostTimerProc = syscall.NewCallback(notchTopmostTick)
	notchTopmostGuards    = map[uintptr]*notchTopmostGuard{}
)

const (
	notchTopmostPoll     = 0x4D4701
	notchTopmostDeferred = 0x4D4702
)

type notchTopmostGuard struct {
	hwnd            uintptr
	hooks           [2]uintptr
	pending, closed bool
}

func (g *notchTopmostGuard) start() {
	if g.closed || notchTopmostGuards[g.hwnd] != nil {
		return
	}
	notchTopmostGuards[g.hwnd] = g
	// Out-of-context hooks need no injected DLL or elevated privileges.
	g.hooks[0], _, _ = notchSetWinEventHook.Call(3, 3, 0, notchTopmostEventProc, 0, 0, 0) // foreground
	g.hooks[1], _, _ = notchSetWinEventHook.Call(0x8002, 0x800B, 0, notchTopmostEventProc, 0, 0, 0)
	// A low-frequency watchdog also covers missed events or failed hooks.
	// It does not invalidate a view or request animation frames.
	notchSetTimer.Call(g.hwnd, notchTopmostPoll, 500, notchTopmostTimerProc)
	g.check()
}

func (g *notchTopmostGuard) stop() {
	delete(notchTopmostGuards, g.hwnd)
	notchKillTimer.Call(g.hwnd, notchTopmostPoll)
	notchKillTimer.Call(g.hwnd, notchTopmostDeferred)
	g.pending = false
	for i, hook := range g.hooks {
		if hook != 0 {
			notchUnhookWinEvent.Call(hook)
			g.hooks[i] = 0
		}
	}
}

func (g *notchTopmostGuard) close() {
	g.closed = true
	g.stop()
}

func notchTopmostEvent(hook, event, hwnd, object, child, thread, stamp uintptr) uintptr {
	// Ignore caret, accessibility and child-control events. Our own SetWindowPos
	// must not feed back into another raise. Reorder can name the desktop (0).
	if event != 3 && (object != 0 || child != 0 || (event != 0x8002 && event != 0x8004 && event != 0x800B)) {
		return 0
	}
	for _, g := range notchTopmostGuards {
		if hwnd == g.hwnd || g.pending || (hook != g.hooks[0] && hook != g.hooks[1]) {
			continue
		}
		// Coalesce event bursts; never restart this delay while it is pending.
		id, _, _ := notchSetTimer.Call(g.hwnd, notchTopmostDeferred, 16, notchTopmostTimerProc)
		g.pending = id != 0
	}
	return 0
}

func notchTopmostTick(hwnd, message, id, stamp uintptr) uintptr {
	if g := notchTopmostGuards[hwnd]; g != nil {
		if id == notchTopmostDeferred {
			notchKillTimer.Call(hwnd, id)
			g.pending = false
		} else if id != notchTopmostPoll {
			return 0
		}
		g.check()
	}
	return 0
}

func (g *notchTopmostGuard) check() {
	visible, _, _ := notchIsVisible.Call(g.hwnd)
	if g.closed || visible == 0 {
		return // Never ShowWindow: disabled/hidden islands must stay hidden.
	}
	style, _, _ := notchGetWindowLong.Call(g.hwnd, ^uintptr(19)) // GWL_EXSTYLE (-20)
	if style&8 == 0 || notchCovered(g.hwnd) {                    // WS_EX_TOPMOST
		// HWND_TOPMOST, SWP_NOSIZE | SWP_NOMOVE | SWP_NOACTIVATE.
		// Do not toggle NOTOPMOST, activate, resize, or move the window.
		notchSetWindowPos.Call(g.hwnd, ^uintptr(0), 0, 0, 0, 0, 0x13)
	}
}

type notchNativeRect struct{ left, top, right, bottom int32 }

func notchCovered(hwnd uintptr) bool {
	var island notchNativeRect
	if ok, _, _ := notchGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&island))); ok == 0 {
		return false
	}
	// GW_HWNDPREV walks only windows above us in native z-order. Raising only
	// when needed avoids endlessly fighting unrelated topmost windows.
	above, _, _ := notchGetWindow.Call(hwnd, 3)
	for visited := 0; above != 0 && visited < 512; visited++ {
		current := above
		above, _, _ = notchGetWindow.Call(current, 3)
		visible, _, _ := notchIsVisible.Call(current)
		iconic, _, _ := notchIsIconic.Call(current)
		if visible == 0 || iconic != 0 {
			continue
		}
		var r notchNativeRect
		ok, _, _ := notchGetWindowRect.Call(current, uintptr(unsafe.Pointer(&r)))
		if ok != 0 && r.left < island.right && r.right > island.left && r.top < island.bottom && r.bottom > island.top {
			return true
		}
	}
	return false
}
