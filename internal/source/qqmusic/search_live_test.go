package qqmusic

import (
	"os"
	"testing"

	"milkfrog-music/internal/source"
)

// MyGO searches return navigable entities for each supported category in the signed-in desktop API.
func TestLiveSearchCategories(t *testing.T) {
	if os.Getenv("LIVE_QQ_CATALOG") == "" {
		t.Skip("requires QQ session")
	}
	for _, kind := range []source.SearchKind{source.SearchArtists, source.SearchTracks, source.SearchAlbums, source.SearchPlaylists} {
		v, e := new(Source).Search(t.Context(), source.SearchRequest{Query: "MyGO!!!!!", Kind: kind, Page: source.PageRequest{Limit: 10}})
		if e != nil || len(v.Artists)+len(v.Tracks)+len(v.Albums)+len(v.Playlists) == 0 {
			t.Errorf("%s: empty search or error %v", kind, e)
		}
	}
}
