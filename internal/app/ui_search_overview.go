package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
)

func (r route) sourceID() source.SourceID {
	if r.searchSource != "" {
		return r.searchSource
	}
	return catalogActiveSourceID()
}

func (r route) supportsSearch(kind catalogSearchType) bool {
	feature, _ := catalogSearchCapability(sourceSearchKind(kind))
	for _, s := range source.DefaultRegistry().EnabledSources() {
		if s.ID == r.sourceID() {
			return s.Capabilities.Features&feature != 0
		}
	}
	return r.sourceID() == source.SourceNetEase
}

func (a *app) viewRef(id int64) source.Ref {
	ref := refFromID(id)
	if id < 0 || id >= 1<<61 {
		return ref
	}
	if a.route.page == pageSearch && a.route.searchSource != "" {
		ref.Source = a.route.searchSource
	} else if a.route.ref.Source != "" && id < qqPageKey(1) {
		ref.Source = a.route.ref.Source
	}
	return ref
}

func (a *app) desktopSearchOverview(c *ui.Context) {
	a.scrollPage(c, func() { ui.Column(c).FillWidth().Gap(18).Children(func() { a.searchOverview(c, a.route) }) })
}

func (a *app) searchSourceSelector(c *ui.Context, r route) {
	var infos []source.SourceInfo
	active := 0
	for _, s := range source.DefaultRegistry().EnabledSources() {
		if s.Capabilities.Features&source.CapSearchTracks == 0 {
			continue
		}
		if s.ID == r.sourceID() {
			active = len(infos)
		}
		infos = append(infos, s)
	}
	if len(infos) < 2 {
		return
	}
	pick := func(i int) {
		if i == active {
			return
		}
		r.searchSource = infos[i].ID
		if r.searchSource == catalogActiveSourceID() {
			r.searchSource = ""
		}
		a.show(r)
	}
	p := a.palette(c)
	ui.Row(c).Wrap().FillWidth().Radius(14).Background(p.Sidebar).Padding(7, 12).Gap(6).Children(func() {
		for i, s := range infos {
			btn := ui.ButtonBase(c.Key(s.ID)).Grow(1).MinWidth(74).Height(32).Center().Gap(5).Radius(9).Label("搜索源 " + s.DisplayName).Checked(i == active).OnClick(func() { pick(i) })
			fg := p.Muted
			if i == active {
				btn.Background(p.Hover)
				fg = a.selectedText(c)
			}
			btn.Children(func() {
				a.sourceMark(c, s.ID, s.DisplayName, 15, fg, 1)
				ui.Text(c, s.DisplayName).FontSize(12).TextColor(fg).SingleLine()
			})
		}
	})
}

type searchHit struct {
	kind                 catalogSearchType
	index                int
	name, sub, art, back string
	id                   int64
}

func searchHits(res *catalogSearchResult, kind catalogSearchType) []searchHit {
	var hits []searchHit
	switch kind {
	case catalogSearchArtists:
		for _, v := range res.Artists {
			art := v.Avatar
			if art == "" {
				art = v.PicURL
			}
			sub := strings.Join(v.Alias, " / ")
			if v.MusicSize+v.AlbumSize > 0 {
				sub = strings.TrimSpace(sub + fmt.Sprintf("  %d 首歌曲 · %d 张专辑", v.MusicSize, v.AlbumSize))
			}
			hits = append(hits, searchHit{name: v.Name, sub: sub, art: art, back: v.PicURL, id: v.ID})
		}
	case catalogSearchSongs:
		for _, v := range res.Songs {
			hits = append(hits, searchHit{name: v.Name, sub: v.ArtistNames(), art: v.Album.PicURL, id: v.ID})
		}
	case catalogSearchAlbums:
		for _, v := range res.Albums {
			hits = append(hits, searchHit{name: v.Name, sub: v.ArtistNames(), art: v.PicURL, id: v.ID})
		}
	case catalogSearchPlaylists:
		for _, v := range res.Playlists {
			hits = append(hits, searchHit{name: v.Name, sub: v.Creator.Nickname, art: v.Cover(), id: v.ID})
		}
	}
	return hits
}

func (a *app) bestSearchHit(r route) (best searchHit) {
	score := -1
	query := strings.ToLower(r.query)
	for _, kind := range []catalogSearchType{catalogSearchArtists, catalogSearchSongs, catalogSearchAlbums, catalogSearchPlaylists} {
		r.kind = kind
		d := a.searches[r]
		if d == nil {
			continue
		}
		if n := d.res.Len(); n != d.ranked {
			d.ranked = n
			d.score = -1
			for i, h := range searchHits(&d.res, kind) {
				rank := 0
				name := strings.ToLower(h.name)
				switch {
				case name == query:
					rank = 100
				case strings.HasPrefix(name, query):
					rank = 65
				case strings.Contains(name, query):
					rank = 45
				}
				if kind == catalogSearchSongs {
					rank += 5
				}
				if kind == catalogSearchArtists && name == query {
					rank += 10
				}
				rank -= min(i, 20)
				if rank > d.score && h.name != "" {
					d.best, d.score = h, rank
					d.best.kind, d.best.index = kind, i
				}
			}
		}
		if d.best.kind != 0 && d.score > score {
			best, score = d.best, d.score
		}
	}
	return
}

