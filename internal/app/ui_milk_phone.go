package app

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/netease"
)

const (
	milkMiniHeight    = 66
	milkMiniGap       = 8
	milkMiniClearance = milkMiniHeight + milkMiniGap
)

// The supplied mascot is used sparingly, as in the reviewed phone prototype.
//
//go:embed assets/milkfrog-mascot.png
var milkMascotPNG []byte
var milkMascot, _, _ = decodeArt(milkMascotPNG)

var milkSettingsIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M4 7h16M4 17h16" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/><circle cx="9" cy="7" r="3" fill="currentColor"/><circle cx="15" cy="17" r="3" fill="currentColor"/></svg>`))

var milkRadioRipple = ui.MustParseSVG([]byte(`<svg viewBox="0 0 76 66"><g fill="none" stroke="currentColor" stroke-width="1.35"><circle cx="57" cy="33" r="17"/><circle cx="57" cy="33" r="26"/><circle cx="57" cy="33" r="35"/></g><circle cx="57" cy="33" r="4" fill="currentColor"/></svg>`))
var milkRadioIcon = strokeIcon(`<path d="M9 15a4 4 0 0 1 0-6m6 0a4 4 0 0 1 0 6M6 18a8.5 8.5 0 0 1 0-12m12 0a8.5 8.5 0 0 1 0 12"/><circle cx="12" cy="12" r="1.7" fill="currentColor" stroke="none"/>`)

func (a *app) milkPhoneView(c *ui.Context) {
	top, right, bottom, left := c.SafeArea()
	ui.Box(c).Fill().Background(a.pal.bg).Children(func() {
		ui.Column(c).Fill().Padding(top+4, right, bottom, left).Children(func() {
			if a.route.page == pageHome {
				ui.Row(c).FillWidth().Height(62).PaddingX(20).AlignItems(ui.Center).Shrink(0).Children(func() {
					h := greeting(c.Now())
					if c.Now().Hour() == 13 {
						h = "中午好"
					}
					ui.Text(c, h).Grow(1).FontSize(25).FontWeight(750)
					iconButton(c.Key("search"), iconSearch, 22, a.pal.text, "打开搜索").OnClick(func() { a.open(route{page: pageSearch}) })
					iconButton(c.Key("settings"), milkSettingsIcon, 23, a.pal.text, "打开设置").OnClick(a.openSettings)
				})
			} else {
				height := float32(53)
				if a.route.page == pagePlaylist || a.route.page == pageArtist || a.route.page == pageAlbum || a.route.page == pageSettings {
					height = 48
				}
				ui.Row(c).FillWidth().Height(height).PaddingX(8).AlignItems(ui.Center).Shrink(0).Children(func() {
					if a.route.page == pageMine {
						iconButton(c.Key("home"), iconBack, 22, a.pal.text, "返回首页").OnClick(a.phoneHome)
					} else if a.canBack() {
						iconButton(c.Key("back"), iconBack, 22, a.pal.text, "返回").OnClick(a.back)
					}
					title := a.pageTitle()
					switch a.route.page {
					case pageSearch:
						title = "搜索"
					case pageArtist:
						title = "歌手"
					case pageAlbum:
						title = "专辑"
					case pagePlaylist:
						title = "歌单"
					}
					size := float32(23)
					switch a.route.page {
					case pagePlaylist, pageArtist, pageAlbum:
						size = 19
					case pageSettings:
						size = 21
						if a.route.id == milkToolsSettings {
							title = "补源工具"
						}
					}
					ui.Text(c, title).FontSize(size).FontWeight(750).SingleLine()
					ui.Spacer(c)
					switch a.route.page {
					case pagePlaylist, pageArtist, pageAlbum:
						iconButton(c.Key("settings"), milkSettingsIcon, 22, a.pal.text, "打开设置").OnClick(a.openSettings)
					case pageSettings:
						ui.Text(c, "MILKFROGE").FontSize(10).FontWeight(700).TextColor(a.pal.muted).PaddingX(12)
					}
				})
			}
			ui.Column(c).Grow(1).MinHeight(0).Children(func() { a.content(c) })
		})
		if bottom < keyboardTakes {
			a.milkMiniPlayer(c.Key("milk-mini"), right, bottom, left)
		}
	})
	a.phoneQueueSheet(c, &a.miniQueueSheet)
}

