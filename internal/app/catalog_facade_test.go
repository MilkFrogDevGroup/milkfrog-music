package app

import (
	"context"
	"errors"
	"testing"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// A search tab keeps its NetEase type when it crosses the facade.
func TestCatalogSearchMapsKind(t *testing.T) {
	old := searchResults
	defer func() { searchResults = old }()
	var got netease.SearchType
	searchResults = func(_ string, kind netease.SearchType, _, _ int) (netease.SearchResult, error) {
		got = kind
		return netease.SearchResult{}, nil
	}
	c := neteaseCatalog{source: source.SourceNetEase}
	if _, err := c.Search(context.Background(), "春日影", source.SearchArtists, 10, 0); err != nil {
		t.Fatal(err)
	}
	if got != netease.SearchArtists {
		t.Fatalf("searched NetEase type %d", got)
	}
}

// A ref of another source is a contract error and leaves the NetEase call alone.
func TestCatalogUnsupportedSource(t *testing.T) {
	old := playlistDetail
	defer func() { playlistDetail = old }()
	called := false
	playlistDetail = func(int64) (*netease.Playlist, error) {
		called = true
		return &netease.Playlist{ID: 42}, nil
	}
	c := neteaseCatalog{source: source.SourceNetEase}
	pl, err := c.Playlist(context.Background(), source.Ref{Source: source.SourceLocal, ID: "42"})
	var sourceErr *source.SourceError
	if !errors.As(err, &sourceErr) || sourceErr.Code != source.CodeUnsupported || pl != nil || called {
		t.Fatalf("playlist %+v, error %v, called %v", pl, err, called)
	}
}

// A ref whose id is not decimal is a contract error, not an empty result.
func TestCatalogBadID(t *testing.T) {
	c := neteaseCatalog{source: source.SourceNetEase}
	_, err := c.Playlist(context.Background(), source.Ref{Source: source.SourceNetEase, ID: "not-an-id"})
	var sourceErr *source.SourceError
	if !errors.As(err, &sourceErr) || sourceErr.Code != source.CodeConfig {
		t.Fatalf("error %v", err)
	}
}

// A NetEase route's numeric id becomes a source-qualified ref.
func TestCatalogRef(t *testing.T) {
	if got, want := catalogRef(42), (source.Ref{Source: source.SourceNetEase, ID: "42"}); got != want {
		t.Fatalf("ref %+v, want %+v", got, want)
	}
}

// A NetEase ref reaches the old function as the id it names.
func TestCatalogRefToID(t *testing.T) {
	old := playlistDetail
	defer func() { playlistDetail = old }()
	var got int64
	playlistDetail = func(id int64) (*netease.Playlist, error) {
		got = id
		return &netease.Playlist{ID: id}, nil
	}
	c := neteaseCatalog{source: source.SourceNetEase}
	pl, err := c.Playlist(context.Background(), source.Ref{Source: source.SourceNetEase, ID: "42"})
	if err != nil || got != 42 || pl == nil || pl.ID != 42 {
		t.Fatalf("asked for %d, got playlist %+v, error %v", got, pl, err)
	}
}
