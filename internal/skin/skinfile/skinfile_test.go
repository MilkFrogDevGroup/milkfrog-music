package skinfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

const (
	nord = `name = "Nord Dusk"
hint = "冷色黄昏"

[light]
background = "#f5f2e8"
foreground = "#2e3036"
accent = "#4c7a5c"

[dark]
background = "#1f2229"
foreground = "#e6e1d3"
accent = "#9cc7a6"
`
	// splitTail completes a body that has just written the [light] table.
	splitTail = `[light]
background = "#f5f2e8"
foreground = "#2e3036"
accent = "#4c7a5c"
[dark]
background = "#1f2229"
foreground = "#e6e1d3"
accent = "#9cc7a6"
`
)

func writeAt(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func loadBody(t *testing.T, name, body string) skin.Skin {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	writeAt(t, path, body)
	s, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile(%s): %v", name, err)
	}
	return s
}

// A skin with both palettes fills in its name, hint, sidebar, and the control
// colours, answers each appearance with its own colours, and reads clearly
// on the surfaces it names.
func TestBuildNeedsBothPalettesAndFollowsAppearance(t *testing.T) {
	s := loadBody(t, "nord.toml", nord)
	if s.ID != "nord" || s.Name != "Nord Dusk" || s.Hint != "冷色黄昏" {
		t.Fatalf("id/name/hint = %q/%q/%q", s.ID, s.Name, s.Hint)
	}
	if s.Light.Dark || !s.Dark.Dark {
		t.Fatalf("dark flags = %v / %v", s.Light.Dark, s.Dark.Dark)
	}
	if s.Light.BG != ui.Hex("#f5f2e8") || s.Dark.BG != ui.Hex("#1f2229") {
		t.Fatalf("BG light/dark = %v / %v", s.Light.BG, s.Dark.BG)
	}
	if s.Dark.Sidebar != s.Dark.BG || s.Dark.Sheet != s.Dark.BG {
		t.Fatalf("unspecified surfaces = %v / %v, want background %v", s.Dark.Sidebar, s.Dark.Sheet, s.Dark.BG)
	}
	if tok := s.Dark; tok.Radius != 6 || tok.ScrollbarWidth != 6 || tok.FocusRingWidth != 2 {
		t.Fatalf("geometry = radius %v, scrollbar %v, ring %v", tok.Radius, tok.ScrollbarWidth, tok.FocusRingWidth)
	}
	assertLegible(t, s.Light)
	assertLegible(t, s.Dark)
}

// Colours that would read poorly are pushed toward black or white until the
// text floors hold, instead of being drawn as written.
func TestBuildRaisesPoorContrast(t *testing.T) {
	s := loadBody(t, "washed.toml", `[light]
background = "#f7f7f7"
sidebar = "#ededed"
foreground = "#eeeeee"
muted = "#e0e0e0"
accent = "#ffe9a8"
on-accent = "#fff6d8"
[dark]
background = "#141414"
sidebar = "#5a5a5a"
foreground = "#3a3a3a"
accent = "#203040"
`)
	light := s.Light
	if light.Text == ui.Hex("#eeeeee") || light.Muted == ui.Hex("#e0e0e0") || light.OnAccent == ui.Hex("#fff6d8") {
		t.Fatalf("unreadable colours were kept: text %v muted %v on-accent %v", light.Text, light.Muted, light.OnAccent)
	}
	assertLegible(t, light)
	assertLegible(t, s.Dark)
}

