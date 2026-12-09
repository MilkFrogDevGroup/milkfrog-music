package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	searchOverviewCount = 4
	phoneSearchDebounce = 500 * time.Millisecond
)

// Edit the current search rather than stacking one route for every keystroke or tab.
func (a *app) changePhoneSearch(query string, kind catalogSearchType, remember bool) {
	query = strings.TrimSpace(query)
	if query == "" {
		kind = 0
	}
	r := route{page: pageSearch, query: query, kind: kind}
	a.phoneSearchDue = time.Time{}
	if remember && query != "" {
		a.rememberSearch(query)
	}
	if r != a.route {
		// Only navigation (show) replaces the input buffer. Publishing a search
		// must not reset selection or an Android IME composition by writing the
		// trimmed keyword back into the bound text field.
		a.route, a.searched = r, r
		a.loadSearch(r, false)
		a.scrolled = r
		a.pageScroll = ui.ScrollState{}
	}
}

func (a *app) phoneSearchPage(c *ui.Context) {
	p := a.palette(c)
	ui.Column(c.Key("milk-search-header")).FillWidth().Padding(3, 20, 10, 20).Gap(12).Shrink(0).Children(func() {
		ui.Row(c).FillWidth().Height(46).PaddingX(12).Radius(16).Background(p.Hover).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, iconSearch).Size(19, 19).TextColor(a.selectedText(c)).Shrink(0)
			in := ui.TextInputBase(c.Key("query"), &a.query).Bind(&a.searchBox).Grow(1).MinWidth(0).Height(40).PaddingX(2).FontSize(14).Label("搜索关键词").Placeholder("歌曲、歌手、专辑或歌单").Keyboard(ui.KeyboardSearch).ReturnKey(ui.ReturnSearch).Capitalize(ui.CapitalizeNone)
			if in.Submitted() {
				a.changePhoneSearch(a.query, a.route.kind, true)
			} else if in.Changed() {
				a.phoneSearchDue = c.Now().Add(phoneSearchDebounce)
			}
			if a.query != "" {
				iconButton(c.Key("clear"), iconX, 19, p.Muted, "清空搜索").OnClick(func() { a.query = ""; a.changePhoneSearch("", 0, false) })
			}
		})
		if strings.TrimSpace(a.query) != "" {
			ui.Row(c).FillWidth().Gap(5).Children(func() {
				a.phoneSearchTab(c.Key("all"), "综合", 0)
				for _, tab := range searchKinds[:searchOverviewCount] {
					a.phoneSearchTab(c.Key(tab.kind), tab.label, tab.kind)
				}
			})
		}
	})
	if !a.phoneSearchDue.IsZero() {
		if delay := a.phoneSearchDue.Sub(c.Now()); delay > 0 {
			c.After(delay)
		} else {
			query := strings.TrimSpace(a.query)
			if query != a.route.query {
				a.changePhoneSearch(query, 0, false)
			} else {
				a.phoneSearchDue = time.Time{}
			}
		}
	}
	r := a.route
	_, clearance := a.insets(c)
	phoneElasticScroll(c, r, &a.pageScroll, func() {
		ui.Scroll(c.Key(r)).TrackScroll(&a.pageScroll).Grow(1).MinHeight(0).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Padding(5, 20, 24+clearance, 20).Gap(15).Children(func() {
				if r.query == "" {
					a.phoneSearchHistory(c)
					return
				}
				// Keep these existing searches available without adding a sixth primary tab.
				if d := a.searches[r]; d != nil && !d.grouped && (r.kind == catalogSearchUsers || r.kind == catalogSearchPodcasts) {
					if r.kind == catalogSearchUsers {
						for i := range d.res.Users {
							a.userRow(c.Key(d.res.Users[i].UserID), &d.res.Users[i])
						}
					} else {
						for i := range d.res.Podcasts {
							a.podcastRow(c.Key(d.res.Podcasts[i].ID), &d.res.Podcasts[i])
						}
					}
					a.pageFoot(c, &d.page, func() { a.moreResults(r, d) })
					if d.page.loaded && d.res.Len() == 0 {
						a.phoneSearchEmpty(c)
					}
					return
				}
				if r.kind != 0 {
					if d := a.searches[r]; d != nil && a.phoneSearchGroup(c.Key(r.kind), r, d, false) {
						return
					}
					a.phoneSearchEmpty(c)
					return
				}
				found := false
				for _, k := range searchKinds[:searchOverviewCount] {
					part := route{page: pageSearch, query: r.query, kind: k.kind}
					if d := a.searches[part]; d != nil {
						found = a.phoneSearchGroup(c.Key(k.kind), part, d, true) || found
					}
				}
				if !found {
					a.phoneSearchEmpty(c)
				}
				ui.Row(c).Gap(8).Children(func() {
					for _, tab := range searchKinds[searchOverviewCount:] {
						ui.ButtonBase(c.Key(tab.kind)).Label("搜索" + tab.label).Padding(8).OnClick(func() { a.changePhoneSearch(r.query, tab.kind, true) }).Children(func() { ui.Text(c, "搜索"+tab.label+" ›").FontSize(11).TextColor(a.selectedText(c)) })
					}
				})
			})
		})
	})
}

