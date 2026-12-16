package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

type privateState struct {
	id                      source.SourceID
	gen                     int
	made, saved             []catalogPlaylist
	shelves                 map[string]catalogSearchResult
	favorites               catalogSearchResult
	genres                  []source.Collection
	genresErr, favoritesErr string
	selected                string
	list                    catalogSearchResult
	loading, more           bool
	visible                 int
	err                     string
}

func privateClient(ctx context.Context, id source.SourceID) (*subsonic.Client, error) {
	src, err := source.DefaultRegistry().Lookup(ctx, id)
	if err != nil {
		return nil, err
	}
	c, ok := src.(*subsonic.Client)
	if !ok {
		return nil, errors.New("私人音乐库不可用")
	}
	return c, nil
}

func (a *app) openPrivatePage(id source.SourceID) {
	if a.private.selected != "" {
		a.private.selected = ""
		a.private.loading = false
		a.private.gen++
	}
	a.loadPrivate(id)
}

func privateCategoryTitle(kind string) string {
	switch kind {
	case "genres":
		return "音乐流派"
	case "artists":
		return "全部歌手"
	case "alphabeticalByName":
		return "全部专辑"
	case "newest":
		return "最近添加"
	case "frequent":
		return "经常播放"
	case "starred":
		return "我的收藏"
	}
	return strings.TrimPrefix(kind, "genre:")
}

func (a *app) goPrivateCategory(kind string) {
	a.open(route{page: pageHome, ref: source.Ref{Source: a.private.id}, query: kind})
}

func (a *app) openPrivateCategory(kind string) {
	st := &a.private
	st.gen++
	st.loading, st.more, st.err = false, false, ""
	st.selected, st.list, st.visible = kind, catalogSearchResult{}, 0
	if kind == "genres" || kind == "starred" {
		a.loadPrivate(st.id)
		return
	}
	a.browsePrivate(kind, false)
}

func (a *app) loadPrivate(id source.SourceID) {
	if a.private.id == id && a.private.loading {
		return
	}
	gen := a.private.gen + 1
	stamp := a.catalogGen
	a.private.gen = gen
	a.private.id = id
	a.private.loading = true
	a.homeLoading = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		state := privateState{id: id, gen: gen, shelves: map[string]catalogSearchResult{}}
		c, e := privateClient(ctx, id)
		if e == nil {
			var rec *source.Recommendation
			rec, e = c.GetRecommend(ctx, source.RecommendRequest{Count: 8})
			if e == nil {
				for _, section := range rec.Sections {
					state.shelves[section.ID], _ = catalogSearchResultFromSource(source.SearchResult{Albums: section.Albums, Tracks: section.Tracks})
				}
				ids := &catalogIDs{}
				for _, pl := range rec.Playlists {
					p := catalogPlaylistFromSource(ids, pl)
					if pl.IsSubscribed {
						state.saved = append(state.saved, p)
					} else {
						state.made = append(state.made, p)
					}
				}
				fav, favErr := c.List(ctx, "starred", source.PageRequest{})
				state.favorites, _ = catalogSearchResultFromSource(fav)
				var genreErr error
				state.genres, genreErr = c.BrowseRoots(ctx, nil)
				if favErr != nil {
					state.favoritesErr = favErr.Error()
				}
				if genreErr != nil {
					state.genresErr = genreErr.Error()
				}
			}
		}
		if e != nil {
			state.err = e.Error()
		}
		a.post(func() {
			if a.catalogGen != stamp || a.private.gen != gen || source.DefaultRegistry().ActiveID() != id {
				return
			}
			if a.private.id == id && a.private.selected != "" {
				state.selected = a.private.selected
				state.list = a.private.list
				state.more = a.private.more
			}
			if state.err == "" && state.favoritesErr == "" {
				a.setPrivateFavorites(id, state.favorites)
			}
			if a.privateStatus == nil {
				a.privateStatus = make(map[source.SourceID]string)
			}
			if state.err != "" {
				a.privateStatus[id] = "连接失败"
			} else {
				a.privateStatus[id] = "已连接"
			}
			a.private = state
			a.homeLoading = false
			a.homeAt = time.Now()
			a.daily = state.shelves["random"].Songs
		})
	}()
}

