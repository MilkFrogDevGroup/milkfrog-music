package netease

import (
	"context"
	"net/http"
	"testing"

	"milkfrog-music/internal/source"
)

// Catalogue requests use the Cookie header from the restored session, so a
// signed-in listener searches as themselves rather than as a guest.
func TestCatalogueRequestsCarryRestoredSession(t *testing.T) {
	const cookie = "MUSIC_U=session; __csrf=csrf"
	searchBody := readFixture(t, "search.json")
	detailBody := readFixture(t, "song_detail.json")
	requests := 0
	s := newFakeSource(t, func(r *http.Request) (*http.Response, error) {
		requests++
		if got := r.Header.Get("Cookie"); got != cookie {
			t.Errorf("%s Cookie = %q, want %q", r.URL.Path, got, cookie)
		}
		switch r.URL.Path {
		case "/api/cloudsearch/pc":
			return jsonResponse(http.StatusOK, searchBody), nil
		case "/api/song/detail":
			return jsonResponse(http.StatusOK, detailBody), nil
		}
		return jsonResponse(http.StatusNotFound, []byte("not found")), nil
	})
	s.client.session = func() string { return cookie }

	if _, err := s.Search(context.Background(), source.SearchRequest{Query: "晴天", Kind: source.SearchTracks}); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want search and song detail", requests)
	}
}
