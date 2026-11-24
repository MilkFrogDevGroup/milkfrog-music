package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

var iconSearch = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><circle cx="10.5" cy="10.5" r="6" fill="none" stroke="currentColor" stroke-width="1.7"/><path d="m15 15 5 5" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/></svg>`))
var iconForward = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="m9 6 6 6-6 6" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>`))

type searchKind int

const (
	searchAll searchKind = iota
	searchSong
	searchArtist
	searchAlbum
	searchPlaylist
)

var searchTabs = [...]string{"综合", "单曲", "歌手", "专辑", "歌单"}

type searchState struct {
	query      string
	kind       searchKind
	scroll     ui.ScrollState
	fromResult bool
}

type searchResult struct {
	kind                      searchKind
	index                     int
	title, subtitle, duration string
	art                       *ui.Bitmap
	collection, album         bool
}

func (a *demo) openSearch() { a.openPage("search") }

func (a *demo) findSearch(query string) []searchResult {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return nil
	}
	matches := func(title, subtitle string) bool {
		text := strings.ToLower(title + " " + subtitle)
		for _, term := range terms {
			if !strings.Contains(text, term) {
				return false
			}
		}
		return true
	}
	var out []searchResult
	for i, t := range a.tracks {
		if matches(t.title, t.artist) {
			out = append(out, searchResult{kind: searchSong, index: i, title: t.title, subtitle: t.artist, duration: clockText(t.duration), art: t.cover})
		}
	}
	seen := map[string]bool{}
	for _, group := range []struct {
		songs []librarySong
		album bool
	}{{artistSongs, false}, {albumSongs, true}} {
		for i, t := range group.songs {
			if seen[t.title] || !matches(t.title, t.artist) {
				continue
			}
			seen[t.title] = true
			art := a.forestArt
			if !group.album && (i == 3 || i == 4) {
				art = a.portraitArt
			}
			out = append(out, searchResult{kind: searchSong, index: i, title: t.title, subtitle: t.artist, duration: t.duration, art: art, collection: true, album: group.album})
		}
	}
	for _, r := range []searchResult{
		{kind: searchArtist, title: "Bon Iver", subtitle: "独立民谣 / 实验流行", art: a.artistArt},
		{kind: searchAlbum, title: "Bon Iver, Bon Iver", subtitle: "Bon Iver · 2011 · 10 首", art: a.forestArt},
	} {
		if matches(r.title, r.subtitle) {
			out = append(out, r)
		}
	}
	for i, p := range homePlaylists {
		if matches(p.title, p.subtitle) {
			var art *ui.Bitmap
			if !p.liked {
				art = a.homeArt[p.art]
			}
			out = append(out, searchResult{kind: searchPlaylist, index: i, title: p.title, subtitle: fmt.Sprintf("%s · %d 首", playlistCategory(i), len(a.playlistSongs(i))), art: art})
		}
	}
	return out
}

func (a *demo) chooseSearch(r searchResult, now time.Time) {
	switch r.kind {
	case searchSong:
		if r.collection {
			a.history = nil
			a.loadCollection(r.index, r.album, now)
		} else {
			a.playDemoSong(r.index, now)
		}
		return
	case searchArtist:
		a.openPage("artist")
	case searchAlbum:
		a.openPage("album")
	case searchPlaylist:
		a.openPlaylist(r.index)
	}
	a.search.fromResult = true
}

func (a *demo) searchView(c *ui.Context, top, right, bottom, left float32) {
	p := a.palette()
	c.SetTheme(p.theme(a.font))
	query := strings.TrimSpace(a.search.query)
	results := a.findSearch(query)
	ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Padding(top+4, right, bottom, left).Background(p.background).TextColor(p.text).Children(func() {
		ui.Row(c).FillWidth().Height(53).PaddingX(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			iconButton(c.Key("back"), "返回首页", iconBack, 22, p.text).OnClick(a.openHome)
			ui.Text(c, "搜索").FontSize(23).FontWeight(750)
		})
		ui.Column(c).FillWidth().Padding(3, 20, 10, 20).Gap(12).Shrink(0).Children(func() {
			ui.Row(c).FillWidth().Height(46).PaddingX(12).Radius(16).Background(p.container).AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Icon(c, iconSearch).Size(19, 19).TextColor(p.green).Shrink(0)
				in := ui.TextInputBase(c.Key("query"), &a.search.query).Grow(1).MinWidth(0).Height(40).PaddingX(2).FontSize(14).Label("搜索关键词").Placeholder("歌曲、歌手、专辑或歌单").Keyboard(ui.KeyboardSearch).ReturnKey(ui.ReturnSearch).Capitalize(ui.CapitalizeNone)
				if in.Changed() {
					a.search.scroll.ScrollTo(0, 0, ui.Animation{})
				}
				if a.search.query != "" {
					iconButton(c.Key("clear"), "清空搜索", iconClose, 19, p.muted).OnClick(func() { a.setSearchQuery("") })
				}
			})
			if query != "" {
				ui.Row(c).FillWidth().Gap(5).Children(func() {
					for i, title := range searchTabs {
						kind := searchKind(i)
						bg, fg := p.surface, p.text
						if kind == a.search.kind {
							bg, fg = p.primary, p.onPrimary
						}
						ui.ButtonBase(c.Key(i)).Label("搜索分类 " + title).Checked(a.search.kind == kind).Grow(1).MinWidth(0).Height(34).Radius(12).Background(bg).TextColor(fg).Center().OnClick(func() {
							a.search.kind = kind
							a.search.scroll.ScrollTo(0, 0, ui.Animation{})
						}).Children(func() { ui.Text(c, title).FontSize(12).FontWeight(650) })
					}
				})
			}
		})
		ui.Scroll(c.Key("results")).FillWidth().Grow(1).MinHeight(0).TrackScroll(&a.search.scroll).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Padding(5, 20, 24+miniPlayerClearance, 20).Gap(15).Children(func() {
				if query == "" {
					a.searchSuggestions(c, p)
					return
				}
				found := false
				// In the overview, show a short group per kind; the category shows all rows.
				for _, kind := range []searchKind{searchSong, searchArtist, searchAlbum, searchPlaylist} {
					if a.search.kind != searchAll && a.search.kind != kind {
						continue
					}
					var group []searchResult
					for _, r := range results {
						if r.kind == kind {
							group = append(group, r)
						}
					}
					if len(group) == 0 {
						continue
					}
					found = true
					a.searchGroup(c.Key(kind), p, kind, group)
				}
				if !found {
					a.searchEmpty(c, p)
				}
			})
		})
	})
	c.OnShortcut(0, ui.KeyEscape, a.openHome)
}

