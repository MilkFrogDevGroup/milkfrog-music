package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

// artistLinks shows a track's artists as its credits read, each a link to
// their page in color, brightening to hover under the pointer, and then,
// with album, a link to its album. An artist NetEase has no page for,
// credited by name alone, is plain text. An episode's host and podcast,
// in its artists' and album's place, link to the podcast's page.
func (a *app) artistLinks(c *ui.Context, tr *catalogTrack, color, hover ui.Color, album ...bool) ui.Element {
	podcastID := podcastIDOf(tr)
	trackLink := func(id int64) source.Ref {
		ref := refFromID(id)
		ref.Source = source.SourceNetEase
		if tr.Ref.Source != "" {
			ref.Source = tr.Ref.Source
		}
		return ref
	}
	podcast := route{page: pagePodcast, ref: trackLink(podcastID)}
	return ui.RichText(c).TextColor(color).Children(func() {
		for i, ar := range tr.Artists {
			if i > 0 {
				ui.Text(c, ", ")
			}
			switch {
			case podcastID != 0:
				a.link(c.Key(i), ar.Name, color, hover, podcast)
			case ar.ID != 0:
				a.link(c.Key(i), ar.Name, color, hover, route{page: pageArtist, ref: trackLink(ar.ID)})
			default:
				ui.Text(c, ar.Name)
			}
		}
		if len(album) > 0 && album[0] && tr.Album.Name != "" {
			ui.Text(c, " — ")
			switch {
			case podcastID != 0:
				a.link(c.Key("album"), tr.Album.Name, color, hover, podcast)
			case tr.Album.ID != 0:
				a.link(c.Key("album"), tr.Album.Name, color, hover, route{page: pageAlbum, ref: trackLink(tr.Album.ID)})
			default:
				ui.Text(c, tr.Album.Name)
			}
		}
	})
}

// link is text in a RichText that opens a page.
func (a *app) link(c *ui.Context, text string, color, hover ui.Color, r route) {
	link := ui.Link(c, text, "").TextColor(color)
	if link.Hovered() {
		link.TextColor(hover)
	}
	// Once built: a song's row is in a list, which a new page resets.
	link.OnClick(func() { a.openPage(r) })
}

// openPage opens a page in the main window, from wherever a link to it
// shows: over Now Playing, which closes, or the notch.
func (a *app) openPage(r route) {
	a.open(r)
	a.showMain()
	a.redraw()
}

// openArtist opens an artist's page in the main window.
func (a *app) openArtist(id int64) { a.openPage(route{page: pageArtist, ref: catalogRef(id)}) }

// followArtist follows an artist; tests replace it.
var followArtist = netease.FollowArtist

// artistData is what the app has of an artist: who they are, with their
// most popular songs, and their newest songs, albums and events once
// asked for.
type artistData struct {
	profile       *catalogArtistProfile
	loading       bool
	err           string
	latest        []catalogTrack
	latestLoading bool
	latestErr     string
	albums        []catalogAlbumProfile
	albumsPage    paged
	events        []catalogEvent
	eventsPage    paged
	eventsBefore  int64 // the time of the last event loaded, the next page's start
	following     bool  // a follow or unfollow is on its way
}

// What an artist's page lists: their songs, the most popular or the
// newest, their albums, or their events.
const (
	artistHot = iota
	artistLatest
	artistAlbums
	artistEvents
)

// latestCount is how many of an artist's newest songs their page lists;
// albumsPage and eventsPage how many albums and events load at a time.
const (
	phoneHotSongs  = 10
	phoneHotAlbums = 4
	latestCount    = 100
	albumsPage     = 30
	eventsPage     = 20
)

func (a *app) artist(ref source.Ref) *artistData {
	d := a.artists[ref]
	if d == nil {
		d = &artistData{}
		a.artists[ref] = d
	}
	return d
}

// loadArtist loads an artist's page, and what it lists.
func (a *app) loadArtist(ref source.Ref) {
	a.fetchArtist(ref, false)
}

