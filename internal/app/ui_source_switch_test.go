package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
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

// Source pages follow the capabilities a source declares, rather than a
// hard-coded list of pages that NetEase may or may not implement today.
func TestSourcePagesFollowCapabilities(t *testing.T) {
	_, reg := sourceSwitchTestApp(t)
	pages := []struct {
		page       pageKind
		capability source.CapabilitySet
	}{
		{pageHome, source.CapRecommend},
		{pageDaily, source.CapDailyRecommend},
		{pageCharts, source.CapCharts},
		{pageFM, source.CapRadio},
		{pagePodcasts, source.CapPodcast},
		{pageMine, source.CapPlaylist},
		{pageLocal, source.CapLocalFiles},
	}
	for _, id := range []source.SourceID{source.SourceNetEase, source.SourceLocal} {
		for _, p := range pages {
			want := sourceFeatures(id)&p.capability != 0
			if got := sourceSupportsPage(id, route{page: p.page}); got != want {
				t.Errorf("%s page %v support=%v, capability %x declared=%v", id, p.page, got, p.capability, want)
			}
		}
	}
	for _, page := range []pageKind{pageRecent, pageSearch, pageSettings} {
		if !sourceSupportsPage(source.SourceLocal, route{page: page}) {
			t.Errorf("local does not support shared page %v", page)
		}
		if !sourceSupportsPage(source.SourceNetEase, route{page: page}) {
			t.Errorf("NetEase does not support shared page %v", page)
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

// The NetEase account row belongs to NetEase: switching to local hides it,
// and switching back brings it out again.
func TestAccountRowFollowsSource(t *testing.T) {
	a, _ := sourceSwitchTestApp(t)
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	a.route = route{page: pageHome}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "小明"); !ok {
		t.Fatal("NetEase's account row is missing while NetEase is active")
	}
	if err := tt.Click("本地音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "小明"); ok {
		t.Fatal("NetEase's account row stayed after switching to local")
	}
	if err := tt.Click("网易云音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "小明"); !ok {
		t.Fatal("NetEase's account row did not return with NetEase")
	}
}

// The phone's personal tab carries the same source tiles, drops the old local
// row, and keeps NetEase's account row only while NetEase is active.
func TestPhoneMineSourceSwitcher(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	a.route, a.tab = route{page: pageMine}, 2
	tt := phoneFrame(a)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "本地音乐"); !ok {
		t.Fatal("the phone's personal tab has no local source tile")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "本地歌曲"); ok {
		t.Fatal("the old local row is still on the phone's personal tab")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "小明"); !ok {
		t.Fatal("NetEase's account row is missing before switching")
	}
	if err := tt.Click("本地音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := reg.ActiveID(); got != source.SourceLocal {
		t.Fatalf("active source=%q, want local", got)
	}
	if a.route.page != pageLocal {
		t.Fatalf("switching from the unsupported personal page opened %v, want local", a.route.page)
	}
	a.open(route{page: pageMine})
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "本地音乐"); !ok {
		t.Fatal("the source tile disappeared from the personal tab")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "小明"); ok {
		t.Fatal("NetEase's account row stayed on local's personal tab")
	}
	if err := tt.Click("网易云音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "小明"); !ok {
		t.Fatal("NetEase's account row did not return on the personal tab")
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