func (a *demo) setSearchQuery(query string) {
	a.search.query = query
	a.search.kind = searchAll
	a.search.scroll.ScrollTo(0, 0, ui.Animation{})
}

func (a *demo) searchSuggestions(c *ui.Context, p demoPalette) {
	ui.Column(c).FillWidth().Padding(16).Gap(8).Radius(18).Background(p.surface).Children(func() {
		ui.Text(c, "从一首喜欢的歌找起").FontSize(17).FontWeight(700)
		ui.Text(c, "本地演示曲库 · 试试下面的关键词").FontSize(11).TextColor(p.muted)
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			for _, term := range []string{"Bon Iver", "夜の余白", "奶蛙"} {
				ui.ButtonBase(c.Key(term)).Label("搜索 " + term).Height(34).PaddingX(9).Radius(12).Background(p.container).Center().OnClick(func() { a.setSearchQuery(term) }).Children(func() {
					ui.Text(c, term).FontSize(11).FontWeight(600).SingleLine()
				})
			}
		})
	})
}

func (a *demo) searchEmpty(c *ui.Context, p demoPalette) {
	ui.Column(c).FillWidth().Padding(32, 12).Gap(10).AlignItems(ui.Center).Children(func() {
		if a.settings.theme == themeMilk {
			ui.Image(c, a.mascot).Size(44, 52).Fit(ui.Contain)
		} else {
			ui.Icon(c, iconSearch).Size(34, 34).TextColor(p.muted)
		}
		ui.Text(c, "这一组没有找到结果").FontSize(16).FontWeight(700)
		ui.Text(c, "换个关键词，或试试其他分类。").FontSize(12).TextColor(p.muted)
	})
}

func (a *demo) searchGroup(c *ui.Context, p demoPalette, kind searchKind, rows []searchResult) {
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		ui.Row(c).FillWidth().PaddingX(3).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, searchTabs[kind]).FontSize(17).FontWeight(700)
			ui.Text(c, fmt.Sprint(len(rows))).FontSize(11).TextColor(p.muted)
			ui.Box(c).Grow(1)
			if a.search.kind == searchAll && len(rows) > 3 {
				ui.ButtonBase(c.Key("more")).Label("查看全部" + searchTabs[kind]).Height(34).PaddingX(7).OnClick(func() {
					a.search.kind = kind
					a.search.scroll.ScrollTo(0, 0, ui.Animation{})
				}).Children(func() { ui.Text(c, "查看全部 ›").FontSize(11).TextColor(p.green) })
			}
		})
		ui.Column(c).FillWidth().Padding(3, 0).Radius(16).Background(p.surface).Children(func() {
			if a.search.kind == searchAll {
				rows = rows[:min(3, len(rows))]
			}
			for _, r := range rows {
				label := "打开搜索结果 " + r.title
				if kind == searchSong {
					label = "搜索播放 " + r.title
				}
				ui.ButtonBase(c.Key(r.title)).Label(label).FillWidth().Height(54).PaddingX(9).AlignItems(ui.Center).Gap(10).OnClick(func() { a.chooseSearch(r, c.Now()) }).Children(func() {
					radius := float32(8)
					if kind == searchArtist {
						radius = 21
					}
					if kind == searchPlaylist && homePlaylists[r.index].liked {
						ui.Box(c).Size(40, 40).Radius(radius).Shrink(0).Background(p.primary).Center().Children(func() {
							ui.Icon(c, iconHeart).Size(19, 19).TextColor(p.onPrimary)
						})
					} else {
						ui.Image(c, r.art).Size(40, 40).Fit(ui.Cover).Radius(radius).Shrink(0)
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, r.title).FontSize(13).FontWeight(650).SingleLine()
						ui.Text(c, r.subtitle).FontSize(10).TextColor(p.muted).SingleLine()
					})
					if kind == searchSong {
						ui.Text(c, r.duration).FontSize(10).TextColor(p.muted).Shrink(0)
						ui.Icon(c, iconPlay).Size(14, 14).TextColor(p.green).Shrink(0)
					} else {
						ui.Icon(c, iconForward).Size(17, 17).TextColor(p.muted).Shrink(0)
					}
				})
			}
		})
	})
}
