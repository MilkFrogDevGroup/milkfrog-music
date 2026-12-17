package app

import (
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// A vertical pan on the local page stays a scroll: it neither shows the
// source strip nor is taken from the list.
func TestPhoneSourceDrawerLocalScroll(t *testing.T) {
	asPhone(t)
	a, reg := sourceDrawerTestApp(t)
	if err := reg.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageLocal}
	tt := phoneFrame(a)
	tt.Frame()

	tt.FingerDown(200, 620)
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	for i := 1; i <= 5; i++ {
		tt.FingerMove(200, 620-float32(i)*44)
		tt.Frame()
		tt.Advance(20 * time.Millisecond)
	}
	tt.FingerUp(200, 400)
	tt.Advance(time.Second)
	tt.Frame()

	if a.sourceDrawer.shown {
		t.Fatal("a vertical pan on the local page showed the source strip")
	}
	if a.pageScroll.Y <= 0 {
		t.Fatalf("the vertical pan did not scroll the local page: y=%v", a.pageScroll.Y)
	}
}

// A right swipe on the local page opens the source strip, so local music can
// return to NetEase.
func TestPhoneSourceDrawerLocalSwipe(t *testing.T) {
	asPhone(t)
	a, reg := sourceDrawerTestApp(t)
	if err := reg.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	a.profile = nil
	a.route = route{page: pageLocal}
	tt := phoneFrame(a)
	tt.Frame()
	openPhoneSourceDrawer(t, a, tt)

	local, ok := tt.AccessByRole(ui.RoleRadio, "本地音乐")
	if !ok || !local.Checked {
		t.Fatalf("local row missing or unchecked: present=%v checked=%v", ok, local.Checked)
	}
	netease, ok := tt.AccessByRole(ui.RoleRadio, "网易云音乐")
	if !ok || netease.Checked {
		t.Fatalf("NetEase row missing or checked: present=%v checked=%v", ok, netease.Checked)
	}
	if err := tt.Click("网易云音乐"); err != nil {
		t.Fatal(err)
	}
	if got := reg.ActiveID(); got != source.SourceLocal {
		t.Fatalf("the source switched to %q before the strip left", got)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if got := reg.ActiveID(); got != source.SourceNetEase {
		t.Fatalf("active source=%q, want NetEase", got)
	}
	if a.phoneSourceWipe.source != source.SourceNetEase {
		t.Fatal("drawer did not start the destination beam")
	}
	if a.login.open || a.providerLogin != nil {
		t.Fatal("source switch opened a login dialog")
	}
	if a.route.page != pageHome {
		t.Fatalf("switching back to NetEase opened %v, want home", a.route.page)
	}
}

// A detail page keeps the swipe for itself: it is not a top-level page, so
// the source strip does not open there.
func TestPhoneSourceDrawerDetailSwipe(t *testing.T) {
	asPhone(t)
	a, _ := sourceDrawerTestApp(t)
	a.route = route{page: pageAlbum, ref: catalogRef(8)}
	tt := phoneFrame(a)
	tt.Frame()

	tt.FingerDown(160, 400)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.FingerMove(240, 400)
	tt.Frame()
	tt.FingerUp(240, 400)
	tt.Advance(350 * time.Millisecond)
	tt.Frame()

	if a.sourceDrawer.shown {
		t.Fatal("an album page opened the source strip")
	}
}

// With one source there is nothing to choose: neither the home nor the local
// page responds to the source swipe.
func TestPhoneSourceDrawerOnlyWithChoice(t *testing.T) {
	asPhone(t)
	a, reg := sourceDrawerTestApp(t)
	if err := reg.SetSourceEnabled(context.Background(), source.SourceQQMusic, false); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetSourceEnabled(context.Background(), source.SourceLocal, false); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetSourceEnabled(context.Background(), source.SourceBilibili, false); err != nil {
		t.Fatal(err)
	}
	tt := phoneFrame(a)
	for _, page := range []pageKind{pageHome, pageLocal} {
		a.route = route{page: page}
		tt.Frame()
		tt.FingerDown(160, 400)
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
		tt.FingerMove(240, 400)
		tt.Frame()
		tt.FingerUp(240, 400)
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
		if a.sourceDrawer.shown {
			t.Fatalf("the source strip opened on %v with only one source", page)
		}
	}
}

// With NM_FRAMES set, record the same home before and after opening the source bookmark.
func TestPhoneSourceBookmarkFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	asPhone(t)
	a, _ := sourceDrawerTestApp(t)
	tt := phoneFrame(a)
	tt.Frame()
	save := func(name string) {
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
	save("source-home")
	openPhoneSourceDrawer(t, a, tt)
	tt.Advance(time.Second)
	save("source-bookmark")
	if err := tt.Click("哔哩哔哩"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	save("source-beam")
}

// A settled bookmark stays open until the next gesture pushes it back, without changing source.
func TestPhoneSourceBookmarkPushBack(t *testing.T) {
	asPhone(t)
	a, reg := sourceDrawerTestApp(t)
	tt := phoneFrame(a)
	tt.Frame()
	openPhoneSourceDrawer(t, a, tt)
	tt.Advance(time.Second)
	if !a.sourceDrawer.shown || reg.ActiveID() != source.SourceNetEase {
		t.Fatal("bookmark did not wait for choice")
	}
	tt.FingerDown(290, 400)
	tt.Frame()
	for i := 1; i <= 5; i++ {
		tt.Advance(24 * time.Millisecond)
		tt.FingerMove(290-float32(i)*28, 400)
		tt.Frame()
	}
	if !a.sourceDrawer.gesture || a.sourceDrawer.offset >= 0 {
		t.Fatalf("bookmark did not follow finger: %+v", a.sourceDrawer)
	}
	tt.FingerUp(150, 400)
	tt.Advance(time.Second)
	tt.Frame()
	if a.sourceDrawer.shown || reg.ActiveID() != source.SourceNetEase {
		t.Fatal("pushing bookmark back must dismiss without switching source")
	}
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

type sourceDrawerMusicFile struct {
	Location string
	Filename string
}

type sourceDrawerMusicEntry struct {
	Hidden bool
	File   sourceDrawerMusicFile
	Track  netease.Track
}

func sourceDrawerTestApp(t *testing.T) (*app, source.Registry) {
	t.Helper()
	a := phoneApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	reg, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		t.Fatal(err)
	}
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	t.Cleanup(func() { source.SetDefaultRegistry(old) })

	root := t.TempDir()
	entries := make([]sourceDrawerMusicEntry, 24)
	for i := range entries {
		entries[i] = sourceDrawerMusicEntry{
			File:  sourceDrawerMusicFile{Location: filepath.Join(root, fmt.Sprintf("%02d.mp3", i))},
			Track: netease.Track{ID: -int64(i + 1), Name: fmt.Sprintf("本地歌曲 %02d", i+1), Duration: 180000},
		}
	}
	data, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "system-music.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	a.music, err = library.OpenMusic(root)
	if err != nil {
		t.Fatal(err)
	}
	return a, reg
}

// A slow destination used to block the phone wipe until all home requests finished.
func TestPhoneSourceWipeRunsWhileHomeLoads(t *testing.T) {
	asPhone(t)
	a, reg := sourceDrawerTestApp(t)
	if err := reg.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}
	tt := phoneFrame(a)
	a.homeLoading = true
	a.phoneSourceWipe = phoneSourceWipeState{source: source.SourceLocal, background: ui.Hex("#111111")}
	tt.Frame()
	if a.phoneSourceWipe.start.IsZero() || !a.homeLoading {
		t.Fatal("source wipe did not start while the destination was loading")
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if a.phoneSourceWipe.source != "" {
		t.Fatal("source wipe did not settle")
	}
}
