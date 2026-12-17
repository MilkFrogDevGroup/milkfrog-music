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
	"milkfrog-music/internal/source/subsonic"
)

// A private library used to push Bilibili onto a second page instead of keeping all five sources selectable together.
func TestSourceFlagsWithPrivateLibrary(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	cfg := subsonic.Config{ID: subsonic.NewID(), Name: "Navidrome", Server: "navidrome"}
	a.settings.Private = []subsonic.Config{cfg}
	if err := source.ReplacePrivate(reg, cfg.ID, cfg); err != nil {
		t.Fatal(err)
	}
	if err := reg.MoveSource(context.Background(), 4, 1); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key  ui.Key
		want source.SourceID
	}{{0, source.SourceBilibili}, {ui.Key3, source.SourceNetEase}, {ui.Key5, cfg.ID}} {
		a.sourceSwitch = sourceSwitchState{}
		tt := ui.NewTester(a.view, 1180, 780)
		tt.Frame()
		expandSourceSwitcher(t, tt, "网易云音乐")
		if tc.key == 0 {
			tt.Move(590, 690)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			if dir := os.Getenv("NM_FRAMES"); dir != "" {
				savePrivateFrame(t, tt, dir, "five-flags")
			}
			tapSource(t, tt, "哔哩哔哩")
		} else {
			tt.Key(0, tc.key)
			tt.Frame()
		}
		got := reg.ActiveID()
		if tr := a.sourceSwitch.pending; tr != nil {
			got = tr.target
		}
		if got != tc.want || a.sourceSwitch.picker.Open {
			t.Fatalf("selected %q, open=%v, want %q with picker closing", got, a.sourceSwitch.picker.Open, tc.want)
		}
	}
}

// A choice from a detail page must reveal the new home over the old home, never over flags.
func TestSourceFlagsHomeReveal(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	a.route = route{page: pageDaily}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	save := func(name string) {
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "source-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	expandSourceSwitcher(t, tt, "网易云音乐")
	save("flags")
	tapSource(t, tt, "本地音乐")
	tr := a.sourceSwitch.pending
	if tr == nil {
		t.Fatal("missing pending choice")
	}
	// Hold the capture callback until the tester supplies the outgoing frame.
	tr.capturing = true
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if a.sourceSwitch.picker != nil || a.route.page != pageHome || reg.ActiveID() != source.SourceNetEase {
		t.Fatalf("not showing clean original home: page=%v source=%v switch=%+v", a.route.page, reg.ActiveID(), a.sourceSwitch)
	}
	save("before")
	a.finishSourceCapture(tr, ui.NewBitmap(tt.Image()))
	a.homeLoading = true
	tt.Frame()
	if tr.start.IsZero() {
		t.Fatal("the reveal waited for the destination to load")
	}
	tt.Advance(time.Second)
	tt.Frame()
	save("half")
	if tr.home == nil || a.sourceSwitch.pending != tr || reg.ActiveID() != source.SourceLocal || a.route.page != pageLocal {
		t.Fatal("wipe did not keep original home over the live local catalog")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.Key2)
	tt.Advance(time.Second)
	tt.Frame()
	save("after")
	if a.sourceSwitch.busy() || reg.ActiveID() != source.SourceLocal {
		t.Fatal("transition did not release its history or accepted a second choice")
	}
	a.show(route{page: pageRecent})
	tt.Frame()
	expandSourceSwitcher(t, tt, "本地音乐")
	tapSource(t, tt, "本地音乐")
	tt.Advance(time.Second)
	tt.Frame()
	if a.route.page != pageLocal || a.sourceSwitch.busy() {
		t.Fatal("active flag must return home without another reveal")
	}
}

// A choice disabled while the home capture is pending must not take effect.
func TestSourceFlagsCancelStaleChoice(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	expandSourceSwitcher(t, tt, "网易云音乐")
	tapSource(t, tt, "本地音乐")
	tr := a.sourceSwitch.pending
	if tr == nil {
		t.Fatal("missing pending choice")
	}
	// Hold the capture callback until the tester supplies the outgoing frame.
	tr.capturing = true
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if err := reg.SetSourceEnabled(context.Background(), source.SourceLocal, false); err != nil {
		t.Fatal(err)
	}
	a.finishSourceCapture(tr, ui.NewBitmap(tt.Image()))
	if a.sourceSwitch.busy() || reg.ActiveID() != source.SourceNetEase {
		t.Fatal("stale choice changed catalog or blocked input")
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

// Escape dismisses the picker without launching a transition.
func TestSourceSwitcherEscapeCloses(t *testing.T) {
	a, _ := sourceSwitchTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	node, ok := tt.AccessByRole(ui.RoleRadio, "网易云音乐")
	if !ok {
		t.Fatal("the active source is not in the top bar")
	}
	tt.ClickAt(node.Bounds.X+node.Bounds.W/2, node.Bounds.Y+node.Bounds.H/2)
	tt.Advance(time.Second)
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
	tapSource(t, tt, "本地音乐")
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "小明"); ok {
		t.Fatal("NetEase's account row stayed after switching to local")
	}
	expandSourceSwitcher(t, tt, "本地音乐")
	tapSource(t, tt, "网易云音乐")
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "小明"); !ok {
		t.Fatal("NetEase's account row did not return with NetEase")
	}
}

// The home carries no source entry: the Mine page owns the chooser.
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
		t.Fatal("the home offers a source row")
	}
}

// With one source there is nothing to choose, so the Mine page has no
// chooser row.
func TestPhoneMineSourceChooserOnlyWithChoice(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	if err := reg.SetSourceEnabled(context.Background(), source.SourceQQMusic, false); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetSourceEnabled(context.Background(), source.SourceBilibili, false); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetSourceEnabled(context.Background(), source.SourceLocal, false); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageMine}
	tt := phoneFrame(a)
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
	if a.phoneSourceWipe.source != source.SourceLocal {
		t.Fatal("source list did not start the destination beam")
	}
	if !tt.HasText("已切换到「本地音乐」") {
		t.Fatal("switching did not say which source is now playing")
	}
}

// Choosing a source from Mine never starts an unsolicited QR login.
func TestPhoneSourceChooserWithoutLogin(t *testing.T) {
	asPhone(t)
	a, line := sourceSwitchTestApp(t)
	a.route = route{page: pageMine}
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("切换音源"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	row := "网易云音乐，在线音乐，已选中"
	if _, ok := tt.AccessByRole(ui.RoleRadio, row); !ok {
		t.Fatal("the unsigned-in NetEase row is missing")
	}
	if err := tt.Click(row); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := line.ActiveID(); got != source.SourceNetEase || a.login.open {
		t.Fatalf("the unsigned-in row changed the source to %q", got)
	}
}

// tapSource presses a source's tile where it was measured: the sidebar's own
// local entry can show the same words, so the words alone are no target.
func tapSource(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	n, ok := tt.AccessByRole(ui.RoleRadio, name)
	if !ok {
		t.Fatalf("the %q tile is not in the switcher", name)
	}
	tt.ClickAt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
}

func expandSourceSwitcher(t *testing.T, tt *ui.Tester, active string) {
	t.Helper()
	node, ok := tt.AccessByRole(ui.RoleRadio, active)
	if !ok {
		t.Fatalf("the active source %q is not in the top bar", active)
	}
	r := node.Bounds
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(time.Second)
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

// With NM_FRAMES set, saves the phone's Mine chooser in both palettes.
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
		a.route = route{page: pageMine}
		tt := frame(a, theme.dark)
		if err := tt.Click("切换音源"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		save(tt, "phone-source-chooser-"+theme.name)
	}
}
