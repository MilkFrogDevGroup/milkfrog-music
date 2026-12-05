package app

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

const (
	phoneMiniHeight    = 66
	phoneMiniGap       = 8
	phoneMiniClearance = phoneMiniHeight + phoneMiniGap
)

// The supplied mascot is used sparingly, as in the reviewed phone prototype.
//
//go:embed assets/milkfrog-mascot.png
var milkMascotPNG []byte
var milkMascot, _, _ = decodeArt(milkMascotPNG)

var phoneRadioRipple = ui.MustParseSVG([]byte(`<svg viewBox="0 0 76 66"><g fill="none" stroke="currentColor" stroke-width="1.35"><circle cx="57" cy="33" r="17"/><circle cx="57" cy="33" r="26"/><circle cx="57" cy="33" r="35"/></g><circle cx="57" cy="33" r="4" fill="currentColor"/></svg>`))
var phoneRadioIcon = strokeIcon(`<path d="M9 15a4 4 0 0 1 0-6m6 0a4 4 0 0 1 0 6M6 18a8.5 8.5 0 0 1 0-12m12 0a8.5 8.5 0 0 1 0 12"/><circle cx="12" cy="12" r="1.7" fill="currentColor" stroke="none"/>`)

func (a *app) phonePages(c *ui.Context) {
	env := a.env(c)
	env.Do = a.do
	body := func(c *ui.Context) ui.Element {
		return ui.Column(c).Grow(1).MinHeight(0).Children(func() { a.content(c) })
	}
	a.pages().Phone(env, skin.PhonePage{Scene: a.phoneScene(c), Body: body})
	a.phoneQueueSheet(c, &a.miniQueueSheet)
}

// phoneScene is what a phone's frame says: its bar, its words and the
// player over its foot.
func (a *app) phoneScene(c *ui.Context) scene.Phone {
	s := scene.Phone{Page: phoneScenePage(a.route.page)}
	if _, bottom := a.insets(c); bottom >= keyboardTakes {
		s.HideMini = true
	}
	if a.route.page == pageHome {
		s.Home, s.Greet = true, greeting(c.Now())
		if c.Now().Hour() == 13 {
			s.Greet = "中午好"
		}
		s.Search, s.Settings = true, true
	} else {
		s.Title = a.pageTitle()
		switch a.route.page {
		case pageSearch:
			s.Title = "搜索"
		case pageArtist:
			s.Title = "歌手"
		case pageAlbum:
			s.Title = "专辑"
		case pagePlaylist:
			s.Title = "歌单"
		}
		s.ToHome = a.route.page == pageMine
		s.Back = !s.ToHome && a.canBack()
		switch a.route.page {
		case pagePlaylist, pageArtist, pageAlbum:
			s.Settings = true
		case pageSettings:
			s.Caption = "MILKFROGE"
		}
	}
	if tr := a.pl.Current(); tr != nil {
		sub := tr.ArtistNames()
		if a.pl.Loading() {
			sub = a.pl.LoadingStatus()
		} else if a.pl.Err() != "" {
			sub = a.pl.Err()
		}
		s.Mini = scene.PhoneMini{
			HasTrack: true,
			Title:    tr.Name,
			Sub:      sub,
			Picture:  scene.Picture{URL: tr.Album.PicURL, PX: 120},
			Playing:  a.pl.Playing(),
		}
	}
	return s
}

func phoneScenePage(k pageKind) scene.Page {
	switch k {
	case pageHome:
		return scene.PageHome
	case pageDaily:
		return scene.PageDaily
	case pageCharts:
		return scene.PageCharts
	case pagePlaylist:
		return scene.PagePlaylist
	case pageSearch:
		return scene.PageSearch
	case pageFM:
		return scene.PageFM
	case pagePhoneRadio:
		return scene.PageRadio
	case pageArtist:
		return scene.PageArtist
	case pageAlbum:
		return scene.PageAlbum
	case pageUser:
		return scene.PageUser
	case pagePodcast:
		return scene.PagePodcast
	case pagePodcasts:
		return scene.PagePodcasts
	case pageMine:
		return scene.PageMine
	case pageSettings:
		return scene.PageSettings
	}
	return ""
}