func (a *app) phoneSearchTab(c *ui.Context, label string, kind catalogSearchType) {
	p := a.palette(c)
	bg, fg := p.Sidebar, p.Text
	active := a.route.kind == kind
	if active {
		bg, fg = p.Accent, p.OnAccent
	}
	ui.ButtonBase(c).Label("搜索分类 " + label).Checked(active).Grow(1).MinWidth(0).Height(34).Radius(12).Background(bg).TextColor(fg).Center().OnClick(func() { a.changePhoneSearch(a.query, kind, true) }).Children(func() { ui.Text(c, label).FontSize(12).FontWeight(650) })
}

func (a *app) phoneSearchHistory(c *ui.Context) {
	p := a.palette(c)
	ui.Column(c).FillWidth().Padding(16).Gap(8).Radius(18).Background(p.Sidebar).Children(func() {
		ui.Text(c, "从一首喜欢的歌找起").FontSize(17).FontWeight(700)
		if len(a.settings.SearchHistory) == 0 {
			ui.Text(c, "输入歌名、歌手或专辑来搜索").FontSize(11).TextColor(p.Muted)
			return
		}
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "最近搜索").FontSize(11).TextColor(p.Muted).Grow(1)
			iconButton(c.Key("clear-history"), iconTrash, 15, p.Muted, "清空最近搜索").OnClick(a.clearSearchHistory)
		})
		ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
			for _, term := range a.settings.SearchHistory {
				ui.ButtonBase(c.Key(term)).Label("搜索 " + term).Height(34).PaddingX(9).Radius(12).Background(p.Hover).Center().OnClick(func() { a.query = term; a.changePhoneSearch(term, 0, true) }).Children(func() { ui.Text(c, term).FontSize(11).FontWeight(600).SingleLine() })
			}
		})
	})
}

func (a *app) phoneSearchEmpty(c *ui.Context) {
	p := a.palette(c)
	ui.Column(c).FillWidth().Padding(32, 12).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(44, 52).Center().Children(func() {
			if s := a.skinOf(); s.Artwork != nil {
				ui.Image(c, s.Artwork).Size(44, 52).Fit(ui.Contain)
			} else {
				ui.Icon(c, iconSearch).Size(32, 32).TextColor(p.Muted)
			}
		})
		ui.Text(c, "这一组没有找到结果").FontSize(16).FontWeight(700)
		ui.Text(c, "换个关键词，或试试其他分类。").FontSize(12).TextColor(p.Muted)
	})
}

