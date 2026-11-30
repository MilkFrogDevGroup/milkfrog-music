package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/netease"
)

const (
	searchOverviewCount = 4
	milkSearchDebounce  = 500 * time.Millisecond
)

// Edit the current search rather than stacking one route for every keystroke or tab.
func (a *app) changeMilkSearch(query string, kind netease.SearchType, remember bool) {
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

func (a *app) milkSearch(c *ui.Context) {
	p := a.pal
	ui.Column(c.Key("milk-search-header")).FillWidth().Padding(3, 20, 10, 20).Gap(12).Shrink(0).Children(func() {
		ui.Row(c).FillWidth().Height(46).PaddingX(12).Radius(16).Background(p.hover).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, iconSearch).Size(19, 19).TextColor(a.selectedText()).Shrink(0)
			in := ui.TextInputBase(c.Key("query"), &a.query).Bind(&a.searchBox).Grow(1).MinWidth(0).Height(40).PaddingX(2).FontSize(14).Label("搜索关键词").Placeholder("歌曲、歌手、专辑或歌单").Keyboard(ui.KeyboardSearch).ReturnKey(ui.ReturnSearch).Capitalize(ui.CapitalizeNone)
			if in.Submitted() {
				a.changeMilkSearch(a.query, a.route.kind, true)
			} else if in.Changed() {
				a.phoneSearchDue = c.Now().Add(milkSearchDebounce)
			}
			if a.query != "" {
				iconButton(c.Key("clear"), iconX, 19, p.muted, "清空搜索").OnClick(func() { a.query = ""; a.changeMilkSearch("", 0, false) })
			}
		})
		if strings.TrimSpace(a.query) != "" {
			ui.Row(c).FillWidth().Gap(5).Children(func() {
				a.milkSearchTab(c.Key("all"), "综合", 0)
				for _, tab := range searchKinds[:searchOverviewCount] {
					a.milkSearchTab(c.Key(tab.kind), tab.label, tab.kind)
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
				a.changeMilkSearch(query, 0, false)
			} else {
				a.phoneSearchDue = time.Time{}
			}
		}
	}
	r := a.route
	_, clearance := a.insets(c)
	milkElasticScroll(c, r, &a.pageScroll, func() {
		ui.Scroll(c.Key(r)).TrackScroll(&a.pageScroll).Grow(1).MinHeight(0).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Padding(5, 20, 24+clearance, 20).Gap(15).Children(func() {
				if r.query == "" {
					a.milkSearchHistory(c)
					return
				}
				// Keep these existing searches available without adding a sixth primary tab.
				if r.kind == netease.SearchUsers || r.kind == netease.SearchPodcasts {
					if d := a.searches[r]; d != nil {
						if r.kind == netease.SearchUsers {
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
							a.milkSearchEmpty(c)
						}
					}
					return
				}
				if r.kind != 0 {
					if d := a.searches[r]; d != nil && a.milkSearchGroup(c.Key(r.kind), r, d, false) {
						return
					}
					a.milkSearchEmpty(c)
					return
				}
				found := false
				for _, k := range searchKinds[:searchOverviewCount] {
					part := route{page: pageSearch, query: r.query, kind: k.kind}
					if d := a.searches[part]; d != nil {
						found = a.milkSearchGroup(c.Key(k.kind), part, d, true) || found
					}
				}
				if !found {
					a.milkSearchEmpty(c)
				}
				ui.Row(c).Gap(8).Children(func() {
					for _, tab := range searchKinds[searchOverviewCount:] {
						ui.ButtonBase(c.Key(tab.kind)).Label("搜索" + tab.label).Padding(8).OnClick(func() { a.changeMilkSearch(r.query, tab.kind, true) }).Children(func() { ui.Text(c, "搜索"+tab.label+" ›").FontSize(11).TextColor(a.selectedText()) })
					}
				})
			})
		})
	})
}

func (a *app) milkSearchTab(c *ui.Context, label string, kind netease.SearchType) {
	p := a.pal
	bg, fg := p.sidebar, p.text
	active := a.route.kind == kind
	if active {
		bg, fg = p.accent, p.onAccent
	}
	ui.ButtonBase(c).Label("搜索分类 " + label).Checked(active).Grow(1).MinWidth(0).Height(34).Radius(12).Background(bg).TextColor(fg).Center().OnClick(func() { a.changeMilkSearch(a.query, kind, true) }).Children(func() { ui.Text(c, label).FontSize(12).FontWeight(650) })
}

func (a *app) milkSearchHistory(c *ui.Context) {
	p := a.pal
	ui.Column(c).FillWidth().Padding(16).Gap(8).Radius(18).Background(p.sidebar).Children(func() {
		ui.Text(c, "从一首喜欢的歌找起").FontSize(17).FontWeight(700)
		if len(a.settings.SearchHistory) == 0 {
			ui.Text(c, "输入歌名、歌手或专辑来搜索").FontSize(11).TextColor(p.muted)
			return
		}
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "最近搜索").FontSize(11).TextColor(p.muted).Grow(1)
			iconButton(c.Key("clear-history"), iconTrash, 15, p.muted, "清空最近搜索").OnClick(a.clearSearchHistory)
		})
		ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
			for _, term := range a.settings.SearchHistory {
				ui.ButtonBase(c.Key(term)).Label("搜索 " + term).Height(34).PaddingX(9).Radius(12).Background(p.hover).Center().OnClick(func() { a.query = term; a.changeMilkSearch(term, 0, true) }).Children(func() { ui.Text(c, term).FontSize(11).FontWeight(600).SingleLine() })
			}
		})
	})
}