// A single palette keeps the light or dark appearance its mode names on
// either system appearance, gets the same derived colours and contrast floors,
// and takes opacity from the window keys like a two-palette skin.
func TestBuildSinglePaletteKeepsItsMode(t *testing.T) {
	single := func(mode, bg, fg, accent string) string {
		return `mode = "` + mode + `"
[colors]
background = "` + bg + `"
foreground = "` + fg + `"
accent = "` + accent + `"
`
	}
	dark := loadBody(t, "omarchy-dark.toml", single(" Dark ", "#101418", "#e8e8e8", "#e0a060")+`[window]
background-opacity = 0.6
sidebar-opacity = 0.35
`)
	if dark.Light.Dark != true || !dark.Dark.Dark {
		t.Fatalf("dark single palette flags = light %v / dark %v", dark.Light.Dark, dark.Dark.Dark)
	}
	wantBG := ui.Hex("#101418")
	wantBG.A = 153
	for label, theme := range map[string]*ui.Theme{"system light": ui.LightTheme(), "system dark": ui.DarkTheme()} {
		got := dark.Tokens(theme)
		if !got.Dark || got.BG != wantBG || got.Sidebar.A != 89 || got.Sheet.A != 255 {
			t.Fatalf("%s: BG %v (want %v), Sidebar alpha %d, Sheet alpha %d", label, got.BG, wantBG, got.Sidebar.A, got.Sheet.A)
		}
		if got.Text.A != 255 || got.Roles.Surface != got.BG || got.Roles.SurfaceVariant != got.Sidebar {
			t.Fatalf("%s: text alpha %d, roles out of step with translucent surfaces", label, got.Text.A)
		}
		assertLegible(t, got)
	}

	light := loadBody(t, "omarchy-light.toml", single("light", "#f4f6fa", "#1c2430", "#2f6fd6"))
	if light.Light.Dark || light.Dark.Dark {
		t.Fatalf("light single palette flags = light %v / dark %v", light.Light.Dark, light.Dark.Dark)
	}
	for label, theme := range map[string]*ui.Theme{"system light": ui.LightTheme(), "system dark": ui.DarkTheme()} {
		got := light.Tokens(theme)
		if got.Dark || got.BG != ui.Hex("#f4f6fa") || got.BG.A != 255 || got.Sidebar.A != 255 {
			t.Fatalf("%s: BG %v, dark flag %v, alphas %d/%d", label, got.BG, got.Dark, got.BG.A, got.Sidebar.A)
		}
		assertLegible(t, got)
	}
}

// Opacity comes only from the window keys; it makes the page and sidebar
// translucent in both palettes and keeps panels opaque.
func TestBuildWindowOpacity(t *testing.T) {
	s := loadBody(t, "glass.toml", `[light]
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
sidebar-opacity = 0.35
`)
	for name, tok := range map[string]skin.Tokens{"light": s.Light, "dark": s.Dark} {
		if tok.BG.A != 153 || tok.Sidebar.A != 89 || tok.Sheet.A != 255 {
			t.Fatalf("%s alphas = BG %d, Sidebar %d, Sheet %d; want 153 / 89 / 255", name, tok.BG.A, tok.Sidebar.A, tok.Sheet.A)
		}
		if tok.Roles.Surface != tok.BG || tok.Roles.SurfaceVariant != tok.Sidebar {
			t.Fatalf("%s roles out of step with translucent surfaces", name)
		}
		if tok.Text.A != 255 || tok.Accent.A != 255 {
			t.Fatalf("%s text or accent became translucent: %v %v", name, tok.Text, tok.Accent)
		}
	}

	follow := loadBody(t, "follow.toml", strings.Replace(splitTail, "[dark]", "[window]\nbackground-opacity = 0.5\n[dark]", 1))
	for name, tok := range map[string]skin.Tokens{"light": follow.Light, "dark": follow.Dark} {
		if tok.Sidebar.A != 128 || tok.Sidebar.A != tok.BG.A {
			t.Fatalf("%s sidebar did not follow background-opacity: sidebar %d, bg %d", name, tok.Sidebar.A, tok.BG.A)
		}
	}

	opaque := loadBody(t, "solid.toml", splitTail+"[window]\nbackground-opacity = 1\n")
	if opaque.Dark.BG.A != 255 || opaque.Light.BG.A != 255 {
		t.Fatalf("opacity 1 became translucent: alphas dark %d light %d", opaque.Dark.BG.A, opaque.Light.BG.A)
	}
}

