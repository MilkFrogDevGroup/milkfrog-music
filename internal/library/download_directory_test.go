//go:build linux && !android

package library

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

// A new download lands directly in Music or the chosen folder, while an old interrupted download is recovered only in its old folder.
func TestDownloadDirectoryChange(t *testing.T) {
	root := t.TempDir()
	music := filepath.Join(root, "音乐")
	downloads := filepath.Join(root, "下载")
	mygo.App.SetPath(mygo.PathMusic, music)
	mygo.App.SetPath(mygo.PathDownloads, downloads)
	defer mygo.App.SetPath(mygo.PathMusic, "")
	defer mygo.App.SetPath(mygo.PathDownloads, "")
	s := PlatformStorage{}
	for _, dest := range []string{"", t.TempDir()} {
		p, err := s.Create(dest, "track.mp3")
		if err != nil {
			t.Fatal(err)
		}
		want := dest
		if want == "" {
			want = music
		}
		if p != filepath.Join(want, "track.mp3") {
			t.Fatalf("created %q, expected in %q", p, want)
		}
	}
	old := filepath.Join(downloads, "MilkFrog Music")
	if err := os.MkdirAll(old, 0700); err != nil {
		t.Fatal(err)
	}
	p, err := s.Create(old, "track.mp3")
	if err != nil {
		t.Fatal(err)
	}
	j := filepath.Join(root, "pending-old.json")
	if err = writeJSON(j, journal{Name: "track.mp3", Location: p}); err != nil {
		t.Fatal(err)
	}
	d := Downloads{storage: s}
	if err = d.recover(j); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(p + ".part"); !os.IsNotExist(err) {
		t.Fatal("old temporary file not recovered", err)
	}
	if _, err = os.Stat(filepath.Join(music, "track.mp3.part")); err != nil {
		t.Fatal("removed current download", err)
	}
}
