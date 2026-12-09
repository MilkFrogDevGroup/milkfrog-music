package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/netease"
)

// localLibrary points the app at a folder of songs a test wrote itself, and at
// the downloads beside them: the listener's own Music folder is no subject of a
// test.
func localLibrary(t *testing.T, root string, scanned []library.TrackFile, downloads []library.Entry) *app {
	t.Helper()
	type file struct {
		Location, Filename, Title, Artist, Album string
		Duration, Size, Modified                 int64
	}
	type entry struct {
		File  file
		Track netease.Track
	}
	var index []entry
	for _, f := range scanned {
		name := f.Track.Name + ".mp3"
		index = append(index, entry{
			File:  file{Location: filepath.Join(f.Dir, name), Filename: name, Size: 1},
			Track: f.Track,
		})
	}
	writeIndex(t, root, "system-music.json", index)
	m, err := library.OpenMusic(root)
	if err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	a.music = m
	orig := musicRoot
	musicRoot = func() string { return root }
	t.Cleanup(func() { musicRoot = orig })
	if len(downloads) > 0 {
		dir := t.TempDir()
		writeIndex(t, dir, "downloads.json", downloads)
		if a.downloads, err = library.OpenDownloads(dir, library.PlatformStorage{}, nil, nil); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(a.downloads.Stop)
		// The rows read the disk once, as opening the page does.
		a.downloads.Refresh()
	}
	// Opening a page starts a scan of the listener's own folder, which these
	// songs are not: a scan just now keeps it from starting.
	a.lastMusicScan = time.Now()
	return a
}

func writeIndex(t *testing.T, dir, name string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

// saveSong writes the file of a download that is still on disk.
func saveSong(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte{'x'}, 0600); err != nil {
		t.Fatal(err)
	}
}

func trackNames(ts []netease.Track) []string {
	names := make([]string, len(ts))
	for i, t := range ts {
		names[i] = t.Name
	}
	return names
}

