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
	a.search.fromResult = false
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
			if a.search.fromResult {
				iconButton(c.Key("back"), "返回搜索", iconBack, 20, p.text).OnClick(a.openSearch)
			} else {
				iconButton(c.Key("back"), "返回歌词", iconBack, 20, p.text.Alpha(.75)).OnClick(a.openLyrics)
			}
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
				ui.Box(c).Height(14 + miniPlayerClearance)
			})
		})
	})
	if a.search.fromResult {
		c.OnShortcut(0, ui.KeyEscape, a.openSearch)
	}
}
func (a *demo) compactInfo(c *ui.Context) {
	h := collectionHeader{
		kind: "ARTIST", title: "Bon Iver", art: a.artistArt, artist: true,
		meta:    "独立民谣 / 实验流行 · 46 张专辑",
		summary: "Justin Vernon 发起的独立音乐计划，以细腻的人声、民谣与电子声景，记录那些难以言说的情绪。",
		details: "\n\nBon Iver 于 2006 年在美国威斯康星州成立。Justin Vernon 在林间木屋录制首张专辑后，逐渐把声音带向更开阔的创作：从 For Emma, Forever Ago 的低语，到 22, A Million 的数字切片，再到 i,i 的明亮合奏。\n\n来自  美国 · 威斯康星州\n风格  Indie Folk / Art Pop",
	}
	if a.page == "album" {
		h = collectionHeader{
			kind: "ALBUM", title: "Bon Iver, Bon Iver", art: a.forestArt,
			meta:    "Bon Iver · 2011 · 10 首 / 39 分钟",
			summary: "十首歌，十个地名。从温柔的民谣走向层叠的管弦与电子声场。",
			details: "\n\n发行于 2011 年 6 月 17 日。这张同名专辑把个人记忆写成一幅辽阔的地图，在重叠的人声、铜管和细密的节奏中，寻找远方与归属。\n\n类型  独立民谣 / 艺术流行\n唱片公司  Jagjaguwar",
		}
	}
	a.collectionInfo(c, h)
}
func (a *demo) playButton(c *ui.Context) {
	a.collectionPlayButton(c.Key("play-all"), "播放全部", false, func() { a.playCollection(0, c.Now()) })
}
func (a *demo) artistContent(c *ui.Context) {
	ui.Row(c).FillWidth().Padding(8, 16, 13, 16).AlignItems(ui.Center).Children(func() {
		a.sectionTitle(c, a.palette(), "热门歌曲")
		ui.Box(c).Grow(1)
		a.playButton(c)
	})
	for i, s := range artistSongs {
		a.songRow(c, i, s)
	}
	ui.Column(c).FillWidth().Padding(22, 16, 8, 16).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			a.sectionTitle(c, a.palette(), "专辑精选")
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
		a.sectionTitle(c, a.palette(), "歌曲")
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
	art := a.forestArt
	if a.page == "artist" && (index == 3 || index == 4) {
		art = a.portraitArt
	}
	a.librarySongRow(c.Key(fmt.Sprintf("row-%s-%d", a.page, index)), "播放歌曲 "+s.title, s, art, selected,
		func() { a.playCollection(index, c.Now()) })
}
