package island

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The lyrics are set in the listener's own font: PingFang SC on macOS,
// YaHei on Windows. They may download a handwritten one instead, which the
// app registers (Register): it is not in the app, which embedding it made
// 13 MB bigger to download.
const systemFamily = "PingFang SC, Microsoft YaHei UI, Noto Sans CJK SC, Microsoft YaHei, Segoe UI"

// SystemFamily is the platform fallback list, independent of the island override.
func SystemFamily() string { return systemFamily }

// extendedFamily is the family the downloaded font is registered under, and
// the first of the list while it is in use.
const extendedFamily = "LXGW WenKai"

// ExtendedFamily is the family the downloaded font is registered under: what
// the app offers and keeps track of it by.
func ExtendedFamily() string { return extendedFamily }

var fonts struct {
	sync.Mutex
	registered bool // the text system has the downloaded font
	inUse      bool // it comes first, for what it has
}

// registerFont is ui.RegisterFont; the tests replace it.
var registerFont = ui.RegisterFont

// Register sets the lyrics in the downloaded font, for what it has: the
// system's families come after it for the rest. It must run before a
// Renderer shapes its lines, which Family is what they are shaped with.
func Register(data []byte) error {
	fonts.Lock()
	defer fonts.Unlock()
	if !fonts.registered {
		if err := registerFont(data, extendedFamily); err != nil {
			return fmt.Errorf("register %s: %w", extendedFamily, err)
		}
		fonts.registered = true
	}
	fonts.inUse = true
	return nil
}

// Release sets the lyrics in the system's font again. The text system has
// no way to forget a font, so the downloaded one stays registered, unused.
func Release() {
	fonts.Lock()
	defer fonts.Unlock()
	fonts.inUse = false
}

// InUse reports whether the lyrics are set in the downloaded font.
func InUse() bool {
	fonts.Lock()
	defer fonts.Unlock()
	return fonts.inUse
}

// Family is the list of families the lyrics are shaped with: the downloaded
// font for what it has, the listener's system fonts for the rest, or the
// system's alone.
func Family() string {
	fonts.Lock()
	defer fonts.Unlock()
	if fonts.inUse {
		return extendedFamily + ", " + systemFamily
	}
	return systemFamily
}
