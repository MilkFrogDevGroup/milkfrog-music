package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font/gofont/goregular"

	"milkfrog-music/internal/island"
)

// fakeIslandFont points the download at a directory and a font of the test's,
// until the returned function puts them back.
func fakeIslandFont(dir string) func() {
	oldDir, oldFont := islandFontDir, extendedIslandFont
	islandFontDir = func() (string, error) { return dir, nil }
	return func() {
		islandFontDir, extendedIslandFont = oldDir, oldFont
		island.Release()
	}
}

// A font the listener downloaded sets the lyrics, and going back to the
// system's stops it.
func TestDownloadedIslandFontIsUsed(t *testing.T) {
	defer fakeIslandFont(t.TempDir())()
	dir, _ := islandFontDir()
	extendedIslandFont = islandFont{name: "测试字体", file: "test.ttf", size: int64(len(goregular.TTF))}
	if err := os.WriteFile(filepath.Join(dir, "test.ttf"), goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.settings = defaultSettings()

	a.settings.IslandFont = "system"
	if got := a.islandFamily(); got != island.Family() || island.InUse() {
		t.Fatalf("family %q with the system's font chosen", got)
	}

	a.settings.IslandFont = "wenkai"
	family := a.islandFamily()
	if !island.InUse() || !strings.HasPrefix(family, island.ExtendedFamily()) {
		t.Fatalf("family %q does not put the downloaded font first", family)
	}
	// A renderer shaped with the system's font is shaped again once the
	// downloaded one is in use.
	if r := island.NewRenderer(nil); r.Family() != family {
		t.Fatalf("renderer shaped with %q", r.Family())
	}
}

// A font file that is not the one the download would write — a partial one,
// or another version's — is not used for the lyrics.
func TestIncompleteIslandFontIsNotUsed(t *testing.T) {
	dir := t.TempDir()
	defer fakeIslandFont(dir)()
	extendedIslandFont = islandFont{name: "测试字体", file: "test.ttf", size: int64(len(goregular.TTF))}
	partial := goregular.TTF[:len(goregular.TTF)/2]
	if err := os.WriteFile(filepath.Join(dir, "test.ttf"), partial, 0o600); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.IslandFont = "wenkai"
	if a.islandFontReady() {
		t.Fatal("a font of the wrong size counts as installed")
	}
	if family := a.islandFamily(); strings.HasPrefix(family, island.ExtendedFamily()) {
		t.Fatalf("family %q puts a font of the wrong size first", family)
	}
}

// The lyrics are shaped again, with the downloaded font, once the listener's
// choice goes from the system's to it.
func TestIslandShapesWithDownloadedFont(t *testing.T) {
	dir := t.TempDir()
	defer fakeIslandFont(dir)()
	extendedIslandFont = islandFont{name: "测试字体", file: "test.ttf", size: int64(len(goregular.TTF))}
	a, n := lyricNotch()
	a.settings.IslandFont = "system"
	now := time.Unix(1000, 0)
	n.syncLyrics(now)
	system := n.lyrics.renderer
	if system == nil || strings.Contains(system.Family(), island.ExtendedFamily()) {
		t.Fatalf("first renderer shaped with %v", system)
	}

	if err := os.WriteFile(filepath.Join(dir, "test.ttf"), goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	a.settings.IslandFont = "wenkai"
	n.syncLyrics(now)
	if n.lyrics.renderer == system {
		t.Fatal("the lyrics were not shaped again for the downloaded font")
	}
	if family := n.lyrics.renderer.Family(); !strings.HasPrefix(family, island.ExtendedFamily()) {
		t.Fatalf("family %q does not put the downloaded font first", family)
	}
}

// The download lands only when it is the font asked for, and a download that
// is not leaves nothing for the next try to go on from.
func TestInstallIslandFont(t *testing.T) {
	body := []byte("the font's bytes, as far as this test is concerned")
	sum := sha256.Sum256(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer srv.Close()
	dir := t.TempDir()
	defer fakeIslandFont(dir)()
	extendedIslandFont = islandFont{file: "test.ttf", url: srv.URL, sha256: hex.EncodeToString(sum[:]), size: int64(len(body))}

	var done int64
	if err := installIslandFont(context.Background(), func(d, _ int64) { done = d }); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "test.ttf")); err != nil || string(b) != string(body) {
		t.Fatalf("installed %q: %v", b, err)
	}
	if done != int64(len(body)) {
		t.Fatalf("progress ended at %d of %d", done, len(body))
	}

	other := t.TempDir()
	defer fakeIslandFont(other)()
	extendedIslandFont = islandFont{file: "test.ttf", url: srv.URL, sha256: strings.Repeat("0", 64), size: int64(len(body))}
	if err := installIslandFont(context.Background(), func(int64, int64) {}); err == nil {
		t.Fatal("kept a download that is not the font")
	}
	if entries, _ := os.ReadDir(other); len(entries) != 0 {
		t.Fatalf("left %d files behind", len(entries))
	}
}

// Choosing 霞鹜文楷 in the settings downloads the font the app doesn't ship
// with.
func TestChooseIslandFontDownloads(t *testing.T) {
	defer fakeIslandFont(t.TempDir())()
	extendedIslandFont = islandFont{name: "霞鹜文楷", file: "test.ttf", size: 1 << 20}
	started := make(chan struct{}, 1)
	old := installIslandFont
	defer func() { installIslandFont = old }()
	installIslandFont = func(ctx context.Context, got func(int64, int64)) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Notch, a.settings.NotchLyrics = true, true
	a.notch = &notch{a: a}
	a.settingsSection = settingsNotch
	tt := ui.NewTester(a.settingsView, 760, 720)
	tt.Frame()
	if err := tt.Click("霞鹜文楷"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("choosing the font did not download it")
	}
	if a.settings.IslandFont != "wenkai" {
		t.Fatalf("setting %q after choosing the downloaded font", a.settings.IslandFont)
	}
	a.cancelIslandFontDownload()
}
