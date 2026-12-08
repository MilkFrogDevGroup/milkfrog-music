package app

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

// searchGroup is one source's part of a multi-source search. It becomes
// drawable as soon as that source answers, while the others keep loading.
type searchGroup struct {
	info    source.SourceInfo
	res     source.SearchResult
	tracks  []catalogTrack
	loading bool
	err     string
}

// aggregateSearchSources returns the enabled sources that declare the search
// kind, in the listener's source order.
func aggregateSearchSources(kind catalogSearchType) []source.SourceInfo {
	capability := aggregateSearchCapability(kind)
	if capability == 0 {
		return nil
	}
	var out []source.SourceInfo
	for _, info := range source.DefaultRegistry().EnabledSources() {
		if info.Capabilities.Features&capability != 0 {
			out = append(out, info)
		}
	}
	return out
}

func aggregateSearchCapability(kind catalogSearchType) source.CapabilitySet {
	switch kind {
	case catalogSearchSongs:
		return source.CapSearchTracks
	case catalogSearchAlbums:
		return source.CapSearchAlbums
	case catalogSearchArtists:
		return source.CapSearchArtists
	case catalogSearchPlaylists:
		return source.CapSearchPlaylists
	case catalogSearchUsers:
		return source.CapSearchUsers
	case catalogSearchPodcasts:
		return source.CapSearchPodcasts
	default:
		return 0
	}
}

// loadAggregateSearch starts one search across every eligible source. Each
// group lands on the main thread as its source answers, so the page never
// waits for the slowest source's timeout before drawing anything.
func (a *app) loadAggregateSearch(r route, d *searchData, infos []source.SourceInfo) {
	d.grouped = true
	d.page.loading = true
	d.groups = make([]*searchGroup, 0, len(infos))
	for _, info := range infos {
		d.groups = append(d.groups, &searchGroup{info: info, loading: true})
	}
	req := source.AggregateSearchRequest{Query: r.query, Kind: sourceSearchKind(r.kind)}
	go func() {
		source.SearchSourcesEach(context.Background(), source.DefaultRegistry(), req, func(group source.AggregateSearchGroup) {
			a.post(func() { d.applyAggregateGroup(group) })
		})
	}()
}

// applyAggregateGroup fills the matching source's block and leaves the rest
// of the page alone. A source's failure is local to its block.
func (d *searchData) applyAggregateGroup(group source.AggregateSearchGroup) {
	for _, slot := range d.groups {
		if slot.info.ID != group.Source {
			continue
		}
		slot.loading = false
		if group.Err != nil {
			slot.err = "暂时不可用"
			log.Printf("search: source %q: %v", group.Source, group.Err)
			continue
		}
		slot.res = group.Result
		slot.tracks = aggregateTracks(group.Result.Tracks)
	}
	loading := false
	for _, slot := range d.groups {
		loading = loading || slot.loading
	}
	d.page.loading, d.page.loaded = loading, !loading
}

// aggregateTracks converts each source track to the compatibility row model
// the player and existing song menus still take. A ref without a numeric id
// cannot enter that model and is left out rather than becoming song zero.
func aggregateTracks(tracks []source.Track) []catalogTrack {
	out := make([]catalogTrack, 0, len(tracks))
	for _, track := range tracks {
		id, err := legacyID(track.Ref)
		if err != nil {
			continue
		}
		row := catalogTrack{
			ID:          id,
			Name:        track.Title,
			Alias:       append([]string(nil), track.Aliases...),
			Duration:    int64(track.Duration / time.Millisecond),
			Description: track.Description,
			Reason:      track.RecommendationReason,
		}
		for _, artist := range track.Artists {
			row.Artists = append(row.Artists, netease.Artist{Name: artist.Name})
		}
		if track.Album != nil {
			row.Album.Name, row.Album.PicURL = track.Album.Title, track.Album.CoverURL
		}
		if row.Album.PicURL == "" {
			row.Album.PicURL = track.CoverURL
		}
		if track.EpisodeRef != nil {
			row.ProgramID, _ = legacyID(*track.EpisodeRef)
		}
		if track.PodcastRef != nil {
			row.PodcastID, _ = legacyID(*track.PodcastRef)
		}
		ids := &catalogIDs{}
		row.Privilege, row.Fee = catalogPrivilegeFromSource(ids, track)
		out = append(out, row)
	}
	return out
}

