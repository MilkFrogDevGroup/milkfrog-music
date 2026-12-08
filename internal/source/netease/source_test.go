package netease

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"milkfrog-music/internal/source"
)

// Search requests the right NetEase type and fills search results from a real
// response, including privileges fetched separately for songs that lack them.
func TestSearchMapsFixture(t *testing.T) {
	searchBody := readFixture(t, "search.json")
	detailBody := readFixture(t, "song_detail.json")
	s := newFakeSource(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/cloudsearch/pc":
			for key, want := range map[string]string{"type": "1", "limit": "30", "offset": "0", "s": "晴天"} {
				if got := r.URL.Query().Get(key); got != want {
					t.Errorf("query %s = %q, want %q", key, got, want)
				}
			}
			return jsonResponse(http.StatusOK, searchBody), nil
		case "/api/song/detail":
			return jsonResponse(http.StatusOK, detailBody), nil
		}
		return jsonResponse(http.StatusNotFound, []byte("not found")), nil
	})

	got, err := s.Search(context.Background(), source.SearchRequest{Query: "晴天", Kind: source.SearchTracks})
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != source.SourceNetEase || got.Query != "晴天" || len(got.Tracks) != 3 || got.Total != 3 || got.Page.HasMore {
		t.Fatalf("result: %+v", got)
	}
	if got.Tracks[0].Title != "晴天" || got.Tracks[0].Artists[0].Name != "周杰伦" {
		t.Fatalf("track: %+v", got.Tracks[0])
	}
	if got.Tracks[1].Availability.Playable || !got.Tracks[1].Availability.RequiresSubscription {
		t.Fatalf("VIP track: %+v", got.Tracks[1].Availability)
	}
	if !got.Tracks[2].Availability.Playable || got.Tracks[2].Availability.MaxQuality != source.QualityLow {
		t.Fatalf("privileges were not filled: %+v", got.Tracks[2].Availability)
	}
}

// A playlist page loads only the requested slice from trackIds, while the
// detail keeps every ref for later pages.
func TestGetPlaylistPagesTrackIDs(t *testing.T) {
	playlistBody := readFixture(t, "playlist.json")
	detailBody := readFixture(t, "song_detail.json")
	var requested []int64
	s := newFakeSource(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v6/playlist/detail":
			return jsonResponse(http.StatusOK, playlistBody), nil
		case "/api/song/detail":
			var ids []map[string]int64
			if err := json.Unmarshal([]byte(r.URL.Query().Get("ids")), &ids); err != nil {
				t.Errorf("ids: %v", err)
			}
			for _, id := range ids {
				requested = append(requested, id["id"])
			}
			return jsonResponse(http.StatusOK, detailBody), nil
		}
		return jsonResponse(http.StatusNotFound, []byte("not found")), nil
	})

	got, err := s.GetPlaylist(context.Background(), refID(24381616), source.PageRequest{Offset: 1, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.TrackRefs) != 3 || len(got.Tracks.Items) != 1 || got.Tracks.Items[0].Ref.ID != "1002" {
		t.Fatalf("page: %+v", got)
	}
	if got.Tracks.Page.Total != 3 || !got.Tracks.Page.HasMore || got.Playlist.IsPrivate != true {
		t.Fatalf("page info/playlist: %+v", got)
	}
	if len(requested) != 1 || requested[0] != 1002 {
		t.Fatalf("requested ids: %v", requested)
	}
}

// GetTracks returns the requested order even when the detail endpoint answers
// in another one.
func TestGetTracksPreservesRequestOrder(t *testing.T) {
	detailBody := readFixture(t, "song_detail.json")
	s := newFakeSource(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/song/detail" {
			return jsonResponse(http.StatusOK, detailBody), nil
		}
		return jsonResponse(http.StatusNotFound, []byte("not found")), nil
	})

	got, err := s.GetTracks(context.Background(), []source.Ref{refID(1003), refID(186016)})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Ref.ID != "1003" || got[1].Ref.ID != "186016" {
		t.Fatalf("order: %+v", got)
	}
}

// A canceled context returns before the adapter sends a request.
func TestCanceledRequestDoesNotTouchNetwork(t *testing.T) {
	var called atomic.Bool
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		called.Store(true)
		return jsonResponse(http.StatusOK, []byte(`{}`)), nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.Search(ctx, source.SearchRequest{Query: "x", Kind: source.SearchTracks})
	var se *source.SourceError
	if !errors.As(err, &se) || se.Code != source.CodeCanceled {
		t.Fatalf("error: %v", err)
	}
	if called.Load() {
		t.Fatal("request was sent after cancellation")
	}
}

// A ref from another source is a configuration error, not a NetEase lookup.
func TestWrongSourceRef(t *testing.T) {
	s := New()
	for _, ref := range []source.Ref{
		{Source: source.SourceLocal, ID: "1"},
		{Source: source.SourceNetEase, ID: "not-a-number"},
	} {
		_, err := s.GetTrack(context.Background(), ref)
		var se *source.SourceError
		if !errors.As(err, &se) || se.Code != source.CodeConfig {
			t.Fatalf("%+v: error %v", ref, err)
		}
	}
}

// Capabilities name only what the adapter actually implements: catalogue,
// stream, lyrics, recommendations and the personal FM; no login, comments,
// podcasts, library writes or MV playback yet.
func TestCapabilitiesMatchImplementation(t *testing.T) {
	s := New()
	caps := s.Capabilities()
	required := source.CapSearchTracks | source.CapTrackDetail | source.CapStreamURL | source.CapLyrics |
		source.CapWordLyrics | source.CapLyricsTranslation | source.CapPlaylist | source.CapCharts |
		source.CapRecommend | source.CapDailyRecommend | source.CapRadio |
		source.CapPlaybackReport
	if caps.Features&required != required {
		t.Fatalf("missing features: %b", required&^caps.Features)
	}
	unsupported := source.CapLoginQRCode | source.CapLoginPhone | source.CapLoginPassword | source.CapLoginToken |
		source.CapLikeTrack | source.CapPlaylistEdit | source.CapComments | source.CapPodcast |
		source.CapMV | source.CapBrowse
	if caps.Features&unsupported != 0 {
		t.Fatalf("declared unsupported features: %b", caps.Features&unsupported)
	}
	if len(caps.Qualities) != 5 || caps.MaxPageSize != 1000 {
		t.Fatalf("qualities/page: %+v", caps)
	}
	if s.Auth() != nil || s.Library() != nil || s.Podcasts() != nil || s.Comments() != nil ||
		s.Radio() == nil || s.Videos() != nil || s.Reporter() == nil {
		t.Fatal("an unimplemented service was returned")
	}
}
