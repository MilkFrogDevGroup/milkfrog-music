package app

import (
	"testing"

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

// Switching the search provider keeps the browsing source and restores the selected provider after opening a category.
func TestSearchOverviewSourceAndBack(t *testing.T) {
	a, _, local := aggregateSearchApp(t)
	r := route{page: pageSearch, query: "milk"}
	lr := r
	lr.searchSource = source.SourceLocal
	for _, v := range []route{r, lr} {
		v.kind = catalogSearchSongs
		a.searches[v] = &searchData{res: catalogSearchResult{Songs: []catalogTrack{{ID: -7, Name: "milk"}}}, page: paged{loaded: true}}
	}
	a.open(r)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	label := "搜索源 " + local.DisplayName()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != lr || source.DefaultRegistry().ActiveID() != source.SourceNetEase {
		t.Fatal(a.route)
	}
	if err := tt.Click("查看全部单曲"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.kind != catalogSearchSongs || a.route.searchSource != local.id {
		t.Fatal(a.route)
	}
	a.nav().back(a)
	if a.route != lr {
		t.Fatal(a.route)
	}
}

// Tapping source tabs on a phone switches results in both directions while preserving the browsing source.
func TestSearchOverviewPhoneSourceTabs(t *testing.T) {
	asPhone(t)
	a, netease, local := aggregateSearchApp(t)
	r := route{page: pageSearch, query: "milk"}
	for _, id := range []source.SourceID{"", local.id} {
		part := r
		part.kind = catalogSearchSongs
		part.searchSource = id
		a.searches[part] = &searchData{res: catalogSearchResult{Songs: []catalogTrack{{Name: "milk", ID: 3}}}, page: paged{loaded: true}}
	}
	a.open(r)
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("搜索源 " + local.DisplayName()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.searchSource != local.id || source.DefaultRegistry().ActiveID() != source.SourceNetEase {
		t.Fatal(a.route)
	}
	if err := tt.Click("搜索源 " + netease.DisplayName()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != r || source.DefaultRegistry().ActiveID() != netease.id {
		t.Fatal(a.route)
	}
}

// Opening a QQ artist from a NetEase search window used to switch the whole app and discard its search history.
func TestSearchForeignArtistBack(t *testing.T) {
	a, _, _ := aggregateSearchApp(t)
	r := route{page: pageSearch, query: "MyGO!!!!!", kind: catalogSearchArtists, searchSource: source.SourceQQMusic}
	ref := source.Ref{Source: source.SourceQQMusic, ID: "42"}
	ar := catalogArtistProfile{Artist: catalogArtist{ID: qqPageKey(42), Name: r.query}}
	a.searches[r] = &searchData{res: catalogSearchResult{Artists: []catalogArtistProfile{ar}}, page: paged{loaded: true}}
	a.artists[ref] = &artistData{profile: &ar}
	a.open(r)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click(ar.Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.ref != ref || source.DefaultRegistry().ActiveID() != source.SourceNetEase {
		t.Fatalf("opened %+v with active %v", a.route, source.DefaultRegistry().ActiveID())
	}
	a.back()
	if a.route != r {
		t.Fatal(a.route)
	}
}