func (a *app) browsePrivate(kind string, more bool) {
	st := &a.private
	if st.loading {
		return
	}
	if !more {
		st.list = catalogSearchResult{}
		st.selected = kind
		st.more = false
		a.pageScroll = ui.ScrollState{}
	}
	st.loading = true
	st.err = ""
	id, gen, stamp := st.id, st.gen, a.catalogGen
	p := source.PageRequest{Limit: 50, Offset: len(st.list.Albums) + len(st.list.Artists) + len(st.list.Songs)}
	go func() {
		ctx := context.Background()
		var res source.SearchResult
		c, e := privateClient(ctx, id)
		if e == nil {
			if genre, ok := strings.CutPrefix(kind, "genre:"); ok {
				var v source.TrackPage
				v, e = c.Browse(ctx, source.BrowseRequest{Collection: source.Ref{Source: id, ID: genre}, Page: p})
				res.Tracks = v.Items
				res.Page = v.Page
			} else {
				res, e = c.List(ctx, kind, p)
			}
		}
		out, _ := catalogSearchResultFromSource(res)
		a.post(func() {
			if stamp != a.catalogGen || gen != st.gen || st.selected != kind {
				return
			}
			st.loading = false
			if e != nil {
				st.err = e.Error()
				return
			}
			st.more = res.Page.HasMore
			st.list.Songs = append(st.list.Songs, out.Songs...)
			st.list.Artists = append(st.list.Artists, out.Artists...)
			st.list.Albums = append(st.list.Albums, out.Albums...)
		})
	}()
}

func (a *app) privateHome() scene.Home {
	st := &a.private
	lib := &scene.LibraryStart{}
	h := scene.Home{Library: lib, Hello: channelName(activeChannel()), Retry: scene.Action{Kind: scene.Retry}, Error: st.err, Loading: st.loading}
	browse := func(k string) scene.Action {
		return scene.Action{Kind: scene.BrowsePrivate, Target: scene.Target{Query: k}}
	}
	for i, k := range []string{"alphabeticalByName", "artists", "genres"} {
		lib.Links = append(lib.Links, scene.Card{Title: []string{"全部专辑", "全部歌手", "音乐流派"}[i], Open: browse(k)})
	}
	for i, t := range st.shelves["random"].Songs {
		lib.Mix = append(lib.Mix, scene.Track{ID: t.ID, Title: t.Name, Alias: t.ArtistNames(), Picture: scene.Picture{URL: t.Album.PicURL, PX: 400}, Play: scene.Action{Kind: scene.PlayAt, Target: scene.Target{Page: scene.PageDaily, Index: i}}, Menu: a.songSceneMenu(&t, 0)})
	}
	fav := &st.favorites
	starred := browse("starred")
	b := scene.Block{Title: "我的收藏", Open: starred}
	add := func(title, unit, art string, n int) {
		b.Cards = append(b.Cards, scene.Card{Key: int64(len(b.Cards) + 1), Title: title, Sub: fmt.Sprintf("%d %s", n, unit), Picture: scene.Picture{URL: art, PX: 400}, Open: starred})
	}
	if len(fav.Songs) > 0 {
		add("我喜欢的音乐", "首", fav.Songs[0].Album.PicURL, len(fav.Songs))
	}
	if len(fav.Albums) > 0 {
		add("收藏的专辑", "张", fav.Albums[0].PicURL, len(fav.Albums))
	}
	if len(fav.Artists) > 0 {
		add("收藏的歌手", "位", fav.Artists[0].Avatar, len(fav.Artists))
	}
	if len(b.Cards) > 0 {
		h.Blocks = append(h.Blocks, b)
	}
	for i, k := range []string{"newest", "frequent"} {
		b := scene.Block{Title: []string{"最近添加", "经常播放"}[i], Open: browse(k)}
		for _, al := range st.shelves[k].Albums {
			b.Cards = append(b.Cards, scene.Card{Key: al.ID, Title: al.Name, Sub: al.ArtistNames(), Picture: scene.Picture{URL: al.PicURL, PX: 400}, Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageAlbum, ID: al.ID}}})
		}
		if len(b.Cards) > 0 {
			h.Blocks = append(h.Blocks, b)
		}
	}
	for i, l := range [][]catalogPlaylist{st.made, st.saved} {
		if len(l) > 0 {
			h.Blocks = append(h.Blocks, scene.Block{Title: []string{"我的歌单", "其他歌单"}[i], Cards: phonePlaylistCards(l, 3), Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageMine}}})
		}
	}
	return h
}