func (a *app) fetchArtist(ref source.Ref, refresh bool) {
	d := a.artist(ref)
	switch a.artistTab {
	case artistLatest:
		a.loadLatest(ref)
	case artistAlbums:
		if !d.albumsPage.loaded && !(phone && ref.Source == source.SourceQQMusic) {
			a.loadAlbums(ref)
		}
	}
	if d.profile != nil && !refresh || d.loading {
		if a.artistTab == artistEvents && !d.eventsPage.loaded {
			a.loadEvents(ref)
		}
		return
	}
	d.loading, d.err = true, ""
	go func() {
		ar, err := catalogFor(ref.Source).Artist(context.Background(), ref)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "歌手加载失败"
				return
			}
			d.profile = ar
			// Most artists already have four distinct albums in the hot songs. Only
			// supplement sparse previews when the catalogue has more to offer.
			if phone && a.route == (route{page: pageArtist, ref: ref}) && a.artistTab == artistHot &&
				ref.Source != source.SourceQQMusic && !d.albumsPage.loaded && ar != nil && ar.AlbumSize > 0 &&
				len(d.hotAlbums(phoneHotAlbums)) < min(phoneHotAlbums, ar.AlbumSize) {
				a.loadAlbums(ref)
			}
			// Their events are their account's, which their profile names.
			if a.artistTab == artistEvents && a.route == (route{page: pageArtist, ref: ref}) {
				a.loadEvents(ref)
			}
		})
	}()
}

func (a *app) loadLatest(ref source.Ref) {
	d := a.artist(ref)
	if d.latest != nil || d.latestLoading {
		return
	}
	d.latestLoading, d.latestErr = true, ""
	go func() {
		songs, err := catalogFor(ref.Source).ArtistLatestSongs(context.Background(), ref, latestCount)
		a.post(func() {
			d.latestLoading = false
			if err != nil {
				d.latestErr = "歌曲加载失败"
				return
			}
			d.latest = songs
		})
	}()
}

// loadAlbums loads the next page of an artist's albums.
func (a *app) loadAlbums(ref source.Ref) {
	d := a.artist(ref)
	if d.albumsPage.loading {
		return
	}
	d.albumsPage.loading, d.albumsPage.err = true, ""
	offset := len(d.albums)
	go func() {
		albums, more, err := catalogFor(ref.Source).ArtistAlbums(context.Background(), ref, albumsPage, offset)
		a.post(func() {
			d.albumsPage.loading = false
			if err != nil {
				d.albumsPage.err = "专辑加载失败"
				return
			}
			d.albums = append(d.albums, albums...)
			d.albumsPage.loaded, d.albumsPage.more = true, more && len(albums) > 0
		})
	}()
}

// loadEvents loads the next page of an artist's events, once their profile
// says whose they are.
func (a *app) loadEvents(ref source.Ref) {
	d := a.artist(ref)
	if d.profile == nil || d.profile.AccountID == 0 || d.eventsPage.loading {
		return
	}
	d.eventsPage.loading, d.eventsPage.err = true, ""
	uid, before := d.profile.AccountID, d.eventsBefore
	if !d.eventsPage.loaded {
		before = -1
	}
	go func() {
		events, last, more, err := catalogFor(ref.Source).ArtistEvents(context.Background(), source.Ref{Source: ref.Source, ID: strconv.FormatInt(uid, 10)}, eventsPage, before)
		a.post(func() {
			d.eventsPage.loading = false
			if err != nil {
				d.eventsPage.err = "动态加载失败"
				return
			}
			d.events = append(d.events, events...)
			d.eventsPage.loaded = true
			// A page that starts no earlier would load forever.
			d.eventsPage.more = more && len(events) > 0 && (before == -1 || last < before)
			d.eventsBefore = last
		})
	}()
}

// toggleFollow follows an artist, or unfollows them, at once, going back if
// NetEase refuses. Signed out, it asks the listener to sign in.
func (a *app) toggleFollow(id int64) {
	if !neteaseAccountShown() || a.viewRef(id).Source != source.SourceNetEase {
		return
	}
	d := a.artist(a.viewRef(id))
	if d.profile == nil || d.following {
		return
	}
	if a.profile == nil {
		a.openLogin()
		return
	}
	ar := d.profile
	follow := !ar.Followed
	ar.Followed, d.following = follow, true
	go func() {
		err := followArtist(id, follow)
		a.post(func() {
			d.following = false
			switch {
			case err != nil:
				ar.Followed = !follow
				a.toast = "操作失败，请稍后再试"
			case follow:
				a.toast = "已关注"
			default:
				a.toast = "已取消关注"
			}
		})
	}()
}

