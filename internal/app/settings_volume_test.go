package app

import (
	"os"
	"path/filepath"
	"testing"
)

// A settings file still holding the volume older releases defaulted to plays
// at full, once: a volume the listener sets afterwards stays, even 0.8 again.
func TestVolumeMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write(`{"volume":0.8}`)
	if got := loadSettingsFile(path).Volume; got != 1 {
		t.Fatalf("the old default became %v, want 1", got)
	}

	// The launch that moved it saved the mark with it, so the next launch
	// reads a volume nobody has to move again.
	migrated := loadSettingsFile(path)
	if !migrated.VolumeMigrated || migrated.Volume != 1 {
		t.Fatalf("the migrated file holds volume %v, migrated %v, want 1 and true", migrated.Volume, migrated.VolumeMigrated)
	}

	// A listener who sets 0.8 back keeps it: the mark has been made.
	write(`{"volume":0.8,"volumeMigrated":true}`)
	if got := loadSettingsFile(path).Volume; got != 0.8 {
		t.Fatalf("a volume the listener set became %v, want 0.8", got)
	}

	// Any other volume was always a choice and does not move.
	for _, body := range []string{`{"volume":0.6}`, `{"volume":0}`, `{}`} {
		write(body)
		want := defaultSettings().Volume
		switch body {
		case `{"volume":0.6}`:
			want = 0.6
		case `{"volume":0}`:
			want = 0
		}
		if got := loadSettingsFile(path).Volume; got != want {
			t.Fatalf("%s became %v, want %v", body, got, want)
		}
	}
}