// A file that breaks a rule is refused with an error naming what to fix.
func TestLoadFileRejectsBadSkins(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"missing-accent.toml", "[light]\nbackground = \"#f5f2e8\"\nforeground = \"#2e3036\"\n" + strings.SplitN(splitTail, "[dark]", 2)[1:][0], "accent"},
		{"bad-hex.toml", strings.Replace(splitTail, "#f5f2e8", "navy", 1), "background"},
		{"alpha-color.toml", strings.Replace(splitTail, "#f5f2e8", "#f5f2e880", 1), "background-opacity"},
		{"missing-light.toml", "name = \"Only\"\n[dark]\nbackground = \"#101418\"\nforeground = \"#e8e8e8\"\naccent = \"#e0a060\"\n", "[light]"},
		{"missing-dark.toml", "name = \"Only\"\n[light]\nbackground = \"#f5f2e8\"\nforeground = \"#2e3036\"\naccent = \"#4c7a5c\"\n", "[dark]"},
		{"single-no-mode.toml", "[colors]\nbackground = \"#101418\"\nforeground = \"#e8e8e8\"\naccent = \"#e0a060\"\n", "mode"},
		{"single-bad-mode.toml", "mode = \"auto\"\n[colors]\nbackground = \"#101418\"\nforeground = \"#e8e8e8\"\naccent = \"#e0a060\"\n", "不认识"},
		{"single-missing-color.toml", "mode = \"dark\"\n[colors]\nbackground = \"#101418\"\nforeground = \"#e8e8e8\"\n", "accent"},
		{"single-with-light.toml", "mode = \"dark\"\n" + nord + "[colors]\nbackground = \"#101418\"\nforeground = \"#e8e8e8\"\naccent = \"#e0a060\"\n", "不能同时"},
		{"colors-and-split.toml", "[colors]\nbackground = \"#101418\"\nforeground = \"#e8e8e8\"\naccent = \"#e0a060\"\n" + splitTail, "不能同时"},
		{"split-with-mode.toml", "mode = \"dark\"\n" + splitTail, "mode"},
		{"too-clear.toml", splitTail + "[window]\nbackground-opacity = 0.1\n", "background-opacity"},
		{"too-solid.toml", splitTail + "[window]\nsidebar-opacity = 1.2\n", "sidebar-opacity"},
		{"no-palette.toml", "name = \"Empty\"\n", "色板"},
		{"unknown-key.toml", "backgrund = \"#000000\"\n" + splitTail, "backgrund"},
		{"native.toml", splitTail, "内置"},
	}
	for _, c := range cases {
		path := filepath.Join(t.TempDir(), c.name)
		writeAt(t, path, c.body)
		s, err := LoadFile(path)
		if err == nil {
			t.Errorf("%s: accepted, got skin %q", c.name, s.ID)
			continue
		}
		if !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), c.name) {
			t.Errorf("%s: error %q does not name the file and %q", c.name, err, c.want)
		}
	}
}