// artistPage shows who an artist is over their songs, the most popular or
// the newest, their albums or their events.
func (a *app) artistPage(c *ui.Context) {
	ref := a.route.ref
	d := a.artist(ref)
	if d.profile == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.loadArtist(ref) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.artistHeaderSkeleton(c, s) })
		return
	}
	header := func(c *ui.Context) { a.artistHeader(c, d) }
	switch a.artistTab {
	case artistAlbums:
		if !phone && !ref.Source.Private() {
			env := a.pageEnv(c)
			env.Foot = func(c *ui.Context) { a.pageFoot(c, &d.albumsPage, func() { a.loadAlbums(ref) }) }
			a.pages().Artist(env, a.artistScene(d))
			return
		}
		a.scrollPage(c, func() {
			header(c)
			if phone && ref.Source == source.SourceQQMusic {
				a.albumGrid(c, d.hotAlbums(len(d.profile.Songs)))
				return
			}
			a.albumGrid(c, d.albums)
			a.pageFoot(c, &d.albumsPage, func() { a.loadAlbums(ref) })
			if d.albumsPage.loaded && len(d.albums) == 0 {
				a.empty(c, "暂无专辑")
			}
		})
		return
	case artistEvents:
		a.scrollPage(c, func() {
			header(c)
			a.artistEvents(c, d)
		})
		return
	}
	songs := d.profile.Songs
	if a.artistTab == artistLatest {
		switch {
		case d.latest != nil:
			songs = d.latest
		case d.latestLoading:
			a.trackSkeleton(c, a.pageShimmer(c), true, header)
			return
		default:
			songs = nil
			header = func(c *ui.Context) {
				a.artistHeader(c, d)
				ui.Column(c).Padding(40, 0).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, d.latestErr).TextColor(a.palette(c).Muted).FontSize(13)
					if ui.Button(c.Key("retry"), "重试").Clicked() {
						a.loadLatest(ref)
					}
				})
			}
		}
	}
	if !phone && ref.Source.Private() {
		a.trackRows(c, songs, true, header)
		return
	}
	if !phone {
		a.pages().Artist(a.pageEnv(c), a.artistScene(d))
		return
	}
	if a.artistTab == artistHot {
		visible := len(songs)
		if !a.artistHotExpanded {
			visible = min(visible, phoneHotSongs)
		}
		a.trackRowsPreview(c, songs, visible, true, header, func(c *ui.Context) {
			ui.Column(c.Key("artist-footer")).FillWidth().Children(func() {
				if visible < len(songs) {
					p := a.palette(c)
					ui.ButtonBase(c.Key("more-hot")).Label("查看更多热门歌曲").FillWidth().Height(44).Justify(ui.Center).AlignItems(ui.Center).OnClick(func() {
						a.artistHotExpanded = true
					}).Children(func() { ui.Text(c, "查看更多  ›").FontSize(13).TextColor(p.Muted) })
				}
				a.phoneArtistAlbums(c, d)
			})
		})
		return
	}
	a.trackRows(c, songs, true, header)
}

// artistSongs is what the artist page's play buttons start: the songs its
// tab lists.
func (a *app) artistSongs(d *artistData) []catalogTrack {
	if a.artistTab == artistLatest && d.latest != nil {
		return d.latest
	}
	return d.profile.Songs
}

