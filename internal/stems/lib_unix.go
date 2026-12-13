//go:build !windows && !android && !ios

package stems

import "github.com/ebitengine/purego"

// openLibrary loads the library at path, its symbols global so that what it
// depends on resolves within it.
func openLibrary(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func librarySymbol(h uintptr, name string) (uintptr, error) { return purego.Dlsym(h, name) }
