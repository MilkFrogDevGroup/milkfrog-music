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

// The home no longer carries a current-source mark: the strip is only there
// while the listener is swiping or after the swipe has opened it.
func TestPhoneHomeHasNoSourceMark(t *testing.T) {
	asPhone(t)
	a, _ := sourceSwitchTestApp(t)
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "当前音源：网易云音乐，切换音源"); ok {
		t.Fatal("the home still shows the current source")
	}
	if _, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐"); ok {
		t.Fatal("the source strip shows before the listener swipes")
	}
}

// A right swipe in the home's content column pulls the source strip out:
// the strip follows the finger, settles open, and a short, edge or vertical
// swipe never opens it.
func TestPhoneRightSwipeSourceDrawer(t *testing.T) {
	asPhone(t)
	a, _ := sourceSwitchTestApp(t)
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()

	tt.FingerDown(160, 400)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.FingerMove(188, 400)
	tt.Frame()
	if !a.sourceDrawer.shown {
		t.Fatal("the strip did not follow the finger")
	}
	if got, want := a.sourceDrawer.offset, float32(-sourceDrawerWidth+28); abs32(got-want) > .5 {
		t.Fatalf("halfway offset=%v, want %v for 28dp of finger travel", got, want)
	}
	tt.FingerMove(240, 400)
	tt.Frame()
	tt.FingerUp(240, 400)
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if !a.sourceDrawer.open || a.sourceDrawer.offset != 0 {
		t.Fatalf("the strip did not settle open: open=%v offset=%v", a.sourceDrawer.open, a.sourceDrawer.offset)
	}
	local, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐")
	if !ok || local.Checked {
		t.Fatalf("local row missing or checked: present=%v checked=%v", ok, local.Checked)
	}
	netease, ok := tt.AccessByRole(ui.RoleRadio, "网易云音乐")
	if !ok || !netease.Checked {
		t.Fatalf("NetEase row missing or not checked: present=%v checked=%v", ok, netease.Checked)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if a.sourceDrawer.shown {
		t.Fatal("Escape did not close the strip")
	}
	tt.Advance(400 * time.Millisecond)

	tt.FingerDown(160, 400)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.FingerMove(175, 400)
	tt.Frame()
	tt.FingerUp(175, 400)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.sourceDrawer.shown {
		t.Fatal("a swipe under the completion threshold opened the strip")
	}

	tt.FingerDown(20, 400)
	tt.Frame()
	tt.FingerMove(120, 400)
	tt.Frame()
	tt.FingerUp(120, 400)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.sourceDrawer.shown {
		t.Fatal("a swipe from the system's edge opened the strip")
	}

	tt.FingerDown(160, 330)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.FingerMove(175, 400)
	tt.Frame()
	tt.FingerUp(175, 400)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.sourceDrawer.shown {
		t.Fatal("a vertical drag opened the strip")
	}
}

// Choosing a logo puts the strip away first and only then switches, so the
// page reload cannot cut the closing animation short.
func TestPhoneSourceDrawerSwitchesAfterClose(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()
	openPhoneSourceDrawer(t, a, tt)

	if err := tt.Click("本地音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := reg.ActiveID(); got != source.SourceNetEase {
		t.Fatalf("the source switched to %q before the strip left", got)
	}
	if a.sourceDrawer.pending != source.SourceLocal || !a.sourceDrawer.shown {
		t.Fatalf("the strip did not start its exit: pending=%q shown=%v", a.sourceDrawer.pending, a.sourceDrawer.shown)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if got := reg.ActiveID(); got != source.SourceLocal {
		t.Fatalf("active source=%q, want local", got)
	}
	if a.route.page != pageLocal {
		t.Fatalf("switching from home opened %v, want local", a.route.page)
	}
	if a.sourceDrawer.shown {
		t.Fatal("the strip stayed after a switch")
	}
	if !tt.HasText("已切换到「本地音乐」") {
		t.Fatal("switching did not say which source is now playing")
	}
}

// A leftward swipe over an open strip puts it away without choosing.
func TestPhoneSourceDrawerCloseSwipe(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()
	openPhoneSourceDrawer(t, a, tt)

	tt.FingerDown(200, 400)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.FingerMove(160, 400)
	tt.Frame()
	tt.FingerUp(100, 400)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.sourceDrawer.shown {
		t.Fatal("a left swipe did not close the strip")
	}
	if got := reg.ActiveID(); got != source.SourceNetEase {
		t.Fatalf("a closing swipe changed the source to %q", got)
	}

	tt.Advance(400 * time.Millisecond)
	openPhoneSourceDrawer(t, a, tt)
	tt.FingerDown(40, 90)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.FingerMove(4, 90)
	tt.Frame()
	tt.FingerUp(0, 90)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.sourceDrawer.shown {
		t.Fatal("a left swipe from the strip itself did not close it")
	}
}

// With one source there is nothing to choose: the swipe does nothing and
// the Mine page has no chooser row.
func TestPhoneSourceDrawerOnlyWithChoice(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	if err := reg.SetSourceEnabled(context.Background(), source.SourceLocal, false); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()
	tt.FingerDown(160, 400)
	tt.Frame()
	tt.FingerMove(240, 400)
	tt.Frame()
	tt.FingerUp(240, 400)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.sourceDrawer.shown {
		t.Fatal("the strip opened with only one source")
	}
	a.route = route{page: pageMine}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "切换音源"); ok {
		t.Fatal("the Mine page offers a chooser with only one source")
	}
}

// The Mine page's row opens the same sources as a list, and a row switches.
func TestPhoneMineSourceChooser(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	a.route = route{page: pageMine}
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("切换音源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.sourceChooser {
		t.Fatal("the Mine page's chooser did not open")
	}
	if !tt.HasText("选择音源") {
		t.Fatal("the chooser has no title")
	}
	row := "本地音乐，本机文件"
	if _, ok := tt.AccessByRole(ui.RoleRadio, row); !ok {
		t.Fatal("the chooser does not list local music")
	}
	if err := tt.Click(row); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if got := reg.ActiveID(); got != source.SourceLocal {
		t.Fatalf("active source=%q, want local", got)
	}
	if a.route.page != pageLocal {
		t.Fatalf("switching from Mine opened %v, want local", a.route.page)
	}
	if a.sourceChooser {
		t.Fatal("the chooser stayed after a switch")
	}
	if !tt.HasText("已切换到「本地音乐」") {
		t.Fatal("switching did not say which source is now playing")
	}
}

// An unsigned-in NetEase row on the Mine page opens the login instead of
// switching.
func TestPhoneSourceChooserSignsIn(t *testing.T) {
	asPhone(t)
	a, line := sourceSwitchTestApp(t)
	a.route = route{page: pageMine}
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("切换音源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	row := "网易云音乐，未登录，已选中"
	if _, ok := tt.AccessByRole(ui.RoleRadio, row); !ok {
		t.Fatal("the unsigned-in NetEase row is missing")
	}
	if err := tt.Click(row); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := line.ActiveID(); got != source.SourceNetEase {
		t.Fatalf("the unsigned-in row changed the source to %q", got)
	}
}

// A tap outside the open strip closes it without choosing.
func TestPhoneSourceDrawerScrimCloses(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	a.route = route{page: pageHome}
	tt := phoneFrame(a)
	tt.Frame()
	openPhoneSourceDrawer(t, a, tt)
	tt.ClickAt(200, 400)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.sourceDrawer.shown {
		t.Fatal("a tap outside did not close the strip")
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

func openPhoneSourceDrawer(t *testing.T, a *app, tt *ui.Tester) {
	t.Helper()
	tt.FingerDown(160, 400)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.FingerMove(240, 400)
	tt.Frame()
	tt.FingerUp(240, 400)
	tt.Advance(350 * time.Millisecond)
	tt.Frame()
	if !a.sourceDrawer.open {
		t.Fatal("the swipe did not open the source strip")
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

// With NM_FRAMES set, saves the phone's source strip and Mine chooser in
// both palettes.
func TestPhoneSourceSwitchFrames(t *testing.T) {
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
	for _, theme := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		a, _ := sourceSwitchTestApp(t)
		a.profile = &netease.Profile{UserID: 9, Nickname: "听歌的人"}
		a.route = route{page: pageHome}
		tt := frame(a, theme.dark)
		openPhoneSourceDrawer(t, a, tt)
		save(tt, "phone-source-drawer-"+theme.name)
		tt.Key(0, ui.KeyEscape)
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
		a.route = route{page: pageMine}
		tt.Frame()
		if err := tt.Click("切换音源"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		save(tt, "phone-source-chooser-"+theme.name)
	}
}
