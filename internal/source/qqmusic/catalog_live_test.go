package qqmusic

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"milkfrog-music/internal/source"
)

// The signed-in catalogue opens real recommendations, exact recordings and their associated pages.
func TestLiveQQCatalog(t *testing.T) {
	if os.Getenv("LIVE_QQ_CATALOG") == "" {
		t.Skip("requires the acceptance QQ Music session")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	s := &Source{}
	search, err := s.Search(ctx, source.SearchRequest{Query: "我不难过", Kind: source.SearchTracks, Page: source.PageRequest{Limit: 5}})
	if err != nil || len(search.Tracks) == 0 {
		t.Fatal("search", err)
	}
	selected := search.Tracks[0]
	album, err := s.GetAlbum(ctx, selected.Album.Ref, source.PageRequest{Limit: 5})
	if err != nil || len(album.Tracks.Items) == 0 {
		t.Fatal("album", err)
	}
	artist, err := s.GetArtist(ctx, selected.Artists[0].Ref)
	if err != nil || len(artist.TopTracks) == 0 {
		t.Fatal("artist", err)
	}
	lyric, err := s.GetLyric(ctx, selected.Ref)
	if err != nil || len(lyric.Lines) == 0 {
		t.Fatal("lyrics", err)
	}
	comments, err := s.List(ctx, selected.Ref, source.PageRequest{Limit: 5})
	if err != nil || len(comments.Latest) == 0 {
		t.Fatal("comments", err)
	}
	if comments.Page.HasMore {
		next, err := s.List(ctx, selected.Ref, source.PageRequest{Limit: 5, Offset: 5, Cursor: comments.Page.NextCursor})
		if err != nil || len(next.Latest) == 0 || next.Latest[0].Ref == comments.Latest[0].Ref {
			t.Fatal("comment cursor", err)
		}
	}
	home, err := s.GetRecommend(ctx, source.RecommendRequest{Kind: source.RecommendHome, Count: 5})
	if err != nil || len(home.Playlists) == 0 {
		t.Fatal("home", err)
	}
	pl, err := s.GetPlaylist(ctx, home.Playlists[0].Ref, source.PageRequest{Limit: 200})
	if err != nil || len(pl.Tracks.Items) == 0 {
		t.Fatal("playlist", err)
	}
	charts, err := s.GetCharts(ctx)
	if err != nil || len(charts) == 0 {
		t.Fatal("charts", err)
	}
	chart, err := s.GetPlaylist(ctx, charts[0].Playlist.Ref, source.PageRequest{Limit: 10})
	if err != nil || len(chart.Tracks.Items) == 0 {
		t.Fatal("chart detail", err)
	}
	daily, err := s.GetRecommend(ctx, source.RecommendRequest{Kind: source.RecommendDaily})
	if err != nil || len(daily.Tracks) == 0 {
		t.Fatal("daily", err)
	}
	mine, err := s.CreatedPlaylists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) > 0 {
		if _, err := s.GetPlaylist(ctx, mine[0].Ref, source.PageRequest{Limit: 5}); err != nil {
			t.Fatal("personal playlist", err)
		}
	}
	t.Logf("%d search hits, %d daily tracks, %d personal lists, %d playlist tracks, %d charts, %d lyric lines, %d comments", len(search.Tracks), len(daily.Tracks), len(mine), len(pl.Tracks.Items), len(charts), len(lyric.Lines), len(comments.Latest))
	r := source.StreamRequest{Track: ref("0016hfoy28wyTn"), Quality: source.QualityHigh, AllowQualityFallback: true}
	info, err := s.GetDownloadURL(ctx, r)
	if err != nil {
		var se *source.SourceError
		if !errors.As(err, &se) || se.Code != source.CodeForbidden {
			t.Fatal("download permission", err)
		}
		t.Log("download denied by QQ Music")
	} else if info == nil || info.URL == "" {
		t.Fatal("empty download accepted")
	}
}

// The public comments endpoint must accept the player's page size and advance to another page without a login.
func TestLiveQQCommentPages(t *testing.T) {
	if os.Getenv("LIVE") != "1" {
		t.Skip("set LIVE=1 for public QQ comments")
	}
	s := &Source{}
	req := source.PageRequest{Limit: 30}
	for i := 0; i < 2; i++ {
		p, err := s.ListSongComments(t.Context(), 97773, req)
		if err != nil || len(p.Latest) == 0 || !p.Page.HasMore || (i == 0 && len(p.Hot) == 0) {
			t.Fatalf("page %d: latest=%d hot=%d more=%t err=%v", i, len(p.Latest), len(p.Hot), p.Page.HasMore, err)
		}
		t.Logf("page %d: latest=%d hot=%d", i, len(p.Latest), len(p.Hot))
		req.Offset += p.Page.Limit
		req.Cursor = p.Page.NextCursor
	}
}
