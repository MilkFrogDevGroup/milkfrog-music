package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/bilibili"
)

type biliState struct {
	liked           map[string]bool
	likedKnown      map[string]bool
	likedLoading    map[string]bool
	user            *source.User
	generation      int
	loading, failed bool
	accountChecked  bool
	savedFolders    []bilibili.Folder
	homeFolders     []bilibili.Folder
	list            biliList
}
type biliList struct {
	folders      []bilibili.Folder
	savedFolders []bilibili.Folder
	tracks       []catalogTrack
	page         int
	busy, more   bool
	err          string
	cancel       context.CancelFunc
}

func (a *app) resetBili(user *source.User) {
	if cancel := a.bili.list.cancel; cancel != nil {
		cancel()
	}
	a.bili = biliState{user: user, generation: a.bili.generation + 1, liked: map[string]bool{}, likedKnown: map[string]bool{}, likedLoading: map[string]bool{}}
	a.pl.PlaybackSettingsChanged()
	a.invalidateSettings()
}
func (a *app) loadBiliAccount() {
	a.bili.loading = true
	gen := a.bili.generation
	go func() {
		st, err := bilibili.Default.Status(context.Background())
		a.post(func() {
			if gen != a.bili.generation {
				return
			}
			a.bili.user = st.User
			a.bili.loading = false
			a.bili.failed = err != nil
			a.bili.accountChecked = true
			a.invalidateSettings()
			if source.DefaultRegistry().ActiveID() == source.SourceBilibili {
				if st.SignedIn && err == nil {
					a.loadHome()
				} else {
					a.homeErr = "请先在设置的登录管理中扫码登录哔哩哔哩"
					a.homeLoading = false
					a.redraw()
				}
			}
		})
	}()
}
func (a *app) openBiliLogin() {
	if a.providerLogin != nil {
		a.providerLogin.generation++
		a.providerLogin.cancel()
	}
	v := &qrLoginDialog{name: "哔哩哔哩", interval: 2500 * time.Millisecond, ctx: context.Background(), auth: bilibili.Default, win: a.win}
	a.login = loginState{open: true, gen: a.login.gen + 1}
	a.providerLogin = v
	v.confirmed = func(user *source.User) {
		a.login.open = false
		a.resetBili(user)
		if a.route.page == pageBili {
			a.show(route{page: pageHome})
		} else {
			a.loadHome()
		}
	}
	v.start()
}
func (a *app) logoutBili() {
	a.bili.generation++
	a.bili.loading = true
	gen := a.bili.generation
	go func() {
		err := bilibili.Default.Logout(context.Background())
		a.post(func() {
			if gen != a.bili.generation {
				return
			}
			if err != nil {
				a.toast = "退出哔哩哔哩失败"
				a.bili.loading = false
				a.invalidateSettings()
				return
			}
			a.resetBili(nil)
		})
	}()
}
func (a *app) loadBiliHome() {
	if a.bili.user == nil {
		if !a.bili.accountChecked && !a.bili.loading {
			a.loadBiliAccount()
		}
		return
	}
	a.homeLoading = true
	a.bili.loading = true
	gen := a.bili.generation
	go func() {
		created, _, e1 := bilibili.Default.Folders(context.Background(), false, 1)
		saved, _, e2 := bilibili.Default.Folders(context.Background(), true, 1)
		a.post(func() {
			if gen != a.bili.generation {
				return
			}
			a.bili.loading = false
			a.homeLoading = false
			if e1 == nil {
				a.bili.homeFolders = created
			}
			if e2 == nil {
				a.bili.savedFolders = saved
			}
			a.bili.failed = e1 != nil && bilibili.Default.Expired()
			a.homeErr = ""
			a.homeAt = time.Now()
		})
	}()
}

