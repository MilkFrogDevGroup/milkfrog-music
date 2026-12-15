package desktoplyrics

import "golang.org/x/sys/windows"

func init() {
	key := windows.NewLazySystemDLL("user32.dll").NewProc("GetAsyncKeyState")
	primaryDown = func() bool { state, _, _ := key.Call(1); return state&0x8000 != 0 }
}