func (a *app) phoneSearchGroup(c *ui.Context, r route, d *searchData, overview bool) bool {
	p := a.palette(c)
	var n, total int
	if d.grouped {
		for _, g := range d.groups {
			n += g.phoneCount(r.kind)
		}
		total = n
	} else {
		switch r.kind {
		case catalogSearchSongs:
			n = len(d.res.Songs)
		case catalogSearchArtists:
			n = len(d.res.Artists)
		case catalogSearchAlbums:
			n = len(d.res.Albums)
		case catalogSearchPlaylists:
			n = len(d.res.Playlists)
		}
		total = max(n, d.res.Total)
	}
	if n == 0 && (!d.grouped || !d.hasGroupError()) && d.page.loaded && !d.page.loading && d.page.err == "" {
		return false
	}
	label := "结果"
	for _, k := range searchKinds {
		if k.kind == r.kind {
			label = k.label
			break
		}
	}
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		ui.Row(c).FillWidth().PaddingX(3).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, label).FontSize(17).FontWeight(700)
			if d.page.loaded {
				ui.Text(c, fmt.Sprint(total)).FontSize(11).TextColor(p.Muted)
			}
			ui.Spacer(c)
			if overview && (n > 3 || d.page.more) {
				ui.ButtonBase(c.Key("more")).Label("查看全部" + label).Height(34).PaddingX(7).OnClick(func() { a.changePhoneSearch(r.query, r.kind, true) }).Children(func() { ui.Text(c, "查看全部 ›").FontSize(11).TextColor(a.selectedText(c)) })
			}
		})
		if d.grouped {
			left := n
			if overview {
				left = min(3, left)
			}
			for _, g := range d.groups {
				count := min(left, g.phoneCount(r.kind))
				if count == 0 && !g.loading && g.err == "" {
					continue
				}
				ui.Column(c.Key(g.info.ID)).FillWidth().Gap(3).Children(func() {
					a.aggregateSearchHeader(c, g, r.kind)
					switch {
					case g.loading:
						a.aggregateSearchNote(c, "正在搜索…")
					case g.err != "":
						a.aggregateSearchNote(c, g.err)
					default:
						ui.Column(c).FillWidth().Padding(3, 0).Radius(16).Background(p.Sidebar).Children(func() {
							for i := range count {
								a.phoneGroupedResult(c.Key(i), g, r.kind, i)
							}
						})
					}
				})
				left -= count
			}
			return
		}
		if n > 0 {
			limit := n
			if overview {
				limit = min(n, 3)
			}
			ui.Column(c).FillWidth().Padding(3, 0).Radius(16).Background(p.Sidebar).Children(func() {
				for i := range limit {
					a.phoneSearchResult(c.Key(i), &d.res, r.kind, i)
				}
			})
		}
		if !overview || n == 0 {
			a.pageFoot(c, &d.page, func() { a.moreResults(r, d) })
		}
	})
	return true
}

func (a *app) phoneSearchResult(c *ui.Context, res *catalogSearchResult, kind catalogSearchType, i int) {
	var title, sub, art, duration string
	var open func()
	radius := float32(8)
	enabled := true
	switch kind {
	case catalogSearchSongs:
		tr := &res.Songs[i]
		title, sub, art, duration = tr.Name, tr.ArtistNames(), tr.Album.PicURL, clock(tr.Length())
		enabled = a.canPlay(tr)
		open = func() {
			if enabled {
				a.pl.PlayQueueTrack(res.Songs, i)
			}
		}
	case catalogSearchArtists:
		ar := res.Artists[i]
		title, sub, art = ar.Name, fmt.Sprintf("%d 首歌曲 · %d 张专辑", ar.MusicSize, ar.AlbumSize), ar.Avatar
		if art == "" {
			art = ar.PicURL
		}
		radius = 21
		open = func() { a.open(route{page: pageArtist, ref: catalogRef(ar.ID)}) }
	case catalogSearchAlbums:
		al := res.Albums[i]
		title, sub, art = al.Name, al.ArtistNames(), al.PicURL
		open = func() { a.open(route{page: pageAlbum, ref: catalogRef(al.ID)}) }
	case catalogSearchPlaylists:
		pl := res.Playlists[i]
		title, sub, art = pl.Name, fmt.Sprintf("%s · %d 首", pl.Creator.Nickname, pl.TrackCount), pl.Cover()
		open = func() { a.open(route{page: pagePlaylist, ref: catalogRef(pl.ID)}) }
	default:
		return
	}
	var track *catalogTrack
	if kind == catalogSearchSongs {
		track = &res.Songs[i]
	}
	a.phoneResultRow(c, title, sub, art, duration, radius, track, enabled, open)
}

