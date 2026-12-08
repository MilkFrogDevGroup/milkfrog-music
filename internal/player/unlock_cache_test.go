//go:build windows || (darwin && !ios) || (linux && !android)

package player

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

// A YouTube track kept in the cache plays only while both switches allow it:
// turning unlocking off must stop paying for what it downloaded before.
func TestCachedYouTubeTrackNeedsTheSwitches(t *testing.T) {
	const trackID int64 = 4242
	cache := NewCache(t.TempDir(), 1<<20)
	src := filepath.Join(t.TempDir(), "fetched.m4a")
	data, err := os.ReadFile("testdata/desktop-fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	meta := &netease.Stream{Path: src, Type: "m4a", Level: "higher"}
	d, err := cache.openLocal(trackID, meta, src)
	if err != nil {
		t.Fatal(err)
	}
	cache.keepM4A(trackID, meta, d)

	oldURL, oldFind := songURL, findStream
	defer func() { songURL, findStream = oldURL, oldFind }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, netease.ErrUnavailable
	}
	asked := 0
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		asked++
		return nil, unlock.ErrNotFound
	}

	p := New(func(func()) {})
	p.Cache = cache
	tr := netease.Track{ID: trackID, Name: "Song", Artists: []netease.Artist{{Name: "Artist"}}, Duration: 20000}

	for _, on := range [][2]bool{{true, true}, {true, false}, {false, true}, {false, false}} {
		asked = 0
		p.Cache = cache
		_, s, err := p.openOptions(tr, "exhigh", on[0], on[1])
		if on[0] && on[1] {
			if err != nil {
				t.Fatalf("cache hit refused with both switches on: %v", err)
			}
			s.Close()
			continue
		}
		if s != nil {
			s.Close()
			t.Fatalf("cached YouTube track played with unlock=%v youtube=%v", on[0], on[1])
		}
		if on[0] && !(errors.Is(err, unlock.ErrNotFound) || errors.Is(err, netease.ErrUnavailable)) {
			t.Fatalf("with unlocking on: %v", err)
		}
		if !on[0] {
			if asked != 0 {
				t.Fatalf("with unlocking off, %d lookups went to other platforms", asked)
			}
			if !errors.Is(err, netease.ErrUnavailable) {
				t.Fatalf("with unlocking off: %v", err)
			}
		}
	}
}
