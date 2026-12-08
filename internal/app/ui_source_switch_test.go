package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// The top bar shows the active source alone, expands the others in the saved
// order on hover, and a click switches source and leaves a NetEase-only page
// for the new source's first page.
func TestSourcePillsSwitchAndFallBack(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	if err := reg.MoveSource(context.Background(), 1, 0); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageDaily}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐"); ok {
		t.Fatal("a source other than the active one shows before the switcher opens")
	}
	expandSourceSwitcher(t, tt, "网易云音乐")

	local, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐")
	if !ok {
		t.Fatal("the local source's tile is not in the opened switcher")
	}
	netease, ok := tt.AccessByRole(ui.RoleRadio, "网易云音乐")
	if !ok {
		t.Fatal("the NetEase source's tile is not in the opened switcher")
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
	local, ok = tt.AccessByRole(ui.RoleRadio, "本地音乐")
	netease, ok = tt.AccessByRole(ui.RoleRadio, "网易云音乐")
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
	expandSourceSwitcher(t, tt, "网易云音乐")
	if _, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐"); ok {
		t.Fatal("a disabled source still shows a pill")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "本地歌曲"); ok {
		t.Fatal("the old fixed local entry is still in the sidebar")
	}
}

// Escape closes the opened row and keeps it closed even though focus returns
// to the current source, as hovering that focused tile would otherwise reopen
// it on the next frame.
func TestSourceSwitcherEscapeCloses(t *testing.T) {
	a, _ := sourceSwitchTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	node, ok := tt.AccessByRole(ui.RoleRadio, "网易云音乐")
	if !ok {
		t.Fatal("the active source is not in the top bar")
	}
	tt.ClickAt(node.Bounds.X+node.Bounds.W/2, node.Bounds.Y+node.Bounds.H/2)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐"); !ok {
		t.Fatal("the switcher did not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐"); ok {
		t.Fatal("the switcher reopened after Escape")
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
	expandSourceSwitcher(t, tt, "网易云音乐")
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

// The phone's home carries the current source beside the greeting; tapping
// it opens the sheet, and choosing another source switches and closes it.
func TestPhoneHomeSourceSheet(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "当前音源：网易云音乐，切换音源"); !ok {
		t.Fatal("the current source is not beside the phone's greeting")
	}
	if _, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐，本机文件"); ok {
		t.Fatal("the source sheet shows before it is opened")
	}
	if err := tt.Click("当前音源：网易云音乐，切换音源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !a.sourceSheet {
		t.Fatal("the source sheet did not open")
	}
	if !tt.HasText("选择音源") {
		t.Fatal("the source sheet has no title")
	}
	if _, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐，本机文件"); !ok {
		t.Fatal("the source sheet does not list local music")
	}
	if err := tt.Click("本地音乐，本机文件"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if got := reg.ActiveID(); got != source.SourceLocal {
		t.Fatalf("active source=%q, want local", got)
	}
	if a.route.page != pageLocal {
		t.Fatalf("switching from home opened %v, want local", a.route.page)
	}
	if a.sourceSheet {
		t.Fatal("the source sheet stayed after a switch")
	}
	if !tt.HasText("已切换到「本地音乐」") {
		t.Fatal("switching did not say which source is now playing")
	}
}

// The source mark belongs to home alone, and only when there is another
// source to choose.
func TestPhoneSourceMarkOnlyOnHomeWithChoice(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	a.route = route{page: pagePlaylist, ref: catalogRef(30)}
	tt := phoneFrame(a)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "当前音源：网易云音乐，切换音源"); ok {
		t.Fatal("the source mark is on a page where switching would lose the page")
	}
	a.route = route{page: pageHome}
	if err := reg.SetSourceEnabled(context.Background(), source.SourceLocal, false); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "当前音源：网易云音乐，切换音源"); ok {
		t.Fatal("the source mark shows when there is only one source")
	}
}

// An unsigned-in NetEase row opens the login instead of switching: a source
// that cannot play is not a source the listener can choose.
func TestPhoneSourceSheetSignsIn(t *testing.T) {
	asPhone(t)
	a, line := sourceSwitchTestApp(t)
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("当前音源：网易云音乐，切换音源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	row := "网易云音乐，未登录，已选中"
	if _, ok := tt.AccessByRole(ui.RoleRadio, row); !ok {
		t.Fatal("the unsigned-in NetEase row is missing")
	}
	if err := tt.Click(row); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.login.open {
		t.Fatal("the unsigned-in row did not open the login")
	}
	if got := line.ActiveID(); got != source.SourceNetEase {
		t.Fatalf("the unsigned-in row changed the source to %q", got)
	}
}

// Escape closes the phone's source sheet, leaving the home as it was.
func TestPhoneSourceSheetEscape(t *testing.T) {
	asPhone(t)
	a, _ := sourceSwitchTestApp(t)
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("当前音源：网易云音乐，切换音源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !a.sourceSheet {
		t.Fatal("the source sheet did not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.sourceSheet {
		t.Fatal("Escape did not close the source sheet")
	}
	if !tt.Focused("当前音源：网易云音乐，切换音源") {
		t.Fatal("focus did not return to the source mark")
	}
}

// A tap outside the phone's source sheet closes it without choosing.
func TestPhoneSourceSheetScrimCloses(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("当前音源：网易云音乐，切换音源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.ClickAt(16, 120)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.sourceSheet {
		t.Fatal("a tap outside did not close the source sheet")
	}
	if got := reg.ActiveID(); got != source.SourceNetEase {
		t.Fatalf("a tap outside changed the source to %q", got)
	}
}

// expandSourceSwitcher hovers the active tile long enough for the others to
// settle into view.
func expandSourceSwitcher(t *testing.T, tt *ui.Tester, active string) {
	t.Helper()
	node, ok := tt.AccessByRole(ui.RoleRadio, active)
	if !ok {
		t.Fatalf("the active source %q is not in the top bar", active)
	}
	r := node.Bounds
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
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

// With NM_FRAMES set, saves the phone's source mark and sheet in both
// palettes, plus the single-source home without an entry.
func TestPhoneSourceSheetFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	asPhone(t)
	save := func(tt *ui.Tester, name string) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	frame := func(a *app, dark bool) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			if dark {
				c.SetTheme(ui.DarkTheme())
			} else {
				c.SetTheme(ui.LightTheme())
			}
			a.view(c)
		}, 375, 812)
		tt.SetInsets(59, 0, 34, 0)
		tt.Advance(time.Second)
		tt.Frame()
		return tt
	}
	for _, theme := range []struct{ name, appearance string }{{"light", "light"}, {"dark", "dark"}} {
		a, _ := sourceSwitchTestApp(t)
		a.profile = &netease.Profile{UserID: 9, Nickname: "听歌的人"}
		a.route = route{page: pageHome}
		tt := frame(a, theme.appearance == "dark")
		save(tt, "phone-source-mark-"+theme.name)
		if err := tt.Click("当前音源：网易云音乐，切换音源"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		save(tt, "phone-source-sheet-"+theme.name)
	}
	a, reg := sourceSwitchTestApp(t)
	if err := reg.SetSourceEnabled(context.Background(), source.SourceLocal, false); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageHome}
	save(frame(a, false), "phone-source-mark-single")
}
