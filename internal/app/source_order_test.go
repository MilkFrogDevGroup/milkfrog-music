package app

import (
	"path/filepath"
	"testing"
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
