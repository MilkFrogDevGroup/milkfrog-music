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
	// The order moves from the source list itself.
	if err := tt.Click("降低网易云音乐优先级"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	ordered := reg.OrderedSources()
	if len(ordered) != 4 || ordered[0].ID != source.SourceLocal || ordered[1].ID != source.SourceNetEase {
		t.Fatalf("order after moving NetEase down=%+v", ordered)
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
