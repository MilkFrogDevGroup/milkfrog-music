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

// searchLimit is how many results load at a time.
const searchLimit = 60

// searchKinds are the kinds of search, as their tabs show them.
var searchKinds = []struct {
	kind        catalogSearchType
	label, unit string
}{
	{catalogSearchSongs, "单曲", "首单曲"},
	{catalogSearchArtists, "歌手", "位歌手"},
	{catalogSearchAlbums, "专辑", "张专辑"},
	{catalogSearchPlaylists, "歌单", "个歌单"},
	{catalogSearchUsers, "用户", "位用户"},
	{catalogSearchPodcasts, "播客", "个播客"},
}

// searchData is what a search found, as far as its pages have loaded.
type searchData struct {
	res        catalogSearchResult
	page       paged
	nextOffset int
	ranked     int
	best       searchHit
	score      int
}

// search opens the overview for a new query on the current browsing source.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	a.searchFor(route{page: pageSearch, query: q})
}

// searchFor opens the page of a search, remembering its query. Searched
// for again, it loads anew.
func (a *app) searchFor(r route) {
	a.rememberSearch(r.query)
	a.dismissSuggestions()
	if r == a.route {
		a.nowPlaying = false
		a.loadSearch(r, true)
		return
	}
	a.open(r)
}

// loadSearch loads the first page of a search, unless it has, or again.
func (a *app) loadSearch(r route, again bool) {
	if r.query == "" {
		return
	}
	if r.kind == 0 {
		for _, k := range searchKinds {
			if !r.supportsSearch(k.kind) {
				continue
			}
			part := r
			part.kind = k.kind
			a.loadSearch(part, again)
		}
		return
	}
	if a.searches[r] != nil && !again {
		return
	}
	d := &searchData{}
	a.searches[r] = d
	a.moreResults(r, d)
}

// moreResults loads the next page of a search. A search done again has
// new data, so the last one's pages land where nothing shows them.
func (a *app) moreResults(r route, d *searchData) {
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	id := r.sourceID()
	limit := searchPageSize(id)
	offset := max(d.res.Len(), d.nextOffset)
	catalog := catalogFor(id)
	go func() {
		res, err := catalog.Search(context.Background(), r.query, sourceSearchKind(r.kind), limit, offset)
		a.post(func() {
			d.page.loading = false
			if err != nil {
				d.page.err = "搜索失败，请稍后再试"
				return
			}
			d.res.Append(res)
			d.nextOffset = d.res.Len()
			if id == source.SourceQQMusic {
				d.nextOffset = offset + limit
			}
			// A server can claim more while sending none.
			d.page.loaded, d.page.more = true, res.Len() > 0 && d.nextOffset < d.res.Total
		})
	}()
}

// searchHistoryLimit is how many searches the history keeps.
const searchHistoryLimit = 20

// rememberSearch puts q first in the history of searches, once.
func (a *app) rememberSearch(q string) {
	history := []string{q}
	for _, s := range a.settings.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
}

func (a *app) searchPage(c *ui.Context) {
	r := a.route
	d := a.searches[r]
	if d == nil {
		return
	}
	more := func() { a.moreResults(r, d) }
	if r.kind == catalogSearchSongs && !d.page.loaded && d.page.loading {
		a.trackSkeleton(c, a.pageShimmer(c), true, func(c *ui.Context) { a.searchHeader(c, d) })
		return
	}
	e := a.pageEnv(c)
	e.Foot = func(c *ui.Context) { a.pageFoot(c, &d.page, more) }
	e.SkeletonCards = func(c *ui.Context) { a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 156), 156, false) }
	e.Bars = func(c *ui.Context) { a.nowPlayingBars(c) }
	q := a.resultsScene(r, d)
	if q.SongsShown {
		// A list builds only the rows it can see, so its marks disappear
		// once it scrolls away from either end. Both edges start shown, and
		// the marks close them when the ends come into view.
		a.underTop, a.underBottom = true, true
	}
	a.pages().Results(e, q)
}

