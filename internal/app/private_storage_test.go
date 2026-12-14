//go:build !android

package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

// Two servers with identical song ids and names must survive restart and deletion independently.
func TestPrivateSameRecording(t *testing.T) {
	root, dest := t.TempDir(), t.TempDir()
	h, e := library.OpenHistory(root)
	if e != nil {
		t.Fatal(e)
	}
	done := make(chan int64, 2)
	export := func(_ context.Context, tr catalogTrack, _ player.ExportOptions, dir string, _ func(string)) (player.Exported, error) {
		path := filepath.Join(dir, "test.flac")
		return player.Exported{Path: path}, os.WriteFile(path, []byte(tr.Ref.Source), 0600)
	}
	d, e := library.OpenDownloads(root, library.PlatformStorage{}, export, func(id int64) {
		if id != 0 {
			done <- id
		}
	})
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	var tracks []catalogTrack
	for i := range 2 {
		ref := source.Ref{Source: subsonic.NewID(), ID: "0001"}
		tr := catalogTrackFromSource(&catalogIDs{}, source.Track{Ref: ref, Title: "Lake", Artists: []source.Artist{{Name: "Frog"}}})
		if !h.Record(tr, string(ref.Source), time.Unix(100+int64(i), 0)) {
			t.Fatal("lost play")
		}
		if e := d.Enqueue(tr, player.ExportOptions{}, dest); e != nil {
			t.Fatal(e)
		}
		tracks = append(tracks, tr)
	}
	<-done
	<-done
	d.Close()
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	h, e = library.OpenHistory(root)
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	d, e = library.OpenDownloads(root, library.PlatformStorage{}, export, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	if len(d.Entries()) != 2 || len(h.Plays()) != 2 {
		t.Fatal("library identities collided")
	}
	for _, entry := range d.Entries() {
		ref := entry.Track.Ref
		data, e := os.ReadFile(entry.Location)
		if e != nil || string(data) != string(ref.Source) || filepath.Ext(entry.Location) != ".flac" {
			t.Fatal("overwritten audio")
		}
		plays := h.PlaysFrom(string(ref.Source))
		if len(plays) != 1 || plays[0].Track.Ref != ref {
			t.Fatal("history crossed servers")
		}
	}
	if err := d.Remove(tracks[0].ID, true); err != nil || !d.Has(tracks[1].ID) || d.Has(tracks[0].ID) {
		t.Fatal("incorrect removal", err)
	}
}
