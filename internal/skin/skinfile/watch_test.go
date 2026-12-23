package skinfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"milkfrog-music/internal/skin"
)

func skinBody(name string) string {
	return `name = "` + name + `"
[light]
background = "#f4f6fa"
foreground = "#1c2430"
accent = "#2f6fd6"
[dark]
background = "#10141a"
foreground = "#e6e6e6"
accent = "#7fb4ff"
`
}

// awaitSkin waits for a watch callback and checks the directory reads as want.
func awaitSkin(t *testing.T, changed <-chan struct{}, dir string, what string, want func([]skin.Skin) bool) {
	t.Helper()
	deadline := time.After(6 * time.Second)
	var last []skin.Skin
	for {
		select {
		case <-changed:
			list, _ := LoadDir(dir)
			last = list
			if want(list) {
				return
			}
		case <-deadline:
			list, problems := LoadDir(dir)
			entries, _ := os.ReadDir(dir)
			t.Fatalf("timed out waiting for %s; last read: %v, now: %v (entries %v, problems %v)", what, skinNames(last), skinNames(list), entries, problems)
		}
	}
}

func skinNames(list []skin.Skin) []string {
	var names []string
	for _, s := range list {
		names = append(names, s.ID+"="+s.Name)
	}
	return names
}

func hasName(name string) func([]skin.Skin) bool {
	return func(list []skin.Skin) bool {
		for _, s := range list {
			if s.Name == name {
				return true
			}
		}
		return false
	}
}

func noID(id string) func([]skin.Skin) bool {
	return func(list []skin.Skin) bool {
		for _, s := range list {
			if s.ID == id {
				return false
			}
		}
		return true
	}
}

// Writing, rewriting and removing a skin file each reload the set, without
// the app restarting.
func TestWatchReportsWritesRewritesAndRemovals(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skins")
	changed := make(chan struct{}, 1)
	stop, err := Watch(dir, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	path := filepath.Join(dir, "theme.toml")
	writeAt(t, path, skinBody("Theme A"))
	awaitSkin(t, changed, dir, "new file", hasName("Theme A"))

	// An in-place rewrite, as an editor saving the same file.
	writeAt(t, path, skinBody("Theme B"))
	awaitSkin(t, changed, dir, "rewritten file", hasName("Theme B"))

	// A rename into place, as atomic-save editors do.
	tmp := filepath.Join(dir, "theme.tmp")
	writeAt(t, tmp, skinBody("Theme C"))
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	awaitSkin(t, changed, dir, "renamed into place", hasName("Theme C"))

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	awaitSkin(t, changed, dir, "removed file", noID("theme"))
}

// A symlinked skin follows the link being repointed and the real file being
// rewritten in place, which leaves the skins directory untouched.
func TestWatchFollowsSymlinksAndTheirTargets(t *testing.T) {
	roots := t.TempDir()
	dir := filepath.Join(roots, "skins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	realA := filepath.Join(roots, "a", "theme.toml")
	realB := filepath.Join(roots, "b", "theme.toml")
	writeAt(t, realA, skinBody("A1"))
	writeAt(t, realB, skinBody("B1"))
	link := filepath.Join(dir, "theme.toml")
	if err := os.Symlink(realA, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	changed := make(chan struct{}, 1)
	stop, err := Watch(dir, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if list, _ := LoadDir(dir); !hasName("A1")(list) {
		t.Fatalf("initial link read as %v, want A1", skinNames(list))
	}

	// Rewriting the real file behind the link fires no event in dir itself.
	writeAt(t, realA, skinBody("A2"))
	awaitSkin(t, changed, dir, "in-place rewrite of the link target", hasName("A2"))

	// Repointing the link, done atomically as a theme tool would.
	next := filepath.Join(dir, ".theme.toml.next")
	if err := os.Symlink(realB, next); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, link); err != nil {
		t.Fatal(err)
	}
	awaitSkin(t, changed, dir, "repointed link", hasName("B1"))

	writeAt(t, realB, skinBody("B2"))
	awaitSkin(t, changed, dir, "in-place rewrite of the new target", hasName("B2"))
}

// A skins directory removed and made again is picked up without a restart,
// and files written into it right away are loaded once the watch is back.
func TestWatchReattachesWhenDirectoryIsRecreated(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skins")
	changed := make(chan struct{}, 1)
	stop, err := Watch(dir, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	// Let the watch see the directory go.
	time.Sleep(150 * time.Millisecond)
	writeAt(t, filepath.Join(dir, "fresh.toml"), skinBody("Fresh"))
	awaitSkin(t, changed, dir, "recreated directory", hasName("Fresh"))
}
