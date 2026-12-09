package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

type catalogFakeSource struct {
	source.MusicSource
	id           source.SourceID
	capabilities source.Capabilities

	playlist     func(context.Context, source.Ref, source.PageRequest) (*source.PlaylistDetail, error)
	search       func(context.Context, source.SearchRequest) (source.SearchResult, error)
	suggest      func(context.Context, string) (source.SearchSuggestions, error)
	artistEvents func(context.Context, source.ArtistEventsRequest) (source.EventPage, error)
	charts       func(context.Context) ([]source.Chart, error)
	recommend    func(context.Context, source.RecommendRequest) (*source.Recommendation, error)
	getStream    func(context.Context, source.StreamRequest) (*source.StreamInfo, error)
	playlistAt   source.PageRequest
}

func (f *catalogFakeSource) ID() source.SourceID { return f.id }
func (f *catalogFakeSource) DisplayName() string { return string(f.id) }
func (f *catalogFakeSource) Capabilities() source.Capabilities {
	return f.capabilities
}

func (f *catalogFakeSource) GetPlaylist(ctx context.Context, ref source.Ref, page source.PageRequest) (*source.PlaylistDetail, error) {
	f.playlistAt = page
	if f.playlist == nil {
		return nil, catalogFakeUnsupported("Playlist")
	}
	return f.playlist(ctx, ref, page)
}

func (f *catalogFakeSource) Search(ctx context.Context, req source.SearchRequest) (source.SearchResult, error) {
	if f.search == nil {
		return source.SearchResult{}, catalogFakeUnsupported("Search")
	}
	return f.search(ctx, req)
}

func (f *catalogFakeSource) SearchSuggest(ctx context.Context, query string) (source.SearchSuggestions, error) {
	if f.suggest == nil {
		return source.SearchSuggestions{}, catalogFakeUnsupported("SearchSuggest")
	}
	return f.suggest(ctx, query)
}

func (f *catalogFakeSource) GetArtistEvents(ctx context.Context, req source.ArtistEventsRequest) (source.EventPage, error) {
	if f.artistEvents == nil {
		return source.EventPage{}, catalogFakeUnsupported("GetArtistEvents")
	}
	return f.artistEvents(ctx, req)
}

func (f *catalogFakeSource) GetCharts(ctx context.Context) ([]source.Chart, error) {
	if f.charts == nil {
		return nil, catalogFakeUnsupported("Charts")
	}
	return f.charts(ctx)
}

func (f *catalogFakeSource) GetRecommend(ctx context.Context, req source.RecommendRequest) (*source.Recommendation, error) {
	if f.recommend == nil {
		return nil, catalogFakeUnsupported("GetRecommend")
	}
	return f.recommend(ctx, req)
}

func (f *catalogFakeSource) GetStreamURL(ctx context.Context, req source.StreamRequest) (*source.StreamInfo, error) {
	if f.getStream == nil {
		return nil, catalogFakeUnsupported("GetStreamURL")
	}
	return f.getStream(ctx, req)
}

func catalogFakeUnsupported(op string) error {
	return &source.SourceError{Source: source.SourceLocal, Op: op, Code: source.CodeUnsupported}
}

type catalogFakeFactory struct {
	src *catalogFakeSource
}

func (f catalogFakeFactory) Info() source.SourceInfo {
	return source.SourceInfo{ID: f.src.id, DisplayName: string(f.src.id), Capabilities: f.src.capabilities}
}

func (f catalogFakeFactory) Open(context.Context, source.SourceConfig) (source.MusicSource, error) {
	return f.src, nil
}

func useCatalogRegistry(t *testing.T, registry source.Registry) {
	t.Helper()
	old := catalogService
	catalogService = registryCatalog{registry: func() source.Registry { return registry }}
	t.Cleanup(func() { catalogService = old })
}

func registerCatalogFake(t *testing.T, registry source.Registry, fake *catalogFakeSource) {
	t.Helper()
	if err := registry.Register(catalogFakeFactory{src: fake}); err != nil {
		t.Fatal(err)
	}
}

