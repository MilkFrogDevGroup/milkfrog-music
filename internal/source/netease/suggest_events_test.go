package netease

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"milkfrog-music/internal/source"
)

// Suggestions keep NetEase's ranked kinds and map songs, artists, albums and
// playlists into the unified model without leaking raw response shapes.
func TestSearchSuggest(t *testing.T) {
	body := []byte(`{"code":200,"result":{"songs":[{"id":1,"name":"Song","artists":[{"id":2,"name":"Artist"}],"album":{"id":3,"name":"Album","picUrl":"p"},"duration":1000}],"artists":[{"id":2,"name":"Artist"}],"albums":[{"id":3,"name":"Album","picUrl":"p","artist":{"id":2,"name":"Artist"}}],"playlists":[{"id":4,"name":"List","coverImgUrl":"c","creator":{"userId":5,"nickname":"Owner"}}],"order":["songs","albums","unknown"]}}`)
	var query string
	s := newFakeSource(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/search/suggest/web" {
			t.Errorf("path %q", r.URL.Path)
		}
		query = r.URL.Query().Get("s")
		return jsonResponse(http.StatusOK, body), nil
	})

	got, err := s.SearchSuggest(context.Background(), "晴天")
	if err != nil {
		t.Fatal(err)
	}
	if query != "晴天" {
		t.Fatalf("query %q", query)
	}
	if len(got.Tracks) != 1 || got.Tracks[0].Ref.ID != "1" || got.Tracks[0].Title != "Song" {
		t.Fatalf("songs %+v", got.Tracks)
	}
	if len(got.Artists) != 1 || got.Artists[0].Ref.ID != "2" {
		t.Fatalf("artists %+v", got.Artists)
	}
	if len(got.Albums) != 1 || got.Albums[0].Ref.ID != "3" || len(got.Albums[0].Artists) != 1 {
		t.Fatalf("albums %+v", got.Albums)
	}
	if len(got.Playlists) != 1 || got.Playlists[0].Ref.ID != "4" || got.Playlists[0].Owner.Name != "Owner" {
		t.Fatalf("playlists %+v", got.Playlists)
	}
	if len(got.Order) != 2 || got.Order[0] != source.SearchTracks || got.Order[1] != source.SearchAlbums {
		t.Fatalf("order %v", got.Order)
	}
}

// Artist events page by the before-time cursor and map their shared song,
// pictures and counts into the unified model.
func TestGetArtistEventsPages(t *testing.T) {
	body := []byte(`{"code":200,"events":[{"id":9,"eventTime":1700000000000,"user":{"userId":7,"nickname":"A","avatarUrl":"av"},"pics":[{"squareUrl":"p1"}],"info":{"likedCount":1,"commentCount":2,"shareCount":3},"json":"{\"msg\":\"hi\",\"song\":{\"id\":11,\"name\":\"S\",\"artists\":[{\"id\":12,\"name\":\"B\"}],\"album\":{\"id\":13,\"name\":\"Al\",\"picUrl\":\"c\"},\"duration\":1000}}"}],"lasttime":1699999999000,"more":true}`)
	var times []string
	s := newFakeSource(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/event/get/42" {
			t.Errorf("path %q", r.URL.Path)
		}
		times = append(times, r.URL.Query().Get("time"))
		return jsonResponse(http.StatusOK, body), nil
	})

	first, err := s.GetArtistEvents(context.Background(), source.ArtistEventsRequest{
		Account: refID(42),
		Page:    source.PageRequest{Limit: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 {
		t.Fatalf("events %+v", first.Items)
	}
	event := first.Items[0]
	if event.Ref.ID != "9" || event.Author.Name != "A" || event.Message != "hi" ||
		event.LikeCount != 1 || event.CommentCount != 2 || event.ShareCount != 3 ||
		len(event.Pictures) != 1 || event.Pictures[0] != "p1" {
		t.Fatalf("event %+v", event)
	}
	if event.Track == nil || event.Track.Ref.ID != "11" || event.Track.Title != "S" {
		t.Fatalf("shared track %+v", event.Track)
	}
	if first.Page.NextCursor != "1699999999000" || !first.Page.HasMore || first.Page.Limit != 2 {
		t.Fatalf("page %+v", first.Page)
	}
	if len(times) != 1 || times[0] != "-1" {
		t.Fatalf("first page asked for time %v", times)
	}

	if _, err := s.GetArtistEvents(context.Background(), source.ArtistEventsRequest{
		Account: refID(42),
		Page:    source.PageRequest{Limit: 2, Cursor: first.Page.NextCursor},
	}); err != nil {
		t.Fatal(err)
	}
	if len(times) != 2 || times[1] != "1699999999000" {
		t.Fatalf("next page asked for time %v", times)
	}
}

// A cursor that is not a before-time is a configuration error and never
// reaches the network.
func TestGetArtistEventsRejectsBadCursor(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("bad cursor reached the network")
		return nil, nil
	})
	_, err := s.GetArtistEvents(context.Background(), source.ArtistEventsRequest{
		Account: refID(42),
		Page:    source.PageRequest{Cursor: "later"},
	})
	var se *source.SourceError
	if !errors.As(err, &se) || se.Code != source.CodeConfig {
		t.Fatalf("error %v", err)
	}
}