func (a *app) privatePage(c *ui.Context) {
	st := &a.private
	mine := a.route.page == pageMine
	if !mine && st.selected == "" {
		a.pages().Home(a.pageEnv(c), a.privateHome())
		return
	}
	a.scrollPage(c, func() {
		ui.Column(c.Key("private-library")).FillWidth().Gap(14).Children(func() {
			p := a.palette(c)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
				title := channelName(activeChannel())
				if st.selected != "" {
					title = privateCategoryTitle(st.selected)
				}
				if phone && !mine {
					ui.Spacer(c)
				} else {
					ui.Text(c, title).FontSize(21).Bold().SingleLine().Grow(1).MinWidth(0)
				}
				if mine {
					iconButtonIn(c.Key("recent"), iconRecent, 19, 40, p.Text, "最近播放").OnClick(func() { a.open(route{page: pageRecent}) })
					iconButtonIn(c.Key("local"), iconDownload, 19, 40, p.Text, "本地歌曲").OnClick(func() { a.open(route{page: pageLocal}) })
					iconButtonIn(c.Key("add"), iconPlus, 19, 40, p.Text, "新建歌单").Disabled(st.err != "").OnClick(func() { a.newPlaylist(nil) })
				}
				iconButtonIn(c.Key("refresh"), iconReload, 19, 40, p.Text, "刷新").Disabled(st.loading).OnClick(func() { a.load(a.route) })
				if phone && mine {
					iconButtonIn(c.Key("settings"), iconSettings, 19, 40, p.Text, "设置").OnClick(a.openSettings)
				}
			})
			if mine && phone && a.bili.user != nil {
				a.styleOf().MineRow(a.env(c.Key("bili-favorites")), skin.MineRow{Label: "B 站收藏夹", Icon: skin.IconPlay}).OnClick(func() { a.open(route{page: pageBili}) })
			}
			if st.err != "" {
				ui.Text(c, st.err).TextColor(a.palette(c).Muted)
				return
			}
			if st.loading {
				ui.Text(c, "正在读取音乐库…")
			}
			if st.selected != "" && st.selected != "starred" {
				a.privateRows(c.Key("browse"), &st.list)
				if !st.loading && st.selected != "genres" && st.list.Len() == 0 {
					a.empty(c, "暂无内容")
				}
				if st.more {
					ui.Button(c, "加载更多").Disabled(st.loading).OnClick(func() { a.browsePrivate(st.selected, true) })
				}
				return
			}
			if mine || st.selected == "starred" {
				if st.favoritesErr != "" {
					ui.Text(c, st.favoritesErr).TextColor(p.Muted)
				}
				if len(st.favorites.Songs) > 0 {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, "我喜欢的音乐").FontSize(18).Bold().Grow(1)
						iconButtonIn(c.Key("play-likes"), iconPlay, 19, 40, p.Text, "播放收藏歌曲").OnClick(func() { a.playQueue(st.favorites.Songs) })
					})
				}
				a.privateRows(c.Key("likes"), &st.favorites)
				if max(len(st.favorites.Songs), len(st.favorites.Albums), len(st.favorites.Artists)) > st.visible+50 {
					ui.Button(c, "显示更多收藏").OnClick(func() { st.visible += 50 })
				}
				if !mine {
					if !st.loading && st.favoritesErr == "" && st.favorites.Len() == 0 {
						a.empty(c, "暂无收藏")
					}
					return
				}
			}
			for i, lists := range [][]catalogPlaylist{st.made, st.saved} {
				if len(lists) == 0 {
					continue
				}
				ui.Text(c, []string{"我的歌单", "其他歌单"}[i]).FontSize(18).Bold()
				for j := range lists {
					pl := &lists[j]
					a.playlistRow(c.Key(pl.ID), pl).OnClick(func() { a.open(route{page: pagePlaylist, ref: catalogRef(pl.ID)}) })
				}
			}
		})
	})
}