// resultsScene describes what a search found of the kind showing, for a skin
// to draw.
func (a *app) resultsScene(r route, d *searchData) scene.Results {
	q := scene.Results{Title: "“" + r.query + "”", Sub: "搜索"}
	active := 0
	for i, k := range searchKinds {
		if !r.supportsSearch(k.kind) {
			continue
		}
		if k.kind == r.kind {
			active = len(q.Tabs)
			if d.page.loaded {
				q.Sub = fmt.Sprintf("搜索 · 找到 %d %s", d.res.Total, k.unit)
			}
		}
		q.Tabs = append(q.Tabs, scene.Tab{
			Label: k.label,
			Open:  scene.Action{Kind: scene.PickTab, Target: scene.Target{Page: scene.PageSearch, Query: r.query, Index: i}},
		})
	}
	q.Active = active
	q.Loading = !d.page.loaded && d.page.loading
	q.Empty = d.page.loaded && d.res.Len() == 0
	res := &d.res
	q.SongsShown = r.kind == catalogSearchSongs
	if q.SongsShown {
		cur := a.pl.Current()
		for i := range res.Songs {
			tr := &res.Songs[i]
			q.Songs = append(q.Songs, scene.Track{
				ID:       tr.ID,
				Number:   i + 1,
				Title:    tr.Name,
				Alias:    firstAlias(tr.Alias),
				Artists:  sceneLinks(tr, tr.Artists),
				Album:    sceneAlbum(tr),
				Picture:  scene.Picture{URL: tr.Album.PicURL, PX: 96},
				Covers:   true,
				Length:   clock(tr.Length()),
				Playing:  cur != nil && cur.ID == tr.ID,
				Playable: a.canPlay(tr),
				Like:     a.likeOf(tr),
				Reason:   tr.Reason,
				Play: scene.Action{Kind: scene.PlayTrack, Target: scene.Target{
					Page: scene.PageSearch, Query: r.query, Index: i,
				}},
				Menu: a.songSceneMenu(tr, 0),
			})
		}
		return q
	}
	switch r.kind {
	case catalogSearchArtists:
		for i := range res.Artists {
			ar := &res.Artists[i]
			photo := ar.Avatar
			if photo == "" {
				photo = ar.PicURL
			}
			q.Artists = append(q.Artists, scene.ArtistCard{
				Key: ar.ID, Name: ar.Name, Picture: scene.Picture{URL: photo, PX: 400},
				Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageArtist, ID: ar.ID}},
			})
		}
	case catalogSearchAlbums:
		for i := range res.Albums {
			al := &res.Albums[i]
			var meta []string
			if al.ArtistNames() != "" {
				meta = append(meta, al.ArtistNames())
			}
			if al.PublishTime > 0 {
				meta = append(meta, time.UnixMilli(al.PublishTime).Format("2006"))
			}
			q.Albums = append(q.Albums, scene.AlbumCard{
				Key: al.ID, Name: al.Name, Meta: strings.Join(meta, " · "), Picture: scene.Picture{URL: al.PicURL, PX: 400},
				Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageAlbum, ID: al.ID}},
			})
		}
	case catalogSearchPlaylists:
		for i := range res.Playlists {
			pl := &res.Playlists[i]
			sub := fmt.Sprintf("%d 首", pl.TrackCount)
			if pl.Creator.Nickname != "" {
				sub += " · " + pl.Creator.Nickname
			}
			count := ""
			if pl.PlayCount > 0 {
				count = plays(pl.PlayCount)
			}
			q.Playlists = append(q.Playlists, scene.Card{
				Key: pl.ID, Title: pl.Name, Sub: sub,
				Picture: scene.Picture{URL: pl.Cover(), PX: 400}, Count: count,
				Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PagePlaylist, ID: pl.ID}},
				Play: scene.Action{Kind: scene.Play, Target: scene.Target{Page: scene.PagePlaylist, ID: pl.ID}},
			})
		}
	case catalogSearchUsers:
		for i := range res.Users {
			u := &res.Users[i]
			q.Users = append(q.Users, scene.UserRow{
				Key: u.UserID, Name: u.Nickname, Signature: u.Signature, Picture: scene.Picture{URL: u.AvatarURL, PX: 120},
				Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageUser, ID: u.UserID}},
			})
		}
	case catalogSearchPodcasts:
		for i := range res.Podcasts {
			pod := &res.Podcasts[i]
			meta := []string{fmt.Sprintf("%d 期", pod.ProgramCount)}
			if pod.DJ.Nickname != "" {
				meta = append([]string{pod.DJ.Nickname}, meta...)
			}
			q.Podcasts = append(q.Podcasts, scene.PodcastRow{
				Key: pod.ID, Name: pod.Name, Meta: strings.Join(meta, " · "), Desc: pod.Description,
				Picture: scene.Picture{URL: pod.PicURL, PX: 160},
				Open:    scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PagePodcast, ID: pod.ID}},
			})
		}
	}
	return q
}