// With NetEase active the facade still calls the old NetEase functions, not a
// registered source with the same id.
func TestCatalogNetEaseKeepsLegacyPath(t *testing.T) {
	fake := &catalogFakeSource{id: source.SourceNetEase, capabilities: source.Capabilities{Features: source.CapPlaylist}}
	fakeCalled := false
	fake.playlist = func(context.Context, source.Ref, source.PageRequest) (*source.PlaylistDetail, error) {
		fakeCalled = true
		return &source.PlaylistDetail{}, nil
	}
	registry := source.NewRegistry()
	registerCatalogFake(t, registry, fake)
	useCatalogRegistry(t, registry)

	old := playlistDetail
	defer func() { playlistDetail = old }()
	var asked int64
	playlistDetail = func(id int64) (*netease.Playlist, error) {
		asked = id
		return &netease.Playlist{ID: id, Name: "legacy"}, nil
	}

	playlist, err := catalogService.Playlist(context.Background(), catalogRef(42))
	if err != nil || playlist == nil || playlist.ID != 42 || playlist.Name != "legacy" || asked != 42 {
		t.Fatalf("playlist %+v, asked %d, error %v", playlist, asked, err)
	}
	if fakeCalled {
		t.Fatal("the facade used the adapter instead of the NetEase path")
	}
	if got := catalogRef(42).Source; got != source.SourceNetEase {
		t.Fatalf("catalogRef named source %q", got)
	}
}

