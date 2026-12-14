package app

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

// Switching from Local used to leave the old list visible instead of opening the NAS.
func TestPrivateSwitchFromLocal(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	cfg := subsonic.Config{ID: subsonic.NewID(), Name: "NAS"}
	if err := source.ReplacePrivate(reg, cfg.ID, cfg); err != nil {
		t.Fatal(err)
	}
	a.switchMusicSource(source.SourceLocal)
	a.downloadTab = true
	a.switchMusicSourceFromUI(cfg.ID)
	if a.route.page != pageHome || a.private.id != cfg.ID || a.downloadTab {
		t.Fatal(a.route, a.private.id)
	}
	a.open(route{page: pageLocal})
	if a.route.page != pageLocal || reg.ActiveID() != cfg.ID {
		t.Fatal("local library no longer accessible")
	}
}

// A library with only a starred album opens its collection and returns via the phone navigation stack.
func TestPrivateStarredAlbum(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	cfg := subsonic.Config{ID: subsonic.NewID(), Name: "NAS"}
	if err := source.ReplacePrivate(reg, cfg.ID, cfg); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetActive(context.Background(), cfg.ID); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageHome}
	a.private = privateState{id: cfg.ID, favorites: catalogSearchResult{Albums: []catalogAlbumProfile{{Album: netease.Album{ID: 42, Name: "Test album"}}}}}
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("收藏的专辑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.private.selected != "starred" || !a.canBack() {
		t.Fatal(a.route)
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageHome}) || a.private.selected != "" {
		t.Fatal(a.route)
	}
}

