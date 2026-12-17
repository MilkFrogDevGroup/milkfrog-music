package app

import (
	"os"
	"path/filepath"
	"testing"

	"milkfrog-music/internal/source"
)

// The chosen order survives a restart, which a renamed JSON field would break.
func TestSourceOrderSetting(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.SourceOrder = "youtube"
	a.settings.save()
	b := newTestApp()
	b.settings = loadSettingsFile(a.settings.path)
	if b.settings.SourceOrder != "youtube" {
		t.Fatalf("the order did not persist: %q", b.settings.SourceOrder)
	}
}

// Moving fallback providers preserves the pinned native source and the new relative order after restart.
func TestMovePlaybackSourcePersists(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.SourceOrder = "youtube"
	reg, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		t.Fatal(err)
	}
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	defer source.SetDefaultRegistry(old)
	a.reorderMusicSource(1, 0)
	a.setMusicSourceEnabled(source.SourceYouTube, false)
	got := loadSettingsFile(a.settings.path)
	if got.SourceOrder != "kuwo,youtube,netease,local,qqmusic,bilibili" {
		t.Fatalf("saved %q", got.SourceOrder)
	}
	if _, err := newActiveSourceRegistry(&got); err != nil {
		t.Fatal(err)
	}
	if got.YouTube || a.pl.SourceOrder() != "kuwo,netease,local,qqmusic,bilibili" || !a.pl.Unlock() {
		t.Fatal("disabled provider remained in the playback order")
	}
}

// Upgrading drops the global gate without re-enabling providers explicitly disabled in older settings.
func TestMusicSourceMigration(t *testing.T) {
	a := newTestApp()
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"unlock":false,"bilibiliOff":true,"youtube":false,"activeSource":"bilibili"}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.settings = loadSettingsFile(path)
	reg, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		t.Fatal(err)
	}
	old := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	defer source.SetDefaultRegistry(old)
	a.configurePlaybackCredentials()
	if !a.pl.Unlock() || a.pl.PlaybackEnabled(source.SourceBilibili) || a.pl.PlaybackEnabled(source.SourceYouTube) || reg.ActiveID() == source.SourceBilibili {
		t.Fatalf("bad migrated policy: %s, active %s", a.pl.SourceOrder(), reg.ActiveID())
	}
	a.setMusicSourceEnabled(source.SourceBilibili, true)
	saved := loadSettingsFile(path)
	restored, err := newActiveSourceRegistry(&saved)
	if err != nil {
		t.Fatal(err)
	}
	source.SetDefaultRegistry(restored)
	a.settings = saved
	a.configurePlaybackCredentials()
	if !a.pl.PlaybackEnabled(source.SourceBilibili) || a.pl.PlaybackEnabled(source.SourceYouTube) {
		t.Fatalf("provider selection lost on restart: %s", a.pl.SourceOrder())
	}
}
