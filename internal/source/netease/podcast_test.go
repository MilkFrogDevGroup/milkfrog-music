package netease

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// Podcast details map channel metadata and the host's identity.
func TestPodcastDetailMaps(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake podcast should not use HTTP")
		return nil, nil
	})
	s.podDetail = func(_ context.Context, id int64) (*ncm.Podcast, error) {
		if id != 5 {
			t.Fatalf("podcast id = %d", id)
		}
		return &ncm.Podcast{
			ID: 5, Name: "夜航电台", PicURL: "pod-cover", Description: "每晚陪你说说话。",
			Category: "情感", DJ: ncm.User{UserID: 6, Nickname: "主播"}, ProgramCount: 120,
			SubCount: 34000, Subed: true, LastProgram: "第120期：晚安",
		}, nil
	}

	pod, err := s.Podcasts().GetPodcast(context.Background(), refID(5))
	if err != nil {
		t.Fatal(err)
	}
	if pod.Ref != refID(5) || pod.Title != "夜航电台" || pod.CoverURL != "pod-cover" ||
		pod.Description != "每晚陪你说说话。" || pod.Category != "情感" ||
		pod.Host.Ref != refID(6) || pod.Host.Name != "主播" || pod.EpisodeCount != 120 ||
		pod.SubscriberCount != 34000 || !pod.IsSubscribed || pod.LastEpisodeTitle != "第120期：晚安" {
		t.Fatalf("podcast: %+v", pod)
	}
}