func (a *app) milkMiniPlayer(c *ui.Context, right, bottom, left float32) {
	p, pl := a.pal, a.pl
	background := p.hover
	if !a.milkTheme() {
		background = p.sidebar
	}
	tr := pl.Current()
	ui.Row(c).Absolute().Left(left+10).Right(right+10).Bottom(bottom+milkMiniGap).
		Height(milkMiniHeight).Radius(30).Background(background.Alpha(.90)).TextColor(p.text).
		Shadow(0, 3, 12, 0, ui.Hex("#211a0e").Alpha(.17)).PaddingX(9).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.ButtonBase(c.Key("np-open")).Label("打开正在播放").Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Center).OnClick(func() { a.nowPlaying = true }).Children(func() {
			cover, title, sub := "", "未在播放", ""
			if tr != nil {
				cover, title, sub = tr.Album.PicURL, tr.Name, tr.ArtistNames()
				if pl.Loading() {
					sub = pl.LoadingStatus()
				} else if pl.Err() != "" {
					sub = pl.Err()
				}
			}
			a.milkMiniCover(c.Key("disc"), cover)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, title).FontSize(12).FontWeight(650).SingleLine()
				if sub != "" {
					ui.Text(c, sub).FontSize(10).TextColor(p.muted).SingleLine()
				}
			})
		})
		iconButton(c.Key("queue"), iconQueue, 22, p.text.Alpha(.8), "打开播放队列").OnClick(func() { a.miniQueueSheet = true })
		a.phonePlayButton(c.Key("play"), pl.Playing()).Disabled(tr == nil).OnClick(pl.TogglePlay)
	})
}

func (a *app) milkHome(c *ui.Context) {
	p := a.pal
	_, clearance := a.insets(c)
	// Use the same native touch pan, fling and stretch as My Music and Charts.
	ui.Scroll(c.Key("home-scroll")).TrackScroll(&a.pageScroll).FillWidth().Grow(1).MinHeight(0).Scrollbars(false).Children(func() {
		ui.Column(c).FillWidth().Padding(10, 20, 24+clearance, 20).Gap(24).Children(func() {
			ui.Column(c.Key("discover")).FillWidth().Gap(10).Children(func() {
				a.milkDailyCard(c)
				a.milkDiscovery(c)
			})
			mine := slices.Clone(a.mine)
			if at := slices.IndexFunc(mine, func(pl netease.Playlist) bool { return pl.SpecialType == 5 }); at > 0 {
				liked := mine[at]
				copy(mine[1:at+1], mine[:at])
				mine[0] = liked
			}
			a.milkShelf(c.Key("mine"), "我创建的歌单", "YOUR COLLECTION", mine, 3, func() { a.open(route{page: pageMine}) })
			a.milkShelf(c.Key("saved"), "收藏的歌单", "SAVED FOR LATER", a.saved, 2, nil)
			recommended := a.recPlaylists
			if len(recommended) == 0 {
				recommended = a.featured
			}
			a.milkShelf(c.Key("recommend"), "再发现一些喜欢", "MADE FOR YOU", recommended, 2, nil)
			if a.homeErr != "" {
				ui.Button(c.Key("reload"), "重试加载推荐").OnClick(a.loadHome)
			}
			ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
				for _, link := range []struct {
					page  pageKind
					label string
				}{{pageMine, "我的音乐"}, {pagePodcasts, "播客"}, {pageCharts, "排行榜"}} {
					ui.ButtonBase(c.Key(link.page)).Label(link.label).Grow(1).Height(42).PaddingX(10).Radius(14).Background(p.sidebar).Center().OnClick(func() { a.open(route{page: link.page}) }).Children(func() { ui.Text(c, link.label+"  ›").FontSize(12).FontWeight(600) })
				}
			})
			if a.profile == nil {
				a.accountRow(c)
			}
		})
	})
}

func (a *app) milkDailyCard(c *ui.Context) {
	p := a.pal
	w, _ := c.Size()
	artWidth := min(float32(132), w*.37)
	ui.ButtonBase(c.Key("daily")).Label("每日推荐").FillWidth().Height(154).Radius(24).Background(p.hover).OnClick(func() { a.open(route{page: pageDaily}) }).Children(func() {
		ui.Row(c).Fill().Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Padding(18, 0, 18, 18).Gap(8).Justify(ui.Center).Children(func() {
				ui.Text(c, "给你的每日推荐").FontSize(10).FontWeight(650).TextColor(a.selectedText())
				ui.Text(c, "让好心情\n慢慢发芽").FontSize(24).FontWeight(750).LineHeight(1.22)
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, iconPlay).Size(13, 13)
					ui.Text(c, "今日漫游  ·  现在出发").FontSize(10).TextColor(p.muted).SingleLine()
				})
			})
			cover := ""
			if len(a.daily) > 0 {
				cover = a.daily[0].Album.PicURL
			}
			ui.Box(c).Width(artWidth).FillHeight().Shrink(0).Children(func() { a.coverFill(c, cover, 600, 0, 24, 24, 0) })
		})
	})
}