// firstAlias is the alias a row shows after the title, if it has one.
func firstAlias(alias []string) string {
	if len(alias) == 0 {
		return ""
	}
	return alias[0]
}

// sceneLinks describes a song's artists as links; an episode's credits open
// its podcast instead.
func sceneLinks(tr *catalogTrack, artists []catalogArtist) []scene.Link {
	out := make([]scene.Link, len(artists))
	podcastID := podcastIDOf(tr)
	for i, ar := range artists {
		out[i] = scene.Link{Name: ar.Name, Page: scene.PageArtist, ID: ar.ID}
		if podcastID != 0 {
			out[i] = scene.Link{Name: ar.Name, Page: scene.PagePodcast, ID: podcastID}
		}
	}
	return out
}

// sceneAlbum is the album a song's row opens, or the podcast an episode's
// does.
func sceneAlbum(tr *catalogTrack) scene.Link {
	if podcastID := podcastIDOf(tr); podcastID != 0 {
		return scene.Link{Name: tr.Album.Name, Page: scene.PagePodcast, ID: podcastID}
	}
	return scene.Link{Name: tr.Album.Name, Page: scene.PageAlbum, ID: tr.Album.ID}
}

// searchHeader is what was searched for, how many it found, and the tabs
// of what it may look for instead.
func (a *app) searchHeader(c *ui.Context, d *searchData) {
	r := a.route
	sub := "搜索"
	var labels []string
	var kinds []catalogSearchType
	at := 0
	for _, k := range searchKinds {
		if !r.supportsSearch(k.kind) {
			continue
		}
		if k.kind == r.kind {
			at = len(kinds)
			if d.page.loaded {
				sub = fmt.Sprintf("搜索 · 找到 %d %s", d.res.Total, k.unit)
			}
		}
		kinds = append(kinds, k.kind)
		labels = append(labels, k.label)
	}
	a.heading(c, "“"+r.query+"”", sub)
	ui.Row(c).Margin(0, 0, 18, 0).Children(func() {
		if len(kinds) > 0 && a.segmented(c.Key("kind"), &at, labels...) {
			r.kind = kinds[at]
			a.show(r)
		}
	})
}

// artistCard is an artist's round photo over their name, opening their page.
func (a *app) artistCard(c *ui.Context, ar *catalogArtistProfile) {
	photo := ar.Avatar
	if photo == "" {
		photo = ar.PicURL
	}
	d := skin.ArtistCard{Name: ar.Name, Cover: skin.Cover{URL: photo, PX: 400}}
	if a.styleOf().ArtistCard(a.env(c), d).Clicked() {
		a.open(route{page: pageArtist, ref: a.viewRef(ar.ID)})
	}
}

// foundPlaylistCard is a playlist a search found: its card, with how many
// songs it has and who made it under its name, as strangers' playlists
// are told apart by their makers.
func (a *app) foundPlaylistCard(c *ui.Context, pl *catalogPlaylist) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if pl.Creator.Nickname != "" {
		sub += " · " + pl.Creator.Nickname
	}
	if a.coverCard(c, pl.Name, pl.Cover(), pl.PlayCount, sub, func() { a.loadPlaylist(a.viewRef(pl.ID), true) }) {
		a.open(route{page: pagePlaylist, ref: a.viewRef(pl.ID)})
	}
}

// The QQ singer endpoint returns an empty page for the desktop's 60-row request.
func searchPageSize(id source.SourceID) int {
	if id == source.SourceQQMusic {
		return 10
	}
	return searchLimit
}
