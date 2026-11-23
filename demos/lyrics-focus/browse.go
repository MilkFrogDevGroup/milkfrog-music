package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

var panel = ui.Hex("#111315")
var secondary = ui.Hex("#969b9f")
var coral = ui.Hex("#ff5967")
var iconShuffle = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M3 6h3c5 0 7 12 12 12h3m-4-4 4 4-4 4M3 18h3c2 0 3-2 4-4m4-4c1-2 2-4 4-4h3m-4-4 4 4-4 4" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
var iconBack = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="m14 5-7 7 7 7" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>`))
var iconMore = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.5" fill="currentColor"/><circle cx="12" cy="12" r="1.5" fill="currentColor"/><circle cx="19" cy="12" r="1.5" fill="currentColor"/></svg>`))

type librarySong struct{ title, artist, duration string }

var artistSongs = []librarySong{
	{"exile (feat. Bon Iver)", "Taylor Swift · folklore", "4:45"},
	{"Holocene", "Bon Iver · Bon Iver, Bon Iver", "5:36"},
	{"Skinny Love", "Bon Iver · For Emma, Forever Ago", "3:58"},
	{"Sins Of The Father", "Daniel Caesar, Bon Iver", "7:51"},
	{"Moon (feat. Bon Iver)", "Daniel Caesar · Son Of Spergy", "5:17"},
	{"Blood Bank", "Bon Iver · Blood Bank", "4:45"},
	{"Perth", "Bon Iver · Bon Iver, Bon Iver", "4:22"},
	{"Hey, Ma", "Bon Iver · i,i", "3:36"},
	{"Re: Stacks", "Bon Iver · For Emma, Forever Ago", "6:41"},
}
var albumSongs = []librarySong{
	{"Perth", "Bon Iver", "4:22"}, {"Minnesota, WI", "Bon Iver", "3:52"}, {"Holocene", "Bon Iver", "5:36"},
	{"Towers", "Bon Iver", "3:08"}, {"Michicant", "Bon Iver", "3:45"}, {"Hinnom, TX", "Bon Iver", "2:45"},
	{"Wash.", "Bon Iver", "4:58"}, {"Calgary", "Bon Iver", "4:10"}, {"Lisbon, OH", "Bon Iver", "1:33"}, {"Beth/Rest", "Bon Iver", "5:16"},
}