// Loading a directory keeps the good files sorted, skips what is not a skin,
// follows symlinks, and reports broken files without dropping the rest.
func TestLoadDirKeepsGoodFilesAndReportsBadOnes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skins")
	writeAt(t, filepath.Join(dir, "z-last.toml"), strings.Replace(nord, "Nord Dusk", "Last", 1))
	writeAt(t, filepath.Join(dir, "a-first.toml"), strings.Replace(nord, "Nord Dusk", "First", 1))
	writeAt(t, filepath.Join(dir, "m-broken.toml"), "mode = \"dark\"\n[colors]\nbackground = \"#101418\"\n")
	writeAt(t, filepath.Join(dir, "notes.txt"), "not a skin")
	writeAt(t, filepath.Join(dir, ".hidden.toml"), nord)
	writeAt(t, filepath.Join(dir, "folder.toml", "inner.txt"), "not a file")

	target := filepath.Join(t.TempDir(), "real-theme.toml")
	writeAt(t, target, strings.Replace(nord, "Nord Dusk", "Linked", 1))
	if err := os.Symlink(target, filepath.Join(dir, "linked.toml")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	list, problems := LoadDir(dir)
	var ids []string
	for _, s := range list {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, ",") != "a-first,linked,z-last" {
		t.Fatalf("skins = %v, want [a-first linked z-last]", ids)
	}
	if len(problems) != 1 || !strings.Contains(problems[0].Error(), "m-broken.toml") {
		t.Fatalf("problems = %v, want one naming m-broken.toml", problems)
	}
	if list[1].Name != "Linked" {
		t.Fatalf("symlinked skin name = %q, want Linked", list[1].Name)
	}

	// Rewriting the link's target is a new skin on the next load.
	writeAt(t, target, strings.Replace(nord, "Nord Dusk", "Rewritten", 1))
	list, _ = LoadDir(dir)
	if len(list) != 3 || list[1].Name != "Rewritten" {
		t.Fatalf("after target rewrite, list[1].Name = %q", list[1].Name)
	}

	if missing := filepath.Join(t.TempDir(), "absent"); true {
		if list, problems := LoadDir(missing); len(list) != 0 || len(problems) != 0 {
			t.Fatalf("missing dir gave %d skins and %v problems", len(list), problems)
		}
	}
}

// assertLegible checks the contrast floors the skin contract holds every
// palette to.
func assertLegible(t *testing.T, tok skin.Tokens) {
	t.Helper()
	surfaces := map[string]ui.Color{"BG": tok.BG, "Sidebar": tok.Sidebar, "Sheet": tok.Sheet}
	for name, bg := range surfaces {
		if got := contrast(tok.Text, bg); got < 4.5 {
			t.Errorf("Text on %s = %.2f, want >= 4.5", name, got)
		}
		if got := contrast(tok.Muted, bg); got < 3 {
			t.Errorf("Muted on %s = %.2f, want >= 3", name, got)
		}
		if got := contrast(tok.Focus, bg); got < 3 {
			t.Errorf("Focus on %s = %.2f, want >= 3", name, got)
		}
		if got := contrast(tok.Selected, bg); got < 3.5 {
			t.Errorf("Selected on %s = %.2f, want >= 3.5", name, got)
		}
	}
	if got := contrast(tok.OnAccent, tok.Accent); got < 3 {
		t.Errorf("OnAccent on Accent = %.2f, want >= 3", got)
	}
}

func TestBuildWindowBlur(t *testing.T) {
	cases := []struct {
		blur string
		want string
	}{
		{"", ""},
		{"false", ""},
		{"true", skin.WindowBlurAuto},
		{`"none"`, ""},
		{`"off"`, "bad"},
		{`"auto"`, skin.WindowBlurAuto},
		{`"window"`, "window"},
		{`"sidebar"`, "sidebar"},
		{`"under-window"`, "under-window"},
		{`"glass"`, "glass"},
		{`"acrylic"`, "acrylic"},
		{`"mica"`, "mica"},
		{`" Sidebar "`, "sidebar"},
		{`"blurry"`, "bad"},
		{"1", "bad"},
	}
	for _, c := range cases {
		body := splitTail
		if c.blur != "" {
			body += "[window]\nblur = " + c.blur + "\n"
		}
		path := filepath.Join(t.TempDir(), "s.toml")
		writeAt(t, path, body)
		s, err := LoadFile(path)
		if c.want == "bad" {
			if err == nil || !strings.Contains(err.Error(), "blur") {
				t.Errorf("blur = %s: err %v, want a blur error", c.blur, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("blur = %s: %v", c.blur, err)
			continue
		}
		if s.WindowBlur != c.want {
			t.Errorf("blur = %s: got %q, want %q", c.blur, s.WindowBlur, c.want)
		}
	}
}
