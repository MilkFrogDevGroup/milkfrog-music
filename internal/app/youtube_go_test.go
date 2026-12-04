package app

import (
	"path/filepath"
	"testing"

	"milkfrog-music/internal/unlock"
)

// The built-in engine is off until the listener turns it on, and the choice
// survives a restart.
func TestBuiltInEngineSetting(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	if a.settings.YouTubeGo {
		t.Fatal("the built-in engine is on by default")
	}
	a.settings.YouTubeGo = true
	a.settings.save()
	b := newTestApp()
	b.settings = loadSettingsFile(a.settings.path)
	if !b.settings.YouTubeGo {
		t.Fatal("the built-in engine did not persist")
	}
}

// With the built-in engine on, the phone is not asked to install tools it
// does not use.
func TestBuiltInEngineSkipsToolNotice(t *testing.T) {
	asPhone(t)
	fakeSourceTools(t, func() unlock.ToolPaths {
		return unlock.ToolPaths{YtDlp: "detected-yt"}
	})
	a := phoneApp()
	a.settings.Unlock = true
	a.settings.YouTube = true
	a.settings.YouTubeGo = true
	a.settings.YouTubeNoticeSeen = false
	a.offerYouTubeNotice()
	if a.sourceTools.networkOpen {
		t.Fatal("the built-in engine still offered to set up tools")
	}
}
