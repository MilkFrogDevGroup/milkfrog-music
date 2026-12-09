//go:build linux && !android

package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/library"
	"milkfrog-music/internal/source"
	"path/filepath"
	"testing"
)

// Entering the local library starts its scanner without a second click; leaving stops the periodic refresh.
func TestAutomaticMusicEntry(t *testing.T) {
	root := t.TempDir()
	mygo.App.SetPath(mygo.PathMusic, filepath.Join(root, "absent"))
	defer mygo.App.SetPath(mygo.PathMusic, "")
	a := newTestApp()
	var err error
	a.music, err = library.OpenMusic(root)
	if err != nil {
		t.Fatal(err)
	}
	a.downloads, err = library.OpenDownloads(root, library.PlatformStorage{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.downloads.Stop()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(root, "settings.json")
	reg, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		t.Fatal(err)
	}
	oldSource := source.DefaultRegistry()
	source.SetDefaultRegistry(reg)
	defer source.SetDefaultRegistry(oldSource)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	expandSourceSwitcher(t, tt, "网易云音乐")
	if err = tt.Click("本地音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.scanCancel == nil || a.musicTimer == nil {
		t.Fatal("entry did not start automatic scan")
	}
	a.scanCancel()
	a.show(route{page: pageRecent})
	if a.musicTimer != nil {
		t.Fatal("unmounted page kept polling")
	}
}
