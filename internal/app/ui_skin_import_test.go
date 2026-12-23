package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// Many skins wrap into several rows on a phone and every card stays clickable.
func TestSkinPickerWrapsCardsOnPhone(t *testing.T) {
	asPhone(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Cleanup(func() { skin.ReplaceExternal(nil) })
	dir, err := skinsDir()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		body := strings.Replace(glassSkin, `name = "Glass"`, fmt.Sprintf(`name = "Extra %d"`, i), 1)
		writeExternalSkin(t, dir, fmt.Sprintf("extra%d", i), body)
	}
	a := phoneApp()
	a.loadExternalSkins(dir)
	a.open(route{page: pageSettings, section: settingsAppearance})
	tt := ui.NewTester(func(c *ui.Context) { a.view(c) }, 414, 896)
	tt.SetInsets(59, 0, 34, 0)
	tt.Advance(time.Second)
	tt.Frame()

	type card struct {
		s skin.Skin
		r ui.Rect
	}
	var cards []card
	minY := float32(1 << 30)
	for _, s := range skin.All() {
		r, ok := tt.Find(s.Name + "主题")
		if !ok || r.W <= 0 || r.H <= 0 {
			t.Fatalf("skin card %q not shown: %v", s.Name, ok)
		}
		cards = append(cards, card{s, r})
		if r.Y < minY {
			minY = r.Y
		}
		if r.W > 200.5 {
			t.Fatalf("skin card %q is %.1f wide, want at most 200", s.Name, r.W)
		}
	}
	rows := map[int][]ui.Rect{}
	var below *card
	for i := range cards {
		r := cards[i].r
		rows[int(r.Y)] = append(rows[int(r.Y)], r)
		if r.Y > minY+1 && below == nil {
			below = &cards[i]
		}
	}
	if below == nil || len(rows) < 2 {
		t.Fatalf("all %d skin cards stayed in one row", len(skin.All()))
	}
	for y, row := range rows {
		sort.Slice(row, func(i, j int) bool { return row[i].X < row[j].X })
		for i := 1; i < len(row); i++ {
			if row[i].X < row[i-1].X+row[i-1].W {
				t.Fatalf("cards overlap on row %d: %+v", y, row)
			}
		}
	}
	if err := tt.Click(below.s.Name + "主题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.MobileTheme != below.s.ID || a.skinOf().ID != below.s.ID {
		t.Fatalf("clicking %q selected %q (skin %q)", below.s.Name, a.settings.MobileTheme, a.skinOf().ID)
	}
}

// A picked skin file is validated, installed without replacing another file, and deleting it brings back the fallback.
func TestImportedSkinIsValidatedSavedAndDeleted(t *testing.T) {
	asPhone(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Cleanup(func() { skin.ReplaceExternal(nil) })
	a := newTestApp()
	dir, err := skinsDir()
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(glassSkin, `name = "Glass"`, `name = "Moss"`, 1)
	bad := []struct{ name, body string }{
		{"broken.toml", "name = \"Broken\"\n"},
		{"notes.txt", body},
		{"../escape.toml", body},
		{"milk.toml", body},
	}
	for _, c := range bad {
		if err := a.saveImportedSkin(c.name, []byte(c.body)); err == nil {
			t.Fatalf("saveImportedSkin(%q) succeeded", c.name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "escape.toml")); !os.IsNotExist(err) {
		t.Fatalf("a rejected skin escaped the default folder: %v", err)
	}
	if err := a.saveImportedSkin("moss.toml", []byte(body)); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(dir, "moss.toml")
	if data, err := os.ReadFile(installed); err != nil || string(data) != body {
		t.Fatalf("installed file = %q, %v", data, err)
	}
	if got := skin.Lookup("moss"); got.Name != "Moss" || !skin.IsExternal("moss") {
		t.Fatalf("Lookup(moss) = %q external=%v", got.Name, skin.IsExternal("moss"))
	}

	other := strings.Replace(glassSkin, `name = "Glass"`, `name = "Other"`, 1)
	if err := a.saveImportedSkin("moss.toml", []byte(other)); err == nil {
		t.Fatal("importing over an existing skin succeeded")
	}
	if data, _ := os.ReadFile(installed); string(data) != body {
		t.Fatalf("a failed import replaced the existing skin with %q", data)
	}

	a.settings.MobileTheme = "moss"
	a.settings.DesktopTheme = "moss"
	if got := a.skinOf().ID; got != "moss" {
		t.Fatalf("selected skin = %q, want moss", got)
	}
	if err := a.deleteImportedSkin("moss"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(installed); !os.IsNotExist(err) {
		t.Fatalf("skin file still exists: %v", err)
	}
	if skin.IsExternal("moss") || a.skinOf().ID != skin.Native {
		t.Fatalf("after delete: external=%v selected=%q", skin.IsExternal("moss"), a.skinOf().ID)
	}
	if err := a.deleteImportedSkin("milk"); err == nil {
		t.Fatal("a built-in skin could be deleted")
	}
}

// Deleting from the phone asks first; cancel keeps the file and confirm removes it and its card.
func TestPhoneSettingsDeletesImportedSkinAfterConfirmation(t *testing.T) {
	asPhone(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Cleanup(func() { skin.ReplaceExternal(nil) })
	a := phoneApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	body := strings.Replace(glassSkin, `name = "Glass"`, `name = "Moss"`, 1)
	if err := a.saveImportedSkin("moss.toml", []byte(body)); err != nil {
		t.Fatal(err)
	}
	a.settings.MobileTheme = "moss"
	a.open(route{page: pageSettings, section: settingsAppearance})
	tt := ui.NewTester(func(c *ui.Context) { a.view(c) }, 414, 896)
	tt.SetInsets(59, 0, 34, 0)
	tt.Advance(time.Second)
	path, _ := a.importedSkinPath("moss")
	if _, ok := tt.Find("Moss主题"); !ok {
		t.Fatal("imported skin is not shown in the picker")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Frame()
	}
	click("删除")
	if !a.skinConfirm.open || !tt.HasText("确认删除") {
		t.Fatal("delete did not ask for confirmation")
	}
	click("取消")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("cancel removed the file: %v", err)
	}
	click("删除")
	click("确认删除")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("confirm kept the file: %v", err)
	}
	if a.skinOf().ID != skin.Native || tt.HasText("Moss主题") {
		t.Fatalf("after confirm selected=%q, card still shown=%v", a.skinOf().ID, tt.HasText("Moss主题"))
	}
}
