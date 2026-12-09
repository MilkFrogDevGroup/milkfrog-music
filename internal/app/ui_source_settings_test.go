package app

import (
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
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	t.Cleanup(func() { source.SetDefaultRegistry(old) })
	a.settingsSection = settingsSources
	tt := ui.NewTester(a.settingsView, 760, 720)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()

	if err := tt.Click("切换：本地音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := reg.EnabledSources(); len(got) != 1 || got[0].ID != source.SourceNetEase {
		t.Fatalf("enabled after switching local off=%+v", got)
	}
	if last, ok := tt.Access("切换：网易云音乐"); !ok || !last.Disabled {
		t.Fatal("the last enabled source's switch is not disabled")
	}
	if err := tt.Click("下移"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	ordered := reg.OrderedSources()
	if len(ordered) != 2 || ordered[0].ID != source.SourceLocal || ordered[1].ID != source.SourceNetEase {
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
	if len(saved.Sources) != 2 || saved.Sources[0] != (sourceSetting{ID: "local", Enabled: false}) || saved.Sources[1] != (sourceSetting{ID: "netease", Enabled: true}) {
		t.Fatalf("saved sources after interactions=%+v", saved.Sources)
	}
}