func (a *app) playSearchHit(r route, h searchHit, shuffle bool) {
	play := func(tracks []catalogTrack) {
		if len(tracks) == 0 {
			a.toast = "没有可播放的歌曲"
			return
		}
		if a.pl.Shuffle() != shuffle {
			a.pl.ToggleShuffle()
		}
		a.playQueue(tracks)
	}
	if h.kind == catalogSearchSongs {
		r.kind = h.kind
		d := a.searches[r]
		if d != nil {
			play(d.res.Songs[h.index : h.index+1])
		}
		return
	}
	ref := a.viewRef(h.id)
	catalog := catalogFor(ref.Source)
	go func() {
		var tracks []catalogTrack
		var err error
		ctx := context.Background()
		switch h.kind {
		case catalogSearchArtists:
			var ar *catalogArtistProfile
			ar, err = catalog.Artist(ctx, ref)
			if ar != nil {
				tracks = ar.Songs
			}
		case catalogSearchAlbums:
			var al *catalogAlbumProfile
			al, err = catalog.Album(ctx, ref)
			if al != nil {
				tracks = al.Songs
			}
		case catalogSearchPlaylists:
			var pl *catalogPlaylist
			pl, err = catalog.Playlist(ctx, ref)
			if pl != nil {
				tracks = pl.Tracks
			}
		}
		a.post(func() {
			if a.route != r {
				return
			}
			if err != nil {
				a.toast = "加载歌曲失败，请重试"
				return
			}
			play(tracks)
		})
	}()
}

func (a *app) searchBanner(c *ui.Context, r route, h searchHit) {
	p := a.palette(c)
	label := ""
	for _, k := range searchKinds {
		if k.kind == h.kind {
			label = k.label
		}
	}
	bg := h.back
	if bg == "" {
		bg = h.art
	}
	white := ui.RGB(255, 255, 255)
	deep, _, _ := dailyColors(a.art.get(artworkSize(bg, 960), false))
	ui.Box(c).FillWidth().Height(166).Radius(18).Clip().Background(deep).Children(func() {
		ui.Box(c).Absolute().Right(0).Top(0).Bottom(0).WidthPercent(60).Children(func() { a.coverFill(c, bg, 960) })
		ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Right(0).Radius(18).LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: deep, At: 0}, {Color: deep, At: .4}, {Color: deep.Alpha(.75), At: .57}, {Color: deep.Alpha(.08), At: .9}}})
		ui.Row(c).Absolute().Top(0).Bottom(0).Left(16).Right(16).AlignItems(ui.Center).Gap(14).Children(func() {
			a.cover(c, h.art, 200, 66, 33).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, label).FontSize(12).TextColor(white)
				ui.Text(c, h.name).FontSize(24).FontWeight(750).TextColor(white).SingleLine()
				if h.sub != "" {
					ui.Text(c, h.sub).FontSize(12).TextColor(white).SingleLine()
				}
				ui.Row(c).Gap(8).Children(func() {
					for i, text := range []string{"播放", "随机播放"} {
						if i == 1 && h.kind == catalogSearchSongs {
							break
						}
						ui.ButtonBase(c.Key(text)).Label(label+text).Padding(5, 12).Radius(14).Background(p.Sidebar).OnClick(func() { a.playSearchHit(r, h, i == 1) }).Children(func() { ui.Text(c, text).TextColor(p.Text).FontSize(12) })
					}
				})
			})
		})
	})
}

func (a *app) searchOverview(c *ui.Context, r route) {
	if h := a.bestSearchHit(r); h.kind != 0 {
		a.searchBanner(c.Key("best"), r, h)
	}
	a.searchSourceSelector(c.Key("sources"), r)
	found := false
	module := func(kind catalogSearchType) {
		part := r
		part.kind = kind
		if d := a.searches[part]; d != nil {
			found = a.phoneSearchGroup(c.Key(kind), part, d, true) || found
		}
	}
	module(catalogSearchPlaylists)
	if !phone && !a.narrow(c) {
		ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Start).Children(func() {
			for _, k := range []catalogSearchType{catalogSearchAlbums, catalogSearchSongs} {
				ui.Column(c.Key(k)).Grow(1).Basis(0).MinWidth(0).Children(func() { module(k) })
			}
		})
	} else {
		module(catalogSearchSongs)
		module(catalogSearchAlbums)
	}
	module(catalogSearchArtists)
	module(catalogSearchUsers)
	module(catalogSearchPodcasts)
	if !found {
		a.phoneSearchEmpty(c)
	}
}
