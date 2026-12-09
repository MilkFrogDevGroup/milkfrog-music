package app

import (
	"bytes"
	"context"
	"log"
	"path/filepath"
	"strings"
	"testing"

	"milkfrog-music/internal/source"
)

// A source chosen now is the active source after a restart.
func TestActiveSourcePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := defaultSettings()
	s.path = path

	reg, err := newActiveSourceRegistry(&s)
	if err != nil {
		t.Fatal(err)
	}
	if got := reg.ActiveID(); got != source.DefaultActiveSource {
		t.Fatalf("first launch active source = %q, want %q", got, source.DefaultActiveSource)
	}
	if err := reg.SetActive(context.Background(), source.SourceLocal); err != nil {
		t.Fatal(err)
	}

	restored := loadSettingsFile(path)
	if restored.ActiveSource != string(source.SourceLocal) {
		t.Fatalf("saved active source = %q, want %q", restored.ActiveSource, source.SourceLocal)
	}
	again, err := newActiveSourceRegistry(&restored)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.ActiveID(); got != source.SourceLocal {
		t.Fatalf("reloaded active source = %q, want %q", got, source.SourceLocal)
	}
}

// A saved source that is no longer registered falls back to NetEase, with a
// log line naming both sources.
func TestActiveSourceFallsBackWhenUnregistered(t *testing.T) {
	s := defaultSettings()
	s.path = filepath.Join(t.TempDir(), "settings.json")
	s.ActiveSource = "subsonic"
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)

	reg, err := newActiveSourceRegistry(&s)
	if err != nil {
		t.Fatal(err)
	}
	if got := reg.ActiveID(); got != source.DefaultActiveSource {
		t.Fatalf("active source = %q, want fallback %q", got, source.DefaultActiveSource)
	}
	for _, want := range []string{`"subsonic"`, `"netease"`} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("fallback log %q does not name %s", logs.String(), want)
		}
	}
}
