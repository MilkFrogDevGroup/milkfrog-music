package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

var iconHome = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="m3 10 9-7 9 7v10H6V10m4 10v-7h5v7" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"/></svg>`))

type homePlaylist struct {
	title, subtitle string
	art             int
	songs           []int
	liked           bool
}

var homePlaylists = []homePlaylist{
	{title: "我喜欢", subtitle: "把心动留在这里", art: -1, liked: true},
	{title: "奶蛙的散步时间", subtitle: "我创建 · 3 首", art: 0, songs: []int{1, 0, 2}},
	{title: "黄昏慢慢听", subtitle: "我创建 · 2 首", art: 2, songs: []int{2, 1}},
	{title: "在睡莲边发呆", subtitle: "收藏 · 氛围与轻民谣", art: 0, songs: []int{1, 2}},
	{title: "星星也在听", subtitle: "收藏 · 深夜的声音", art: 1, songs: []int{1, 0}},
	{title: "今日漫游", subtitle: "为你推荐 · 3 首", art: 2, songs: []int{0, 1, 2}},
	{title: "不赶时间", subtitle: "为你推荐 · 2 首", art: 1, songs: []int{2, 1}},
}

func (a *demo) openHome()              { a.closed = true; a.openPage("home") }
func (a *demo) openPlaylist(index int) { a.selectedPlaylist = index; a.openPage("playlist") }
func (a *demo) playlistSongs(index int) []int {
	p := homePlaylists[index]
	if !p.liked {
		return p.songs
	}
	var songs []int
	for i := range a.tracks {
		if a.saved[fmt.Sprintf("demo-%d", i)][0] {
			songs = append(songs, i)
		}
	}
	return songs
}
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 14:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

