package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The app names no skin: the registry's fields say what a skin changes, so a
// third skin does not need a branch here.
func TestNoSkinChecksInApp(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"milkTheme", "skinLabel", "\"milk\""} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s names %s; ask the skin's fields instead", name, bad)
			}
		}
	}
}
