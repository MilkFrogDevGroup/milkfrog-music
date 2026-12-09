package source

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type searchFakeSource struct {
	MusicSource
	id       SourceID
	name     string
	features CapabilitySet
	search   func(context.Context, SearchRequest) (SearchResult, error)
}

func (s *searchFakeSource) ID() SourceID { return s.id }

func (s *searchFakeSource) DisplayName() string { return s.name }

func (s *searchFakeSource) Capabilities() Capabilities {
	return Capabilities{Features: s.features}
}

func (s *searchFakeSource) Search(ctx context.Context, req SearchRequest) (SearchResult, error) {
	if s.search != nil {
		return s.search(ctx, req)
	}
	return SearchResult{Source: s.id, Query: req.Query, Kind: req.Kind}, nil
}

type searchFakeFactory struct{ src *searchFakeSource }

func (f searchFakeFactory) Info() SourceInfo {
	return SourceInfo{ID: f.src.id, DisplayName: f.src.name, Capabilities: f.src.Capabilities()}
}

func (f searchFakeFactory) Open(context.Context, SourceConfig) (MusicSource, error) {
	return f.src, nil
}

func newSearchRegistry(t *testing.T, prefs []SourcePreference, sources ...*searchFakeSource) Registry {
	t.Helper()
	var opts []RegistryOption
	if prefs != nil {
		opts = append(opts, WithSourcePreferences(NewSourcePreferences(prefs, nil)))
	}
	reg := NewRegistry(opts...)
	for _, src := range sources {
		if err := reg.Register(searchFakeFactory{src: src}); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

func groupBySource(groups []AggregateSearchGroup, id SourceID) *AggregateSearchGroup {
	for i := range groups {
		if groups[i].Source == id {
			return &groups[i]
		}
	}
	return nil
}

// Both sources start before either answers, and groups keep the listener's
// source order rather than completion order.
func TestSearchSourcesConcurrentAndOrdered(t *testing.T) {
	started := make(chan SourceID, 2)
	release := make(chan struct{})
	makeSearch := func(id SourceID) func(context.Context, SearchRequest) (SearchResult, error) {
		return func(context.Context, SearchRequest) (SearchResult, error) {
			started <- id
			<-release
			return SearchResult{Tracks: []Track{{Ref: Ref{Source: id, ID: "1"}}}}, nil
		}
	}
	first := &searchFakeSource{id: "first", name: "First", features: CapSearchTracks, search: makeSearch("first")}
	second := &searchFakeSource{id: "second", name: "Second", features: CapSearchTracks, search: makeSearch("second")}
	reg := newSearchRegistry(t, []SourcePreference{
		{ID: "second", Enabled: true},
		{ID: "first", Enabled: true},
	}, first, second)

	done := make(chan []AggregateSearchGroup, 1)
	go func() {
		done <- SearchSources(context.Background(), reg, AggregateSearchRequest{Query: "q", Kind: SearchTracks})
	}()
	for range 2 {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("sources did not start together")
		}
	}
	close(release)
	groups := <-done
	if len(groups) != 2 || groups[0].Source != "second" || groups[1].Source != "first" {
		t.Fatalf("groups=%+v", groups)
	}
	if len(groups[0].Result.Tracks) != 1 || groups[0].Result.Tracks[0].Ref.Source != "second" {
		t.Fatalf("first group result=%+v", groups[0].Result)
	}
}

// A failing or timed-out source keeps its own error while the healthy source
// still returns its results.
func TestSearchSourcesIsolatesFailures(t *testing.T) {
	good := &searchFakeSource{id: "good", name: "Good", features: CapSearchTracks,
		search: func(context.Context, SearchRequest) (SearchResult, error) {
			return SearchResult{Tracks: []Track{{Ref: Ref{Source: "good", ID: "1"}}}}, nil
		}}
	bad := &searchFakeSource{id: "bad", name: "Bad", features: CapSearchTracks,
		search: func(context.Context, SearchRequest) (SearchResult, error) {
			return SearchResult{}, errors.New("offline")
		}}
	slow := &searchFakeSource{id: "slow", name: "Slow", features: CapSearchTracks,
		search: func(ctx context.Context, _ SearchRequest) (SearchResult, error) {
			<-ctx.Done()
			return SearchResult{}, ctx.Err()
		}}
	reg := newSearchRegistry(t, nil, good, bad, slow)

	groups := SearchSources(context.Background(), reg, AggregateSearchRequest{
		Query: "q", Kind: SearchTracks, PerSourceTimeout: 20 * time.Millisecond,
	})
	if len(groups) != 3 {
		t.Fatalf("groups=%+v", groups)
	}
	if got := groupBySource(groups, "good"); got == nil || got.Err != nil || len(got.Result.Tracks) != 1 {
		t.Fatalf("good group=%+v", got)
	}
	if got := groupBySource(groups, "bad"); got == nil || got.Err == nil {
		t.Fatalf("bad group=%+v", got)
	}
	got := groupBySource(groups, "slow")
	if got == nil || !errors.Is(got.Err, context.DeadlineExceeded) {
		t.Fatalf("slow group=%+v", got)
	}
	var sourceErr *SourceError
	if !errors.As(got.Err, &sourceErr) || sourceErr.Code != CodeTemporary || !sourceErr.Retryable {
		t.Fatalf("slow error=%v", got.Err)
	}
}

// The callback variant reports each group as it finishes while returning the
// same complete, source-ordered slice as SearchSources.
func TestSearchSourcesEachReportsEveryGroup(t *testing.T) {
	good := &searchFakeSource{id: "good", name: "Good", features: CapSearchTracks,
		search: func(context.Context, SearchRequest) (SearchResult, error) {
			return SearchResult{Tracks: []Track{{Ref: Ref{Source: "good", ID: "1"}}}}, nil
		}}
	bad := &searchFakeSource{id: "bad", name: "Bad", features: CapSearchTracks,
		search: func(context.Context, SearchRequest) (SearchResult, error) {
			return SearchResult{}, errors.New("offline")
		}}
	reg := newSearchRegistry(t, []SourcePreference{
		{ID: "good", Enabled: true},
		{ID: "bad", Enabled: true},
	}, good, bad)

	reported := make(chan AggregateSearchGroup, 2)
	groups := SearchSourcesEach(context.Background(), reg, AggregateSearchRequest{Query: "q", Kind: SearchTracks}, func(group AggregateSearchGroup) {
		reported <- group
	})
	if len(groups) != 2 || groups[0].Source != "good" || groups[1].Source != "bad" {
		t.Fatalf("groups=%+v", groups)
	}
	seen := map[SourceID]AggregateSearchGroup{}
	for range 2 {
		group := <-reported
		seen[group.Source] = group
	}
	if len(seen) != 2 || seen["good"].Err != nil || len(seen["good"].Result.Tracks) != 1 || seen["bad"].Err == nil {
		t.Fatalf("reported groups=%+v", seen)
	}
}

// Sources that are disabled or do not declare the requested search kind are
// skipped, not reported as failures.
func TestSearchSourcesSkipsUnsupported(t *testing.T) {
	enabled := &searchFakeSource{id: "enabled", features: CapSearchTracks}
	disabled := &searchFakeSource{id: "disabled", features: CapSearchTracks}
	albumsOnly := &searchFakeSource{id: "albums", features: CapSearchAlbums}
	suggestOnly := &searchFakeSource{id: "suggest", features: CapSearchSuggest}
	reg := newSearchRegistry(t, []SourcePreference{
		{ID: "enabled", Enabled: true},
		{ID: "disabled", Enabled: false},
		{ID: "albums", Enabled: true},
		{ID: "suggest", Enabled: true},
	}, enabled, disabled, albumsOnly, suggestOnly)

	groups := SearchSources(context.Background(), reg, AggregateSearchRequest{Query: "q", Kind: SearchTracks})
	if len(groups) != 1 || groups[0].Source != "enabled" || groups[0].Err != nil {
		t.Fatalf("groups=%+v", groups)
	}

	all := SearchSources(context.Background(), reg, AggregateSearchRequest{Query: "q", Kind: SearchAll})
	if len(all) != 2 || all[0].Source != "enabled" || all[1].Source != "albums" {
		t.Fatalf("SearchAll groups=%+v", all)
	}
}

// Each source is asked for N items and its slices are cut to N even if the
// source ignores the page limit. Zero uses the default of 20.
func TestSearchSourcesTruncatesEachSource(t *testing.T) {
	var asked atomic.Int32
	many := func(ctx context.Context, req SearchRequest) (SearchResult, error) {
		asked.Store(int32(req.Page.Limit))
		n := 25
		if req.Page.Limit == 2 {
			n = 5
		}
		res := SearchResult{}
		for i := range n {
			res.Tracks = append(res.Tracks, Track{Ref: Ref{Source: "many", ID: string(rune('a' + i))}})
			res.Albums = append(res.Albums, Album{Ref: Ref{Source: "many", ID: "a"}})
			res.Artists = append(res.Artists, Artist{Ref: Ref{Source: "many", ID: "a"}})
			res.Playlists = append(res.Playlists, Playlist{Ref: Ref{Source: "many", ID: "a"}})
			res.Users = append(res.Users, User{Ref: Ref{Source: "many", ID: "a"}})
			res.Podcasts = append(res.Podcasts, Podcast{Ref: Ref{Source: "many", ID: "a"}})
		}
		return res, nil
	}
	src := &searchFakeSource{id: "many", features: CapSearchTracks, search: many}
	reg := newSearchRegistry(t, nil, src)

	groups := SearchSources(context.Background(), reg, AggregateSearchRequest{Query: "q", Kind: SearchTracks, Limit: 2})
	if len(groups) != 1 || groups[0].Err != nil {
		t.Fatalf("groups=%+v", groups)
	}
	if asked.Load() != 2 {
		t.Fatalf("source asked for %d items", asked.Load())
	}
	res := groups[0].Result
	if len(res.Tracks) != 2 || len(res.Albums) != 2 || len(res.Artists) != 2 ||
		len(res.Playlists) != 2 || len(res.Users) != 2 || len(res.Podcasts) != 2 {
		t.Fatalf("result not truncated: %+v", res)
	}

	groups = SearchSources(context.Background(), reg, AggregateSearchRequest{Query: "q", Kind: SearchTracks})
	if asked.Load() != DefaultAggregateSearchLimit || len(groups[0].Result.Tracks) != DefaultAggregateSearchLimit {
		t.Fatalf("default limit: asked=%d tracks=%d", asked.Load(), len(groups[0].Result.Tracks))
	}
}

// Cancelling the parent context stops the search and marks unfinished
// sources canceled.
func TestSearchSourcesCancels(t *testing.T) {
	started := make(chan struct{})
	src := &searchFakeSource{id: "slow", features: CapSearchTracks,
		search: func(ctx context.Context, _ SearchRequest) (SearchResult, error) {
			close(started)
			<-ctx.Done()
			return SearchResult{}, ctx.Err()
		}}
	reg := newSearchRegistry(t, nil, src)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan []AggregateSearchGroup, 1)
	go func() {
		done <- SearchSources(ctx, reg, AggregateSearchRequest{Query: "q", Kind: SearchTracks})
	}()
	<-started
	cancel()
	select {
	case groups := <-done:
		if len(groups) != 1 || !errors.Is(groups[0].Err, context.Canceled) {
			t.Fatalf("groups=%+v", groups)
		}
	case <-time.After(time.Second):
		t.Fatal("search did not stop after cancel")
	}
}