func (a *demo) home(c *ui.Context, top, right, bottom, left float32) {
	p := a.palette()
	c.SetTheme(p.theme(a.font))
	ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Padding(top+4, right, bottom, left).Background(p.background).TextColor(p.text).Children(func() {
		ui.Row(c).FillWidth().Height(62).PaddingX(20).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, greeting(c.Now())).Grow(1).FontSize(25).FontWeight(750)
			iconButton(c.Key("search"), "打开搜索", iconSearch, 22, p.text).OnClick(a.openSearch)
			iconButton(c.Key("settings"), "打开设置", iconSettings, 23, p.text).OnClick(a.openSettings)
		})
		ui.Scroll(c.Key("home-scroll")).FillWidth().Grow(1).MinHeight(0).TrackScroll(&a.homeScroll).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Padding(10, 20, 24+miniPlayerClearance, 20).Gap(24).Children(func() {
				ui.Column(c.Key("discover")).FillWidth().Gap(10).Children(func() {
					ui.ButtonBase(c.Key("daily")).Label("打开今日推荐").FillWidth().Height(154).Radius(24).Background(p.container).Clip().OnClick(func() { a.openPlaylist(5) }).Children(func() {
						ui.Row(c).Fill().Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Padding(18, 0, 18, 18).Gap(8).Justify(ui.Center).Children(func() {
								ui.Text(c, "给你的每日推荐").FontSize(10).FontWeight(650).TextColor(p.green)
								ui.Text(c, "让好心情\n慢慢发芽").FontSize(24).FontWeight(750).LineHeight(1.22)
								ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
									ui.Icon(c, iconPlay).Size(13, 13)
									ui.Text(c, "今日漫游  ·  现在出发").FontSize(10).TextColor(p.muted)
								})
							})
							ui.Image(c, a.homeArt[homePlaylists[5].art]).Width(132).FillHeight().Fit(ui.Cover).Shrink(0)
						})
					})
					a.homeDiscovery(c, p)
				})
				a.homeShelf(c, p, "我创建的歌单", "YOUR COLLECTION", []int{0, 1, 2}, true)
				a.homeShelf(c, p, "收藏的歌单", "SAVED FOR LATER", []int{3, 4}, false)
				a.homeShelf(c, p, "再发现一些喜欢", "MADE FOR YOU", []int{5, 6}, false)
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					for _, dest := range []struct{ page, title string }{{"artist", "浏览歌手"}, {"album", "浏览专辑"}} {
						ui.ButtonBase(c.Key(dest.page)).Label("查看" + dest.title).Grow(1).Height(42).Radius(14).Background(p.surface).Center().OnClick(func() { a.openPage(dest.page) }).Children(func() { ui.Text(c, dest.title+"  ›").FontSize(12).FontWeight(600) })
					}
				})
				ui.Text(c, "画作来自奶蛙博物馆 · 仅用于界面概念演示").FontSize(9).TextColor(p.muted)
			})
		})
	})
}
func (a *demo) homeShelf(c *ui.Context, p demoPalette, title, kicker string, indices []int, compact bool) {
	ui.Column(c.Key(title)).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, kicker).FontSize(9).FontWeight(700).TextColor(p.green)
			a.sectionTitle(c, p, title)
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			for _, idx := range indices {
				item := homePlaylists[idx]
				ui.ButtonBase(c.Key(idx)).Label("打开歌单 " + item.title).Column().Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Start).OnClick(func() { a.openPlaylist(idx) }).Children(func() {
					h := float32(128)
					if compact {
						h = 100
					}
					ui.Box(c).FillWidth().Height(h).Radius(17).Clip().Background(p.primary).Center().Children(func() {
						if item.liked {
							ui.Icon(c, iconHeart).Size(34, 34).TextColor(p.onPrimary)
						} else {
							ui.Image(c, a.homeArt[item.art]).Fill().Fit(ui.Cover)
						}
					})
					ui.Text(c, item.title).FontSize(12).FontWeight(650).SingleLine()
					hint := item.subtitle
					if compact {
						hint = fmt.Sprintf("%d 首", len(a.playlistSongs(idx)))
					}
					ui.Text(c, hint).FontSize(10).TextColor(p.muted).SingleLine()
				})
			}
		})
	})
}
func (a *demo) playlistView(c *ui.Context, top, right, bottom, left float32) {
	p := a.palette()
	c.SetTheme(p.theme(a.font))
	item := homePlaylists[a.selectedPlaylist]
	songs := a.playlistSongs(a.selectedPlaylist)
	var duration float64
	for _, i := range songs {
		duration += a.tracks[i].duration
	}
	var art *ui.Bitmap
	if !item.liked {
		art = a.homeArt[item.art]
	}
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(top+4, right, bottom, left).Background(p.background).TextColor(p.text).Children(func() {
		ui.Row(c).FillWidth().Height(48).Shrink(0).PaddingX(8).AlignItems(ui.Center).Children(func() {
			if a.search.fromResult {
				iconButton(c.Key("back"), "返回搜索", iconBack, 20, p.text).OnClick(a.openSearch)
			} else {
				iconButton(c.Key("back"), "返回首页", iconBack, 20, p.text.Alpha(.75)).OnClick(a.openHome)
			}
			ui.Text(c, "歌单").FontSize(16).FontWeight(650)
			ui.Box(c).Grow(1)
			iconButton(c.Key("settings"), "打开设置", iconSettings, 22, p.text).OnClick(a.openSettings)
		})
		ui.Scroll(c.Key("playlist-scroll")).FillWidth().Grow(1).MinHeight(0).TrackScroll(&a.browseScroll).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				a.collectionInfo(c, collectionHeader{
					kind: "PLAYLIST", title: item.title, art: art, liked: item.liked,
					meta:    fmt.Sprintf("%d 首 / %d 分钟 · %s", len(songs), int(duration/60), playlistCategory(a.selectedPlaylist)),
					summary: playlistSummaries[a.selectedPlaylist],
					details: "\n\n" + item.subtitle + "。把喜欢的声音放在一起，留给适合它们的时刻。",
				})
				ui.Row(c).FillWidth().Padding(8, 16, 13, 16).AlignItems(ui.Center).Children(func() {
					a.sectionTitle(c, p, "歌曲")
					ui.Text(c, fmt.Sprintf("  %d", len(songs))).FontSize(12).TextColor(p.muted)
					ui.Box(c).Grow(1)
					a.collectionPlayButton(c.Key("play-playlist"), "播放歌单", len(songs) == 0, func() {
						if len(songs) > 0 {
							a.playDemoSong(songs[0], c.Now())
						}
					})
				})
				if len(songs) == 0 {
					ui.Column(c).FillWidth().Padding(24, 24).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconHeartOutline).Size(32, 32).TextColor(p.muted)
						ui.Text(c, "在播放页点亮爱心，喜欢的歌曲会出现在这里。").FontSize(12).LineHeight(1.6).TextColor(p.muted)
					})
				}
				for _, i := range songs {
					t := a.tracks[i]
					a.librarySongRow(c.Key(i), "歌单播放 "+t.title,
						librarySong{t.title, t.artist, clockText(t.duration)}, t.cover,
						!a.collectionPlaying && a.song == i,
						func() { a.playDemoSong(i, c.Now()) })
				}
				ui.Text(c, "Milkfroge · 把喜欢的声音留在身边").FontSize(10).TextColor(p.muted).Padding(20, 16)
				ui.Box(c).Height(14 + miniPlayerClearance)
			})
		})
	})
	if a.search.fromResult {
		c.OnShortcut(0, ui.KeyEscape, a.openSearch)
	} else {
		c.OnShortcut(0, ui.KeyEscape, a.openHome)
	}
}

var playlistSummaries = []string{
	"每次心动都值得留下。这里收好你点亮爱心的歌，想听的时候，随时回来。",
	"把脚步放慢一点，让风、树影和喜欢的声音陪你走一小段路。",
	"天色慢慢变暖，旋律也慢下来。留一点时间给今天的最后一束光。",
	"像睡莲浮在水面，轻轻地听，不急着去任何地方。",
	"给深夜留一盏小灯，也留几首适合独处的歌。",
	"今天的声音小旅行。从熟悉的旋律出发，遇见新的喜欢。",
	"暂时不看时钟。让一首接一首的歌，把这段时间变得柔软。",
}

func playlistCategory(index int) string {
	switch index {
	case 0:
		return "私人收藏"
	case 1, 2:
		return "我创建的歌单"
	case 3, 4:
		return "收藏的歌单"
	default:
		return "为你推荐"
	}
}

func (a *demo) playDemoSong(i int, now time.Time) {
	a.history = nil
	a.collectionPlaying = false
	a.song = i
	a.seek(0, now)
	a.playing = true
	clear(a.layouts)
}
