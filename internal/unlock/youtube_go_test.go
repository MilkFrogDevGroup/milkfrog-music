package unlock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"milkfrog-music/internal/youtube"
)

// The built-in engine ranks a search like the tool and hands back an AAC file
// the player can open.
func TestYouTubeGoSource(t *testing.T) {
	oldSearch, oldFetch := searchYouTube, fetchYouTube
	defer func() { searchYouTube, fetchYouTube = oldSearch, oldFetch }()
	searchYouTube = func(context.Context, string) ([]youtube.Result, error) {
		return []youtube.Result{
			{ID: "wrong", Title: "some live stream", Channel: "radio", Seconds: 7200},
			{ID: "song", Title: "富士山下 - 陈奕迅 (Official Video)", Channel: "陈奕迅", Seconds: 259},
		}, nil
	}
	var fetched string
	fetchYouTube = func(_ context.Context, id, path string) (*youtube.Track, error) {
		fetched = id
		body := make([]byte, 128<<10)
		if err := os.WriteFile(path, body, 0o600); err != nil {
			return nil, err
		}
		return &youtube.Track{Path: path, Itag: 140, Bytes: int64(len(body)), Status: 206}, nil
	}
	q := Query{Name: "富士山下", Artists: []string{"陈奕迅"}, Duration: 259 * time.Second}
	dir := t.TempDir()
	y := ytGo{dir: dir}
	found, err := y.search(context.Background(), q)
	if err != nil || len(found) != 1 || !strings.Contains(found[0].id, "song") {
		t.Fatalf("search returned %+v, %v", found, err)
	}
	st, err := y.stream(context.Background(), found[0], false)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(st.Path)
	if fetched != "song" || st.Type != "m4a" || st.Size != 128<<10 || st.Source != SourceYouTube {
		t.Fatalf("stream returned %+v (fetched %q)", st, fetched)
	}
	if !strings.HasPrefix(st.Path, dir) {
		t.Fatalf("stream wrote outside the cache folder: %s", st.Path)
	}
}

// A video without an AAC track is named as such, and leaves no file behind.
func TestYouTubeGoWithoutAAC(t *testing.T) {
	oldFetch := fetchYouTube
	defer func() { fetchYouTube = oldFetch }()
	fetchYouTube = func(context.Context, string, string) (*youtube.Track, error) {
		return nil, errors.New("youtube: no AAC audio format")
	}
	dir := t.TempDir()
	_, err := ytGo{dir: dir}.stream(context.Background(), candidate{id: "https://www.youtube.com/watch?v=x"}, false)
	if !errors.Is(err, ErrNoAAC) || !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing AAC returned %v", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("a failed fetch left %d files behind", len(entries))
	}
}

// Turning the built-in engine on makes YouTube available without any tool.
func TestSourceNamesWithBuiltInEngine(t *testing.T) {
	toolMu.Lock()
	oldTools, oldCached := cachedTools, toolsCached
	cachedTools, toolsCached = ToolPaths{}, true
	toolMu.Unlock()
	t.Cleanup(func() {
		toolMu.Lock()
		cachedTools, toolsCached = oldTools, oldCached
		toolMu.Unlock()
	})
	if got := SourceNames(Options{YouTube: true}); len(got) != 1 {
		t.Fatalf("without tools and without the engine, sources are %v", got)
	}
	if got := SourceNames(Options{YouTube: true, YouTubeGo: true}); len(got) != 2 || got[1] != SourceYouTube {
		t.Fatalf("with the engine, sources are %v", got)
	}
}

// The engine's own path works against YouTube, with no tools installed.
func TestYouTubeGoLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE to search YouTube")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	st, err := find(ctx, Query{Name: "Me at the zoo", Duration: 19 * time.Second}, "exhigh",
		[]source{ytGo{dir: t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(st.Path)
	if st.Type != "m4a" || st.Size < 100<<10 {
		t.Fatalf("got %+v", st)
	}
	if _, err := youtube.Verify(st.Path); err != nil {
		t.Fatalf("downloaded track does not decode: %v", err)
	}
	t.Logf("%s %s %d bytes %s", st.Source, st.Type, st.Size, filepath.Base(st.Path))
}