func (a *app) privateRows(c *ui.Context, v *catalogSearchResult) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		if v == &a.private.list && a.private.selected == "genres" {
			if a.private.genresErr != "" {
				ui.Text(c, a.private.genresErr).TextColor(a.palette(c).Muted)
				return
			}
			if len(a.private.genres) == 0 && !a.private.loading {
				a.empty(c, "曲库中暂无流派标签")
			}
			for _, g := range a.private.genres {
				ui.ButtonBase(c.Key(g.Title)).Label(g.Title).Height(48).FillWidth().AlignItems(ui.Center).Gap(12).OnClick(func() { a.goPrivateCategory("genre:" + g.Title) }).Children(func() {
					ui.Icon(c, iconNote).Size(18, 18).TextColor(a.selectedText(c))
					ui.Text(c, g.Title).Grow(1).MinWidth(0).SingleLine()
					ui.Icon(c, iconForward).Size(14, 14).TextColor(a.palette(c).Muted)
				})
			}
			return
		}
		for _, k := range []catalogSearchType{catalogSearchSongs, catalogSearchAlbums, catalogSearchArtists} {
			n := len(v.Songs)
			if k == catalogSearchArtists {
				n = len(v.Artists)
			} else if k == catalogSearchAlbums {
				n = len(v.Albums)
			}
			if v == &a.private.favorites {
				n = min(n, 50+a.private.visible)
			}
			if n == 0 {
				continue
			}
			if v == &a.private.favorites && k != catalogSearchSongs {
				title := "收藏的专辑"
				if k == catalogSearchArtists {
					title = "收藏的歌手"
				}
				ui.Text(c, title).FontSize(17).Bold()
			}
			ui.Column(c.Key(k)).FillWidth().Gap(3).Children(func() {
				for i := 0; i < n; i++ {
					ui.Row(c.Key(i)).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.phoneSearchResult(c, v, k, i) })
						switch k {
						case catalogSearchSongs:
							t := &v.Songs[i]
							a.likeHeart(c, t, 18, a.palette(c).Muted)
							a.songMenu(c, t, 18, a.palette(c).Muted)
						case catalogSearchArtists:
							a.privateStar(c, v.Artists[i].ID, "artistId")
						case catalogSearchAlbums:
							a.privateStar(c, v.Albums[i].ID, "albumId")
						}
					})
				}
			})
		}
	})
}

type privateStarKey struct {
	ref  source.Ref
	kind string
}

type privateStarChange struct {
	confirmed, desired bool
}

func (a *app) setPrivateFavorites(id source.SourceID, fav catalogSearchResult) {
	if a.privateLikes == nil {
		a.privateLikes = make(map[source.SourceID]map[privateStarKey]bool)
	}
	likes := make(map[privateStarKey]bool)
	for _, tr := range fav.Songs {
		likes[privateStarKey{tr.Ref, "id"}] = true
	}
	for _, al := range fav.Albums {
		likes[privateStarKey{catalogRef(al.ID), "albumId"}] = true
	}
	for _, ar := range fav.Artists {
		likes[privateStarKey{catalogRef(ar.ID), "artistId"}] = true
	}
	a.privateLikes[id] = likes
}

// Pending clicks take precedence over snapshots fetched before the write.
func (a *app) privateStarred(k privateStarKey) bool {
	if pending := a.privatePending[k]; pending != nil {
		return pending.desired
	}
	return a.privateLikes[k.ref.Source][k]
}

func (a *app) privateStar(c *ui.Context, id int64, kind string) {
	r := catalogRef(id)
	on := a.privateStarred(privateStarKey{r, kind})
	label, icon, color := "收藏", iconHeart, a.palette(c).Muted
	if on {
		label, icon, color = "取消收藏", iconHeartFill, a.selectedText(c)
	}
	iconButtonIn(c.Key("star"), icon, 20, 40, color, label).OnClick(func() { a.privateToggle(r, kind, !on) })
}