func (a *app) phoneResultRow(c *ui.Context, title, sub, art, duration string, radius float32, track *catalogTrack, enabled bool, open func()) {
	p := a.palette(c)
	label := "打开搜索结果 " + title
	if track != nil {
		label = "搜索播放 " + title
	}
	row := ui.ButtonBase(c).Label(label).FillWidth().Height(54).PaddingX(9).AlignItems(ui.Center).Gap(10).OnClick(open)
	if !enabled {
		row.Opacity(.48)
	}
	if track != nil {
		row.ContextMenu(a.songItems(track, 0))
	}
	row.Children(func() {
		a.cover(c, art, 120, 40, radius).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(650).SingleLine()
			ui.Text(c, sub).FontSize(10).TextColor(p.Muted).SingleLine()
		})
		if track != nil {
			ui.Text(c, duration).FontSize(10).TextColor(p.Muted).Shrink(0)
			ui.Icon(c, iconPlay).Size(14, 14).TextColor(a.selectedText(c)).Shrink(0)
		} else {
			ui.Icon(c, iconForward).Size(17, 17).TextColor(p.Muted).Shrink(0)
		}
	})
}

// Grouped song rows use the same playable slice as their click handlers.
func (g *searchGroup) phoneCount(kind catalogSearchType) int {
	if kind == catalogSearchSongs {
		return len(g.tracks)
	}
	return g.resultCount(kind)
}

func (d *searchData) hasGroupError() bool {
	for _, g := range d.groups {
		if g.err != "" {
			return true
		}
	}
	return false
}

func (a *app) phoneGroupedResult(c *ui.Context, g *searchGroup, kind catalogSearchType, i int) {
	var title, sub, art string
	var target route
	radius := float32(8)
	switch kind {
	case catalogSearchSongs:
		a.phoneSearchResult(c, &catalogSearchResult{Songs: g.tracks}, kind, i)
		return
	case catalogSearchArtists:
		v := g.res.Artists[i]
		title, sub, art = v.Name, strings.Join(v.Aliases, " / "), v.AvatarURL
		if art == "" {
			art = v.HeaderURL
		}
		radius = 21
		target = route{page: pageArtist, ref: v.Ref}
	case catalogSearchAlbums:
		v := g.res.Albums[i]
		title, sub, art = v.Title, aggregateAlbumMeta(v), v.CoverURL
		target = route{page: pageAlbum, ref: v.Ref}
	case catalogSearchPlaylists:
		v := g.res.Playlists[i]
		title, sub, art = v.Title, fmt.Sprintf("%s · %d 首", v.Owner.Name, v.TrackCount), v.CoverURL
		target = route{page: pagePlaylist, ref: v.Ref}
	case catalogSearchUsers:
		v := g.res.Users[i]
		title, sub, art = v.Name, v.Signature, v.AvatarURL
		target = route{page: pageUser, ref: v.Ref}
	case catalogSearchPodcasts:
		v := g.res.Podcasts[i]
		title, sub, art = v.Title, v.Host.Name, v.CoverURL
		target = route{page: pagePodcast, ref: v.Ref}
	default:
		return
	}
	a.phoneResultRow(c, title, sub, art, "", radius, nil, true, func() { a.open(target) })
}