func (a *app) phoneHomePage(c *ui.Context) {
	p := a.pal
	_, clearance := a.insets(c)
	// Use the same native touch pan, fling and stretch as My Music and Charts.
	ui.Scroll(c.Key("home-scroll")).TrackScroll(&a.pageScroll).FillWidth().Grow(1).MinHeight(0).Scrollbars(false).Children(func() {
		ui.Column(c).FillWidth().Padding(10, 20, 24+clearance, 20).Gap(24).Children(func() {
			ui.Column(c.Key("discover")).FillWidth().Gap(10).Children(func() {
				a.phoneDailyCard(c)
				a.phoneDiscovery(c)
			})
			mine := slices.Clone(a.mine)
			if at := slices.IndexFunc(mine, func(pl netease.Playlist) bool { return pl.SpecialType == 5 }); at > 0 {
				liked := mine[at]
				copy(mine[1:at+1], mine[:at])
				mine[0] = liked
			}
			a.phoneShelf(c.Key("mine"), "我创建的歌单", "YOUR COLLECTION", mine, 3, func() { a.open(route{page: pageMine}) })
			a.phoneShelf(c.Key("saved"), "收藏的歌单", "SAVED FOR LATER", a.saved, 2, nil)
			recommended := a.recPlaylists
			if len(recommended) == 0 {
				recommended = a.featured
			}
			a.phoneShelf(c.Key("recommend"), "再发现一些喜欢", "MADE FOR YOU", recommended, 2, nil)
			if a.homeErr != "" {
				ui.Button(c.Key("reload"), "重试加载推荐").OnClick(a.loadHome)
			}
			ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
				for _, link := range []struct {
					page  pageKind
					label string
				}{{pageMine, "我的音乐"}, {pagePodcasts, "播客"}, {pageCharts, "排行榜"}} {
					ui.ButtonBase(c.Key(link.page)).Label(link.label).Grow(1).Height(42).PaddingX(10).Radius(14).Background(p.Sidebar).Center().OnClick(func() { a.open(route{page: link.page}) }).Children(func() { ui.Text(c, link.label+"  ›").FontSize(12).FontWeight(600) })
				}
			})
			if a.profile == nil {
				a.accountRow(c)
			}
		})
	})
}

func (a *app) phoneDailyCard(c *ui.Context) {
	p := a.pal
	w, _ := c.Size()
	artWidth := min(float32(132), w*.37)
	ui.ButtonBase(c.Key("daily")).Label("每日推荐").FillWidth().Height(154).Radius(24).Background(p.Hover).OnClick(func() { a.open(route{page: pageDaily}) }).Children(func() {
		ui.Row(c).Fill().Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Padding(18, 0, 18, 18).Gap(8).Justify(ui.Center).Children(func() {
				ui.Text(c, "给你的每日推荐").FontSize(10).FontWeight(650).TextColor(a.selectedText())
				ui.Text(c, "让好心情\n慢慢发芽").FontSize(24).FontWeight(750).LineHeight(1.22)
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, iconPlay).Size(13, 13)
					ui.Text(c, "今日漫游  ·  现在出发").FontSize(10).TextColor(p.Muted).SingleLine()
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

func (a *app) phoneDiscovery(c *ui.Context) {
	p := a.pal
	radioBG := p.Hover
	if a.milkTheme() && !p.Dark {
		radioBG = ui.Hex("#edf0dc")
	}
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		for i, card := range []struct {
			title, sub string
			bg, ink    ui.Color
			icon       *ui.SVG
			page       pageKind
		}{
			{"私人 FM", "随心听一首", p.Hover, p.Text, iconHeadset, pageFM},
			{"电台", "按心情找声音", radioBG, a.selectedText(), phoneRadioIcon, pagePhoneRadio},
		} {
			ui.ButtonBase(c.Key(i)).Label(card.title).Grow(1).Basis(0).MinWidth(0).Height(64).Radius(17).Background(card.bg).AlignItems(ui.Center).PaddingX(10).Gap(7).OnClick(func() { a.open(route{page: card.page}) }).Children(func() {
				if i == 1 {
					ui.Icon(c, phoneRadioRipple).Absolute().Top(2).Right(12).Size(68, 60).TextColor(card.ink.Alpha(.22)).PassThrough()
				}
				ui.Box(c).Size(31, 31).Radius(11).Shrink(0).Background(card.ink.Alpha(.09)).Center().Children(func() { ui.Icon(c, card.icon).Size(18, 18).TextColor(a.selectedText()) })
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, card.title).FontSize(13).FontWeight(700).SingleLine()
					ui.Text(c, card.sub).FontSize(9).TextColor(p.Muted).SingleLine()
				})
				if i == 0 {
					if a.milkTheme() {
						ui.Image(c, milkMascot).Size(30, 37).Fit(ui.Contain).Shrink(0).PassThrough()
					} else {
						ui.Box(c).Size(30, 37).Shrink(0).Center().PassThrough().Children(func() { ui.Icon(c, iconNote).Size(24, 24).TextColor(p.Accent) })
					}
				}
			})
		}
	})
}