func (a *app) loadBiliPage(reset bool) {
	if a.bili.user == nil {
		return
	}
	if reset {
		if cancel := a.bili.list.cancel; cancel != nil {
			cancel()
		}
		a.bili.list = biliList{more: true}
	}
	list := &a.bili.list
	if list.busy || !list.more {
		return
	}
	list.busy = true
	list.err = ""
	ctx, cancel := context.WithCancel(context.Background())
	list.cancel = cancel
	r, page := a.route, list.page+1
	seasonArtist := ""
	if mid, season, ok := parseBiliSeasonRef(r.ref.ID); ok {
		for _, f := range a.bili.savedFolders {
			if f.Mid == mid && f.ID == season {
				seasonArtist = f.Upper.Name
				break
			}
		}
	}
	go func() {
		var folders []bilibili.Folder
		var tracks []catalogTrack
		var more bool
		var err error
		if r.ref.ID == "" {
			folders, more, err = bilibili.Default.Folders(ctx, r.query == "saved", page)
		} else {
			var videos []bilibili.Favorite
			if mid, season, ok := parseBiliSeasonRef(r.ref.ID); ok {
				videos, more, err = bilibili.Default.SeasonArchives(ctx, mid, season, page)
			} else {
				videos, more, err = bilibili.Default.Favorites(ctx, r.ref.ID, page)
			}
			for _, v := range videos {
				if v.Type != 2 || v.Attr != 0 || v.BVID == "" {
					continue
				}
				artist := v.Upper.Name
				if artist == "" {
					artist = seasonArtist
				}
				if artist == "" {
					artist = "哔哩哔哩"
				}
				parts := []bilibili.Part{{Duration: v.Duration}}
				if v.Page > 1 {
					parts, err = bilibili.Default.Parts(ctx, v.BVID)
					if err != nil {
						if ctx.Err() != nil || !bilibili.Default.HasSession() {
							break
						}
						err = nil
						continue
					}
				}
				for _, p := range parts {
					ref := source.Ref{Source: source.SourceBilibili, ID: v.BVID}
					name := v.Title
					if p.CID > 0 {
						ref.ID += ":" + strconv.FormatInt(p.CID, 10)
						name += " · " + p.Part
					}
					id, e := legacyID(ref)
					if e != nil {
						continue
					}
					tracks = append(tracks, catalogTrack{Ref: ref, ID: id, Name: name, Duration: int64(p.Duration) * 1000, Artists: []netease.Artist{{Name: artist}}, Album: netease.Album{PicURL: v.Cover}})
				}
			}
		}
		a.post(func() {
			defer cancel()
			if ctx.Err() != nil || a.route != r {
				return
			}
			list.busy = false
			if err != nil {
				list.err = err.Error()
				return
			}
			list.page = page
			list.more = more
			list.folders = append(list.folders, folders...)
			list.tracks = append(list.tracks, tracks...)
		})
	}()
}
func (a *app) biliPage(c *ui.Context) {
	if a.bili.user == nil || bilibili.Default.Expired() {
		p := a.palette(c)
		ui.Column(c).Grow(1).Center().Children(func() { pillButton(c, nil, "重新登录哔哩哔哩", p.Accent, p.OnAccent).OnClick(a.openBiliLogin) })
		return
	}
	list := &a.bili.list
	p := a.palette(c)
	r := a.route
	footer := func(c *ui.Context) {
		ui.Row(c).FillWidth().Center().Padding(14).Children(func() {
			switch {
			case list.busy:
				ui.Text(c, "正在读取收藏夹…").TextColor(p.Muted)
			case list.err != "":
				pillButton(c, nil, "加载失败，重试", p.Hover.Over(p.BG), p.Text).OnClick(func() { a.loadBiliPage(false) })
			case list.more:
				pillButton(c, nil, "加载更多", p.Hover.Over(p.BG), p.Text).OnClick(func() { a.loadBiliPage(false) })
			case len(list.tracks) == 0 && len(list.folders) == 0:
				ui.Text(c, "暂无可播放的收藏").TextColor(p.Muted)
			}
		})
	}
	a.trackRows(c, list.tracks, true, func(c *ui.Context) {
		ui.Column(c).FillWidth().Gap(12).Padding(12).Children(func() {
			if r.ref.ID != "" {
				a.styleOf().Heading(a.env(c), skin.Heading{Title: r.query, Size: a.m().heading})
				a.phoneTrackHeading(c, "视频音轨", list.tracks, nil)
				return
			}
			if !phone {
				a.styleOf().Heading(a.env(c), skin.Heading{Title: "哔哩哔哩收藏夹", Size: a.m().heading})
			}
			ui.Row(c).Gap(8).Children(func() {
				for _, tab := range []struct{ key, title string }{{"", "我创建的"}, {"saved", "我收藏的"}} {
					bg, fg := p.Hover.Over(p.BG), p.Text
					if r.query == tab.key {
						bg, fg = p.Accent, p.OnAccent
					}
					pillButton(c.Key(tab.key), nil, tab.title, bg, fg).OnClick(func() { a.show(route{page: pageBili, query: tab.key}) })
				}
			})
			for _, f := range list.folders {
				ref := biliFolderRef(f)
				a.styleOf().PlaylistRow(a.env(c.Key(f.ID)), skin.PlaylistRow{Name: f.Title, Cover: skin.Cover{URL: f.Cover, PX: 120}, Sub: biliFolderSub(f)}).OnClick(func() {
					a.open(route{page: pageBili, query: f.Title, ref: ref})
				})
			}
		})
	}, footer)
}

