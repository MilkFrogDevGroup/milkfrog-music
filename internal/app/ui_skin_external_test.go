package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

const glassSkin = `name = "Glass"
[light]
background = "#f4f6fa"
sidebar = "#e6ebf2"
foreground = "#1c2430"
accent = "#2f6fd6"
[dark]
background = "#10141a"
sidebar = "#1a2028"
foreground = "#e8e8e8"
accent = "#7fb4ff"
[window]
background-opacity = 0.6
sidebar-opacity = 0.4
`

const solidSkin = `name = "Glass"
[light]
background = "#f4f6fa"
sidebar = "#e6ebf2"
foreground = "#1c2430"
accent = "#2f6fd6"
[dark]
background = "#10141a"
sidebar = "#1a2028"
foreground = "#e8e8e8"
accent = "#7fb4ff"
`

func writeExternalSkin(t *testing.T, dir, id, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id+".toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A skin file is offered beside the built-in skins, can be selected, and
// when its file goes away (or stops parsing) the app falls back to native.
func TestExternalSkinsSwapAndFallBack(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { skin.ReplaceExternal(nil) })
	writeExternalSkin(t, dir, "glass", glassSkin)

	a := newTestApp()
	a.loadExternalSkins(dir)
	if got := skin.Lookup("glass"); got.ID != "glass" || got.Name != "Glass" || !skin.IsExternal("glass") {
		t.Fatalf("Lookup(glass) = %q %q, external=%v", got.ID, got.Name, skin.IsExternal("glass"))
	}
	found := false
	for _, s := range skin.All() {
		if s.ID == "glass" {
			found = true
		}
	}
	if !found {
		t.Fatalf("All() does not offer the external skin")
	}

	a.settings.DesktopTheme = "glass"
	if got := a.skinOf().ID; got != "glass" {
		t.Fatalf("skinOf = %q, want glass", got)
	}

	// The file is rewritten into something the loader refuses: the skin is
	// gone from the offer and the chosen id reads as native, without a panic
	// or a need to touch the setting.
	writeExternalSkin(t, dir, "glass", "name = \"Broken\"\n")
	a.loadExternalSkins(dir)
	if skin.IsExternal("glass") {
		t.Fatalf("broken skin is still offered")
	}
	if got := a.skinOf().ID; got != skin.Native {
		t.Fatalf("skinOf after removing the chosen file = %q, want native", got)
	}

	// Fixed again: the same chosen id picks it up once it parses.
	writeExternalSkin(t, dir, "glass", strings.Replace(glassSkin, `"Glass"`, `"Glass 2"`, 1))
	a.loadExternalSkins(dir)
	if got := a.skinOf(); got.ID != "glass" || got.Name != "Glass 2" {
		t.Fatalf("skinOf after fixing the file = %q %q", got.ID, got.Name)
	}
}

// Opaque phone windows keep even a translucent palette opaque; desktop
// windows carry an alpha channel from startup.
func TestTranslucentSurfacesFollowTheWindowAlpha(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { skin.ReplaceExternal(nil) })
	writeExternalSkin(t, dir, "glass", glassSkin)

	oldPhone := phone
	phone = false
	t.Cleanup(func() { phone = oldPhone })

	a := newTestApp()
	a.loadExternalSkins(dir)
	a.settings.DesktopTheme = "glass"
	dark := ui.DarkTheme()

	a.windowAlpha = false
	if tok := a.tokensFor(nil, dark); tok.BG.A != 255 || tok.Sidebar.A != 255 {
		t.Fatalf("opaque window drew translucent surfaces: BG alpha %d, Sidebar alpha %d", tok.BG.A, tok.Sidebar.A)
	}

	if !desktopWindowsCarryAlpha() {
		t.Fatalf("desktop windows were not made with an alpha channel")
	}
	a.windowAlpha = desktopWindowsCarryAlpha()
	tok := a.tokensFor(nil, dark)
	if tok.BG.A != 153 || tok.Sidebar.A != 102 {
		t.Fatalf("desktop window: BG alpha %d (want 153), Sidebar alpha %d (want 102)", tok.BG.A, tok.Sidebar.A)
	}
	if tok.Sheet.A != 255 || tok.Text.A != 255 {
		t.Fatalf("panels or text became translucent: sheet %d, text %d", tok.Sheet.A, tok.Text.A)
	}
	if tok.Roles.Surface != tok.BG || tok.Roles.SurfaceVariant != tok.Sidebar {
		t.Fatalf("roles out of step with the translucent palette")
	}

	// Each appearance gets its own palette from the skin, with the alpha kept.
	glass := skin.Lookup("glass")
	light := *ui.LightTheme()
	gotLight := a.paintTheme(nil, &light)
	if light.Dark || gotLight.Dark || gotLight.BG != glass.Light.BG || gotLight.BG.A != 153 {
		t.Fatalf("painted light: theme dark=%v, tokens dark=%v, BG=%v, want %v with alpha 153", light.Dark, gotLight.Dark, gotLight.BG, glass.Light.BG)
	}

	darkTheme := *ui.DarkTheme()
	gotDark := a.paintTheme(nil, &darkTheme)
	if !darkTheme.Dark || !gotDark.Dark || gotDark.BG != glass.Dark.BG || gotDark.BG.A != 153 {
		t.Fatalf("painted dark: theme dark=%v, tokens dark=%v, BG=%v, want %v with alpha 153", darkTheme.Dark, gotDark.Dark, gotDark.BG, glass.Dark.BG)
	}
	if gotLight.BG == gotDark.BG {
		t.Fatalf("light and dark appearances got the same palette")
	}
}

// A translucent skin written or switched in after startup becomes translucent
// immediately on desktop, because the window already has an alpha channel.
func TestExternalSkinBecomesTranslucentWithoutRelaunch(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { skin.ReplaceExternal(nil) })
	oldPhone := phone
	phone = false
	t.Cleanup(func() { phone = oldPhone })

	writeExternalSkin(t, dir, "glass", solidSkin)
	a := newTestApp()
	a.windowAlpha = desktopWindowsCarryAlpha()
	a.loadExternalSkins(dir)
	a.settings.DesktopTheme = "glass"
	dark := ui.DarkTheme()
	if tok := a.tokensFor(nil, dark); tok.BG.A != 255 || tok.Sidebar.A != 255 {
		t.Fatalf("solid skin at startup: BG alpha %d, Sidebar alpha %d", tok.BG.A, tok.Sidebar.A)
	}

	writeExternalSkin(t, dir, "glass", glassSkin)
	a.loadExternalSkins(dir)
	tok := a.tokensFor(nil, dark)
	if tok.BG.A != 153 || tok.Sidebar.A != 102 || tok.Sheet.A != 255 {
		t.Fatalf("rewritten skin: BG alpha %d, Sidebar alpha %d, Sheet alpha %d", tok.BG.A, tok.Sidebar.A, tok.Sheet.A)
	}
}

// External skins live under ~/.config/milkfrog-music/skin on every desktop
// platform, named after the slug rather than the display name.
func TestSkinsDirUsesConfigSlugPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	got, err := skinsDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".config", "milkfrog-music", "skin")
	if got != want {
		t.Fatalf("skinsDir = %q, want %q", got, want)
	}
}