// A phone can browse by genre from the private home and return to the same shelves.
func TestPrivateHomeNavigation(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	cfg := subsonic.Config{ID: subsonic.NewID(), Name: "Navidrome"}
	if err := source.ReplacePrivate(reg, cfg.ID, cfg); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetActive(context.Background(), cfg.ID); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageHome}
	a.private = privateState{id: cfg.ID, shelves: map[string]catalogSearchResult{"random": {Songs: []catalogTrack{{ID: 1, Name: "Lily Pad", Artists: []netease.Artist{{Name: "MilkFrog"}}}, {ID: 2, Name: "Ripple"}}}, "newest": {Albums: []catalogAlbumProfile{{Album: netease.Album{ID: 4, Name: "Sound Check"}, Artists: []netease.Artist{{Name: "MilkFrog"}}}}}}}
	tt := ui.NewTester(a.view, 360, 760)
	tt.Frame()
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		savePrivateFrame(t, tt, dir, "start")
	}
	if err := tt.Click("音乐流派"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.private.selected != "genres" {
		t.Fatal("genre route not selected")
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.private.selected != "" {
		t.Fatal("stuck in genres")
	}
}

func savePrivateFrame(t *testing.T, tt *ui.Tester, dir, name string) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, "private-"+name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// Switching auth on a narrow screen clears the password without changing the library name.
func TestPrivatePhoneEditor(t *testing.T) {
	asPhone(t)
	a := newTestApp()
	a.editPrivate("")
	a.privateEdit.form.Name = "NAS"
	a.privateEdit.secret = "fixture"
	tt := ui.NewTester(a.privateDialog, 340, 700)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		savePrivateFrame(t, tt, dir, "editor")
	}
	if err := tt.Click("API Key"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.privateEdit.secret != "" || a.privateEdit.form.Name != "NAS" || !a.privateEdit.form.Key {
		t.Fatal("invalid form after switching auth")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
}

// Remembering a copy decision suppresses just the retention prompt, until reset.
func TestPrivateTransferChoice(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	cfg := subsonic.Config{ID: subsonic.NewID(), Name: "NAS"}
	a.settings.Private = []subsonic.Config{cfg}
	if err := source.ReplacePrivate(reg, cfg.ID, cfg); err != nil {
		t.Fatal(err)
	}
	a.daily = []catalogTrack{{ID: 33, Name: "test"}}
	act := a.privateDownloadAction(scene.Target{ID: 33}, false)
	a.do(act)
	tt := ui.NewTester(a.transferDialog, 340, 680)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("以后都这么做"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("不保留"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.settings = loadSettingsFile(a.settings.path)
	a.do(act)
	if a.privateTransfer.open || a.settings.PrivateCopy != "temporary" {
		t.Fatal("retention decision lost")
	}
	a.pressSetting("private-copy-reset")
	a.do(act)
	if !a.privateTransfer.open {
		t.Fatal("prompt not restored")
	}
}

// Editing and cancelling a new private library must leave other sources alone.
func TestPrivateSettingsCancel(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsSection = settingsSources
	tt := ui.NewTester(a.settingsView, 820, 840)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if e := tt.Click("添加"); e != nil {
		t.Fatal(e)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.privateEdit == nil || !a.privateEdit.open {
		t.Fatal("editor did not open")
	}
	if e := tt.Click("API Key"); e != nil {
		t.Fatal(e)
	}
	tt.Frame()
	if !a.privateEdit.form.Key {
		t.Fatal("wrong auth method")
	}
	if e := tt.Click("取消"); e != nil {
		t.Fatal(e)
	}
	tt.Frame()
	if a.privateEdit != nil && a.privateEdit.open || len(a.settings.Private) > 0 {
		t.Fatal("cancel persisted a source")
	}
}

// The same opaque id on two servers must round-trip separately even in another search tab.
func TestPrivateIdentity(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageSearch, searchSource: source.SourceQQMusic}
	seen := map[int64]bool{}
	for range 2 {
		r := source.Ref{Source: subsonic.NewID(), ID: "007-曲目"}
		x := catalogTrackFromSource(&catalogIDs{}, source.Track{Ref: r, Title: "song"})
		if seen[x.ID] || x.Ref != r || a.viewRef(x.ID) != r || x.CatalogID() != 0 {
			t.Fatal(x)
		}
		seen[x.ID] = true
	}
}

// A repeated song's second playlist occurrence is selected by position, without a NetEase login.
func TestPrivateSelection(t *testing.T) {
	a := newTestApp()
	id := subsonic.NewID()
	ref := source.Ref{Source: id, ID: "list"}
	pid, _ := legacyID(ref)
	r := source.Ref{Source: id, ID: "track"}
	tr := catalogTrackFromSource(&catalogIDs{}, source.Track{Ref: r, Title: "song"})
	a.route = route{page: pagePlaylist, ref: ref}
	a.playlists = map[source.Ref]*catalogPlaylist{ref: {ID: pid, Tracks: []catalogTrack{tr, tr}}}
	a.beginSelection(scene.Target{Page: scene.PagePlaylist, ID: pid, Song: tr.ID, Index: 1})
	if a.selection == nil || !a.selection.ids[2] || len(a.selection.ids) != 1 {
		t.Fatal(a.selection)
	}
}

// Restoring a serialized queue must recover actual artist and album IDs even after switching libraries.
func TestPrivateRestoredLinks(t *testing.T) {
	id := subsonic.NewID()
	artist := source.Ref{Source: id, ID: "music-artist-X"}
	album := source.Ref{Source: id, ID: "010-专辑"}
	tr := catalogTrackFromSource(&catalogIDs{}, source.Track{Ref: source.Ref{Source: id, ID: "song"}, Artists: []source.Artist{{Ref: artist, Name: "artist"}}, Album: &source.Album{Ref: album, Title: "album"}})
	data, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []int64{tr.ID, tr.Album.ID, tr.Artists[0].ID} {
		privateRefs.Delete(h)
	}
	var saved catalogTrack
	if e := json.Unmarshal(data, &saved); e != nil {
		t.Fatal(e)
	}
	restorePrivateLinks(saved)
	if catalogRef(saved.Album.ID) != album || catalogRef(saved.Artists[0].ID) != artist || catalogRef(saved.ID) != tr.Ref {
		t.Fatal("lost library links")
	}
}

// Removing a disabled private source must not resurrect it on restart or change another library's preferences.
func TestPrivateRegistryRoundTrip(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	ctx := context.Background()
	one := subsonic.Config{ID: subsonic.NewID(), Name: "one"}
	two := subsonic.Config{ID: subsonic.NewID(), Name: "two", Isolated: true}
	a.settings.Private = []subsonic.Config{one, two}
	for _, cfg := range a.settings.Private {
		if err := source.ReplacePrivate(reg, cfg.ID, cfg); err != nil {
			t.Fatal(err)
		}
	}
	if !source.Linked(one.ID) || source.Linked(two.ID) {
		t.Fatal("link policy leaked across instances")
	}
	if err := reg.SetSourceEnabled(ctx, one.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Lookup(ctx, one.ID); err == nil || source.Linked(one.ID) {
		t.Fatal("disabled source still accessible")
	}
	if e := source.ReplacePrivate(reg, one.ID, nil); e != nil {
		t.Fatal(e)
	}
	a.settings.Private = a.settings.Private[1:]
	restored, e := newActiveSourceRegistry(&a.settings)
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := sourceInfo(restored.OrderedSources(), one.ID); ok {
		t.Fatal("removed instance returned")
	}
	if cfg, ok := sourceInfo(restored.EnabledSources(), two.ID); !ok || !cfg.Isolated {
		t.Fatal("lost remaining instance")
	}
}

// Local songs remain reachable from Mine when the private server is offline.
func TestPrivateOfflineMine(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	cfg := subsonic.Config{ID: subsonic.NewID(), Name: "NAS"}
	if err := source.ReplacePrivate(reg, cfg.ID, cfg); err != nil {
		t.Fatal(err)
	}
	if err := reg.SetActive(context.Background(), cfg.ID); err != nil {
		t.Fatal(err)
	}
	a.route = route{page: pageMine}
	a.private = privateState{id: cfg.ID, err: "offline"}
	tt := ui.NewTester(a.content, 410, 800)
	tt.Frame()
	if err := tt.Click("本地歌曲"); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageLocal || a.login.open {
		t.Fatal("blocked by server login")
	}
}

// Private artwork restricted to a single display must disappear once its row leaves the page.
func TestPrivateArtLifetime(t *testing.T) {
	if artLifetime("private, max-age=900, no-store") != 0 || artLifetime("private, max-age=12") != 12*time.Second {
		t.Fatal("ignored server policy")
	}
	c := newArtCache(func(func()) {})
	const key = "milkfrog://fixture/getCoverArt?id=A"
	item := &artwork{}
	c.transient = map[string]*artwork{key: item}
	c.visible = map[string]bool{}
	if c.get(key, false) != item {
		t.Fatal("visible cover unavailable")
	}
	c.finishFrame()
	c.finishFrame()
	if c.transient[key] != nil || c.art[key] != nil || c.gone[key].Value() != nil {
		t.Fatal("cover retained after leaving the page")
	}
}

// Pressing a private song heart must repaint before the server replies and roll back a rejected write.
func TestPrivateHeartImmediate(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	r := source.Ref{Source: subsonic.NewID(), ID: "one"}
	id, err := legacyID(r)
	if err != nil {
		t.Fatal(err)
	}
	tr := netease.Track{ID: id, Ref: r, Name: "One", Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("喜欢"); err != nil {
		t.Fatal(err)
	}
	key := privateStarKey{r, "id"}
	change := a.privatePending[key]
	a.setPrivateFavorites(r.Source, catalogSearchResult{})
	if change == nil || !a.likeOf(&tr).On || a.privateStarred(privateStarKey{r, "artistId"}) || a.privateStarred(privateStarKey{source.Ref{Source: subsonic.NewID(), ID: r.ID}, "id"}) {
		t.Fatal("pending favourite was lost or leaked")
	}
	a.finishPrivateStar(key, change, true, context.DeadlineExceeded)
	if a.likeOf(&tr).On || a.privatePending[key] != nil {
		t.Fatal("failed favourite did not roll back")
	}
}

// A quick second tap on an album wins even when the first write finishes later.
func TestPrivateAlbumHeartRetap(t *testing.T) {
	a := newTestApp()
	r := source.Ref{Source: subsonic.NewID(), ID: "shared"}
	id, err := legacyID(r)
	if err != nil {
		t.Fatal(err)
	}
	k := privateStarKey{r, "albumId"}
	tt := ui.NewTester(func(c *ui.Context) { a.privateStar(c, id, k.kind) }, 160, 100)
	tt.Frame()
	if err := tt.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	change := a.privatePending[k]
	if change == nil || !a.privateStarred(k) {
		t.Fatal("album heart did not update")
	}
	tt.Frame()
	if err := tt.Click("取消收藏"); err != nil {
		t.Fatal(err)
	}
	a.finishPrivateStar(k, change, true, nil)
	if a.privateStarred(k) || a.privatePending[k] != change {
		t.Fatal("old response won")
	}
	a.finishPrivateStar(k, change, false, nil)
	if a.privateStarred(k) || a.privatePending[k] != nil {
		t.Fatal("second write lost")
	}
}
