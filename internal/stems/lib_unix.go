//go:build !windows && !android && !ios

package stems

import (
	"os"
	"runtime"

	"github.com/ebitengine/purego"
)

// prepareLibraryDir does nothing here: the worker's environment carries the
// runtime's directory on the library path.
func prepareLibraryDir(string) {}

// nvidiaDriver reports whether the NVIDIA driver is loaded on Linux.
func nvidiaDriver() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := os.Stat("/proc/driver/nvidia/version"); err == nil {
		return true
	}
	_, err := os.Stat("/dev/nvidiactl")
	return err == nil
}

// openLibrary loads the library at path, its symbols global so that what it
// depends on resolves within it.
func openLibrary(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func librarySymbol(h uintptr, name string) (uintptr, error) { return purego.Dlsym(h, name) }
