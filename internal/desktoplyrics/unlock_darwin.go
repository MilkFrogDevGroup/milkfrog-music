//go:build darwin && !ios

package desktoplyrics

import (
	"github.com/ebitengine/purego"
	"sync"
)

func init() {
	state := sync.OnceValue(func() func(int32, uint32) bool {
		lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY)
		if err != nil {
			return nil
		}
		var pressed func(int32, uint32) bool
		purego.RegisterLibFunc(&pressed, lib, "CGEventSourceButtonState")
		return pressed
	})
	primaryDown = func() bool { check := state(); return check != nil && check(0, 0) }
}