// Switching the active source makes both the facade and new refs use it.
func TestCatalogFollowsActiveSource(t *testing.T) {
	fake := &catalogFakeSource{id: source.SourceLocal, capabilities: source.Capabilities{Features: source.CapPlaylist}}
	var got source.Ref
	fake.playlist = func(_ context.Context, ref source.Ref, _ source.PageRequest) (*source.PlaylistDetail, error) {
		got = ref
		return &source.PlaylistDetail{
			Playlist: source.Playlist{Ref: ref, Title: "Local", TrackCount: 1},
			Tracks: source.TrackPage{Items: []source.Track{{
				Ref:   source.Ref{Source: source.SourceLocal, ID: "9"},
				Title: "Track",
			}}},
		}, nil
	}
	registry := source.NewRegistry()
	registerCatalogFake(t, registry, fake)
	if err := registry.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	useCatalogRegistry(t, registry)

	ref := catalogRef(7)
	if ref.Source != source.SourceLocal {
		t.Fatalf("catalogRef named source %q", ref.Source)
	}
	playlist, err := catalogService.Playlist(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	if got != (source.Ref{Source: source.SourceLocal, ID: "7"}) {
		t.Fatalf("the source was asked for %+v", got)
	}
	if playlist == nil || playlist.ID != 7 || playlist.Name != "Local" || len(playlist.Tracks) != 1 || playlist.Tracks[0].ID != 9 {
		t.Fatalf("playlist %+v", playlist)
	}
	if fake.playlistAt.Limit != 1000 {
		t.Fatalf("the source was asked for limit %d", fake.playlistAt.Limit)
	}
}

// A capability the active source does not declare yields an empty result and
// no error, without calling the source.
func TestCatalogUnsupportedCapabilityIsEmpty(t *testing.T) {
	fake := &catalogFakeSource{id: source.SourceLocal, capabilities: source.Capabilities{Features: source.CapPlaylist}}
	fake.charts = func(context.Context) ([]source.Chart, error) {
		t.Fatal("a source without charts was asked for them")
		return nil, nil
	}
	registry := source.NewRegistry()
	registerCatalogFake(t, registry, fake)
	if err := registry.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	useCatalogRegistry(t, registry)

	charts, err := catalogService.Charts(context.Background())
	if err != nil || len(charts) != 0 {
		t.Fatalf("charts %v, error %v", charts, err)
	}
	res, err := catalogService.Search(context.Background(), "q", source.SearchTracks, 10, 0)
	if err != nil || res.Len() != 0 {
		t.Fatalf("search %+v, error %v", res, err)
	}
}

// A source that declares a capability but answers CodeUnsupported is treated
// like a source without it: empty, no error, and a log line.
func TestCatalogDeclaredCapabilityCanAnswerUnsupported(t *testing.T) {
	fake := &catalogFakeSource{id: source.SourceLocal, capabilities: source.Capabilities{Features: source.CapCharts}}
	fake.charts = func(context.Context) ([]source.Chart, error) {
		return nil, &source.SourceError{Source: source.SourceLocal, Op: "GetCharts", Code: source.CodeUnsupported}
	}
	registry := source.NewRegistry()
	registerCatalogFake(t, registry, fake)
	if err := registry.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	useCatalogRegistry(t, registry)

	charts, err := catalogService.Charts(context.Background())
	if err != nil || len(charts) != 0 {
		t.Fatalf("charts %v, error %v", charts, err)
	}
}

// A ref from another source is rejected before it reaches the active source.
// A non-numeric id reaches the source unchanged, which owns its format and
// reports a recognisable error rather than the facade turning it into 0.
func TestCatalogRejectsForeignAndBadRefs(t *testing.T) {
	fake := &catalogFakeSource{id: source.SourceLocal, capabilities: source.Capabilities{Features: source.CapPlaylist}}
	var reached source.Ref
	fake.playlist = func(_ context.Context, ref source.Ref, _ source.PageRequest) (*source.PlaylistDetail, error) {
		reached = ref
		return nil, &source.SourceError{Source: source.SourceLocal, Op: "GetPlaylist", Code: source.CodeConfig}
	}
	registry := source.NewRegistry()
	registerCatalogFake(t, registry, fake)
	if err := registry.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	useCatalogRegistry(t, registry)

	_, err := catalogService.Playlist(context.Background(), source.Ref{Source: source.SourceNetEase, ID: "7"})
	var sourceErr *source.SourceError
	if !errors.As(err, &sourceErr) || sourceErr.Code != source.CodeUnsupported {
		t.Fatalf("foreign ref error %v", err)
	}
	_, err = catalogService.Playlist(context.Background(), source.Ref{Source: source.SourceLocal, ID: "seven"})
	if !errors.As(err, &sourceErr) || sourceErr.Code != source.CodeConfig {
		t.Fatalf("bad id error %v", err)
	}
	if reached != (source.Ref{Source: source.SourceLocal, ID: "seven"}) {
		t.Fatalf("source saw %+v, want the id unchanged", reached)
	}
}

// A local file ref reaches both the page route and the facade unchanged,
// so a non-numeric source id never becomes NetEase id 0.
func TestLocalFileRefFlowsThroughRouteAndFacade(t *testing.T) {
	asked := make(chan source.Ref, 1)
	fake := &catalogFakeSource{id: source.SourceLocal, capabilities: source.Capabilities{Features: source.CapPlaylist}}
	fake.playlist = func(_ context.Context, ref source.Ref, _ source.PageRequest) (*source.PlaylistDetail, error) {
		asked <- ref
		return &source.PlaylistDetail{Playlist: source.Playlist{Ref: ref, Title: "local"}}, nil
	}
	registry := source.NewRegistry()
	registerCatalogFake(t, registry, fake)
	if err := registry.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	useCatalogRegistry(t, registry)

	a := newTestApp()
	a.open(route{page: pagePlaylist, ref: source.Ref{Source: source.SourceLocal, ID: "file:-42"}})
	if got := wait(t, asked, "the local playlist"); got != (source.Ref{Source: source.SourceLocal, ID: "file:-42"}) {
		t.Fatalf("facade saw %+v", got)
	}
}

// A local file's compatibility id is the library id after file:, not zero.
func TestLocalFileRefKeepsItsLibraryID(t *testing.T) {
	ids := &catalogIDs{}
	tracks := catalogTracksFromSource(ids, []source.Track{{Ref: source.Ref{Source: source.SourceLocal, ID: "file:-7"}, Title: "local"}})
	if ids.err != nil || len(tracks) != 1 || tracks[0].ID != -7 {
		t.Fatalf("tracks %+v, error %v", tracks, ids.err)
	}
}

// Playback follows the track's own source, not the active catalogue source.
func TestPlayerUsesTrackSourceNotActiveSource(t *testing.T) {
	asked := make(chan source.StreamRequest, 4)
	neteaseFake := &catalogFakeSource{id: source.SourceNetEase, capabilities: source.Capabilities{Features: source.CapStreamURL}}
	neteaseFake.getStream = func(_ context.Context, req source.StreamRequest) (*source.StreamInfo, error) {
		asked <- req
		return nil, errors.New("offline")
	}
	localFake := &catalogFakeSource{id: source.SourceLocal, capabilities: source.Capabilities{Features: source.CapStreamURL}}
	localFake.getStream = func(context.Context, source.StreamRequest) (*source.StreamInfo, error) {
		t.Error("a NetEase track asked the active local source")
		return nil, errors.New("wrong source")
	}
	registry := source.NewRegistry()
	registerCatalogFake(t, registry, neteaseFake)
	registerCatalogFake(t, registry, localFake)
	if err := registry.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(registry)
	defer source.SetDefaultRegistry(old)

	a := newTestApp()
	a.pl.ResolveLyrics = func(context.Context, netease.Track) (lyricsource.Result, error) {
		return lyricsource.Result{}, nil
	}
	a.pl.PlayQueue([]netease.Track{{ID: 7, Name: "Track"}}, 0)
	select {
	case req := <-asked:
		if req.Track.Source != source.SourceNetEase || req.Track.ID != "7" {
			t.Fatalf("the source was asked for %+v", req.Track)
		}
	case <-time.After(time.Second):
		t.Fatal("the track's source was not asked for a stream")
	}
}

// Suggestions and artist events use the source's dedicated methods instead of
// falling back to a plain search or returning empty pages.
func TestCatalogUsesSourceSuggestAndEvents(t *testing.T) {
	fake := &catalogFakeSource{
		id:           source.SourceLocal,
		capabilities: source.Capabilities{Features: source.CapSearchSuggest | source.CapArtistEvents},
	}
	fake.search = func(context.Context, source.SearchRequest) (source.SearchResult, error) {
		t.Fatal("suggestions fell back to a plain search")
		return source.SearchResult{}, nil
	}
	var askedQuery string
	fake.suggest = func(_ context.Context, query string) (source.SearchSuggestions, error) {
		askedQuery = query
		return source.SearchSuggestions{
			Tracks: []source.Track{{Ref: source.Ref{Source: source.SourceLocal, ID: "1"}, Title: "Suggested"}},
			Order:  []source.SearchKind{source.SearchTracks},
		}, nil
	}
	var askedEvents source.ArtistEventsRequest
	fake.artistEvents = func(_ context.Context, req source.ArtistEventsRequest) (source.EventPage, error) {
		askedEvents = req
		return source.EventPage{
			Items: []source.Event{{
				Ref:     source.Ref{Source: source.SourceLocal, ID: "3"},
				Message: "posted",
			}},
			Page: source.PageInfo{NextCursor: "1699999999000", HasMore: true},
		}, nil
	}
	registry := source.NewRegistry()
	registerCatalogFake(t, registry, fake)
	if err := registry.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	useCatalogRegistry(t, registry)

	suggestions, err := catalogService.SearchSuggest(context.Background(), "迷跡")
	if err != nil {
		t.Fatal(err)
	}
	if askedQuery != "迷跡" || len(suggestions.Songs) != 1 || suggestions.Songs[0].ID != 1 ||
		len(suggestions.Order) != 1 || suggestions.Order[0] != "songs" {
		t.Fatalf("query %q, suggestions %+v", askedQuery, suggestions)
	}

	events, last, more, err := catalogService.ArtistEvents(context.Background(),
		source.Ref{Source: source.SourceLocal, ID: "9"}, 20, -1)
	if err != nil {
		t.Fatal(err)
	}
	if askedEvents.Account.ID != "9" || askedEvents.Page.Limit != 20 || askedEvents.Page.Cursor != "-1" {
		t.Fatalf("asked %+v", askedEvents)
	}
	if len(events) != 1 || events[0].ID != 3 || events[0].Content.Msg != "posted" || last != 1699999999000 || !more {
		t.Fatalf("events %+v, last %d, more %v", events, last, more)
	}
}