// Episodes map to playable podcast tracks, keeping both the episode and the
// podcast as refs, and forward the offset and limit.
func TestPodcastEpisodesMap(t *testing.T) {
	var gotID int64
	var gotLimit, gotOffset int
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake episodes should not use HTTP")
		return nil, nil
	})
	s.podPrograms = func(_ context.Context, id int64, limit, offset int) ([]ncm.Program, bool, error) {
		gotID, gotLimit, gotOffset = id, limit, offset
		return []ncm.Program{programFromJSON(t, `{
			"id": 40, "name": "第120期：晚安", "coverUrl": "ep-cover", "duration": 600000,
			"createTime": 1700000000000, "description": "今晚聊聊告别", "mainSong": {"id": 99}
		}`)}, true, nil
	}

	page, err := s.Podcasts().Episodes(context.Background(), refID(5), source.PageRequest{Offset: 1, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if gotID != 5 || gotLimit != 2 || gotOffset != 1 {
		t.Fatalf("request = (%d, %d, %d)", gotID, gotLimit, gotOffset)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items: %+v", page.Items)
	}
	ep := page.Items[0]
	if ep.Ref.ID != "99" || ep.Kind != source.TrackPodcastEpisode || ep.Title != "第120期：晚安" ||
		ep.Duration != 10*time.Minute || ep.CoverURL != "ep-cover" || ep.Description != "今晚聊聊告别" {
		t.Fatalf("episode: %+v", ep)
	}
	if ep.EpisodeRef == nil || ep.EpisodeRef.ID != "40" || ep.PodcastRef == nil || ep.PodcastRef.ID != "5" {
		t.Fatalf("episode refs: %+v", ep)
	}
	if page.Page.Offset != 1 || page.Page.Limit != 2 || page.Page.Total != -1 || !page.Page.HasMore {
		t.Fatalf("page: %+v", page.Page)
	}
}

// Recommended and hot lists map their podcast summaries, and pages apply to
// both the locally sliced picks and the server-paged hot list.
func TestPodcastListsMap(t *testing.T) {
	pods := []ncm.Podcast{
		{ID: 5, Name: "夜航电台", PicURL: "cover-5", DJ: ncm.User{Nickname: "主播甲"}, ProgramCount: 12},
		{ID: 6, Name: "清晨书桌", PicURL: "cover-6", DJ: ncm.User{Nickname: "主播乙"}, SubCount: 7},
	}
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake podcast lists should not use HTTP")
		return nil, nil
	})
	s.podPicks = func(context.Context) ([]ncm.Podcast, error) { return pods, nil }
	picks, err := s.Podcasts().Recommended(context.Background(), source.PageRequest{Offset: 1, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(picks.Items) != 1 || picks.Items[0].Ref != refID(6) || picks.Items[0].Title != "清晨书桌" ||
		picks.Page.Total != 2 {
		t.Fatalf("recommended: %+v", picks)
	}

	var gotLimit, gotOffset int
	s.podHot = func(_ context.Context, limit, offset int) ([]ncm.Podcast, bool, error) {
		gotLimit, gotOffset = limit, offset
		return pods[1:], true, nil
	}
	hot, err := s.Podcasts().Hot(context.Background(), source.PageRequest{Offset: 1, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if gotLimit != 1 || gotOffset != 1 {
		t.Fatalf("hot request = (%d, %d)", gotLimit, gotOffset)
	}
	if len(hot.Items) != 1 || hot.Items[0].Ref != refID(6) || hot.Items[0].Host.Name != "主播乙" ||
		!hot.Page.HasMore || hot.Page.Total != -1 {
		t.Fatalf("hot: %+v", hot)
	}
}

// Episode likes need the listener's session, and report that explicitly
// instead of failing at the upstream request.
func TestPodcastLikesRequireSession(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake likes should not use HTTP")
		return nil, nil
	})
	s.likeProgram = func(context.Context, int64, bool) error {
		t.Fatal("episode was liked without a session")
		return nil
	}
	s.podsLiked = func(context.Context, []int64) (map[int64]bool, error) {
		t.Fatal("liked episodes were fetched without a session")
		return nil, nil
	}
	var se *source.SourceError
	if err := s.Podcasts().SetEpisodeLiked(context.Background(), refID(40), true); !errors.As(err, &se) || se.Code != source.CodeUnauthorized {
		t.Fatalf("like error = %v, want unauthorized", err)
	}
	if _, err := s.Podcasts().LikedEpisodes(context.Background(), []source.Ref{refID(40)}); !errors.As(err, &se) || se.Code != source.CodeUnauthorized {
		t.Fatalf("liked error = %v, want unauthorized", err)
	}
}

// Likes map to episode ids and back to the refs the caller asked about.
func TestPodcastLikesMapRefs(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake likes should not use HTTP")
		return nil, nil
	})
	s.client.session = func() string { return "MUSIC_U=session" }
	var likedID int64
	var liked bool
	s.likeProgram = func(_ context.Context, id int64, like bool) error {
		likedID, liked = id, like
		return nil
	}
	if err := s.Podcasts().SetEpisodeLiked(context.Background(), refID(40), true); err != nil {
		t.Fatal(err)
	}
	if likedID != 40 || !liked {
		t.Fatalf("like = (%d, %t)", likedID, liked)
	}

	var asked []int64
	s.podsLiked = func(_ context.Context, ids []int64) (map[int64]bool, error) {
		asked = append([]int64(nil), ids...)
		return map[int64]bool{40: true, 41: false}, nil
	}
	refs := []source.Ref{refID(40), refID(41)}
	got, err := s.Podcasts().LikedEpisodes(context.Background(), refs)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || asked[0] != 40 || asked[1] != 41 {
		t.Fatalf("asked = %v", asked)
	}
	if !got[refs[0]] || got[refs[1]] {
		t.Fatalf("liked = %+v", got)
	}
}

// An upstream sign-in refusal keeps the unified unauthorized kind.
func TestPodcastErrorMapsUpstreamCode(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake podcast should not use HTTP")
		return nil, nil
	})
	s.podDetail = func(context.Context, int64) (*ncm.Podcast, error) {
		return nil, &apiCodeError{Path: "/api/djradio/v2/get", Code: 301}
	}
	_, err := s.Podcasts().GetPodcast(context.Background(), refID(5))
	var se *source.SourceError
	if !errors.As(err, &se) || se.Code != source.CodeUnauthorized {
		t.Fatalf("error = %v, want unauthorized", err)
	}
}

func programFromJSON(t *testing.T, body string) ncm.Program {
	t.Helper()
	var p ncm.Program
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	return p
}
