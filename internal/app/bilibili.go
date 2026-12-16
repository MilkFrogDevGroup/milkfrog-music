package app

import (
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/bilibili"
)

type biliState struct {
	user            *source.User
	generation      int
	loading, failed bool
	list            biliList
}
type biliList struct {
	folders    []bilibili.Folder
	tracks     []catalogTrack
	page       int
	busy, more bool
	err        string
	cancel     context.CancelFunc
}

func (a *app) resetBili(user *source.User) {
	if cancel := a.bili.list.cancel; cancel != nil {
		cancel()
	}
	a.bili = biliState{user: user, generation: a.bili.generation + 1}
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
			a.invalidateSettings()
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
			a.show(route{page: pageBili})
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
	go func() {
		var folders []bilibili.Folder
		var tracks []catalogTrack
		var more bool
		var err error
		if r.ref.ID == "" {
			folders, more, err = bilibili.Default.Folders(ctx, r.query == "saved", page)
		} else {
			var videos []bilibili.Favorite
			videos, more, err = bilibili.Default.Favorites(ctx, r.ref.ID, page)
			for _, v := range videos {
				if v.Type != 2 || v.Attr != 0 || v.BVID == "" {
					continue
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
					tracks = append(tracks, catalogTrack{Ref: ref, ID: id, Name: name, Duration: int64(p.Duration) * 1000, Artists: []netease.Artist{{Name: v.Upper.Name}}, Album: netease.Album{PicURL: v.Cover}})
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
				a.styleOf().PlaylistRow(a.env(c.Key(f.ID)), skin.PlaylistRow{Name: f.Title, Cover: skin.Cover{URL: f.Cover, PX: 120}, Sub: strconv.Itoa(f.Count) + " 个视频"}).OnClick(func() {
					a.open(route{page: pageBili, query: f.Title, ref: source.Ref{Source: source.SourceBilibili, ID: strconv.FormatInt(f.ID, 10)}})
				})
			}
		})
	}, footer)
}