// artistScene describes an artist's page as the skin draws it.
func (a *app) artistScene(d *artistData) scene.Artist {
	ar := d.profile
	photo := ar.Avatar
	if photo == "" {
		photo = ar.PicURL
	}
	var meta []string
	if aka := distinct(append([]string{ar.Trans}, ar.Alias...)); len(aka) > 0 {
		meta = append(meta, strings.Join(aka, " / "))
	}
	if ar.MusicSize > 0 {
		meta = append(meta, fmt.Sprintf("%d 首歌曲", ar.MusicSize))
	}
	if ar.AlbumSize > 0 {
		meta = append(meta, fmt.Sprintf("%d 张专辑", ar.AlbumSize))
	}
	tabs := make([]scene.Tab, len(artistTabLabels))
	for i, label := range artistTabLabels {
		tabs[i] = scene.Tab{Label: label, Open: scene.Action{Kind: scene.PickArtistTab, Target: scene.Target{Page: scene.PageArtist, ID: ar.ID, Index: i}}}
	}
	cur := a.pl.Current()
	songs := a.artistSongs(d)
	rows := make([]scene.Track, len(songs))
	for i := range songs {
		tr := &songs[i]
		rows[i] = scene.Track{
			ID: tr.ID, Number: i + 1, Title: tr.Name, Alias: firstAlias(tr.Alias),
			Artists: sceneLinks(tr, tr.Artists), Album: sceneAlbum(tr),
			Picture: scene.Picture{URL: tr.Album.PicURL, PX: 96}, Covers: true,
			Length: clock(tr.Length()), Playing: cur != nil && cur.ID == tr.ID,
			Playable: a.canPlay(tr), Like: a.likeOf(tr), Reason: tr.Reason,
			Play: scene.Action{Kind: scene.PlayAt, Target: scene.Target{Page: scene.PageArtist, ID: ar.ID, Index: i}},
			Menu: a.songSceneMenu(tr, 0),
		}
	}
	ds := scene.Artist{
		Kind: "歌手", Title: ar.Name, Picture: scene.Picture{URL: photo, PX: 600}, Round: true,
		Meta: strings.Join(meta, " · "), Description: strings.TrimSpace(ar.BriefDesc),
		Play:     scene.Action{Kind: scene.PlayList, Target: scene.Target{Page: scene.PageArtist, ID: ar.ID}},
		Shuffle:  scene.Action{Kind: scene.ShuffleList, Target: scene.Target{Page: scene.PageArtist, ID: ar.ID}},
		Follow:   scene.Action{Kind: scene.ToggleFollow, Target: scene.Target{Page: scene.PageArtist, ID: ar.ID}},
		Followed: ar.Followed, Tabs: tabs, Active: a.artistTab, TabTitle: artistTabTitles[a.artistTab],
		SongsShown: a.artistTab != artistAlbums,
		Songs:      rows,
	}
	if a.artistTab == artistLatest && d.latest == nil {
		ds.Error = d.latestErr
		ds.Retry = scene.Action{Kind: scene.Retry, Target: scene.Target{Page: scene.PageArtist, ID: ar.ID}}
	}
	if a.artistTab == artistAlbums {
		ds.AlbumsShown = true
		ds.AlbumsEmpty = d.albumsPage.loaded && len(d.albums) == 0
		for _, al := range d.albums {
			meta := ""
			if al.PublishTime > 0 {
				meta = time.UnixMilli(al.PublishTime).Format("2006")
			}
			ds.Albums = append(ds.Albums, scene.AlbumCard{Key: al.ID, Name: al.Name, Meta: meta, Picture: scene.Picture{URL: al.PicURL, PX: 400}, Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageAlbum, ID: al.ID}}})
		}
	}
	return ds
}

var artistTabLabels = [...]string{"热门", "最新", "专辑", "动态"}

// scrollPage scrolls a page of cards and rows, inset as one of tracks is:
// a tab of a page that lists tracks puts its header in the same place.
func (a *app) scrollPage(c *ui.Context, content func()) {
	top, bottom := a.insets(c)
	ui.Scroll(c.Key(a.route)).TrackScroll(&a.pageScroll).Grow(1).Padding(top+a.shell().PageGap, a.pageInset(), bottom+32, a.pageInset()).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		content()
	})
}

// empty says a list has nothing in it.
func (a *app) empty(c *ui.Context, msg string) {
	a.styleOf().Empty(a.env(c), msg)
}

// artistPhotoSize is the width of an artist's round photo on their page.
const artistPhotoSize = 212

func (a *app) artistHeader(c *ui.Context, d *artistData) {
	p := a.palette(c)
	ar := d.profile
	// What the buttons play: the songs listed, or else the most popular.
	songs := ar.Songs
	if a.artistTab == artistLatest && d.latest != nil {
		songs = d.latest
	}
	if phone {
		a.artistHeaderPhone(c, ar, songs)
		return
	}
	photo := ar.Avatar
	if photo == "" {
		photo = ar.PicURL
	}
	var meta []string
	if aka := distinct(append([]string{ar.Trans}, ar.Alias...)); len(aka) > 0 {
		meta = append(meta, strings.Join(aka, " / "))
	}
	if ar.MusicSize > 0 {
		meta = append(meta, fmt.Sprintf("%d 首歌曲", ar.MusicSize))
	}
	if ar.AlbumSize > 0 {
		meta = append(meta, fmt.Sprintf("%d 张专辑", ar.AlbumSize))
	}
	a.styleOf().Collection(a.env(c), skin.Collection{
		Kind: "歌手", Title: ar.Name, Cover: skin.Cover{URL: photo, PX: 600}, Round: true, Bottom: 8,
		Meta:        func(c *ui.Context) { ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.Muted) },
		Description: strings.TrimSpace(ar.BriefDesc),
		Actions: func(c *ui.Context) {
			if pillButton(c.Key("play"), iconPlay, "播放", p.Accent, p.OnAccent).Clicked() {
				if a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.playQueue(songs)
			}
			if pillButton(c.Key("shuffle"), iconShuffle, "随机播放", p.Hover.Over(p.BG), p.Text).Clicked() {
				if !a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.playQueue(songs)
			}
			if a.route.ref.Source.Private() {
				a.privateStar(c, ar.ID, "artistId")
				return
			}
			icon, label := iconPlus, "关注"
			if ar.Followed {
				icon, label = iconCheck, "已关注"
			}
			if a.viewRef(ar.ID).Source == source.SourceNetEase && neteaseAccountShown() && pillButton(c.Key("follow"), icon, label, p.Hover.Over(p.BG), p.Text).Clicked() {
				a.toggleFollow(ar.ID)
			}
		},
		Tail: func(c *ui.Context) { a.artistTabs(c) },
	})
}

