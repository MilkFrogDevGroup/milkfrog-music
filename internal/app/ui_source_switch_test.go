package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
)

// The sidebar shows the enabled sources as pills in the saved order, checks
// the active one, and a click switches source and leaves a NetEase-only page
// for the new source's first page.
func TestSourcePillsSwitchAndFallBack(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	if err := reg.MoveSource(context.Background(), 1, 0); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageDaily}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	local, ok := tt.AccessByRole(ui.RoleButton, "本地音乐")
	if !ok {
		t.Fatal("the local source's pill is not in the sidebar")
	}
	netease, ok := tt.AccessByRole(ui.RoleButton, "网易云音乐")
	if !ok {
		t.Fatal("the NetEase source's pill is not in the sidebar")
	}
	if local.Bounds.X >= netease.Bounds.X {
		t.Fatalf("pills are not in the saved order: local x=%v, NetEase x=%v", local.Bounds.X, netease.Bounds.X)
	}
	if !netease.Checked || local.Checked {
		t.Fatalf("checked before switching: NetEase=%v, local=%v", netease.Checked, local.Checked)
	}

	if err := tt.Click("本地音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if got := reg.ActiveID(); got != source.SourceLocal {
		t.Fatalf("active source=%q, want %q", got, source.SourceLocal)
	}
	if c, ok := catalogService.(interface{ ActiveSourceID() source.SourceID }); !ok || c.ActiveSourceID() != source.SourceLocal {
		t.Fatal("the catalog still names the old source")
	}
	if a.route.page != pageLocal {
		t.Fatalf("page after switching to local=%v, want local", a.route.page)
	}
	local, ok = tt.AccessByRole(ui.RoleButton, "本地音乐")
	netease, ok = tt.AccessByRole(ui.RoleButton, "网易云音乐")
	if !ok || !local.Checked || netease.Checked {
		t.Fatalf("checked after switching: local=%v, NetEase=%v", local.Checked, netease.Checked)
	}

	a.show(route{page: pageRecent})
	tt.Frame()
	if err := tt.Click("本地音乐"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageLocal {
		t.Fatalf("clicking the active local pill opened %v, want local", a.route.page)
	}
}

// Source pages follow the capabilities a source declares: NetEase keeps its
// catalogue pages, while local keeps only the pages it can fill.
func TestSourcePagesFollowCapabilities(t *testing.T) {
	_, reg := sourceSwitchTestApp(t)
	neteasePages := []pageKind{pageHome, pageDaily, pageCharts, pageMine}
	for _, page := range neteasePages {
		if !sourceSupportsPage(source.SourceNetEase, route{page: page}) {
			t.Errorf("NetEase does not support page %v", page)
		}
		if sourceSupportsPage(source.SourceLocal, route{page: page}) {
			t.Errorf("local supports NetEase-only page %v", page)
		}
	}
	for _, page := range []pageKind{pageFM, pagePodcasts} {
		if sourceSupportsPage(source.SourceNetEase, route{page: page}) {
			t.Errorf("NetEase supports unimplemented page %v", page)
		}
	}
	if !sourceSupportsPage(source.SourceLocal, route{page: pageLocal}) {
		t.Error("local does not support its own page")
	}
	if sourceSupportsPage(source.SourceNetEase, route{page: pageLocal}) {
		t.Error("NetEase supports the local page")
	}
	for _, page := range []pageKind{pageRecent, pageSearch, pageSettings} {
		if !sourceSupportsPage(source.SourceLocal, route{page: page}) {
			t.Errorf("local does not support shared page %v", page)
		}
	}

	if err := reg.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	if got := sourceDefaultPage(source.SourceLocal); got.page != pageLocal {
		t.Fatalf("local default page=%v, want local", got.page)
	}
}

// A source switched off in settings has no pill and leaves no fixed local
// entry behind.
func TestSourcePillsOmitDisabledSource(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	if err := reg.SetSourceEnabled(context.Background(), source.SourceLocal, false); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageDaily}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "本地音乐"); ok {
		t.Fatal("a disabled source still shows a pill")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "本地歌曲"); ok {
		t.Fatal("the old fixed local entry is still in the sidebar")
	}
}

// Turning the active source off in settings moves the app to the source it
// activates, and a NetEase-only page does not stay open over local music.
func TestDisablingActiveSourceLeavesItsPage(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	a.route = route{page: pageDaily}
	a.setMusicSourceEnabled(source.SourceNetEase, false)
	if got := reg.ActiveID(); got != source.SourceLocal {
		t.Fatalf("active source=%q, want local", got)
	}
	if a.route.page != pageLocal {
		t.Fatalf("page after disabling NetEase=%v, want local", a.route.page)
	}
}

func sourceSwitchTestApp(t *testing.T) (*app, source.Registry) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	reg, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		t.Fatal(err)
	}
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	t.Cleanup(func() { source.SetDefaultRegistry(old) })
	return a, reg
}
