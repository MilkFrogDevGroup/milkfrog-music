//go:build !android

package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Nested music is found without following links outside Music or importing unrelated files.
func TestMusicWalk(t *testing.T) {
	root := t.TempDir()
	album := filepath.Join(root, "album")
	if e := os.Mkdir(album, 0700); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"track.M4A", "cover.jpg", "partial.mp3.part"} {
		if e := os.WriteFile(filepath.Join(album, name), []byte{'x'}, 0600); e != nil {
			t.Fatal(e)
		}
	}
	_ = os.Symlink(t.TempDir(), filepath.Join(album, "link"))
	fs, e := walkMusic(context.Background(), root)
	if e != nil || len(fs) != 1 || fs[0].Filename != "track.M4A" {
		t.Fatal(fs, e)
	}
}
