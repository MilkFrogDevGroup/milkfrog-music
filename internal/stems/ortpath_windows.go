//go:build windows

package stems

import "syscall"

// ortChar is ORTCHAR_T on Windows: a UTF-16 code unit, not a byte. Passing
// a Go byte string to CreateSession there turns the path into mojibake and
// the model never loads, even when the library itself did.
type ortChar = uint16

// ortPath passes model as ONNX Runtime wants it on Windows.
func ortPath(model string) *ortChar {
	p, err := syscall.UTF16PtrFromString(model)
	if err != nil {
		return nil
	}
	return p
}