// groupedSubtitle says how many sources are still coming, or how many
// results already arrived across all of them.
func (d *searchData) groupedSubtitle(kind catalogSearchType) string {
	total, loading := 0, false
	for _, group := range d.groups {
		loading = loading || group.loading
		if group.err == "" {
			total += group.resultCount(kind)
		}
	}
	if loading {
		if len(d.groups) == 1 {
			return "搜索"
		}
		return fmt.Sprintf("搜索 · %d 个音源", len(d.groups))
	}
	return fmt.Sprintf("搜索 · 找到 %d %s", total, searchUnit(kind))
}

func (g *searchGroup) resultCount(kind catalogSearchType) int {
	switch kind {
	case catalogSearchSongs:
		return len(g.res.Tracks)
	case catalogSearchAlbums:
		return len(g.res.Albums)
	case catalogSearchArtists:
		return len(g.res.Artists)
	case catalogSearchPlaylists:
		return len(g.res.Playlists)
	case catalogSearchUsers:
		return len(g.res.Users)
	case catalogSearchPodcasts:
		return len(g.res.Podcasts)
	default:
		return 0
	}
}

func searchUnit(kind catalogSearchType) string {
	for _, searchKind := range searchKinds {
		if searchKind.kind == kind {
			return searchKind.unit
		}
	}
	return "条结果"
}

// aggregateSearchPage draws one section per source. The header and source
// names appear at once; each source's results fill in when that source
// answers.
func (a *app) aggregateSearchPage(c *ui.Context, r route, d *searchData) {
	top, bottom := a.insets(c)
	scroll := ui.Scroll(c.Key("search")).TrackScroll(&a.pageScroll).Grow(1).
		Padding(top+a.shell().PageGap, a.pageInset(), bottom+32, a.pageInset()).
		ScrollbarInsets(top, 0, bottom, 0)
	scroll.Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		a.searchHeader(c, d)
		for _, group := range d.groups {
			if len(d.groups) > 1 {
				a.aggregateSearchHeader(c, group, r.kind)
			}
			switch {
			case group.loading:
				a.aggregateSearchNote(c, "正在搜索…")
			case group.err != "":
				a.aggregateSearchNote(c, group.err)
			case group.resultCount(r.kind) == 0:
				a.aggregateSearchNote(c, "没有找到结果")
			default:
				a.aggregateSearchGroup(c, r.kind, group)
			}
		}
	})
}

// aggregateSearchHeader names one source above its results: its logo, name,
// and how many results it has once it answers. It follows the source switcher
// spec at 28 high, a 16 logo, and no tile or divider of its own; it scrolls
// with the page instead of sticking.
func (a *app) aggregateSearchHeader(c *ui.Context, group *searchGroup, kind catalogSearchType) {
	p := a.palette(c)
	name := group.info.DisplayName
	if name == "" {
		name = string(group.info.ID)
	}
	count := ""
	if !group.loading && group.err == "" {
		count = fmt.Sprintf("%d%s", group.resultCount(kind), searchCountUnit(kind))
	}
	ui.Row(c.Key("search-source:"+string(group.info.ID))).Height(28).Margin(20, 0, 8, 0).Gap(8).AlignItems(ui.Center).Children(func() {
		sourceMark(c, group.info.ID, name, 16, p.Text, 1)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, name).FontSize(13.5).FontWeight(600).TextColor(p.Text).SingleLine()
			if count != "" {
				ui.Text(c, count).FontSize(12).TextColor(p.Muted).SingleLine()
			}
		})
	})
}

// searchCountUnit is the short noun after a grouped source's result count.
func searchCountUnit(kind catalogSearchType) string {
	switch kind {
	case catalogSearchSongs:
		return " 首"
	case catalogSearchAlbums:
		return " 张"
	case catalogSearchArtists, catalogSearchUsers:
		return " 位"
	case catalogSearchPlaylists, catalogSearchPodcasts:
		return " 个"
	default:
		return " 条"
	}
}

func (a *app) aggregateSearchNote(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(13).TextColor(a.palette(c).Muted).Margin(0, 0, 18, 0)
}