func (a *app) phoneSectionTitle(c *ui.Context, title string) {
	a.styleOf().Section(a.env(c), skin.Section{Title: title, Size: a.m().section})
}

func (a *app) phoneShelf(c *ui.Context, title, kicker string, lists []netease.Playlist, columns int, onOpen func()) {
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
					a.phoneSectionTitle(c, title)
					ui.Spacer(c)
					ui.Icon(c, iconForward).Size(20, 20).TextColor(p.Muted)
				})
			} else {
				a.phoneSectionTitle(c, title)
			}
		})
		ui.Grid(c).Columns(columns).Gap(12).Children(func() {
			for _, pl := range lists[:min(len(lists), columns*2)] {
				name := pl.Name
				if pl.SpecialType == 5 {
					name = "我喜欢"
				}
				ui.ButtonBase(c.Key(pl.ID)).Label(name).Column().FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Start).OnClick(func() { a.open(route{page: pagePlaylist, id: pl.ID}) }).Children(func() {
					ui.Box(c).FillWidth().Height(h).Radius(17).Background(p.Accent).Center().Children(func() {
						a.coverFill(c, pl.Cover(), px, 17)
					})
					ui.Text(c, name).FontSize(12).FontWeight(650).SingleLine()
					hint := fmt.Sprintf("%d 首", pl.TrackCount)
					if columns != 3 && pl.Creator.Nickname != "" {
						hint = pl.Creator.Nickname + " · " + hint
					}
					ui.Text(c, hint).FontSize(10).TextColor(p.Muted).SingleLine()
				})
			}
		})
	})
}

func (a *app) phoneRadioPage(c *ui.Context) {
	p := a.pal
	_, clearance := a.insets(c)
	phoneElasticScroll(c, "radio-edges", &a.pageScroll, func() {
		ui.Scroll(c.Key("radio-scroll")).TrackScroll(&a.pageScroll).Grow(1).Padding(12, 20, 12+clearance, 20).Gap(12).Children(func() {
			ui.Text(c, "选个心情，跟着声音走").FontSize(13).TextColor(p.Muted)
			for i, mode := range fmModes {
				ui.ButtonBase(c.Key(mode.mode)).Label("收听" + mode.label).FillWidth().Height(72).PaddingX(10).Radius(17).Background(p.Hover).AlignItems(ui.Center).Gap(12).OnClick(func() { a.fmMode = i; a.open(route{page: pageFM}); a.playFM() }).Children(func() {
					ui.Box(c).Size(48, 48).Radius(10).Background(p.Sidebar).Center().Children(func() { ui.Icon(c, phoneRadioIcon).Size(22, 22).TextColor(a.selectedText()) })
					ui.Text(c, mode.label).FontSize(15).FontWeight(700).Grow(1)
					ui.Icon(c, iconPlay).Size(17, 17).TextColor(a.selectedText())
				})
			}
		})
	})
}