func (a *app) milkSearchEmpty(c *ui.Context) {
	p := a.pal
	ui.Column(c).FillWidth().Padding(32, 12).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(44, 52).Center().Children(func() {
			if a.milkTheme() {
				ui.Image(c, milkMascot).Size(44, 52).Fit(ui.Contain)
			} else {
				ui.Icon(c, iconSearch).Size(32, 32).TextColor(p.muted)
			}
		})
		ui.Text(c, "这一组没有找到结果").FontSize(16).FontWeight(700)
		ui.Text(c, "换个关键词，或试试其他分类。").FontSize(12).TextColor(p.muted)
	})
}

func (a *app) milkSearchGroup(c *ui.Context, r route, d *searchData, overview bool) bool {
	p := a.pal
	var n int
	switch r.kind {
	case netease.SearchSongs:
		n = len(d.res.Songs)
	case netease.SearchArtists:
		n = len(d.res.Artists)
	case netease.SearchAlbums:
		n = len(d.res.Albums)
	case netease.SearchPlaylists:
		n = len(d.res.Playlists)
	}
	if n == 0 && d.page.loaded && !d.page.loading && d.page.err == "" {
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
				ui.Text(c, fmt.Sprint(max(n, d.res.Total))).FontSize(11).TextColor(p.muted)
			}
			ui.Spacer(c)
			if overview && (n > 3 || d.page.more) {
				ui.ButtonBase(c.Key("more")).Label("查看全部" + label).Height(34).PaddingX(7).OnClick(func() { a.changeMilkSearch(r.query, r.kind, true) }).Children(func() { ui.Text(c, "查看全部 ›").FontSize(11).TextColor(a.selectedText()) })
			}
		})
		if n > 0 {
			limit := n
			if overview {
				limit = min(n, 3)
			}
			ui.Column(c).FillWidth().Padding(3, 0).Radius(16).Background(p.sidebar).Children(func() {
				for i := range limit {
					a.milkSearchResult(c.Key(i), &d.res, r.kind, i)
				}
			})
		}
		if !overview || n == 0 {
			a.pageFoot(c, &d.page, func() { a.moreResults(r, d) })
		}
	})
	return true
}

func (a *app) milkSearchResult(c *ui.Context, res *netease.SearchResult, kind netease.SearchType, i int) {
	p := a.pal
	var title, sub, art, duration string
	var open func()
	radius := float32(8)
	favorite := false
	enabled := true
	switch kind {
	case netease.SearchSongs:
		tr := &res.Songs[i]
		title, sub, art, duration = tr.Name, tr.ArtistNames(), tr.Album.PicURL, clock(tr.Length())
		enabled = a.canPlay(tr)
		open = func() {
			if enabled {
				a.pl.PlayQueueTrack(res.Songs, i)
			}
		}
	case netease.SearchArtists:
		ar := res.Artists[i]
		title, sub, art = ar.Name, fmt.Sprintf("%d 首歌曲 · %d 张专辑", ar.MusicSize, ar.AlbumSize), ar.Avatar
		if art == "" {
			art = ar.PicURL
		}
		radius = 21
		open = func() { a.open(route{page: pageArtist, id: ar.ID}) }
	case netease.SearchAlbums:
		al := res.Albums[i]
		title, sub, art = al.Name, al.ArtistNames(), al.PicURL
		open = func() { a.open(route{page: pageAlbum, id: al.ID}) }
	case netease.SearchPlaylists:
		pl := res.Playlists[i]
		title, sub, art = pl.Name, fmt.Sprintf("%s · %d 首", pl.Creator.Nickname, pl.TrackCount), pl.Cover()
		favorite = pl.SpecialType == 5
		open = func() { a.open(route{page: pagePlaylist, id: pl.ID}) }
	default:
		return
	}
	label := "打开搜索结果 " + title
	if kind == netease.SearchSongs {
		label = "搜索播放 " + title
	}
	row := ui.ButtonBase(c).Label(label).FillWidth().Height(54).PaddingX(9).AlignItems(ui.Center).Gap(10).OnClick(open)
	if !enabled {
		row.Opacity(.48)
	}
	if kind == netease.SearchSongs {
		row.ContextMenu(a.songItems(&res.Songs[i], 0))
	}
	row.Children(func() {
		if favorite {
			a.favoriteCover(c, 40, radius)
		} else {
			a.cover(c, art, 120, 40, radius).Shrink(0)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(13).FontWeight(650).SingleLine()
			ui.Text(c, sub).FontSize(10).TextColor(p.muted).SingleLine()
		})
		if kind == netease.SearchSongs {
			ui.Text(c, duration).FontSize(10).TextColor(p.muted).Shrink(0)
			ui.Icon(c, iconPlay).Size(14, 14).TextColor(a.selectedText()).Shrink(0)
		} else {
			ui.Icon(c, iconForward).Size(17, 17).TextColor(p.muted).Shrink(0)
		}
	})
}
