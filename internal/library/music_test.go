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
	}, search, false)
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
	n, k, err = m.scanFiles(ctx, []musicFile{file}, nil, func(int) {}, func(context.Context, string) ([]netease.Track, error) { t.Fatal("repeated lookup"); return nil, nil }, false)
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
	n, _, err = m.scanFiles(ctx, []musicFile{file}, nil, func(int) {}, search, false)
	if err != nil || n != 0 || len(m.Tracks()) != 0 {
		t.Fatal("automatic scan restored forgotten file", err)
	}
	file.Modified++
	_, _, err = m.scanFiles(ctx, []musicFile{file}, nil, func(int) {}, func(context.Context, string) ([]netease.Track, error) { return nil, errors.New("offline") }, false)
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

// A track number in front of the name is not part of it, whatever way the file was written.
func TestMusicFilenameNumbers(t *testing.T) {
	cases := map[string][2]string{
		"01 - Title.mp3":            {"Title", ""},
		"01. Title.mp3":             {"Title", ""},
		"01 Title.mp3":              {"Title", ""},
		"1-01 Title.mp3":            {"Title", ""},
		"01 - Artist - Title.mp3":   {"Title", "Artist"},
		"1-01 - Artist - Title.mp3": {"Title", "Artist"},
		"24 Hours.mp3":              {"24 Hours", ""},
		"Artist - Song.m4a":         {"Song", "Artist"},
	}
	for name, want := range cases {
		tr := fileTrack(musicFile{Filename: name, Location: name})
		if tr.Name != want[0] || tr.ArtistNames() != want[1] {
			t.Errorf("%s: %q by %q, want %q by %q", name, tr.Name, tr.ArtistNames(), want[0], want[1])
		}
	}
}

// The folders the sidebar draws are the ones the index filed each song under, in the order it keeps.
func TestMusicTrackFiles(t *testing.T) {
	root := t.TempDir()
	m, err := OpenMusic(root)
	if err != nil {
		t.Fatal(err)
	}
	one, two := filepath.Join(root, "Abc"), filepath.Join(root, "Def", "Ghi")
	for _, dir := range []string{one, two} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	files := []musicFile{
		{Location: filepath.Join(two, "02 - Bravo.mp3"), Filename: "02 - Bravo.mp3", Size: 100},
		{Location: filepath.Join(one, "01 - Alpha.mp3"), Filename: "01 - Alpha.mp3", Size: 100},
	}
	if _, _, err := m.scanFiles(context.Background(), files, nil, func(int) {}, func(context.Context, string) ([]netease.Track, error) {
		return nil, nil
	}, false); err != nil {
		t.Fatal(err)
	}
	got := m.TrackFiles()
	if len(got) != 2 || got[0].Track.Name != "Alpha" || got[0].Dir != one || got[1].Track.Name != "Bravo" || got[1].Dir != two {
		t.Fatalf("folders: %+v", got)
	}
	if err := m.Forget(got[0].Track.ID); err != nil {
		t.Fatal(err)
	}
	if got := m.TrackFiles(); len(got) != 1 || got[0].Track.Name != "Bravo" {
		t.Fatalf("forgotten song still in a folder: %+v", got)
	}
}

// Asking to match again looks at a song the automatic scan checked moments ago, since it is the ones that failed that are wanted.
func TestMusicForceRescan(t *testing.T) {
	root := t.TempDir()
	m, err := OpenMusic(root)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "Untitled.mp3")
	if err := os.WriteFile(p, []byte{'x'}, 0600); err != nil {
		t.Fatal(err)
	}
	file := musicFile{Location: p, Filename: filepath.Base(p), Size: 1}
	ctx := context.Background()
	none := func(context.Context, string) ([]netease.Track, error) { return nil, nil }
	if _, _, err := m.scanFiles(ctx, []musicFile{file}, nil, func(int) {}, none, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.scanFiles(ctx, []musicFile{file}, nil, func(int) {}, func(context.Context, string) ([]netease.Track, error) {
		t.Fatal("automatic scan looked again at a song checked moments ago")
		return nil, nil
	}, false); err != nil {
		t.Fatal(err)
	}
	looked := 0
	if _, _, err := m.scanFiles(ctx, []musicFile{file}, nil, func(int) {}, func(context.Context, string) ([]netease.Track, error) {
		looked++
		return nil, nil
	}, true); err != nil || looked != 1 {
		t.Fatalf("forced scan looked %d times, %v", looked, err)
	}
}

// The scan reads every chosen folder; a file under two of them is one file,
// and a folder that is gone only matters when no folder could be read.
func TestMusicListMultipleRoots(t *testing.T) {
	one, two := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(one, "a.mp3"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(two, "Sub")
	if err := os.MkdirAll(sub, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.flac"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	files, err := listMusic(ctx, []string{one, sub})
	if err != nil || len(files) != 2 {
		t.Fatalf("listed %d files, %v", len(files), err)
	}
	if files, err := listMusic(ctx, []string{}); err != nil || len(files) != 0 {
		t.Fatalf("no folders listed %d files, %v", len(files), err)
	}
	if _, err := listMusic(ctx, []string{filepath.Join(t.TempDir(), "gone")}); err == nil {
		t.Fatal("a folder that is not there was not reported")
	}
}

// A scan that reports its own folder keeps it: a phone's document tree is not
// a path to take apart.
func TestMusicTrackFilesReportedFolder(t *testing.T) {
	root := t.TempDir()
	m, err := OpenMusic(root)
	if err != nil {
		t.Fatal(err)
	}
	file := musicFile{Location: "content://doc/audio/1", Filename: "a.mp3", Dir: "content://tree/music", Size: 1}
	if _, _, err := m.scanFiles(context.Background(), []musicFile{file}, nil, func(int) {},
		func(context.Context, string) ([]netease.Track, error) { return nil, nil }, false); err != nil {
		t.Fatal(err)
	}
	if got := m.TrackFiles(); len(got) != 1 || got[0].Dir != "content://tree/music" {
		t.Fatalf("folders %+v", got)
	}
}