func (a *app) privateToggle(r source.Ref, kind string, on bool) {
	k := privateStarKey{r, kind}
	if a.privatePending == nil {
		a.privatePending = make(map[privateStarKey]*privateStarChange)
	}
	change := a.privatePending[k]
	if change == nil {
		change = &privateStarChange{confirmed: a.privateStarred(k), desired: on}
		a.privatePending[k] = change
		a.sendPrivateStar(k, change)
	} else {
		change.desired = on
	}
	a.syncThumbBar()
	a.redraw()
}

// Serialize writes per item, coalescing rapid taps to the last requested state.
func (a *app) sendPrivateStar(k privateStarKey, change *privateStarChange) {
	sent := change.desired
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		c, err := privateClient(ctx, k.ref.Source)
		if err == nil {
			err = c.Star(ctx, k.ref, k.kind, sent)
		}
		a.post(func() { a.finishPrivateStar(k, change, sent, err) })
	}()
}

func (a *app) finishPrivateStar(k privateStarKey, change *privateStarChange, sent bool, err error) {
	if a.privatePending[k] != change {
		return
	}
	if err == nil {
		change.confirmed = sent
	}
	if change.desired != sent {
		a.sendPrivateStar(k, change)
		return
	}
	delete(a.privatePending, k)
	id := k.ref.Source
	if a.privateLikes[id] == nil {
		a.setPrivateFavorites(id, catalogSearchResult{})
	}
	if change.confirmed {
		a.privateLikes[id][k] = true
	} else {
		delete(a.privateLikes[id], k)
	}
	if err != nil {
		a.toast = "收藏更新失败：" + err.Error()
	}
	a.syncThumbBar()
	if id == source.DefaultRegistry().ActiveID() {
		// Supersede any in-flight snapshot before it can overwrite this result.
		a.private.loading = false
		a.loadPrivate(id)
	}
}

func (a *app) privateWrite(id source.SourceID, playlist source.Ref, op func(context.Context, *subsonic.Client) error) {
	stamp := a.catalogGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		c, e := privateClient(ctx, id)
		if e == nil {
			e = op(ctx, c)
		}
		a.post(func() {
			if stamp != a.catalogGen {
				return
			}
			a.toast = "音乐库已更新"
			if e != nil {
				a.toast = e.Error()
			}
			if playlist.ID != "" {
				delete(a.playlists, playlist)
				if a.route.ref == playlist {
					a.loadPlaylist(playlist, false)
				}
			}
			if id == source.DefaultRegistry().ActiveID() {
				a.private.loading = false
				a.loadPrivate(id)
			}
		})
	}()
}

func privateLyrics(ctx context.Context, r source.Ref) lyricsource.Result {
	res := lyricsource.Result{Source: string(r.Source)}
	c, e := privateClient(ctx, r.Source)
	if e != nil {
		return res
	}
	l, e := c.GetLyric(ctx, r)
	if e != nil {
		return res
	}
	res.Verbatim = l.HasWordTiming
	for _, v := range l.Lines {
		line := lyrics.Line{At: v.Start, End: v.End, Text: v.Text, Translation: v.Translation, Timed: len(v.Words) > 0}
		for _, w := range v.Words {
			line.Words = append(line.Words, lyrics.Word{Text: w.Text, Start: w.Start, End: w.End})
		}
		if !line.Timed {
			line.Words = lyrics.SpreadWords(line.Text, line.At, line.End)
		}
		res.Lines = append(res.Lines, line)
	}
	return res
}

func (a *app) removePrivate(r source.Ref, pl *catalogPlaylist, idx []int) {
	if pl == nil || pl.Subscribed || len(idx) == 0 {
		return
	}
	refs := make([]source.Ref, len(pl.Tracks))
	for i, t := range pl.Tracks {
		refs[i] = t.Ref
	}
	a.privateWrite(r.Source, r, func(ctx context.Context, c *subsonic.Client) error { return c.RemoveAt(ctx, r, refs, idx) })
}