func (a *app) milkDiscovery(c *ui.Context) {
	p := a.pal
	radioBG := p.hover
	if a.milkTheme() && !p.dark {
		radioBG = ui.Hex("#edf0dc")
	}
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		for i, card := range []struct {
			title, sub string
			bg, ink    ui.Color
			icon       *ui.SVG
			page       pageKind
		}{
			{"私人 FM", "随心听一首", p.hover, p.text, iconHeadset, pageFM},
			{"电台", "按心情找声音", radioBG, a.selectedText(), milkRadioIcon, pagePhoneRadio},
		} {
			ui.ButtonBase(c.Key(i)).Label(card.title).Grow(1).Basis(0).MinWidth(0).Height(64).Radius(17).Background(card.bg).AlignItems(ui.Center).PaddingX(10).Gap(7).OnClick(func() { a.open(route{page: card.page}) }).Children(func() {
				if i == 1 {
					ui.Icon(c, milkRadioRipple).Absolute().Top(2).Right(12).Size(68, 60).TextColor(card.ink.Alpha(.22)).PassThrough()
				}
				ui.Box(c).Size(31, 31).Radius(11).Shrink(0).Background(card.ink.Alpha(.09)).Center().Children(func() { ui.Icon(c, card.icon).Size(18, 18).TextColor(a.selectedText()) })
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, card.title).FontSize(13).FontWeight(700).SingleLine()
					ui.Text(c, card.sub).FontSize(9).TextColor(p.muted).SingleLine()
				})
				if i == 0 {
					if a.milkTheme() {
						ui.Image(c, milkMascot).Size(30, 37).Fit(ui.Contain).Shrink(0).PassThrough()
					} else {
						ui.Box(c).Size(30, 37).Shrink(0).Center().PassThrough().Children(func() { ui.Icon(c, iconNote).Size(24, 24).TextColor(p.accent) })
					}
				}
			})
		}
	})
}

func (a *app) milkSectionTitle(c *ui.Context, title string) {
	ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
		ui.Box(c).Size(21, 14).Radius(7).Shrink(0).Background(a.pal.accent).Center().Children(func() { a.phoneSectionIcon(c) })
		ui.Text(c, title).FontSize(19).FontWeight(700)
	})
}

func (a *app) milkShelf(c *ui.Context, title, kicker string, lists []netease.Playlist, columns int, onOpen func()) {
	if len(lists) == 0 {
		return
	}
	p := a.pal
	h, px := float32(128), 400
	if columns == 3 {
		h, px = 100, 240
	}
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, kicker).FontSize(9).FontWeight(700).TextColor(a.selectedText())
			if onOpen != nil {
				ui.ButtonBase(c.Key("open")).Label(title).FillWidth().MinHeight(44).AlignItems(ui.Center).OnClick(onOpen).Children(func() {
					a.milkSectionTitle(c, title)
					ui.Spacer(c)
					ui.Icon(c, iconForward).Size(20, 20).TextColor(p.muted)
				})
			} else {
				a.milkSectionTitle(c, title)
			}
		})
		ui.Grid(c).Columns(columns).Gap(12).Children(func() {
			for _, pl := range lists[:min(len(lists), columns*2)] {
				name := pl.Name
				if pl.SpecialType == 5 {
					name = "我喜欢"
				}
				ui.ButtonBase(c.Key(pl.ID)).Label(name).Column().FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Start).OnClick(func() { a.open(route{page: pagePlaylist, id: pl.ID}) }).Children(func() {
					ui.Box(c).FillWidth().Height(h).Radius(17).Background(p.accent).Center().Children(func() {
						if pl.SpecialType == 5 {
							ui.Icon(c, iconHeartFill).Size(34, 34).TextColor(p.onAccent)
						} else {
							a.coverFill(c, pl.Cover(), px, 17)
						}
					})
					ui.Text(c, name).FontSize(12).FontWeight(650).SingleLine()
					hint := fmt.Sprintf("%d 首", pl.TrackCount)
					if columns != 3 && pl.Creator.Nickname != "" {
						hint = pl.Creator.Nickname + " · " + hint
					}
					ui.Text(c, hint).FontSize(10).TextColor(p.muted).SingleLine()
				})
			}
		})
	})
}

func (a *app) milkRadioPage(c *ui.Context) {
	p := a.pal
	_, clearance := a.insets(c)
	milkElasticScroll(c, "radio-edges", &a.pageScroll, func() {
		ui.Scroll(c.Key("radio-scroll")).TrackScroll(&a.pageScroll).Grow(1).Padding(12, 20, 12+clearance, 20).Gap(12).Children(func() {
			ui.Text(c, "选个心情，跟着声音走").FontSize(13).TextColor(p.muted)
			for i, mode := range fmModes {
				ui.ButtonBase(c.Key(mode.mode)).Label("收听" + mode.label).FillWidth().Height(72).PaddingX(10).Radius(17).Background(p.hover).AlignItems(ui.Center).Gap(12).OnClick(func() { a.fmMode = i; a.open(route{page: pageFM}); a.playFM() }).Children(func() {
					ui.Box(c).Size(48, 48).Radius(10).Background(p.sidebar).Center().Children(func() { ui.Icon(c, milkRadioIcon).Size(22, 22).TextColor(a.selectedText()) })
					ui.Text(c, mode.label).FontSize(15).FontWeight(700).Grow(1)
					ui.Icon(c, iconPlay).Size(17, 17).TextColor(a.selectedText())
				})
			}
		})
	})
}
