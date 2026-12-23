package skinfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Extra directories join the default one, the earlier directory wins a
// shared id, and a broken duplicate does not hide the files that still work.
func TestLoadDirsKeepsEarlierDirectoriesFirst(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	writeAt(t, filepath.Join(first, "theme.toml"), skinBody("First"))
	writeAt(t, filepath.Join(second, "theme.toml"), skinBody("Second"))
	writeAt(t, filepath.Join(second, "other.toml"), skinBody("Other"))

	list, problems := LoadDirs([]string{first, "", first, second})
	if !hasName("First")(list) || !hasName("Other")(list) {
		t.Fatalf("LoadDirs = %v, want First and Other", skinNames(list))
	}
	for _, s := range list {
		if s.ID == "theme" && s.Name != "First" {
			t.Fatalf("theme = %q, want the first directory's First", s.Name)
		}
	}
	if len(problems) != 1 || !strings.Contains(problems[0].Error(), "theme") {
		t.Fatalf("problems = %v, want one duplicate-id report", problems)
	}
}

// A change in an extra directory calls the callback and is visible through
// LoadDirs even when the default directory stays untouched.
func TestWatchDirsReportsChangesInExtraDirectories(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	writeAt(t, filepath.Join(first, "theme.toml"), skinBody("First"))
	dirs := []string{first, second}

	changed := make(chan struct{}, 1)
	stop, err := WatchDirs(dirs, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if list, _ := LoadDirs(dirs); !hasName("First")(list) {
		t.Fatalf("initial read = %v, want First", skinNames(list))
	}

	writeAt(t, filepath.Join(second, "other.toml"), skinBody("Other"))
	deadline := time.After(6 * time.Second)
	for {
		select {
		case <-changed:
			if list, _ := LoadDirs(dirs); hasName("Other")(list) {
				return
			}
		case <-deadline:
			list, problems := LoadDirs(dirs)
			entries, _ := os.ReadDir(second)
			t.Fatalf("timed out waiting for extra directory change; read %v, problems %v, entries %v", skinNames(list), problems, entries)
		}
	}
}

// A duplicate skin id from a later directory is reported but the built-in
// and earlier external skins stay available.
func TestLoadDirsNeverReplacesOfferings(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	writeAt(t, filepath.Join(first, "ok.toml"), skinBody("OK"))
	writeAt(t, filepath.Join(second, "ok.toml"), skinBody("Later"))
	list, problems := LoadDirs([]string{first, second})
	if len(list) != 1 || list[0].ID != "ok" || list[0].Name != "OK" {
		t.Fatalf("list = %v, want only first ok", skinNames(list))
	}
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one", problems)
	}
}
