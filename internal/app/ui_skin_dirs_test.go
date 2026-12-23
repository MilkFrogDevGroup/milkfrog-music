package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"milkfrog-music/internal/skin"
)

// Adding an extra skin folder loads its skins now, saves the folder, and
// removing it makes a selected skin from there fall back without relaunching.
func TestExtraSkinDirectoryLoadsSavesAndRemoves(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Cleanup(func() { skin.ReplaceExternal(nil) })

	a := newTestApp()
	a.settings.path = filepath.Join(home, "settings.json")
	extra := filepath.Join(home, "my-skins")
	writeExternalSkin(t, extra, "extra-test", glassSkin)

	a.addSkinDirectory(extra)
	if got := skin.Lookup("extra-test"); got.ID != "extra-test" || !skin.IsExternal("extra-test") {
		t.Fatalf("Lookup(extra-test) = %q, external=%v", got.ID, skin.IsExternal("extra-test"))
	}
	if len(a.settings.SkinDirs) != 1 || a.settings.SkinDirs[0] != extra {
		t.Fatalf("SkinDirs = %v, want [%s]", a.settings.SkinDirs, extra)
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		SkinDirs []string `json:"skinDirs"`
	}
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.SkinDirs) != 1 || saved.SkinDirs[0] != extra {
		t.Fatalf("saved skinDirs = %v, want [%s]", saved.SkinDirs, extra)
	}

	a.settings.DesktopTheme = "extra-test"
	if got := a.skinOf().ID; got != "extra-test" {
		t.Fatalf("selected skin = %q, want extra-test", got)
	}
	a.pressSetting("skin-dir-remove:0")
	if len(a.settings.SkinDirs) != 0 {
		t.Fatalf("SkinDirs after remove = %v, want empty", a.settings.SkinDirs)
	}
	if got := a.skinOf().ID; got == "extra-test" || !skin.IsBuiltin(got) {
		t.Fatalf("fell back to %q, want a built-in skin", got)
	}
}

// Listing the default folder again, a duplicate, or a tilde form of an
// already added folder does not create another row.
func TestExtraSkinDirectoryIgnoresDefaultAndDuplicates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Cleanup(func() { skin.ReplaceExternal(nil) })
	a := newTestApp()
	a.settings.path = filepath.Join(home, "settings.json")
	def, err := skinsDir()
	if err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(home, "skins-extra")
	a.addSkinDirectory(def)
	a.addSkinDirectory("  " + extra + string(os.PathSeparator) + " ")
	a.addSkinDirectory(extra)
	if len(a.settings.SkinDirs) != 1 || a.settings.SkinDirs[0] != extra {
		t.Fatalf("SkinDirs = %v, want [%s]", a.settings.SkinDirs, extra)
	}
}

// The saved setting normalizes paths and drops the default folder.
func TestLoadSettingsNormalizesExtraSkinDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	def := filepath.Join(home, ".config", "milkfrog-music", "skin")
	path := filepath.Join(home, "settings.json")
	b, err := json.Marshal(map[string]any{
		"skinDirs": []string{" " + def + " ", "~/one/", "~/one", "", filepath.Join(home, "two")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFile(path)
	want := []string{filepath.Join(home, "one"), filepath.Join(home, "two")}
	if len(s.SkinDirs) != len(want) || s.SkinDirs[0] != want[0] || s.SkinDirs[1] != want[1] {
		t.Fatalf("SkinDirs = %v, want %v", s.SkinDirs, want)
	}
}