// A folder page lists what is filed directly in that folder and plays only
// that, while a download whose file went away is no longer a song anywhere.
func TestLocalFolderPage(t *testing.T) {
	root := t.TempDir()
	alpha, beta := filepath.Join(root, "Alpha"), filepath.Join(root, "Beta")
	kept := filepath.Join(alpha, "kept.mp3")
	saveSong(t, kept)
	elsewhere := filepath.Join(t.TempDir(), "away.mp3")
	saveSong(t, elsewhere)
	a := localLibrary(t, root,
		[]library.TrackFile{
			{Dir: alpha, Track: netease.Track{ID: -1, Name: "Alpha Scanned"}},
			{Dir: beta, Track: netease.Track{ID: -2, Name: "Beta Scanned"}},
			{Dir: root, Track: netease.Track{ID: -3, Name: "Loose Scanned"}},
		},
		[]library.Entry{
			{Track: netease.Track{ID: -4, Name: "Downloaded"}, Location: kept, Size: 1},
			{Track: netease.Track{ID: -5, Name: "Deleted"}, Location: filepath.Join(alpha, "deleted.mp3"), Size: 1},
			{Track: netease.Track{ID: -6, Name: "Elsewhere"}, Location: elsewhere, Size: 1},
		})
	a.open(localFolderRoute(alpha))
	if got := trackNames(a.localTracks()); len(got) != 2 || got[0] != "Alpha Scanned" || got[1] != "Downloaded" {
		t.Fatalf("folder listed %v", got)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("播放全部"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	queued := a.pl.Queue()
	if len(queued) != 2 || queued[0].ID != -1 || queued[1].ID != -4 || !a.pl.LocalOnly() {
		t.Fatalf("playing the folder queued %+v, local %v", trackNames(queued), a.pl.LocalOnly())
	}

	// Every song the local source holds keeps the download outside the music
	// folder, and drops the one whose file was deleted.
	a.open(route{page: pageLocal})
	got := trackNames(a.localTracks())
	if len(got) != 5 || slices.Contains(got, "Deleted") || !slices.Contains(got, "Elsewhere") {
		t.Fatalf("all songs listed %v", got)
	}

	// A folder the rescan emptied is a page with nothing on it, not a crash.
	a.open(localFolderRoute(filepath.Join(root, "Beta", "Gone")))
	if len(a.localTracks()) != 0 {
		t.Fatal("a folder that is not there listed songs")
	}
	tt.Frame()
}

// Clicking a folder in the sidebar opens it and unfolds what is under it, and
// going back returns to the page that lists every song.
func TestSidebarFolders(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "Alpha")
	a := localLibrary(t, root,
		[]library.TrackFile{{Dir: filepath.Join(alpha, "Inner"), Track: netease.Track{ID: -1, Name: "Inner Song"}}},
		nil)
	a.open(route{page: pageRecent})
	a.open(route{page: pageLocal})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("Alpha")
	if want := localFolderRoute(alpha); a.route != want {
		t.Fatalf("opened %+v, want %+v", a.route, want)
	}
	if !a.foldersOpen[alpha] {
		t.Fatal("opening a folder left it folded in the sidebar")
	}
	click("Inner")
	if want := localFolderRoute(filepath.Join(alpha, "Inner")); a.route != want {
		t.Fatalf("opened %+v, want %+v", a.route, want)
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if want := (route{page: pageLocal}); a.route != want {
		t.Fatalf("back went to %+v", a.route)
	}
}

// A phone has no sidebar, so its local page lists the folders itself — the
// scanned folders first — and the play button starts only that folder's files.
func TestPhoneLocalFolders(t *testing.T) {
	asPhone(t)
	root := t.TempDir()
	alpha := filepath.Join(root, "Alpha")
	a := localLibrary(t, root,
		[]library.TrackFile{
			{Dir: filepath.Join(alpha, "Inner"), Track: netease.Track{ID: -1, Name: "Inner Song"}},
			{Dir: alpha, Track: netease.Track{ID: -2, Name: "Alpha Song"}},
		}, nil)
	a.route = route{page: pageLocal}
	tt := ui.NewTester(a.view, 375, 812)
	tt.SetInsets(59, 0, 34, 0)
	tt.Frame()
	// The scanned folder is the first step down, then its own folders.
	if err := tt.Click(filepath.Base(root)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Alpha"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if want := localFolderRoute(alpha); a.route != want {
		t.Fatalf("opened %+v, want %+v", a.route, want)
	}
	// The folder's own play button, not the desktop's row of pills.
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	queued := a.pl.Queue()
	if len(queued) != 1 || queued[0].ID != -2 || !a.pl.LocalOnly() {
		t.Fatalf("playing the folder queued %v, local %v", trackNames(queued), a.pl.LocalOnly())
	}
}

// Folders chosen in the settings replace the system music folder in the scan,
// and removing them all puts it back.
func TestMusicDirectories(t *testing.T) {
	a := newTestApp()
	fallback := t.TempDir()
	orig := musicRoot
	musicRoot = func() string { return fallback }
	t.Cleanup(func() { musicRoot = orig })
	if got := a.musicRoots(); len(got) != 1 || got[0] != fallback {
		t.Fatalf("default roots %v", got)
	}
	one, two := t.TempDir(), t.TempDir()
	a.addMusicDirectory(one)
	a.addMusicDirectory(two)
	a.addMusicDirectory(one)      // a folder chosen twice is one row
	a.addMusicDirectory(fallback) // the system's folder is scanned already
	if got := a.musicRoots(); len(got) != 3 || got[0] != fallback || got[1] != one || got[2] != two {
		t.Fatalf("chosen roots %v", got)
	}
	// Switching a folder off keeps it in the list, out of the scan.
	a.setMusicDirectoryOn(0, false)
	if got := a.musicRoots(); len(got) != 2 || got[0] != fallback || got[1] != two {
		t.Fatalf("roots with one folder off %v", got)
	}
	a.setMusicDirectoryOn(0, true)
	if got := a.musicRoots(); len(got) != 3 {
		t.Fatalf("roots with it back on %v", got)
	}
	// The system's folder can be switched off too.
	a.settings.MusicDefaultOff = true
	if got := a.musicRoots(); len(got) != 2 || got[0] != one || got[1] != two {
		t.Fatalf("roots without the system folder %v", got)
	}
	a.settings.MusicDefaultOff = false
	a.removeMusicDirectory(0)
	a.removeMusicDirectory(0)
	if got := a.musicRoots(); len(got) != 1 || got[0] != fallback {
		t.Fatalf("roots after removing them all %v", got)
	}
}

// A document tree's id is not a path: its name is decoded for the sidebar.
func TestFolderNameOfDocumentTree(t *testing.T) {
	if got := folderName("content://com.android.externalstorage.documents/tree/primary%3AMusic"); got != "Music" {
		t.Fatalf("tree name %q", got)
	}
	if got := folderName("/Users/me/Music/YUI"); got != "YUI" {
		t.Fatalf("path name %q", got)
	}
}

// A folder keeps the name it was given, and goes by its last part until then.
func TestMusicDirectoryNames(t *testing.T) {
	var s settings
	if err := json.Unmarshal([]byte(`{"music_dirs":["/music/one"]}`), &s); err != nil {
		t.Fatal(err)
	}
	if got := s.MusicDirs[0].Display(); got != "one" {
		t.Fatalf("folder without a name shows %q", got)
	}
	s.MusicDirs[0].Name = "我的收藏"
	if got := s.MusicDirs[0].Display(); got != "我的收藏" {
		t.Fatalf("named folder shows %q", got)
	}
	a := newTestApp()
	a.settings = s
	if got := a.musicDirName("/music/one"); got != "我的收藏" {
		t.Fatalf("tree names the folder %q", got)
	}
}