func (a *app) toggleBiliLike(ref source.Ref, on bool) {
	bv, _, _ := strings.Cut(ref.ID, ":")
	if bv == "" {
		a.toast = "B站视频标识无效"
		return
	}
	if a.bili.liked == nil {
		a.bili.liked = map[string]bool{}
	}
	if a.bili.likedKnown == nil {
		a.bili.likedKnown = map[string]bool{}
	}
	before := a.bili.liked[bv]
	a.bili.liked[bv] = on
	a.bili.likedKnown[bv] = true
	a.redraw()
	go func() {
		err := bilibili.Default.LikeVideo(context.Background(), bv, on)
		a.post(func() {
			if err != nil {
				a.bili.liked[bv] = before
				a.toast = "哔哩哔哩收藏失败，请检查登录状态"
			} else if on {
				a.toast = "已添加到哔哩哔哩「我喜欢的音乐」"
			} else {
				a.toast = "已取消收藏"
			}
			a.redraw()
		})
	}()
}
func (a *app) ensureBiliLike(ref source.Ref) {
	bv, _, _ := strings.Cut(ref.ID, ":")
	if bv == "" || a.bili.likedKnown[bv] || a.bili.likedLoading[bv] || !bilibili.Default.HasSession() {
		return
	}
	if a.bili.likedLoading == nil {
		a.bili.likedLoading = map[string]bool{}
	}
	a.bili.likedLoading[bv] = true
	gen := a.bili.generation
	go func() {
		liked, err := bilibili.Default.IsVideoLiked(context.Background(), bv)
		a.post(func() {
			if gen != a.bili.generation {
				return
			}
			delete(a.bili.likedLoading, bv)
			if err == nil {
				if a.bili.liked == nil {
					a.bili.liked = map[string]bool{}
				}
				if a.bili.likedKnown == nil {
					a.bili.likedKnown = map[string]bool{}
				}
				a.bili.liked[bv] = liked
				a.bili.likedKnown[bv] = true
				a.redraw()
			}
		})
	}()
}
func (a *app) biliHomeScene() scene.Home {
	h := scene.Home{Library: &scene.LibraryStart{}, Hello: "哔哩哔哩", Loading: a.bili.loading, Error: a.homeErr, Retry: scene.Action{Kind: scene.Retry}}
	if a.recent != nil {
		block := scene.Block{Title: "最近播放"}
		for i, play := range a.recent.PlaysFrom(string(source.SourceBilibili)) {
			t := play.Track
			restorePrivateLinks(t)
			block.Cards = append(block.Cards, scene.Card{Key: t.ID, Title: t.Name, Sub: t.ArtistNames(), Picture: scene.Picture{URL: t.Album.PicURL, PX: 400}, Open: scene.Action{Kind: scene.PlayAt, Target: scene.Target{Page: scene.PageRecent, Index: i}}, Play: scene.Action{Kind: scene.PlayAt, Target: scene.Target{Page: scene.PageRecent, Index: i}}})
		}
		if len(block.Cards) > 0 {
			h.Blocks = append(h.Blocks, block)
		}
	}
	block := scene.Block{Title: "我创建的收藏夹"}
	for _, f := range a.bili.homeFolders {
		if f.Title == "我喜欢的音乐" {
			continue
		}
		block.Cards = append(block.Cards, biliFolderCard(f))
	}
	if len(block.Cards) > 0 {
		h.Blocks = append(h.Blocks, block)
	}
	likes := scene.Block{Title: "我喜欢的音乐"}
	for _, f := range a.bili.homeFolders {
		if f.Title == "我喜欢的音乐" {
			likes.Cards = append(likes.Cards, biliFolderCard(f))
		}
	}
	if len(likes.Cards) > 0 {
		h.Blocks = append(h.Blocks, likes)
	}
	others := scene.Block{Title: "我收藏的收藏夹"}
	for _, f := range a.bili.savedFolders {
		others.Cards = append(others.Cards, biliFolderCard(f))
	}
	if len(others.Cards) > 0 {
		h.Blocks = append(h.Blocks, others)
	}
	h.Retry = scene.Action{Kind: scene.Retry}
	if a.bili.failed {
		h.Error = "哔哩哔哩登录失效，请在设置的登录管理中重新扫码"
	}
	return h
}

