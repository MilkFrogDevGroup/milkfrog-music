//go:build windows

package app

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// A later topmost window used to cover the island indefinitely; recover native
// z-order without activation, geometry changes, or a lyric animation frame.
func TestNotchTopmostRecovery(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	// Dummy off-screen HWNDs need no input; avoid automatic IME owner
	// windows interfering with their synthetic z-order without a message loop.
	syscall.NewLazyDLL("imm32.dll").NewProc("ImmDisableIME").Call(0)
	island := newTopmostTestWindow(t)
	other := newTopmostTestWindow(t)
	g := &notchTopmostGuard{hwnd: island}
	defer g.close()
	foreground := topmostTestForeground()
	before := topmostTestRect(island)
	g.start()
	if g.hooks[0] == 0 || g.hooks[1] == 0 {
		t.Fatal("native event hooks were not installed")
	}
	hooks := g.hooks
	g.start()
	if g.hooks != hooks {
		t.Fatal("repeated show installed duplicate hooks")
	}
	if style, _, _ := notchGetWindowLong.Call(island, ^uintptr(19)); style&8 == 0 {
		t.Fatal("show did not establish WS_EX_TOPMOST")
	}
	for _, kind := range []string{"normal", "topmost", "borderless-fullscreen"} {
		func() {
			if kind == "normal" {
				notchSetWindowPos.Call(other, 0, 0, 0, 0, 0, 0x13) // HWND_TOP
				if notchCovered(island) {
					t.Fatal("normal window covered topmost island")
				}
				return
			}
			if kind == "borderless-fullscreen" {
				// A screen-sized borderless popup, kept off-screen to avoid user apps.
				notchSetWindowPos.Call(other, ^uintptr(0), 0, 0, 1920, 1080, 0x12)
			} else {
				notchSetWindowPos.Call(other, ^uintptr(0), 0, 0, 0, 0, 0x13)
			}
			if !notchCovered(island) {
				t.Fatal("test did not reproduce native occlusion")
			}
			// Inject the native watchdog tick, not a wall-clock sleep.
			notchTopmostTick(island, 0, notchTopmostPoll, 0)
			if notchCovered(island) {
				t.Fatal("watchdog did not restore topmost z-order")
			}
		}()
	}
	if topmostTestRect(island) != before || topmostTestForeground() != foreground {
		t.Fatal("z-order recovery moved the island or stole focus")
	}
}

// Window events must be coalesced and filtered, and deferred callbacks must not
// revive a hidden, disabled or destroyed island.
func TestNotchTopmostEventsAndLifecycle(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	// Dummy off-screen HWNDs need no input; avoid automatic IME owner
	// windows interfering with their synthetic z-order without a message loop.
	syscall.NewLazyDLL("imm32.dll").NewProc("ImmDisableIME").Call(0)
	island := newTopmostTestWindow(t)
	other := newTopmostTestWindow(t)
	g := &notchTopmostGuard{hwnd: island}
	defer g.close()
	g.start()
	hook := g.hooks[1]
	// Pump delivery of an actual out-of-context WinEvent, then drive the
	// deferred timer explicitly so the test has no wall-clock dependency.
	notchSetWindowPos.Call(other, ^uintptr(0), 0, 0, 0, 0, 0x13)
	notchUser32.NewProc("NotifyWinEvent").Call(3, other, 0, 0)
	var msg struct {
		hwnd           uintptr
		message        uint32
		wparam, lparam uintptr
		time           uint32
		x, y           int32
		private        uint32
	}
	for i := 0; i < 64; i++ {
		ok, _, _ := notchUser32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
		if ok == 0 {
			break
		}
		notchUser32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
	}
	if !g.pending {
		t.Fatal("native WinEvent delivery did not schedule recovery")
	}
	notchTopmostTick(island, 0, notchTopmostDeferred, 0)
	if notchCovered(island) {
		t.Fatal("native event recovery did not restore z-order")
	}
	for _, args := range [][4]uintptr{
		{0x800B, island, 0, 0},          // our own raise
		{0x800B, other, ^uintptr(3), 0}, // OBJID_CLIENT
		{0x800B, other, 0, 1},           // child control
		{0x8005, other, 0, 0},           // focus, not z-order
	} {
		notchTopmostEvent(hook, args[0], args[1], args[2], args[3], 0, 0)
		if g.pending {
			t.Fatal("unrelated event scheduled a raise")
		}
	}
	for _, event := range []uintptr{3, 0x8002, 0x8004, 0x800B} {
		notchSetWindowPos.Call(other, ^uintptr(0), 0, 0, 0, 0, 0x13)
		notchTopmostEvent(hook, event, other, 0, 0, 0, 0)
		if !g.pending {
			t.Fatal("z-order event did not queue recovery")
		}
		notchTopmostEvent(hook, event, other, 0, 0, 0, 0)
		notchTopmostTick(island, 0, notchTopmostDeferred, 0)
		if g.pending || notchCovered(island) {
			t.Fatal("deferred recovery failed")
		}
	}
	notchUser32.NewProc("ShowWindow").Call(island, 0) // SW_HIDE
	g.stop()
	notchSetWindowPos.Call(island, ^uintptr(1), 0, 0, 0, 0, 0x13) // HWND_NOTOPMOST
	notchTopmostEvent(hook, 3, other, 0, 0, 0, 0)
	notchTopmostTick(island, 0, notchTopmostDeferred, 0)
	g.check()
	visible, _, _ := notchIsVisible.Call(island)
	style, _, _ := notchGetWindowLong.Call(island, ^uintptr(19))
	if visible != 0 || style&8 != 0 || g.pending || g.hooks != [2]uintptr{} || notchTopmostGuards[island] != nil {
		t.Fatal("hidden island was revived or retained native resources")
	}
	g.close()
	g.start()
	if notchTopmostGuards[island] != nil {
		t.Fatal("closed guard restarted")
	}
}

// Test HWNDs are off-screen, never activated, and destroyed on their owning
// thread. These exercise Win32 z-order without interacting with user programs.
func newTopmostTestWindow(t *testing.T) uintptr {
	t.Helper()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	x := int32(-30000)
	hwnd, _, err := notchUser32.NewProc("CreateWindowExW").Call(
		0x08000080, uintptr(unsafe.Pointer(class)), 0, 0x80000000,
		uintptr(x), uintptr(x), 100, 40, 0, 0, 0, 0,
	)
	if hwnd == 0 {
		t.Fatal("CreateWindowExW:", err)
	}
	// Caller closes the guard before test cleanup destroys its HWNDs.
	t.Cleanup(func() { notchUser32.NewProc("DestroyWindow").Call(hwnd) })
	notchUser32.NewProc("ShowWindow").Call(hwnd, 4) // SW_SHOWNOACTIVATE
	return hwnd
}

func topmostTestForeground() uintptr {
	hwnd, _, _ := notchUser32.NewProc("GetForegroundWindow").Call()
	return hwnd
}

func topmostTestRect(hwnd uintptr) notchNativeRect {
	var r notchNativeRect
	notchGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}
