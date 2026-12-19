package app

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

const (
	phoneMiniHeight    = 66
	phoneMiniGap       = 8
	phoneMiniClearance = phoneMiniHeight + phoneMiniGap
)

var phoneRadioIcon = strokeIcon(`<path d="M9 15a4 4 0 0 1 0-6m6 0a4 4 0 0 1 0 6M6 18a8.5 8.5 0 0 1 0-12m12 0a8.5 8.5 0 0 1 0 12"/><circle cx="12" cy="12" r="1.7" fill="currentColor" stroke="none"/>`)

func (a *app) phonePages(c *ui.Context) {
	env := a.env(c)
	env.Do = a.do
	body := func(c *ui.Context) ui.Element {
		col := ui.Column(c.Key("phone-content")).Grow(1).MinHeight(0).Children(func() { a.content(c) })
		a.phoneSourceGesture(c, col)
		return col
	}
	page := a.pages().Phone(env, skin.PhonePage{Scene: a.phoneScene(c), Body: body})
	if m := &a.sourceDrawer; m.shown {
		page.Blur(7 * clamp01(1+m.offset/sourceDrawerWidth))
	}
	a.phoneMiniQueueSheet(c, &a.miniQueueSheet)
}

// phoneScene is what a phone's frame says: its bar, its words and the
// player over its foot.
func (a *app) phoneScene(c *ui.Context) scene.Phone {
	s := scene.Phone{Page: phoneScenePage(a.route.page)}
	if _, bottom := a.insets(c); bottom >= keyboardTakes {
		s.HideMini = true
	}
	if a.route.page == pageHome && a.route.ref.Source.Private() {
		s.Title, s.Back = privateCategoryTitle(a.route.query), true
	} else if a.route.page == pageHome {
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
		case pagePlaylist, pageArtist, pageAlbum, pageLocal, pageRecent:
			// The library's own pages lead to the settings that shape it.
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
	case pageBili:
		return scene.PageBili
	case pageRecent:
		return scene.PageRecent
	case pageLocal:
		return scene.PageLocal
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
	e := a.pageEnv(c)
	if source.DefaultRegistry().ActiveID() == source.SourceBilibili {
		a.pages().Home(e, a.biliHomeScene())
		return
	}
	a.pages().PhoneHome(e, a.phoneHomeScene())
}

// phoneHomeScene describes a phone's home. It keeps the day's songs leading
// the page, and the listener's own shelves under them.
func (a *app) phoneHomeScene() scene.PhoneStart {
	h := scene.PhoneStart{
		Daily: scene.Card{
			Title:   "每日推荐",
			Picture: scene.Picture{PX: 600},
			Open:    scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageDaily}},
		},
		Error:   a.homeErr,
		Retry:   scene.Action{Kind: scene.Retry},
		Account: a.profile == nil,
	}
	if len(a.daily) > 0 {
		h.Daily.Picture.URL = a.daily[0].Album.PicURL
	}
	active := source.DefaultRegistry().ActiveID()
	mine, saved := a.sourcePlaylists(active)
	mine = slices.Clone(mine)
	if active == source.SourceQQMusic {
		h.Account = a.qqUser == nil
	} else if !neteaseAccountShown() {
		h.Account = false
	}
	if at := slices.IndexFunc(mine, func(pl catalogPlaylist) bool { return pl.SpecialType == 5 }); at > 0 {
		liked := mine[at]
		copy(mine[1:at+1], mine[:at])
		mine[0] = liked
	}
	recommended := a.recPlaylists
	if len(recommended) == 0 {
		recommended = a.featured
	}
	h.Shelves = []scene.PhoneShelf{
		{Kind: scene.PhoneShelfMine, Cards: phonePlaylistCards(mine, 3), Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageMine}}},
		{Kind: scene.PhoneShelfSaved, Cards: phonePlaylistCards(saved, 2)},
		{Kind: scene.PhoneShelfRecommend, Cards: phonePlaylistCards(recommended, 2)},
	}
	return h
}

// phonePlaylistCards describes playlists as a phone shelf lists them: the
// name it shows, and how many songs wait behind it.
func phonePlaylistCards(lists []catalogPlaylist, columns int) []scene.Card {
	cards := playlistCards(lists)
	px := 400
	if columns == 3 {
		px = 240
	}
	for i := range lists {
		name := lists[i].Name
		if lists[i].SpecialType == 5 {
			name = "我喜欢"
		}
		hint := fmt.Sprintf("%d 首", lists[i].TrackCount)
		if columns != 3 && lists[i].Creator.Nickname != "" {
			hint = lists[i].Creator.Nickname + " · " + hint
		}
		cards[i].Title, cards[i].Sub = name, hint
		cards[i].Picture.PX = px
	}
	return cards
}

func (a *app) phoneSectionTitle(c *ui.Context, title string) {
	a.styleOf().Section(a.env(c), skin.Section{Title: title, Size: a.m().section})
}

func (a *app) phoneRadioPage(c *ui.Context) {
	p := a.palette(c)
	_, clearance := a.insets(c)
	phoneElasticScroll(c, "radio-edges", &a.pageScroll, func() {
		ui.Scroll(c.Key("radio-scroll")).TrackScroll(&a.pageScroll).Grow(1).Padding(12, 20, 12+clearance, 20).Gap(12).Children(func() {
			ui.Text(c, "选个心情，跟着声音走").FontSize(13).TextColor(p.Muted)
			for i, mode := range fmModes {
				ui.ButtonBase(c.Key(mode.mode)).Label("收听" + mode.label).FillWidth().Height(72).PaddingX(10).Radius(17).Background(p.Hover).AlignItems(ui.Center).Gap(12).OnClick(func() { a.fmMode = i; a.open(route{page: pageFM}); a.playFM() }).Children(func() {
					ui.Box(c).Size(48, 48).Radius(10).Background(p.Sidebar).Center().Children(func() { ui.Icon(c, phoneRadioIcon).Size(22, 22).TextColor(a.selectedText(c)) })
					ui.Text(c, mode.label).FontSize(15).FontWeight(700).Grow(1)
					ui.Icon(c, iconPlay).Size(17, 17).TextColor(a.selectedText(c))
				})
			}
		})
	})
}
