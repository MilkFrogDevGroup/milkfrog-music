package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

// albumData is what the app has of an album.
type albumData struct {
	album   *catalogAlbumProfile
	loading bool
	err     string
}

func (a *app) loadAlbum(ref source.Ref) {
	d := a.albums[ref]
	if d == nil {
		d = &albumData{}
		a.albums[ref] = d
	}
	if d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		al, err := catalogFor(ref.Source).Album(context.Background(), ref)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "专辑加载失败"
				return
			}
			d.album = al
		})
	}()
}

func (a *app) albumPage(c *ui.Context) {
	ref := a.route.ref
	d := a.albums[ref]
	if d.album == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.loadAlbum(ref) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, false, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	if phone || ref.Source.Private() {
		a.trackRows(c, d.album.Songs, phone, func(c *ui.Context) { a.albumHeader(c, d.album) })
		return
	}
	a.pages().Album(a.pageEnv(c), a.albumScene(routeLegacyID(a.route), d.album))
}

// albumScene describes an album's page as the skin draws it.
func (a *app) albumScene(id int64, al *catalogAlbumProfile) scene.Album {
	artists := make([]scene.Link, len(al.Artists))
	for i, ar := range al.Artists {
		artists[i] = scene.Link{Name: ar.Name, Page: scene.PageArtist, ID: ar.ID}
	}
	meta := fmt.Sprintf(" · %d 首", len(al.Songs))
	if al.PublishTime > 0 {
		meta = " · " + time.UnixMilli(al.PublishTime).Format("2006-01-02") + meta
	}
	cur := a.pl.Current()
	songs := make([]scene.Track, len(al.Songs))
	for i := range al.Songs {
		tr := &al.Songs[i]
		songs[i] = scene.Track{
			ID: tr.ID, Number: i + 1, Title: tr.Name, Alias: firstAlias(tr.Alias),
			Artists: sceneLinks(tr, tr.Artists), Album: sceneAlbum(tr),
			Picture: scene.Picture{URL: tr.Album.PicURL, PX: 96}, Covers: false,
			Length: clock(tr.Length()), Playing: cur != nil && cur.ID == tr.ID,
			Playable: a.canPlay(tr), Like: a.likeOf(tr), Reason: tr.Reason,
			Play: scene.Action{Kind: scene.PlayAt, Target: scene.Target{Page: scene.PageAlbum, ID: id, Index: i}},
			Menu: a.songSceneMenu(tr, 0),
		}
	}
	return scene.Album{
		Upload: a.privateDownloadAction(scene.Target{Page: scene.PageAlbum, ID: id}, len(al.Songs) == 0 || a.route.ref.Source.Private()),
		Kind:   "专辑", Title: al.Name, Picture: scene.Picture{URL: al.PicURL, PX: 600},
		Artists: artists, Meta: meta, Description: strings.TrimSpace(al.Description), Songs: songs,
		Play: scene.Action{Kind: scene.Play, Target: scene.Target{Page: scene.PageAlbum, ID: id}},
	}
}

func (a *app) albumHeader(c *ui.Context, al *catalogAlbumProfile) {
	if phone {
		a.albumHeaderPhone(c, al)
		return
	}
	p := a.palette(c)
	a.styleOf().Collection(a.env(c), skin.Collection{
		Kind: "专辑", Title: al.Name, Cover: skin.Cover{URL: al.PicURL, PX: 600}, Bottom: 26,
		Meta: func(c *ui.Context) {
			ui.RichText(c).FontSize(13).TextColor(p.Muted).Children(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(c, ", ")
					}
					a.link(c.Key(i), ar.Name, p.Muted, p.Text, route{page: pageArtist, ref: a.viewRef(ar.ID)})
				}
				meta := fmt.Sprintf(" · %d 首", len(al.Songs))
				if al.PublishTime > 0 {
					meta = " · " + time.UnixMilli(al.PublishTime).Format("2006-01-02") + meta
				}
				ui.Text(c, meta)
			})
		},
		Description: strings.TrimSpace(al.Description),
		Actions: func(c *ui.Context) {
			if a.route.ref.Source.Private() {
				a.privateStar(c, al.ID, "albumId")
			}
			if pillButton(c.Key("play"), iconPlay, "播放", p.Accent, p.OnAccent).Clicked() {
				if a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.playQueue(al.Songs)
			}
		},
	})
}

// albumHeaderPhone preserves artist links and playback in the shared collection layout.
func (a *app) albumHeaderPhone(c *ui.Context, al *catalogAlbumProfile) {
	p := a.palette(c)
	a.styleOf().Collection(a.env(c), skin.Collection{
		Kind: "ALBUM", Title: al.Name, Cover: skin.Cover{URL: al.PicURL, PX: 240}, Compact: true,
		Description: strings.TrimSpace(al.Description), Expanded: a.collectionExpanded,
		OnExpand: func() { a.collectionExpanded = !a.collectionExpanded },
		Meta: func(c *ui.Context) {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.RichText(c).Grow(1).MinWidth(0).FontSize(11).TextColor(p.Muted).Children(func() {
					for i, ar := range al.Artists {
						if i > 0 {
							ui.Text(c, ", ")
						}
						a.link(c.Key(i), ar.Name, p.Muted, p.Text, route{page: pageArtist, ref: a.viewRef(ar.ID)})
					}
					meta := fmt.Sprintf(" · %d 首", len(al.Songs))
					if al.PublishTime > 0 {
						meta = " · " + time.UnixMilli(al.PublishTime).Format("2006-01-02") + meta
					}
					ui.Text(c, meta)
				})
				if a.route.ref.Source.Private() {
					a.privateStar(c, al.ID, "albumId")
				}
			})
		},
	})
	var menu func(*ui.Menu)
	if act := a.privateDownloadAction(scene.Target{Page: scene.PageAlbum, ID: routeLegacyID(a.route)}, len(al.Songs) == 0 || a.route.ref.Source.Private()); act.Valid() {
		menu = func(m *ui.Menu) {
			if m.Item(privateDownloadLabel).Chosen() {
				a.do(act)
			}
		}
	}
	a.phoneTrackHeading(c, "歌曲", al.Songs, menu)
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(c *ui.Context, albums []catalogAlbumProfile) {
	ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
		for i := range albums {
			a.albumCard(c.Key(albums[i].ID), &albums[i])
		}
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out.
func (a *app) albumCard(c *ui.Context, al *catalogAlbumProfile) {
	var meta []string
	if a.route.page != pageArtist {
		meta = append(meta, al.ArtistNames())
	}
	if al.PublishTime > 0 {
		meta = append(meta, time.UnixMilli(al.PublishTime).Format("2006"))
	}
	d := skin.AlbumCard{Name: al.Name, Meta: strings.Join(meta, " · "), Cover: skin.Cover{URL: al.PicURL, PX: 400}}
	if a.styleOf().AlbumCard(a.env(c), d).Clicked() {
		a.open(route{page: pageAlbum, ref: a.viewRef(al.ID)})
	}
}
