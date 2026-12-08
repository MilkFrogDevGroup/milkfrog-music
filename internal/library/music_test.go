package library

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"milkfrog-music/internal/netease"
)

// A tagged file is playable before a lookup finishes, retains its own identity after matching and is never deleted by Forget.
func TestMusicScanLifecycle(t *testing.T) {
	root := t.TempDir()
	m, err := OpenMusic(root)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../player/testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(data, []byte("ID3")) {
		n := 0
		for _, c := range data[6:10] {
			n = n*128 + int(c)
		}
		data = data[10+n:]
	}
	tag := make([]byte, 128)
	copy(tag, "TAG")
	copy(tag[3:33], "Actual title")
	copy(tag[33:63], "Artist")
	copy(tag[63:93], "Album")
	data = append(data, tag...)
	p := filepath.Join(root, "wrong filename.mp3")
	if err = os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	file := musicFile{Location: p, Filename: filepath.Base(p), Size: int64(len(data))}
	ctx := context.Background()
	search := func(ctx context.Context, q string) ([]netease.Track, error) {
		if q != "Actual title Artist" {
			t.Fatalf("lookup used %q", q)
		}
		return []netease.Track{{ID: 12, Name: "Actual Title", Duration: 5000, Artists: []netease.Artist{{Name: "Artist"}}, Album: netease.Album{Name: "Album", PicURL: "https://example.invalid/cover"}}}, nil
	}
	n, k, err := m.scanFiles(ctx, []musicFile{file}, nil, func(n int) {
		if len(m.Tracks()) != 1 {
			t.Fatal("network blocked file publication")
		}
	}, search)
	if err != nil || n != 1 || k != 1 {
		t.Fatalf("scan: %d %d %v, %+v", n, k, err, m.Tracks())
	}
	v := m.Tracks()[0]
	if v.ID >= 0 || v.CatalogID() != 12 || v.Thread() != "R_SO_4_12" || v.Duration <= 0 || v.Album.PicURL == "" {
		t.Fatal(v)
	}
	m, err = OpenMusic(root)
	if err != nil {
		t.Fatal(err)
	}
	n, k, err = m.scanFiles(ctx, []musicFile{file}, nil, func(int) {}, func(context.Context, string) ([]netease.Track, error) { t.Fatal("repeated lookup"); return nil, nil })
	if err != nil || n != 1 || k != 1 || m.Tracks()[0].ID != v.ID {
		t.Fatal("rescan changed identity", err)
	}
	for _, id := range []int64{v.ID, v.MatchedID} {
		f, _, err := m.Open(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if err = m.Forget(v.ID); err != nil || m.Has(v.ID) || m.Has(12) {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(p); e != nil || !bytes.Equal(b, data) {
		t.Fatal("forget touched original file")
	}
	n, _, err = m.scanFiles(ctx, []musicFile{file}, nil, func(int) {}, search)
	if err != nil || n != 0 || len(m.Tracks()) != 0 {
		t.Fatal("automatic scan restored forgotten file", err)
	}
	file.Modified++
	_, _, err = m.scanFiles(ctx, []musicFile{file}, nil, func(int) {}, func(context.Context, string) ([]netease.Track, error) { return nil, errors.New("offline") })
	if err == nil || len(m.Tracks()) != 1 || m.Tracks()[0].Thread() != "" {
		t.Fatal("offline scan lost file or invented comments", err)
	}
}

// A different singer, recording duration, or tied match must not attach another recording's comments.
func TestMusicAmbiguous(t *testing.T) {
	tr := fileTrack(musicFile{Filename: "Artist - Song.m4a", Location: "a", Duration: 125000})
	c := netease.Track{ID: 42, Name: "Song", Artists: []netease.Artist{{Name: "Artist"}}, Duration: 125500}
	other := c
	other.ID = 43
	other.Artists = []netease.Artist{{Name: "Cover band"}}
	if _, ok := catalogMatch(tr, []netease.Track{other}); ok {
		t.Fatal("wrong singer")
	}
	other.Artists = c.Artists
	other.Duration += 12000
	if _, ok := catalogMatch(tr, []netease.Track{other}); ok {
		t.Fatal("different length")
	}
	other.Duration = c.Duration
	if _, ok := catalogMatch(tr, []netease.Track{other, c}); ok {
		t.Fatal("ambiguous match")
	}
	if hit, ok := catalogMatch(tr, []netease.Track{c}); !ok || hit.ID != 42 {
		t.Fatal("expected match")
	}
}