// artistTabs is what an artist's page lists, under their name.
func (a *app) artistTabs(c *ui.Context) {
	ui.Row(c).AlignItems(ui.Center).Margin(34, 0, 14, 0).Children(func() {
		ui.Text(c, artistTabTitles[a.artistTab]).FontSize(19).FontWeight(700).LetterSpacing(-0.3)
		ui.Spacer(c)
		if a.route.ref.Source.Private() || (phone && a.route.ref.Source == source.SourceQQMusic) {
			tab := 0
			if a.artistTab == artistAlbums {
				tab = 1
			}
			if a.segmented(c.Key("tab"), &tab, "热门", "专辑") {
				a.artistTab = []int{artistHot, artistAlbums}[tab]
				a.loadArtist(a.route.ref)
			}
			return
		}
		if a.segmented(c.Key("tab"), &a.artistTab, "热门", "最新", "专辑", "动态") {
			a.loadArtist(a.route.ref)
		}
	})
}

var artistTabTitles = [...]string{"歌曲", "歌曲", "专辑", "动态"}

// artistHeaderPhone keeps the live follow and playback actions in a compact header.
func (a *app) artistHeaderPhone(c *ui.Context, ar *catalogArtistProfile, songs []catalogTrack) {
	p := a.palette(c)
	photo := ar.Avatar
	if photo == "" {
		photo = ar.PicURL
	}
	a.styleOf().Collection(a.env(c), skin.Collection{
		Kind: "ARTIST", Title: ar.Name, Cover: skin.Cover{URL: photo, PX: 240}, Round: true, Compact: true,
		Description: strings.TrimSpace(ar.BriefDesc), Expanded: a.collectionExpanded,
		OnExpand: func() { a.collectionExpanded = !a.collectionExpanded },
		Meta: func(c *ui.Context) {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Textf(c, "%d 首歌曲", max(ar.MusicSize, len(ar.Songs))).FontSize(11).TextColor(p.Muted)
				if a.route.ref.Source.Private() {
					a.privateStar(c, ar.ID, "artistId")
					return
				}
				if a.viewRef(ar.ID).Source != source.SourceNetEase || !neteaseAccountShown() {
					return
				}
				label := "+ 关注"
				if ar.Followed {
					label = "已关注"
				}
				ui.ButtonBase(c.Key("follow")).Label("关注歌手").Checked(ar.Followed).Padding(5, 10).Radius(12).Background(p.Text.Alpha(.08)).OnClick(func() { a.toggleFollow(ar.ID) }).Children(func() { ui.Text(c, label).FontSize(11) })
			})
			meta := ""
			if ar.AlbumSize > 0 {
				meta = fmt.Sprintf("%d 张专辑", ar.AlbumSize)
			}
			if aka := distinct(append([]string{ar.Trans}, ar.Alias...)); len(aka) > 0 {
				if meta != "" {
					meta = " · " + meta
				}
				meta = strings.Join(aka, " / ") + meta
			}
			if meta != "" {
				ui.Text(c, meta).FontSize(11).TextColor(p.Muted)
			}
		},
	})
	if a.artistTab == artistAlbums || a.artistTab == artistEvents {
		a.artistTabs(c)
		return
	}
	title := "热门歌曲"
	if a.artistTab == artistLatest {
		title = "最新歌曲"
	}
	a.phoneTrackHeading(c, title, songs, func(m *ui.Menu) {
		if len(songs) > 0 && m.Item("随机播放").Chosen() {
			a.playCollection(songs, true)
		}
		for tab, label := range []string{"热门歌曲", "最新歌曲", "全部专辑", "动态"} {
			if a.route.ref.Source == source.SourceQQMusic {
				if tab != artistAlbums || len(dedupHotAlbums(ar.Songs, nil, 1)) == 0 {
					continue
				}
				label = "热门专辑"
			}
			if a.route.ref.Source.Private() && (tab == artistLatest || tab == artistEvents) {
				continue
			}
			if tab != a.artistTab && m.Item(label).Chosen() {
				a.artistTab = tab
				a.trackList = ui.ListState{}
				a.loadArtist(a.viewRef(ar.ID))
			}
		}
	})
}