func (a *app) aggregateSearchGroup(c *ui.Context, kind catalogSearchType, group *searchGroup) {
	switch kind {
	case catalogSearchSongs:
		a.aggregateSearchSongs(c, group)
	case catalogSearchArtists:
		ui.Grid(c.Key(group.info.ID+"-artists")).Columns(a.columns(c, 132)).GapX(20).GapY(28).Margin(0, 0, 18, 0).Children(func() {
			for _, artist := range group.res.Artists {
				cover := artist.AvatarURL
				if cover == "" {
					cover = artist.HeaderURL
				}
				card := skin.ArtistCard{Name: artist.Name, Cover: skin.Cover{URL: cover, PX: 400}}
				if a.styleOf().ArtistCard(a.env(c.Key(artist.Ref.ID)), card).Clicked() {
					a.open(route{page: pageArtist, ref: artist.Ref})
				}
			}
		})
	case catalogSearchAlbums:
		ui.Grid(c.Key(group.info.ID+"-albums")).Columns(a.columns(c, 156)).GapX(20).GapY(28).Margin(0, 0, 18, 0).Children(func() {
			for _, album := range group.res.Albums {
				card := skin.AlbumCard{Name: album.Title, Meta: aggregateAlbumMeta(album), Cover: skin.Cover{URL: album.CoverURL, PX: 400}}
				if a.styleOf().AlbumCard(a.env(c.Key(album.Ref.ID)), card).Clicked() {
					a.open(route{page: pageAlbum, ref: album.Ref})
				}
			}
		})
	case catalogSearchPlaylists:
		ui.Grid(c.Key(group.info.ID+"-playlists")).Columns(a.columns(c, 156)).GapX(20).GapY(28).Margin(0, 0, 18, 0).Children(func() {
			for _, playlist := range group.res.Playlists {
				sub := fmt.Sprintf("%d 首", playlist.TrackCount)
				if playlist.Owner.Name != "" {
					sub += " · " + playlist.Owner.Name
				}
				count := ""
				if playlist.PlayCount > 0 {
					count = plays(float64(playlist.PlayCount))
				}
				card := skin.Card{Name: playlist.Title, Sub: sub, Cover: skin.Cover{URL: playlist.CoverURL, PX: 400}, PlayCount: count,
					Play: func() { a.open(route{page: pagePlaylist, ref: playlist.Ref}) }}
				if a.styleOf().PlaylistCard(a.env(c.Key(playlist.Ref.ID)), card).Clicked() {
					a.open(route{page: pagePlaylist, ref: playlist.Ref})
				}
			}
		})
	case catalogSearchUsers:
		ui.Column(c.Key(group.info.ID+"-users")).Gap(4).Margin(0, 0, 18, 0).Children(func() {
			for _, user := range group.res.Users {
				row := skin.UserRow{Name: user.Name, Signature: user.Signature, Cover: skin.Cover{URL: user.AvatarURL, PX: 120}}
				if a.styleOf().UserRow(a.env(c.Key(user.Ref.ID)), row).Clicked() {
					a.open(route{page: pageUser, ref: user.Ref})
				}
			}
		})
	case catalogSearchPodcasts:
		ui.Column(c.Key(group.info.ID+"-podcasts")).Gap(4).Margin(0, 0, 18, 0).Children(func() {
			for _, podcast := range group.res.Podcasts {
				meta := []string{fmt.Sprintf("%d 期", podcast.EpisodeCount)}
				if podcast.Host.Name != "" {
					meta = append([]string{podcast.Host.Name}, meta...)
				}
				row := skin.PodcastRow{Name: podcast.Title, Meta: strings.Join(meta, " · "), Description: podcast.Description,
					Cover: skin.Cover{URL: podcast.CoverURL, PX: 160}}
				if a.styleOf().PodcastRow(a.env(c.Key(podcast.Ref.ID)), row).Clicked() {
					a.open(route{page: pagePodcast, ref: podcast.Ref})
				}
			}
		})
	}
}

func (a *app) aggregateSearchSongs(c *ui.Context, group *searchGroup) {
	tracks := group.tracks
	cur := a.pl.Current()
	w, _ := c.Size()
	wide := w-a.sideWidth() > 820
	ui.Column(c.Key(group.info.ID+"-songs")).Gap(2).Margin(0, 0, 18, 0).Children(func() {
		for i := range tracks {
			tr := &tracks[i]
			playing := cur != nil && cur.ID == tr.ID
			e := a.env(c.Key(i))
			e.Do = a.do
			e.Bars = func(c *ui.Context) { a.nowPlayingBars(c) }
			row := a.styleOf().TrackRow(e, trackOf(tr, i+1, true, wide, playing, a.canPlay(tr), a.likeOf(tr)))
			row.ContextMenu(a.collectionItems(tr, 0))
			if row.Clicked() && a.canPlay(tr) {
				a.pl.PlayQueueTrack(tracks, i)
			}
		}
	})
}

func aggregateAlbumMeta(album source.Album) string {
	var meta []string
	for _, artist := range album.Artists {
		if artist.Name != "" {
			meta = append(meta, artist.Name)
		}
	}
	if !album.ReleasedAt.IsZero() {
		meta = append(meta, album.ReleasedAt.Format("2006"))
	}
	return strings.Join(meta, " · ")
}