// biliFolderRef names a folder page. A collected UGC season (合集) has no
// media id, so its route carries the creator and season id instead.
func biliFolderRef(f bilibili.Folder) source.Ref {
	if f.Season() {
		return source.Ref{Source: source.SourceBilibili, ID: "season:" + strconv.FormatInt(f.Mid, 10) + ":" + strconv.FormatInt(f.ID, 10)}
	}
	return source.Ref{Source: source.SourceBilibili, ID: strconv.FormatInt(f.ID, 10)}
}

func parseBiliSeasonRef(id string) (mid, season int64, ok bool) {
	rest, ok := strings.CutPrefix(id, "season:")
	if !ok {
		return 0, 0, false
	}
	m, s, ok := strings.Cut(rest, ":")
	if !ok {
		return 0, 0, false
	}
	mid, err := strconv.ParseInt(m, 10, 64)
	if err != nil || mid <= 0 {
		return 0, 0, false
	}
	season, err = strconv.ParseInt(s, 10, 64)
	if err != nil || season <= 0 {
		return 0, 0, false
	}
	return mid, season, true
}

func biliFolderSub(f bilibili.Folder) string {
	if f.Season() {
		return "合集 · " + strconv.Itoa(f.Count) + " 个视频"
	}
	return strconv.Itoa(f.Count) + " 个视频"
}

func biliFolderCard(f bilibili.Folder) scene.Card {
	id, _ := legacyID(biliFolderRef(f))
	return scene.Card{Key: id, Title: f.Title, Sub: biliFolderSub(f), Picture: scene.Picture{URL: f.Cover, PX: 400}, Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageBili, ID: id, Query: f.Title}}}
}

// biliAccountRow sits where the NetEase account row sits: the signed-in
// Bilibili listener's avatar and name at the foot of the sidebar.
func (a *app) biliAccountRow(c *ui.Context) {
	p := a.palette(c)
	name, avatar := "登录哔哩哔哩", ""
	if a.bili.user != nil {
		name, avatar = a.bili.user.Name, a.bili.user.AvatarURL
	}
	b := ui.ButtonBase(c.Key("bili-account")).Label(name).Height(40).PaddingX(8).Gap(10).Radius(10).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	if b.Hovered() || b.Pressed() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		a.avatar(c, avatar, 26, p.Press)
		ui.Text(c, name).FontSize(13).FontWeight(600).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ui.Icon(c, iconUpDown).Size(13, 13).TextColor(p.Faint)
	})
	if b.Clicked() {
		a.openSettingsAt(settingsAccount)
	}
}
