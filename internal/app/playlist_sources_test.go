package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

func qqPlaylistFixture(t *testing.T, a *app) (catalogTrack, func()) {
	t.Helper()
	qq := func(id string) source.Ref { return source.Ref{Source: source.SourceQQMusic, ID: id} }
	tr := catalogTrack{ID: netease.QQTrackOffset + 97773, Name: "晴天", Ref: qq("mid"), Duration: 200000}
	a.qqUser = &source.User{Ref: qq("42"), Name: "测试"}
	a.qqMine = []catalogPlaylist{{ID: 5, SpecialType: 5}, {ID: 11, Name: "车载音乐"}}
	a.comments = commentState{track: tr.ID, ref: tr.Ref, loaded: true}
	type write struct {
		owner, dest, song source.Ref
		id                int64
	}
	calls := make(chan write, 2)
	old := addQQPlaylistTrack
	t.Cleanup(func() { addQQPlaylistTrack = old })
	addQQPlaylistTrack = func(_ context.Context, owner, dest, song source.Ref, id int64) (bool, error) {
		calls <- write{owner, dest, song, id}
		return false, nil
	}
	return tr, func() {
		t.Helper()
		select {
		case got := <-calls:
			if got != (write{qq("42"), qq("11"), qq("mid"), 97773}) {
				t.Fatalf("wrong destination: %+v", got)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no QQ playlist request")
		}
	}
}

// Desktop used to resolve the song menu against NetEase even when both providers had a playlist with the same ID.
func TestQQDesktopPlaylistAction(t *testing.T) {
	_, reg := sourceSwitchTestApp(t)
	a := editTestApp()
	if err := reg.SetActive(t.Context(), source.SourceQQMusic); err != nil {
		t.Fatal(err)
	}
	tr, check := qqPlaylistFixture(t, a)
	r := source.Ref{Source: source.SourceQQMusic, ID: "10"}
	a.route = route{page: pagePlaylist, ref: r}
	a.playlists[r] = &catalogPlaylist{ID: 10, Name: "新歌", Tracks: []catalogTrack{tr}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick(tr.Name); err != nil {
		t.Fatal(err)
	}
	if tt.ChooseMenuItem("添加到歌单", "睡前") == nil {
		t.Fatal("offered a NetEase destination")
	}
	if err := tt.ChooseMenuItem("添加到歌单", "车载音乐"); err != nil {
		t.Fatalf("%v %v", err, tt.Menu())
	}
	tt.Frame()
	check()
}

// Tapping the phone player's plus opens QQ playlists without requiring a NetEase profile and sends the original track.
func TestQQPhonePlaylistAction(t *testing.T) {
	asPhone(t)
	_, reg := sourceSwitchTestApp(t)
	a := phoneApp()
	a.profile = nil
	if err := reg.SetActive(t.Context(), source.SourceQQMusic); err != nil {
		t.Fatal(err)
	}
	tr, check := qqPlaylistFixture(t, a)
	a.pl.Cue([]catalogTrack{tr})
	a.pl.Hold(time.Second)
	a.nowPlaying = true
	tt := phoneFrame(a)
	tt.Advance(time.Second)
	tt.Frame()
	tapLabel(t, tt, "添加到歌单")
	tt.Advance(time.Second)
	tt.Frame()
	tapLabel(t, tt, "车载音乐")
	tt.Frame()
	check()
	if a.phoneNow.playlists {
		t.Fatal("playlist drawer remained open")
	}
}

// A late NetEase change cannot evict a QQ playlist with the same numeric ID or expose its saved/liked actions.
func TestPlaylistSourceIsolation(t *testing.T) {
	_, reg := sourceSwitchTestApp(t)
	a := editTestApp()
	if err := reg.SetActive(t.Context(), source.SourceQQMusic); err != nil {
		t.Fatal(err)
	}
	qqPlaylistFixture(t, a)
	ref := source.Ref{Source: source.SourceQQMusic, ID: "5"}
	a.route = route{page: pagePlaylist, ref: ref}
	pl := &catalogPlaylist{ID: 5, SpecialType: 5}
	a.playlists[ref] = pl
	a.playlists[netPlaylistRef(5)] = &catalogPlaylist{ID: 5}
	a.invalidatePlaylist(netPlaylistRef(5))
	if a.playlists[ref] != pl || a.playlists[netPlaylistRef(5)] != nil || a.canSelectSongs() || a.playlistScene(5, pl).Heart || a.isSaved(&catalogPlaylist{ID: 20}) {
		t.Fatal("playlist identity leaked across providers")
	}
	a.qqUser = nil
	if got := a.mineScene(); len(got.Created) != 0 || len(got.Saved) != 0 {
		t.Fatal("signed out account inherited playlists")
	}
	for _, id := range []source.SourceID{source.SourceBilibili, source.SourceLocal, "subsonic:other"} {
		if made, saved := a.sourcePlaylists(id); len(made)+len(saved) != 0 {
			t.Fatalf("%s inherited another provider's playlists", id)
		}
	}
}

// A restored NetEase song used to lose its playlist menu when the listener switched to QQ.
func TestQQRestoredQueuePlaylist(t *testing.T) {
	for _, origin := range []source.SourceID{source.SourceNetEase, source.SourceLocal, "subsonic:mine", source.SourceBilibili} {
		t.Run(string(origin), func(t *testing.T) { checkRestoredPlaylist(t, origin) })
	}
}

func externalTestTrack(t *testing.T, tr *catalogTrack, origin source.SourceID) int64 {
	t.Helper()
	if origin == source.SourceNetEase {
		return tr.ID
	}
	tr.Ref = source.Ref{Source: origin, ID: "opaque"}
	if origin == source.SourceLocal {
		tr.Ref.ID = "file:-23"
	}
	id, err := legacyID(tr.Ref)
	if err != nil {
		t.Fatal(err)
	}
	tr.ID = id
	return 0
}

func checkRestoredPlaylist(t *testing.T, origin source.SourceID) {
	for _, phone := range []bool{false, true} {
		t.Run(map[bool]string{false: "desktop", true: "phone"}[phone], func(t *testing.T) {
			a, reg := sourceSwitchTestApp(t)
			if phone {
				asPhone(t)
				a = phoneApp()
			}
			if err := reg.SetActive(t.Context(), source.SourceQQMusic); err != nil {
				t.Fatal(err)
			}
			_, check := qqPlaylistFixture(t, a)
			a.mine = []catalogPlaylist{{ID: 11, Name: "睡前"}}
			tr := catalogTrack{ID: 3458373098, Name: "无中生有 Ex Nihilo", Artists: []netease.Artist{{Name: "HOYO-MiX"}, {Name: "當山みれい"}}, Duration: 217058}
			tr.Album.Name = "崩坏星穹铁道-神说要有笑（下篇）"
			wantID := externalTestTrack(t, &tr, origin)
			if got := a.playlistTargets(&tr, 11); len(got) != 1 || got[0].Name != a.qqMine[1].Name {
				t.Fatalf("wrong playlist targets: %v", got)
			}
			matched := make(chan lyricsource.Metadata, 2)
			old := matchQQPlaylistTrack
			t.Cleanup(func() { matchQQPlaylistTrack = old })
			matchQQPlaylistTrack = func(_ context.Context, m lyricsource.Metadata) (string, int64, error) {
				matched <- m
				return "mid", 97773, nil
			}
			a.pl.Cue([]catalogTrack{tr})
			a.pl.Hold(time.Second)
			a.nowPlaying = true
			if phone {
				tt := phoneFrame(a)
				tt.Advance(time.Second)
				tt.Frame()
				tapLabel(t, tt, "添加到歌单")
				tt.Advance(time.Second)
				tt.Frame()
				tapLabel(t, tt, "车载音乐")
				tt.Frame()
			} else {
				tt := ui.NewTester(a.view, 1200, 800)
				tt.Advance(time.Second)
				tt.Frame()
				if err := tt.Click("更多"); err != nil {
					t.Fatal(err)
				}
				if err := tt.ChooseMenuItem("添加到歌单", "车载音乐"); err != nil {
					t.Fatalf("%v: %v", err, tt.Menu())
				}
				tt.Frame()
			}
			check()
			if len(matched) != 1 {
				t.Fatalf("unexpected match calls: %d", len(matched))
			}
			m := <-matched
			if m.ID != wantID || m.Title != tr.Name || m.Album != tr.Album.Name || m.Duration != tr.Length() || len(m.Artists) != 2 || m.Artists[1] != tr.Artists[1].Name {
				t.Fatalf("wrong metadata: %+v", m)
			}
			if got := a.pl.Current(); got == nil || got.ID != tr.ID || got.Ref != tr.Ref {
				t.Fatal("playlist action changed playback")
			}
		})
	}
}

// A failed match or switching away during a search must not send a playlist mutation.
func TestQQPlaylistMatchGuard(t *testing.T) {
	active := source.SourceQQMusic
	req := qqPlaylistRequest{active: func() source.SourceID { return active }, write: func(context.Context, source.Ref, source.Ref, source.Ref, int64) (bool, error) {
		t.Fatal("unsafe playlist write")
		return false, nil
	}}
	req.match = func(context.Context, lyricsource.Metadata) (string, int64, error) {
		return "", 0, errors.New("no match")
	}
	if _, err := req.run(t.Context()); !errors.Is(err, errQQRecording) {
		t.Fatal(err)
	}
	req.match = func(context.Context, lyricsource.Metadata) (string, int64, error) {
		active = source.SourceNetEase
		return "mid", 97773, nil
	}
	if _, err := req.run(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Incomplete file and server tags or a podcast must not be submitted to QQ search.
func TestQQPlaylistPrivateIsolation(t *testing.T) {
	a, reg := sourceSwitchTestApp(t)
	if err := reg.SetActive(t.Context(), source.SourceQQMusic); err != nil {
		t.Fatal(err)
	}
	qqPlaylistFixture(t, a)
	for _, tr := range []catalogTrack{{ID: 42, Ref: source.Ref{Source: "subsonic:mine"}}, {ID: 42, Ref: source.Ref{Source: source.SourceLocal}}, {ID: -23}, {ID: 42, ProgramID: 11}, {ID: 42, Ref: source.Ref{Source: source.SourceBilibili}}} {
		if got := a.playlistTargets(&tr, 0); len(got) != 0 {
			t.Fatalf("unexpected destination for %+v", tr.Ref)
		}
	}
}

// A phone double tap on an old NetEase song must match QQ before favoriting, even if the NetEase heart is already filled.
func TestPhoneCrossSourceFavorite(t *testing.T) {
	for _, origin := range []source.SourceID{source.SourceNetEase, source.SourceLocal, "subsonic:mine", source.SourceBilibili} {
		t.Run(string(origin), func(t *testing.T) { checkPhoneFavorite(t, origin) })
	}
}
func checkPhoneFavorite(t *testing.T, origin source.SourceID) {
	asPhone(t)
	_, reg := sourceSwitchTestApp(t)
	a := phoneApp()
	if err := reg.SetActive(t.Context(), source.SourceQQMusic); err != nil {
		t.Fatal(err)
	}
	qq, _ := qqPlaylistFixture(t, a)
	tr := catalogTrack{ID: 777, Name: "晴天", Duration: 200000, Artists: []netease.Artist{{Name: "周杰伦"}}}
	wantID := externalTestTrack(t, &tr, origin)
	a.pl.Cue([]catalogTrack{tr})
	a.pl.Hold(time.Second)
	a.liked = map[int64]bool{tr.ID: true}
	oldMatch, oldWrite, oldNet := matchQQPlaylistTrack, setQQFavorite, likeSong
	t.Cleanup(func() { matchQQPlaylistTrack, setQQFavorite, likeSong = oldMatch, oldWrite, oldNet })
	type call struct {
		owner, pl, song source.Ref
		id              int64
		on              bool
	}
	writes := make(chan call, 3)
	likeSong = func(id int64, on bool) error { writes <- call{id: id, on: on}; return nil }
	matched := make(chan lyricsource.Metadata, 2)
	matchQQPlaylistTrack = func(_ context.Context, m lyricsource.Metadata) (string, int64, error) {
		matched <- m
		return qq.Ref.ID, 97773, nil
	}
	setQQFavorite = func(_ context.Context, owner, pl, song source.Ref, id int64, on bool) (bool, error) {
		writes <- call{owner, pl, song, id, on}
		return false, nil
	}
	tt := phonePagesFrame(a)
	tt.Advance(time.Second)
	tap := func() {
		tt.FingerDown(210, 310)
		tt.Advance(30 * time.Millisecond)
		tt.FingerUp(210, 310)
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	if a.isLiked(&tr) {
		t.Fatal("inherited NetEase heart")
	}
	tap()
	tap()
	tap()
	tap()
	select {
	case w := <-writes:
		if w != (call{a.qqUser.Ref, source.Ref{Source: source.SourceQQMusic, ID: "5"}, qq.Ref, 97773, true}) || len(matched) != 1 || (<-matched).ID != wantID || !a.liked[tr.ID] || a.pl.Current().ID != tr.ID {
			t.Fatalf("wrong favorite: %+v", w)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no favorite request")
	}
	// Model a confirmed add. The lyrics heart must undo that exact MID without searching again.
	a.likeEnd(likeKey{id: tr.ID}, nil)
	a.qqHearts = map[int64]qqHeart{tr.ID: {a.qqUser.Ref, qq.Ref, 97773}}
	a.do(a.likeOf(&tr).Toggle.Action)
	select {
	case w := <-writes:
		if w.on || w.song != qq.Ref || w.id != 97773 || len(matched) != 0 {
			t.Fatalf("unexpected removal: %+v", w)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no unlike request")
	}
}

// QQ recordings in a NetEase session must use a verified NetEase ID for both the drawer and the heart.
func TestPhoneQQToNetEase(t *testing.T) {
	for _, origin := range []source.SourceID{source.SourceQQMusic, source.SourceLocal, "subsonic:mine", source.SourceBilibili} {
		t.Run(string(origin), func(t *testing.T) { checkPhoneToNetEase(t, origin) })
	}
}
func checkPhoneToNetEase(t *testing.T, origin source.SourceID) {
	asPhone(t)
	_, reg := sourceSwitchTestApp(t)
	a := phoneApp()
	if err := reg.SetActive(t.Context(), source.SourceNetEase); err != nil {
		t.Fatal(err)
	}
	tr, _ := qqPlaylistFixture(t, a)
	if origin != source.SourceQQMusic {
		externalTestTrack(t, &tr, origin)
		tr.Artists = []netease.Artist{{Name: "周杰伦"}}
	}
	a.pl.Cue([]catalogTrack{tr})
	a.pl.Hold(time.Second)
	a.nowPlaying = true
	oldMatch, oldAdd, oldLike := matchNetPlaylistTrack, addToPlaylist, likeSong
	t.Cleanup(func() { matchNetPlaylistTrack, addToPlaylist, likeSong = oldMatch, oldAdd, oldLike })
	matches := make(chan lyricsource.Metadata, 1)
	matchNetPlaylistTrack = func(_ context.Context, m lyricsource.Metadata) (int64, error) { matches <- m; return 333, nil }
	writes := make(chan [2]int64, 2)
	addToPlaylist = func(pid int64, ids ...int64) error { writes <- [2]int64{pid, ids[0]}; return nil }
	likeSong = func(id int64, on bool) error {
		if !on {
			id = -id
		}
		writes <- [2]int64{0, id}
		return nil
	}
	tt := phoneFrame(a)
	tt.Advance(time.Second)
	tt.Frame()
	tapLabel(t, tt, "添加到歌单")
	tt.Advance(time.Second)
	tt.Frame()
	tapLabel(t, tt, "通勤路上")
	tt.Frame()
	select {
	case m := <-matches:
		if m.Title != tr.Name || m.ID != 0 {
			t.Fatalf("bad match input %+v", m)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("did not request matching")
	}
	// A headless tester has no window event loop. Exercise the confirmed mapping too.
	a.netRecordings = map[int64]int64{tr.ID: 333}
	a.addTo(30, &tr, "")
	a.do(a.likeOf(&tr).Toggle.Action)
	got := map[[2]int64]bool{}
	for range 2 {
		select {
		case write := <-writes:
			got[write] = true
		case <-time.After(3 * time.Second):
			t.Fatal("no NetEase write")
		}
	}
	if !got[[2]int64{30, 333}] || !got[[2]int64{0, 333}] || a.pl.Current().ID != tr.ID {
		t.Fatalf("bad writes %v", got)
	}
}

// Local and private tag credits can be combined, but a file path or server URL must never become a query.
func TestExternalRecordingTags(t *testing.T) {
	tr := catalogTrack{ID: -23, Name: "Song", Duration: 200000, Artists: []netease.Artist{{Name: "AC/DC / Artist；Singer"}}}
	tr.Album.Name = "https://server/secret"
	m := trackMetadata(&tr)
	if !searchableTrack(&tr) || m.ID != 0 || m.Album != "" || len(m.Artists) != 3 || m.Artists[0] != "AC/DC" || m.Artists[2] != "Singer" {
		t.Fatal(m)
	}
	for _, name := range []string{`C:\songs\track.mp3`, "/home/music/track", "https://server/secret"} {
		tr.Name = name
		if searchableTrack(&tr) {
			t.Fatal(name)
		}
	}
}
