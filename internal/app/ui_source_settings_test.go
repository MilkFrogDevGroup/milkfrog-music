package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

// The settings rows switch a source off, refuse the last one, and move it in
// the saved order.
func TestMusicSourceSettingsInteractions(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	reg, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.SetSourceEnabled(context.Background(), source.SourceBilibili, false); err != nil {
		t.Fatal(err)
	}
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	t.Cleanup(func() { source.SetDefaultRegistry(old) })
	a.settingsSection = settingsSources
	tt := ui.NewTester(a.settingsView, 760, 720)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	if err := tt.Click("启用QQ 音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("启用本地音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := reg.EnabledSources(); len(got) != 1 || got[0].ID != source.SourceNetEase {
		t.Fatalf("enabled after switching local off=%+v", got)
	}
	if last, ok := tt.Access("启用网易云音乐"); !ok || !last.Disabled {
		t.Fatal("the last enabled source's switch is not disabled")
	}
	// Dragging previews a move without persisting it until release.
	src, ok := tt.Find("拖动调整网易云音乐优先级")
	if !ok {
		t.Fatal("missing handle")
	}
	dst, ok := tt.Find("音乐源本地音乐")
	if !ok {
		t.Fatal("missing target")
	}
	x, y, end := src.X+src.W/2, src.Y+src.H/2, dst.Y+dst.H-3
	for _, cancel := range []bool{true, false} {
		tt.Press(x, y)
		tt.Move(x+9, y)
		tt.Move(x, end)
		tt.Frame()
		tt.Advance(160 * time.Millisecond)
		tt.Frame()
		if dir := os.Getenv("NM_FRAMES"); dir != "" && cancel {
			savePrivateFrame(t, tt, dir, "music-drag")
		}
		if reg.OrderedSources()[0].ID != source.SourceNetEase || a.settings.SourceOrder != "" {
			t.Fatal("persisted an uncommitted move")
		}
		if cancel {
			tt.Key(0, ui.KeyEscape)
		}
		tt.Release(x, end)
		tt.Frame()
		if cancel && reg.OrderedSources()[0].ID != source.SourceNetEase {
			t.Fatal("canceled move changed order")
		}
	}
	ordered := reg.OrderedSources()
	if len(ordered) != 4 || ordered[0].ID != source.SourceLocal || ordered[1].ID != source.SourceNetEase {
		t.Fatalf("order after moving NetEase down=%+v", ordered)
	}
	if err := tt.Click("启用酷我音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pl.PlaybackEnabled(source.SourceKuwo) || a.pl.SourceOrder() != "netease,youtube" {
		t.Fatalf("enabled providers=%q", a.pl.SourceOrder())
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Sources) != 4 || saved.Sources[2] != (sourceSetting{ID: "qqmusic", Enabled: false}) || saved.Sources[3] != (sourceSetting{ID: "bilibili", Enabled: false}) || saved.Sources[0] != (sourceSetting{ID: "local", Enabled: false}) || saved.Sources[1] != (sourceSetting{ID: "netease", Enabled: true}) {
		t.Fatalf("saved sources after interactions=%+v", saved.Sources)
	}
}

// A source's settings are a page of their own, opened from its row and not
// listed among the settings' sections.
func TestSourceSettingsPages(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	reg, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		t.Fatal(err)
	}
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	t.Cleanup(func() { source.SetDefaultRegistry(old) })
	for _, s := range a.settingsSections() {
		if s.id == settingsLocal {
			t.Fatalf("section %q is still listed", s.title)
		}
	}
	if got := a.settingsSectionFor(settingsLocal); got.title != "本地音乐" {
		t.Fatalf("local page is titled %q", got.title)
	}
	a.settingsSection = settingsSources
	a.pressSetting("source-config:local")
	if a.settingsSection != settingsLocal {
		t.Fatalf("配置 opened section %d", a.settingsSection)
	}
	has := func(id int64, group string) bool {
		for _, g := range a.settingsBody(id, false).Groups {
			if g.Title == group {
				return true
			}
		}
		return false
	}
	if !has(settingsLocal, "扫描目录") {
		t.Fatal("the local page has no folders")
	}
	if !has(settingsAccount, "账号") {
		t.Fatal("the account page has no account")
	}
}

// Renaming a folder opens a box and keeps what it is given, for the chosen
// folders and the system's own.
func TestMusicDirectoryRename(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.MusicDirs = []MusicDir{{Path: "/music/one"}}
	oldRoot := musicRoot
	root := t.TempDir()
	musicRoot = func() string { return root }
	t.Cleanup(func() { musicRoot = oldRoot })
	reg, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		t.Fatal(err)
	}
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	t.Cleanup(func() { source.SetDefaultRegistry(old) })
	a.settingsSection = settingsLocal
	tt := ui.NewTester(a.settingsView, 760, 720)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.dirNaming.open {
		t.Fatal("the naming box did not open")
	}
	a.openDirName(0)
	a.dirNaming.name = "我的收藏"
	a.submitDirName()
	if got := a.settings.MusicDirs[0].Name; got != "我的收藏" {
		t.Fatalf("named %q", got)
	}
	a.openDirName(-1)
	a.dirNaming.name = "本机音乐"
	a.submitDirName()
	if a.settings.MusicDefaultName != "本机音乐" {
		t.Fatalf("system folder named %q", a.settings.MusicDefaultName)
	}
	if got := a.musicDirName(musicRoot()); got != "本机音乐" {
		t.Fatalf("the tree shows the system folder as %q", got)
	}
}

// On a phone the grip moves a private library past a stream-only source and persists both orders.
func TestPhoneMusicSourceDrag(t *testing.T) {
	asPhone(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	lib := subsonic.Config{ID: subsonic.NewID(), Name: "NAS"}
	a.settings.Private = []subsonic.Config{lib}
	a.settings.SourceOrder = "netease,kuwo,local,qqmusic," + string(lib.ID) + ",bilibili,youtube"
	reg, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		t.Fatal(err)
	}
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	defer source.SetDefaultRegistry(old)
	a.route = route{page: pageSettings, section: settingsSources}
	tt := ui.NewTester(a.settingsPage, 360, 780)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		savePrivateFrame(t, tt, dir, "music-phone")
	}
	src, ok := tt.Find("拖动调整NAS优先级")
	if !ok {
		t.Fatal("missing private library grip")
	}
	dst, ok := tt.Find("音乐源酷我音乐")
	if !ok {
		t.Fatal("missing streaming provider")
	}
	x, y, end := src.X+src.W/2, src.Y+src.H/2, dst.Y+6
	tt.FingerDown(x, y)
	tt.FingerMove(x, y-12)
	tt.FingerMove(x, end)
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		savePrivateFrame(t, tt, dir, "music-phone-drag")
	}
	tt.FingerUp(x, end)
	tt.Frame()
	saved := loadSettingsFile(a.settings.path)
	if saved.SourceOrder != "netease,"+string(lib.ID)+",kuwo,local,qqmusic,bilibili,youtube" || reg.OrderedSources()[1].ID != lib.ID {
		t.Fatalf("bad private source move: %q", saved.SourceOrder)
	}
	a.setMusicSourceEnabled(lib.ID, false)
	if a.pl.PlaybackEnabled(lib.ID) || a.pl.SourceOrder() != "netease,kuwo,local,qqmusic,bilibili,youtube" {
		t.Fatal("disabled library still used")
	}
}
