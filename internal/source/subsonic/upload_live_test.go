package subsonic

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"milkfrog-music/internal/source"
	"milkfrog-music/internal/transfer"
)

// Opt-in fixture: importing the same file twice must produce a single searchable recording.
func TestUploadLive(t *testing.T) {
	file := os.Getenv("MILKFROG_UPLOAD_FIXTURE")
	if file == "" {
		t.Skip("requires dedicated upload fixture and test library")
	}
	cfg := Config{ID: NewID(), Base: os.Getenv("MILKFROG_UPLOAD_URL"), Username: os.Getenv("MILKFROG_UPLOAD_USER"), Name: "Test"}
	key := strings.TrimSpace(os.Getenv("MILKFROG_UPLOAD_PASSWORD"))
	if !strings.HasPrefix(cfg.Base, "https://") || key == "" || cfg.Username == "" {
		t.Fatal("missing HTTPS target or credentials")
	}
	ctx := context.Background()
	c := New(cfg, key)
	defer c.Close()
	if os.Getenv("MILKFROG_UPLOAD_SEARCH_ONLY") == "" {
		if err := c.CheckUpload(ctx); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			var sent atomic.Int64
			watch := transfer.WithReporter(ctx, func(p transfer.Progress) {
				if !p.Confirming {
					sent.Store(p.Done)
				}
			})
			if err := c.Upload(watch, f); err != nil {
				t.Fatal(err)
			}
			if sent.Load() != st.Size() {
				t.Fatalf("progress %d/%d", sent.Load(), st.Size())
			}
			t.Logf("acknowledged %d bytes", sent.Load())
		}
		t.Log("two uploads acknowledged")
		return
	}
	title := os.Getenv("MILKFROG_UPLOAD_TITLE")
	if title == "" {
		t.Fatal("missing fixture title")
	}
	res, e := c.Search(ctx, source.SearchRequest{Kind: source.SearchTracks, Query: title})
	if e != nil || len(res.Tracks) != 1 {
		t.Fatalf("search: %d songs, %v", len(res.Tracks), e)
	}
}
