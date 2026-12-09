package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
)

// aggregateSearchApp installs NetEase and local fakes in source order.
func aggregateSearchApp(t *testing.T) (*app, *catalogFakeSource, *catalogFakeSource) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	netease := &catalogFakeSource{id: source.SourceNetEase, capabilities: source.Capabilities{Features: source.CapSearchTracks}}
	local := &catalogFakeSource{id: source.SourceLocal, capabilities: source.Capabilities{Features: source.CapSearchTracks}}
	reg := source.NewRegistry()
	registerCatalogFake(t, reg, netease)
	registerCatalogFake(t, reg, local)
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	t.Cleanup(func() { source.SetDefaultRegistry(old) })
	return a, netease, local
}

// A search asks every enabled source that declares the chosen kind, in their
// saved order, rather than only the active source.
func TestAggregateSearchQueriesEveryEnabledSource(t *testing.T) {
	a, netease, local := aggregateSearchApp(t)
	type asked struct {
		source source.SourceID
		req    source.SearchRequest
	}
	requests := make(chan asked, 2)
	netease.search = func(_ context.Context, req source.SearchRequest) (source.SearchResult, error) {
		requests <- asked{source.SourceNetEase, req}
		return source.SearchResult{}, nil
	}
	local.search = func(_ context.Context, req source.SearchRequest) (source.SearchResult, error) {
		requests <- asked{source.SourceLocal, req}
		return source.SearchResult{}, nil
	}

	r := route{page: pageSearch, query: "milk", kind: catalogSearchSongs}
	a.loadSearch(r, false)
	d := a.searches[r]
	if d == nil || !d.grouped || len(d.groups) != 2 || d.groups[0].info.ID != source.SourceNetEase || d.groups[1].info.ID != source.SourceLocal {
		t.Fatalf("groups=%+v", d)
	}
	seen := map[source.SourceID]bool{}
	for range 2 {
		select {
		case got := <-requests:
			seen[got.source] = true
			if got.req.Query != "milk" || got.req.Kind != source.SearchTracks || got.req.Page.Limit != source.DefaultAggregateSearchLimit {
				t.Errorf("%q asked for %+v", got.source, got.req)
			}
		case <-time.After(time.Second):
			t.Fatal("not every enabled source was searched")
		}
	}
	if !seen[source.SourceNetEase] || !seen[source.SourceLocal] {
		t.Fatalf("asked sources=%v", seen)
	}
}

// One source failing leaves its block unavailable while the other source's
// results stay loaded, and the page stops loading once both settle.
func TestAggregateSearchGroupsKeepSourceFailuresLocal(t *testing.T) {
	_, netease, local := aggregateSearchApp(t)
	d := &searchData{grouped: true, page: paged{loading: true}, groups: []*searchGroup{
		{info: source.SourceInfo{ID: netease.id, DisplayName: "网易云音乐"}, loading: true},
		{info: source.SourceInfo{ID: local.id, DisplayName: "本地音乐"}, loading: true},
	}}
	d.applyAggregateGroup(source.AggregateSearchGroup{Source: netease.id, Result: source.SearchResult{Tracks: []source.Track{{
		Ref: source.Ref{Source: netease.id, ID: "42"}, Title: "云上歌曲", Availability: source.Availability{Playable: true},
	}}}})
	if len(d.groups[0].tracks) != 1 || d.groups[0].err != "" || !d.groups[1].loading || !d.page.loading {
		t.Fatalf("after first group: %+v", d.groups)
	}
	d.applyAggregateGroup(source.AggregateSearchGroup{Source: local.id, Err: errors.New("offline")})
	if d.groups[1].err != "暂时不可用" || d.groups[1].loading || d.page.loading || !d.page.loaded {
		t.Fatalf("after failure: %+v, page=%+v", d.groups, d.page)
	}
}

// A song from the local group plays with its local id even while NetEase is
// the active catalogue source.
func TestAggregateSearchLocalSongPlays(t *testing.T) {
	a, netease, local := aggregateSearchApp(t)
	a.route = route{page: pageSearch, query: "milk", kind: catalogSearchSongs}
	d := &searchData{grouped: true, page: paged{loaded: true}, groups: []*searchGroup{
		{info: source.SourceInfo{ID: netease.id, DisplayName: "网易云音乐"}},
		{info: source.SourceInfo{ID: local.id, DisplayName: "本地音乐"}},
	}}
	d.applyAggregateGroup(source.AggregateSearchGroup{Source: netease.id, Result: source.SearchResult{Tracks: []source.Track{{
		Ref: source.Ref{Source: netease.id, ID: "42"}, Title: "云上歌曲", Availability: source.Availability{Playable: true},
	}}}})
	d.applyAggregateGroup(source.AggregateSearchGroup{Source: local.id, Result: source.SearchResult{Tracks: []source.Track{{
		Ref: source.Ref{Source: local.id, ID: "file:-7"}, Title: "本地歌曲", Availability: source.Availability{Playable: true},
	}}}})
	a.searches[a.route] = d

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("本地歌曲"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != -7 || cur.Name != "本地歌曲" {
		t.Fatalf("playing %+v", cur)
	}
}
