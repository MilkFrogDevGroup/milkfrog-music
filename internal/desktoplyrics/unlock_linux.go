//go:build linux && !android

package desktoplyrics

import (
	"github.com/ebitengine/purego"
	"sync"
)

func init() {
	state := sync.OnceValue(func() func(uintptr, uintptr, uintptr, *uint32) uintptr {
		lib, err := purego.Dlopen("libgdk-3.so.0", purego.RTLD_LAZY)
		if err != nil {
			return nil
		}
		var pointer func(uintptr, uintptr, uintptr, *uint32) uintptr
		purego.RegisterLibFunc(&pointer, lib, "gdk_window_get_pointer")
		return pointer
	})
	primaryDown = func() bool {
		var mask uint32
		if check := state(); check != nil {
			check(0, 0, 0, &mask)
		}
		return mask&(1<<8) != 0
	}
}
