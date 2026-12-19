package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/source"
	"testing"
)

func phoneArtistPreview(t *testing.T, qq bool) (*app, *ui.Tester) {
	t.Helper()
	asPhone(t)
	a := phoneApp()
	ref := catalogRef(7)
	d := a.artists[ref]
	if qq {
		ref = catalogRef(qqPageKey(7))
		a.artists[ref] = d
		d.albums = nil
	}
	d.profile.Songs = nil
	for i := 1; i <= 14; i++ {
		id := int64((i + 1) / 2)
		album := catalogAlbum{ID: id, Name: fmt.Sprintf("唱片%d", id)}
		if qq {
			album.ID = qqPageKey(id)
		}
		d.profile.Songs = append(d.profile.Songs, catalogTrack{ID: int64(i + 50), Name: fmt.Sprintf("热门%d", i), Album: album, Duration: 200000})
	}
	a.route = route{page: pageArtist, ref: ref}
	tt := ui.NewTester(a.view, 412, 1900)
	tt.Frame()
	tt.Frame()
	return a, tt
}

// The collapsed artist page hides song eleven without cutting the playback queue at ten.
func TestPhoneArtistPreviewPlayback(t *testing.T) {
	a, tt := phoneArtistPreview(t, false)
	if _, ok := tt.Find("热门11"); ok {
		t.Fatal("song eleven was selectable before expansion")
	}
	tapLabel(t, tt, "热门10")
	if q := a.pl.Queue(); len(q) != 5 || q[0].ID != 60 || q[4].ID != 64 {
		t.Fatalf("preview selection queued %d songs", len(q))
	}
}

// Expanding exposes later tracks for playback and does not expand a different artist.
func TestPhoneArtistExpand(t *testing.T) {
	a, tt := phoneArtistPreview(t, false)
	tapLabel(t, tt, "查看更多热门歌曲")
	tapLabel(t, tt, "热门11")
	if q := a.pl.Queue(); len(q) != 4 || q[0].ID != 61 {
		t.Fatalf("wrong expanded queue: %v", q)
	}
	next := catalogRef(9)
	a.artists[next] = &artistData{loading: true, profile: a.artists[a.route.ref].profile}
	a.open(route{page: pageArtist, ref: next})
	if a.artistHotExpanded {
		t.Fatal("new artist inherited the expanded list")
	}
}

// Repeated songs on one album must not crowd the fourth distinct QQ album out of the preview.
func TestPhoneArtistAlbumPreview(t *testing.T) {
	a, tt := phoneArtistPreview(t, true)
	if _, ok := tt.Find("打开专辑 唱片5"); ok {
		t.Fatal("fifth album leaked into preview")
	}
	ref := source.Ref{Source: source.SourceQQMusic, ID: "4"}
	a.albums[ref] = &albumData{loading: true}
	tapLabel(t, tt, "打开专辑 唱片4")
	if a.route != (route{page: pageAlbum, ref: ref}) {
		t.Fatalf("wrong album: %+v", a.route)
	}
}