// Rank distinct albums by their first hot song, not by the most recent release.
func (d *artistData) hotAlbums(limit int) []catalogAlbumProfile {
	return dedupHotAlbums(d.profile.Songs, d.albums, limit)
}

func dedupHotAlbums(songs []catalogTrack, albums []catalogAlbumProfile, limit int) []catalogAlbumProfile {
	seen := make(map[int64]bool)
	var out []catalogAlbumProfile
	add := func(al catalogAlbumProfile) {
		if al.ID != 0 && al.Name != "" && !seen[al.ID] {
			seen[al.ID] = true
			out = append(out, al)
		}
	}
	for i := range songs {
		if len(out) == limit {
			break
		}
		add(catalogAlbumProfile{Album: songs[i].Album})
	}
	for i := range albums {
		if len(out) == limit {
			break
		}
		add(albums[i])
	}
	return out
}

func (a *app) phoneArtistAlbums(c *ui.Context, d *artistData) {
	p := a.palette(c)
	albums := d.hotAlbums(phoneHotAlbums + 1)
	qq := a.route.ref.Source == source.SourceQQMusic
	if len(albums) == 0 && (qq || d.profile.AlbumSize == 0) {
		return
	}
	ui.Column(c).FillWidth().Padding(16, 16, 8, 16).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			a.phoneSectionTitle(c, "热门专辑")
			ui.Spacer(c)
			label, text := "全部专辑", "查看全部  ›"
			if qq {
				if len(albums) <= phoneHotAlbums {
					return
				}
				label, text = "更多热门专辑", "查看更多  ›"
			}
			ui.ButtonBase(c.Key("all-albums")).Label(label).Padding(8, 0).OnClick(func() {
				a.artistTab = artistAlbums
				a.trackList = ui.ListState{}
				a.loadArtist(a.route.ref)
			}).Children(func() { ui.Text(c, text).FontSize(11).TextColor(p.Muted) })
		})
		for _, album := range albums[:min(len(albums), phoneHotAlbums)] {
			ref := a.viewRef(album.ID)
			ui.ButtonBase(c.Key(album.ID)).Label("打开专辑 " + album.Name).FillWidth().Gap(13).AlignItems(ui.Center).OnClick(func() { a.open(route{page: pageAlbum, ref: ref}) }).Children(func() {
				a.cover(c, album.PicURL, 200, 72, 7).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Gap(7).Children(func() {
					ui.Text(c, album.Name).FontSize(15).FontWeight(650).SingleLine()
					ui.Text(c, d.profile.Name+" · 专辑").FontSize(11).TextColor(p.Muted).SingleLine()
				})
			})
		}
	})
}

func (a *app) artistHeaderSkeleton(c *ui.Context, s shimmer) {
	if phone {
		a.collectionHeaderSkeleton(c, s, true)
		phoneTrackHeadingSkeleton(c, s)
		return
	}
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 8, 0).Children(func() {
		s.bone(c, artistPhotoSize/2).Size(artistPhotoSize, artistPhotoSize)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			s.text(c, 12, 1.3).Width(24)
			s.text(c, 30, 1.2).WidthPercent(32)
			s.text(c, 13, 1.3).Width(160)
			ui.Column(c).Margin(2, 0, 0, 0).Children(func() {
				s.text(c, 12.5, 1.45).WidthPercent(78)
				s.text(c, 12.5, 1.45).WidthPercent(52)
			})
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				s.bone(c, 18).Size(92, 36)
				s.bone(c, 18).Size(120, 36)
			})
		})
	})
	a.section(c, "歌曲")
}

// distinct returns ss without empty strings, nor any after its first: an
// artist's translated name is often among their aliases too.
func distinct(ss []string) []string {
	var out []string
	for _, s := range ss {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
