package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"milkfrog-music/internal/source"
)

// The chosen source order, enabled set and active source all survive a restart.
func TestMusicSourceSettingsPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := defaultSettings()
	s.path = path
	reg, err := newActiveSourceRegistry(&s)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := reg.MoveSource(ctx, 1, 0); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetSourceEnabled(ctx, source.SourceNetEase, false); err != nil {
		t.Fatal(err)
	}
	if got := reg.ActiveID(); got != source.SourceLocal {
		t.Fatalf("active source after disabling NetEase=%q, want %q", got, source.SourceLocal)
	}
	restored := loadSettingsFile(path)
	if len(restored.Sources) != 4 || restored.Sources[2] != (sourceSetting{ID: "qqmusic", Enabled: true}) || restored.Sources[3] != (sourceSetting{ID: "bilibili", Enabled: true}) || restored.Sources[0] != (sourceSetting{ID: "local", Enabled: true}) || restored.Sources[1] != (sourceSetting{ID: "netease", Enabled: false}) {
		t.Fatalf("saved sources=%+v", restored.Sources)
	}
	again, err := newActiveSourceRegistry(&restored)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.ActiveID(); got != source.SourceLocal {
		t.Fatalf("reloaded active source=%q, want %q", got, source.SourceLocal)
	}
	enabled := again.EnabledSources()
	if len(enabled) != 3 || enabled[1].ID != source.SourceQQMusic || enabled[0].ID != source.SourceLocal || enabled[2].ID != source.SourceBilibili {
		t.Fatalf("reloaded enabled sources=%+v", enabled)
	}
}

// An old settings file with only activeSource keeps that source and gains the
// default order with every source enabled.
func TestMusicSourceSettingsUpgradeFromActiveOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"activeSource":"local"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFile(path)
	reg, err := newActiveSourceRegistry(&s)
	if err != nil {
		t.Fatal(err)
	}
	if got := reg.ActiveID(); got != source.SourceLocal {
		t.Fatalf("active source=%q, want %q", got, source.SourceLocal)
	}
	ordered := reg.OrderedSources()
	if len(ordered) != 4 || ordered[2].ID != source.SourceQQMusic || ordered[3].ID != source.SourceBilibili || ordered[0].ID != source.SourceNetEase || ordered[1].ID != source.SourceLocal {
		t.Fatalf("ordered sources=%+v", ordered)
	}
	if got := len(reg.EnabledSources()); got != 4 {
		t.Fatalf("enabled sources=%d, want 4", got)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Sources) != 4 || saved.Sources[2].ID != "qqmusic" || saved.Sources[3].ID != "bilibili" || saved.Sources[0].ID != "netease" || saved.Sources[1].ID != "local" {
		t.Fatalf("upgraded sources=%+v", saved.Sources)
	}
}

// A save failure leaves the in-memory order, enabled set and active source as
// they were, so the view does not show a change that did not reach disk.
func TestMusicSourceSettingsSaveFailureRollsBack(t *testing.T) {
	s := defaultSettings()
	s.path = t.TempDir()
	reg, err := newActiveSourceRegistry(&s)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := reg.MoveSource(ctx, 0, 1); err == nil {
		t.Fatal("moving a source saved into a directory")
	}
	ordered := reg.OrderedSources()
	if len(ordered) != 4 || ordered[2].ID != source.SourceQQMusic || ordered[3].ID != source.SourceBilibili || ordered[0].ID != source.SourceNetEase || ordered[1].ID != source.SourceLocal {
		t.Fatalf("order after failed save=%+v", ordered)
	}
	if err := reg.SetSourceEnabled(ctx, source.SourceNetEase, false); err == nil {
		t.Fatal("disabling the active source saved into a directory")
	}
	if got := reg.ActiveID(); got != source.SourceNetEase {
		t.Fatalf("active after failed save=%q, want %q", got, source.SourceNetEase)
	}
	if got := len(reg.EnabledSources()); got != 4 {
		t.Fatalf("enabled after failed save=%d, want 3", got)
	}
}