func (a *demo) openPage(page string) {
	a.page = page
	a.expanded = false
	a.browseScroll = ui.ScrollState{}
}
func (a *demo) openLyrics() { a.closed = false; a.playerPage = "lyrics"; a.follow = -1 }
func (a *demo) openCover()  { a.closed = false; a.playerPage = "cover" }
func (a *demo) playCollection(index int, now time.Time) {
	a.history = nil
	a.loadCollection(index, a.page == "album", now)
}
func (a *demo) loadCollection(index int, album bool, now time.Time) {
	a.collectionSong = index
	a.collectionPlaying = true
	a.collectionAlbum = album
	songs := artistSongs
	if a.collectionAlbum {
		songs = albumSongs
	}
	s := songs[index]
	parts := strings.Split(s.duration, ":")
	minutes, _ := strconv.Atoi(parts[0])
	seconds, _ := strconv.Atoi(parts[1])
	a.collectionTrack = track{title: s.title, artist: s.artist, cover: a.forestArt, tint: a.forestTint, duration: float64(minutes*60 + seconds), lines: []lyric{
		{0, "Let the evening settle slowly", "让暮色缓缓落下 · 演示歌词", ""},
		{24, "Leave a little room for light", "为微光留一点空隙", ""},
		{48, "Every quiet moment finds its way", "每个安静的片刻终会抵达", ""},
		{72, "Through the trees and into the night", "穿过树林，走进夜色", ""},
		{96, "We can take the longer road", "我们可以走远一点", ""},
		{120, "Stay until the morning comes", "等到清晨来临", ""},
	}}
	// Keep even the shortest catalog track's demo timing inside its duration.
	for i := range a.collectionTrack.lines {
		a.collectionTrack.lines[i].at = float64(i) * min(24, a.collectionTrack.duration/7)
	}
	prepareTiming(&a.collectionTrack)
	a.seek(0, now)
	a.scroll = ui.ScrollState{}
	a.playing = true
	clear(a.layouts)
}
func (a *demo) browse(c *ui.Context, top, right, bottom, left float32) {
	p := a.palette()
	c.SetTheme(p.theme(a.font))
	ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Padding(top+4, right, bottom, left).Background(p.background).TextColor(p.text).Children(func() {
		// Small prototype navigation makes all three independent designs reachable.
		ui.Row(c).FillWidth().Height(48).Shrink(0).PaddingX(8).AlignItems(ui.Center).Children(func() {
			iconButton(c.Key("back"), "返回歌词", iconBack, 20, a.palette().text.Alpha(.75)).OnClick(a.openLyrics)
			iconButton(c.Key("home"), "返回首页", iconHome, 21, p.text).OnClick(a.openHome)
			ui.Box(c).Grow(1)
			for _, p := range []struct{ id, title string }{{"artist", "歌手"}, {"album", "专辑"}} {
				col, bg := a.palette().muted, ui.Color{}
				if a.page == p.id {
					col, bg = a.palette().text, a.palette().text.Alpha(.08)
				}
				ui.ButtonBase(c.Key(p.id)).Label("查看"+p.title+"页面").Padding(8, 15).Radius(18).Background(bg).TextColor(col).Children(func() { ui.Text(c, p.title).FontSize(13).FontWeight(600) }).OnClick(func() { a.openPage(p.id) })
			}
			ui.Box(c).Grow(1)
			iconButton(c.Key("settings"), "打开设置", iconSettings, 22, p.text).OnClick(a.openSettings)
		})
		ui.Scroll(c.Key("browse-" + a.page)).Grow(1).FillWidth().MinHeight(0).TrackScroll(&a.browseScroll).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				a.compactInfo(c)
				if a.page == "artist" {
					a.artistContent(c)
				} else {
					a.albumContent(c)
				}
				ui.Box(c).Height(14)
			})
		})
		a.nowPlayingBar(c)
	})
}
func (a *demo) compactInfo(c *ui.Context) {
	album := a.page == "album"
	title, meta := "Bon Iver", "独立民谣 / 实验流行 · 46 张专辑"
	art, size, radius := a.artistArt, float32(68), float32(34)
	if album {
		title, meta = "Bon Iver, Bon Iver", "Bon Iver · 2011 · 10 首 / 39 分钟"
		art, size, radius = a.forestArt, 76, 9
	}
	ui.Column(c).FillWidth().Padding(15, 16, 16, 16).Gap(13).Children(func() {
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Image(c, art).Size(size, size).Radius(radius).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				kind := "ARTIST"
				if album {
					kind = "ALBUM"
				}
				ui.Text(c, kind).FontSize(9).FontWeight(650).LetterSpacing(2).TextColor(a.palette().muted)
				ui.Text(c, title).FontSize(23).FontWeight(750).LineHeight(1.08)
				if !album {
					ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "291 首歌曲").FontSize(11).TextColor(a.palette().muted)
						label := "+ 关注"
						if a.following {
							label = "已关注"
						}
						ui.ButtonBase(c.Key("follow")).Label("关注歌手").Checked(a.following).Padding(5, 10).Radius(12).Background(a.palette().text.Alpha(.08)).Children(func() { ui.Text(c, label).FontSize(11).TextColor(a.palette().text.Alpha(.85)) }).OnClick(func() { a.following = !a.following })
					})
				}
			})
		})
		ui.Text(c, meta).FontSize(11).TextColor(a.palette().muted)
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				intro := "Justin Vernon 发起的独立音乐计划，以细腻的人声、民谣与电子声景，记录那些难以言说的情绪。"
				if album {
					intro = "十首歌，十个地名。从温柔的民谣走向层叠的管弦与电子声场。"
				}
				if a.expanded {
					if album {
						intro += "\n\n发行于 2011 年 6 月 17 日。这张同名专辑把个人记忆写成一幅辽阔的地图，在重叠的人声、铜管和细密的节奏中，寻找远方与归属。\n\n类型  独立民谣 / 艺术流行\n唱片公司  Jagjaguwar"
					} else {
						intro += "\n\nBon Iver 于 2006 年在美国威斯康星州成立。Justin Vernon 在林间木屋录制首张专辑后，逐渐把声音带向更开阔的创作：从 For Emma, Forever Ago 的低语，到 22, A Million 的数字切片，再到 i,i 的明亮合奏。\n\n来自  美国 · 威斯康星州\n风格  Indie Folk / Art Pop"
					}
				}
				ui.Text(c, intro).FontSize(12).LineHeight(1.6).TextColor(a.palette().muted)
			})
			label := "展开"
			if a.expanded {
				label = "收起"
			}
			ui.ButtonBase(c.Key("expand")).Label("展开或收起简介").Checked(a.expanded).Padding(4, 4).TextColor(a.palette().text.Alpha(.75)).Children(func() { ui.Text(c, label).FontSize(11) }).OnClick(func() { a.expanded = !a.expanded })
		})
	})
}
func (a *demo) playButton(c *ui.Context) {
	ui.ButtonBase(c.Key("play-all")).Label("播放全部").Height(40).PaddingX(19).Radius(22).Background(a.palette().primary).TextColor(a.palette().onPrimary).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Icon(c, iconPlay).Size(16, 16)
		ui.Text(c, "播放").FontSize(13).FontWeight(700)
	}).OnClick(func() { a.playCollection(0, c.Now()) })
}
func (a *demo) artistContent(c *ui.Context) {
	ui.Row(c).FillWidth().Padding(8, 16, 13, 16).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "热门歌曲").FontSize(19).FontWeight(700)
		ui.Box(c).Grow(1)
		a.playButton(c)
	})
	for i, s := range artistSongs {
		a.songRow(c, i, s)
	}
	ui.Column(c).FillWidth().Padding(22, 16, 8, 16).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "专辑精选").FontSize(19).FontWeight(700)
			ui.Box(c).Grow(1)
			ui.ButtonBase(c).Label("全部专辑").OnClick(func() { a.openPage("album") }).Children(func() { ui.Text(c, "查看全部  ›").FontSize(11).TextColor(a.palette().muted) })
		})
		ui.ButtonBase(c.Key("album-card")).Label("打开专辑").FillWidth().Gap(13).AlignItems(ui.Center).OnClick(func() { a.openPage("album") }).Children(func() {
			ui.Image(c, a.forestArt).Size(72, 72).Radius(7)
			ui.Column(c).Gap(7).Children(func() {
				ui.Text(c, "Bon Iver, Bon Iver").FontSize(15).FontWeight(650)
				ui.Text(c, "2011 · 专辑 · 10 首").FontSize(11).TextColor(a.palette().muted)
			})
		})
	})
}
func (a *demo) albumContent(c *ui.Context) {
	ui.Row(c).FillWidth().Padding(8, 16, 13, 16).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "歌曲").FontSize(19).FontWeight(700)
		ui.Text(c, "  10").FontSize(12).TextColor(a.palette().muted)
		ui.Box(c).Grow(1)
		a.playButton(c)
	})
	for i, s := range albumSongs {
		a.songRow(c, i, s)
	}
	ui.Text(c, "℗ 2011 Jagjaguwar").FontSize(10).TextColor(a.palette().muted).Padding(20, 16)
}
func (a *demo) songRow(c *ui.Context, index int, s librarySong) {
	selected := a.collectionPlaying && a.collectionAlbum == (a.page == "album") && a.collectionSong == index
	col := a.palette().text.Alpha(.92)
	if selected {
		col = a.palette().primary
	}
	ui.Row(c.Key(fmt.Sprintf("row-%s-%d", a.page, index))).FillWidth().Height(65).PaddingX(12).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.ButtonBase(c.Key("song")).Label("播放歌曲 " + s.title).Grow(1).MinWidth(0).Gap(11).AlignItems(ui.Center).OnClick(func() { a.playCollection(index, c.Now()) }).Children(func() {
			art := a.forestArt
			if a.page == "artist" && (index == 3 || index == 4) {
				art = a.portraitArt
			}
			ui.Image(c, art).Size(43, 43).Radius(5).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, s.title).FontSize(14).FontWeight(600).SingleLine().TextColor(col)
				ui.Text(c, s.artist).FontSize(10.5).SingleLine().TextColor(a.palette().muted)
			})
			ui.Text(c, s.duration).FontSize(10).TextColor(a.palette().muted).PaddingX(2)
		})
		// A passive overflow mark preserves the row's dense rhythm in this demo.
		ui.Icon(c, iconMore).Size(18, 18).TextColor(a.palette().muted)
	})
}
func (a *demo) nowPlayingBar(c *ui.Context) {
	ui.Column(c).FillWidth().Shrink(0).Padding(0, 8, 6, 8).Children(func() {
		ui.Row(c).FillWidth().Height(66).Radius(15).Background(a.palette().container).PaddingX(9).AlignItems(ui.Center).Gap(5).Children(func() {
			ui.ButtonBase(c.Key("nowplaying")).Label("打开播放页面").Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Center).OnClick(a.openCover).Children(func() {
				art, title, artist := a.current().cover, a.current().title, a.current().artist
				ui.Image(c, art).Size(42, 42).Radius(7).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, title).FontSize(12).FontWeight(650).SingleLine()
					ui.Text(c, artist).FontSize(10).TextColor(a.palette().muted).SingleLine()
				})
			})
			iconButton(c.Key("queue"), "打开播放队列", iconQueue, 22, a.palette().text.Alpha(.8)).OnClick(func() { a.queueOpen = true })
			icon := iconPlay
			if a.playing {
				icon = iconPause
			}
			iconButton(c.Key("barplay"), "播放/暂停", icon, 22, a.palette().text).OnClick(func() { a.toggle(c.Now()) })
		})
	})
}
