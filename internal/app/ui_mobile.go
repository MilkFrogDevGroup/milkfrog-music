package app

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/skin"
)

// phone is where the window is a phone's: the view lays it out as one
// screen, a bar along the top, the page under it, and what plays and the
// tabs along its foot, rather than a sidebar beside the pages.
var phone = runtime.GOOS == "android" || runtime.GOOS == "ios"

// The room the phone's bars take, beside the system's.
const (
	// What Now Playing lays out above the pages and under them, in DIPs.
	npBarHeight      = 36
	npMetaHeight     = 58
	npControlsHeight = 108

	phoneHeaderHeight = 44 // the bar along the top, under the status bar
	phoneBarHeight    = 60 // what plays, above the tabs
	phoneTabsHeight   = 54 // the tabs along the foot
	// keyboardTakes is the room at the foot of the screen past which a
	// keyboard, not the bar along the foot, has it.
	keyboardTakes = 120
)

// phoneTab is a destination of the bars along the foot of the phone.
type phoneTab struct {
	icon  *ui.SVG
	label string
	page  pageKind
}

var phoneTabs = []phoneTab{
	{iconHome, "发现", pageHome},
	{iconPodcast, "播客", pagePodcasts},
	{iconHeart, "我的", pageMine},
}

// phoneView is the whole of a phone's window: Now Playing covers it all.
func (a *app) phoneView(c *ui.Context) {
	a.phonePages(c)
}

// phoneTop is the bar along the top of the phone: where the page goes back
// to, what it is, and the search, which turns the bar into its field.
func (a *app) phoneTop(c *ui.Context) {
	p := a.pal
	top, _, _, left := c.SafeArea()
	bar := ui.Row(c).FillWidth().Shrink(0).Height(phoneHeaderHeight+top).
		Padding(top, 12+left, 0, 12+left).AlignItems(ui.Center).Gap(8)
	bar.Children(func() {
		if a.phoneSearch {
			a.phoneSearchBar(c)
			return
		}
		if a.canBack() {
			if iconButton(c.Key("back"), iconBack, 20, p.Text, "返回").Clicked() {
				a.back()
			}
		} else {
			ui.Box(c).Size(30, 30)
		}
		ui.Text(c, a.pageTitle()).FontSize(17).FontWeight(700).Grow(1).MinWidth(0).SingleLine()
		if iconButton(c.Key("search"), iconSearch, 19, p.Text, "搜索").Clicked() {
			a.phoneSearch, a.phoneFocus = true, true
		}
	})
}

// phoneBars keeps the icons of the system's bars legible on the page's
// color, once, as the palette it reads from settles.
func (a *app) phoneBars(c *ui.Context) {
	if a.barsFor == a.pal.Dark {
		return
	}
	a.barsFor = a.pal.Dark
	style := mygo.BarStyleDark
	if a.pal.Dark {
		style = mygo.BarStyleLight
	}
	mygo.SystemBars.SetStyle(style)
}

// phoneSearchBar is the top bar while it searches: the field, and the way
// out of it.
func (a *app) phoneSearchBar(c *ui.Context) {
	p := a.pal
	field := ui.Row(c).Grow(1).Height(34).PaddingX(10).Gap(8).Radius(10).AlignItems(ui.Center).
		Background(p.Hover).Border(1, p.Hairline)
	field.Children(func() {
		ui.Icon(c, iconSearch).Size(14, 14).TextColor(p.Muted)
		cb := ui.ComboboxBase(c.Key("search"), &a.query)
		in := cb.Input.Bind(&a.searchBox).Grow(1).MinWidth(0).
			Placeholder("搜索歌曲、歌手、播客").FontSize(14).Label("搜索").ReturnKey(ui.ReturnSearch)
		if a.phoneFocus {
			// The keyboard comes up with the field, as a phone's does.
			a.phoneFocus = false
			a.searchBox.Focus(c)
		}
		if in.Submitted() && strings.TrimSpace(a.query) != "" {
			a.phoneSearch = false
			a.search(strings.TrimSpace(a.query))
		}
	})
	if iconButton(c.Key("cancel"), iconX, 17, p.Muted, "取消搜索").Clicked() {
		a.phoneSearch, a.query = false, ""
	}
}

// phoneSearchBody is the page under the bar along the top while it
// searches: the searches before, to tap, with nothing there to search for
// yet.
func (a *app) phoneSearchBody(c *ui.Context) {
	p := a.pal
	hist := a.settings.SearchHistory
	if len(hist) == 0 {
		return
	}
	ui.Column(c).Padding(0, a.pad(), 0, a.pad()).Children(func() {
		ui.Row(c).Height(34).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "最近搜索").FontSize(15).FontWeight(700).Grow(1)
			if iconButton(c.Key("clear-history"), iconTrash, 15, p.Muted, "清空最近搜索").Clicked() {
				a.clearSearchHistory()
			}
		})
		for _, q := range hist {
			q := q
			row := ui.ButtonBase(c.Key("h:" + q)).Height(44).PaddingX(2).Gap(10).AlignItems(ui.Center).FocusRing(false).Label(q)
			if row.Hovered() {
				row.Background(p.Hover)
			}
			row.Children(func() {
				ui.Icon(c, iconSearch).Size(14, 14).TextColor(p.Faint)
				ui.Text(c, q).FontSize(14).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			})
			if row.Clicked() {
				a.phoneSearch = false
				a.search(q)
			}
		}
	})
}

// phoneBar is what plays, along the foot of the phone, over the tabs: a
// touch on it opens Now Playing.
func (a *app) phoneBar(c *ui.Context) {
	p := a.pal
	pl := a.pl
	tr := pl.Current()
	a.tickTimes(c)
	col := ui.Column(c).Shrink(0).Background(p.BG).BorderWidth(1, 0, 0, 0).BorderColor(p.Hairline)
	col.Children(func() {
		// How far it is, a hairline over what plays.
		if tr != nil && pl.Duration() > 0 {
			w, _ := c.Size()
			frac := clamp01(float32(pl.Position().Seconds() / pl.Duration().Seconds()))
			ui.Box(c).FillWidth().Height(2).Background(p.Hover).Children(func() {
				ui.Box(c).Width(w * frac).Height(2).Background(p.Accent)
			})
		}
		ui.Row(c).FillWidth().Height(phoneBarHeight).PaddingX(12).Gap(4).AlignItems(ui.Center).Children(func() {
			info := ui.ButtonBase(c.Key("np-open")).Grow(1).Basis(0).MinWidth(0).Gap(10).AlignItems(ui.Center).
				Justify(ui.Start).FocusRing(false).Label("打开正在播放")
			info.Children(func() {
				if tr == nil {
					ui.Box(c).Size(44, 44).Radius(8).Background(p.Hover).Center().Children(func() {
						ui.Icon(c, iconNote).Size(18, 18).TextColor(p.Faint)
					})
					ui.Text(c, "未在播放").FontSize(13).TextColor(p.Muted)
					return
				}
				a.cover(c, tr.Album.PicURL, 120, 44, 8).Shrink(0)
				ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					// What it waits on shows in place of the artists.
					var sub string
					color := p.Muted
					switch {
					case pl.Loading():
						sub = pl.LoadingStatus()
					case pl.Err() != "":
						sub, color = pl.Err(), p.Accent
					}
					ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).SingleLine()
					if sub == "" {
						a.artistLinks(c, tr, p.Muted, p.Text).FontSize(12).SingleLine()
					} else {
						ui.Text(c, sub).FontSize(12).TextColor(color).SingleLine()
					}
				})
			})
			if info.Clicked() {
				a.nowPlaying = true
			}
			if tr == nil {
				return
			}
			play := skin.PlayButton{Box: 48, Icon: 46, Playing: pl.Playing(), Color: p.Text}
			if a.styleOf().PlayButton(a.env(c.Key("play")), play).Clicked() {
				pl.TogglePlay()
			}
			if iconButton(c.Key("next"), iconNext, 19, p.Text, "下一首").Clicked() {
				pl.Next()
			}
		})
	})
}

// phoneTabsBar is the tabs along the foot of the phone, above the system's
// bar.
func (a *app) phoneTabsBar(c *ui.Context) {
	p := a.pal
	sel := a.tabIndex()
	_, _, bottom, left := c.SafeArea()
	bar := ui.Row(c).FillWidth().Shrink(0).Height(phoneTabsHeight+bottom).
		Padding(0, 6+left, bottom, 6+left).Gap(2).AlignItems(ui.Center).
		Background(p.BG).BorderWidth(1, 0, 0, 0).BorderColor(p.Hairline)
	bar.Children(func() {
		for i, t := range phoneTabs {
			on := i == sel
			color := p.Muted
			if on {
				color = a.selectedText()
			}
			item := ui.ButtonBase(c.Key(i)).Column().Grow(1).Basis(0).Height(phoneTabsHeight).
				AlignItems(ui.Center).Justify(ui.Center).Gap(3).FocusRing(false).
				Label(t.label).Role(ui.RoleTab).Checked(on)
			item.Children(func() {
				ui.Icon(c, t.icon).Size(21, 21).TextColor(color)
				ui.Text(c, t.label).FontSize(10.5).FontWeight(600).TextColor(color).NoWrap()
			})
			if item.Clicked() && !on {
				a.tabTo(i)
			}
		}
	})
}

// stack is the pages the phone opened over the tab showing: a tab keeps
// its own, so going to another one and back returns where it was.
func (a *app) stack() *[]route {
	for len(a.stacks) <= a.tab {
		a.stacks = append(a.stacks, nil)
	}
	return &a.stacks[a.tab]
}

// canBack reports whether back on a phone has somewhere to go, rather than
// the system closing the app.
func (a *app) canBack() bool {
	return a.miniQueueSheet || a.nowPlaying || a.tab < len(a.stacks) && len(a.stacks[a.tab]) > 0
}

// tabOfPage is the tab a page belongs to, if it is one of them.
func tabOfPage(page pageKind) (int, bool) {
	for i, t := range phoneTabs {
		if t.page == page {
			return i, true
		}
	}
	return 0, false
}

// tabTo switches tabs, whose page goes back to what was open in it before,
// or to its own.
func (a *app) tabTo(i int) {
	if i < 0 || i >= len(phoneTabs) {
		return
	}
	a.tab, a.nowPlaying = i, false
	if s := *a.stack(); len(s) > 0 {
		a.show(s[len(s)-1])
		return
	}
	a.show(route{page: phoneTabs[i].page})
}

// tabIndex is the tab of the phone that shows.
func (a *app) tabIndex() int { return a.tab }

// pageTitle names the page open, in the bar along the top of the phone.
func (a *app) pageTitle() string {
	switch r := a.route; r.page {
	case pageHome:
		return "发现"
	case pageDaily:
		return "每日推荐"
	case pageCharts:
		return "排行榜"
	case pagePlaylist:
		if pl := a.playlists[r.id]; pl != nil {
			return pl.Name
		}
		return "歌单"
	case pageSearch:
		if r.query != "" {
			return r.query
		}
		return "搜索"
	case pagePhoneRadio:
		return "电台"
	case pageFM:
		return "私人 FM"
	case pageArtist:
		if ar := a.artists[r.id]; ar != nil && ar.profile != nil && ar.profile.Name != "" {
			return ar.profile.Name
		}
		return "歌手"
	case pageAlbum:
		if al := a.albums[r.id]; al != nil && al.album != nil && al.album.Name != "" {
			return al.album.Name
		}
		return "专辑"
	case pageUser:
		if u := a.users[r.id]; u != nil && u.user != nil && u.user.Nickname != "" {
			return u.user.Nickname
		}
		return "用户"
	case pagePodcast:
		return "播客"
	case pagePodcasts:
		return "播客"
	case pageMine:
		return "我的"
	case pageSettings:
		if r.id != 0 {
			return a.settingsSectionFor(r.id).title
		}
		return "设置"
	}
	return "我的音乐"
}

// pad is how far in from the sides of a page its content starts: the
// sidebar is not beside it on a phone, which leaves less room.
func (a *app) pad() float32 {
	return a.m().pad
}

// pageInset is how far in from the sides of the window a page's content
// starts beyond a list of rows, which pads its rows instead.
func (a *app) pageInset() float32 {
	return a.m().inset
}

// minePage is the listener's own music on a phone, which the sidebar holds
// on a desktop: what plays from the day, the radio and the charts, and the
// playlists they made and saved.
func (a *app) minePage(c *ui.Context) {
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("mine")).TrackScroll(&a.pageScroll).Grow(1).
		Padding(top+pageGap, a.pad(), bottom+24, a.pad()).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		hello := "我的音乐"
		if a.profile != nil {
			hello = a.profile.Nickname
		}
		a.heading(c, hello, "")
		entries := []struct {
			icon  *ui.SVG
			label string
			r     route
		}{
			{iconDaily, "每日推荐", route{page: pageDaily}},
			{iconRadio, "私人 FM", route{page: pageFM}},
			{iconCharts, "排行榜", route{page: pageCharts}},
			{iconSettings, "设置", route{page: pageSettings}},
		}
		for i, e := range entries {
			if a.mineRow(c.Key(i), e.icon, e.label, "").Clicked() {
				a.open(e.r)
			}
		}
		if len(a.mine) > 0 {
			a.section(c, "我的歌单")
			for i := range a.mine {
				if a.playlistRow(c.Key(a.mine[i].ID), &a.mine[i]).Clicked() {
					a.open(route{page: pagePlaylist, id: a.mine[i].ID})
				}
			}
		}
		if len(a.saved) > 0 {
			a.section(c, "收藏的歌单")
			for i := range a.saved {
				if a.playlistRow(c.Key(a.saved[i].ID), &a.saved[i]).Clicked() {
					a.open(route{page: pagePlaylist, id: a.saved[i].ID})
				}
			}
		}
		a.accountRow(c)
	})
}

func (a *app) mineRow(c *ui.Context, icon *ui.SVG, label, sub string) ui.Element {
	p := a.pal
	b := ui.ButtonBase(c).Height(48).PaddingX(4).Gap(12).Radius(10).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(label)
	if b.Pressed() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		ui.Box(c).Size(34, 34).Radius(8).Background(p.Hover).Center().Children(func() {
			ui.Icon(c, icon).Size(18, 18).TextColor(p.Text)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(14.5).FontWeight(500).SingleLine()
			if sub != "" {
				ui.Text(c, sub).FontSize(12).TextColor(p.Muted).SingleLine()
			}
		})
	})
	return b
}

// playlistRow is a playlist in a list on a phone: its cover, its name, and
// how many songs it has.
func (a *app) playlistRow(c *ui.Context, pl *netease.Playlist) ui.Element {
	p := a.pal
	b := ui.ButtonBase(c).Height(60).PaddingX(4).Gap(12).Radius(10).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(pl.Name)
	if b.Pressed() {
		b.Background(p.Hover)
	}
	b.Children(func() {
		a.cover(c, pl.Cover(), 120, 48, 8)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, pl.Name).FontSize(14).FontWeight(500).SingleLine()
			sub := pl.Creator.Nickname
			if sub == "" {
				sub = count(int(pl.TrackCount)) + "首"
			}
			ui.Text(c, sub).FontSize(12).TextColor(p.Muted).SingleLine()
		})
	})
	return b
}

// phoneNowPlaying is Now Playing on a phone: the cover and the lyrics are
// two pages a finger swipes between, or a tap on the cover turns to; what
// plays and the controls stay under them, and the queue and the comments
// come up over them as sheets.
// npBase is the color Now Playing paints behind everything, and what the
// window shows behind the system's bars while it is open: the top of its
// backdrop, so that the bar and the page are one.
func (a *app) npBase() ui.Color {
	milk := a.phoneNowLayout()
	tint := ui.RGB(120, 120, 130)
	switch tr := a.pl.Current(); {
	case tr == nil:
	case tr.Album.PicURL != "":
		if art := a.art.get(netease.Sized(tr.Album.PicURL, 600), !milk); art != nil && !art.failed {
			tint = art.tint
		} else if a.npArt != nil && !a.npArt.failed {
			tint = a.npArt.tint
		}
	default:
		if a.npArt != nil && !a.npArt.failed {
			tint = a.npArt.tint
		}
	}
	if milk {
		base, _ := phoneGlowPalette(tint)
		if !a.phoneNow.lyrics {
			base = ui.RGB(0, 0, 0).Alpha(.32).Over(base)
		}
		return base
	}
	top, _ := backdropColors(tint)
	return top
}

func (a *app) phoneNowPlaying(c *ui.Context) {
	top, _, bottom, left := c.SafeArea()
	pl := a.pl
	tr := pl.Current()
	art := a.art.get(netease.Sized(tr.Album.PicURL, 600), true)
	shown := art
	if art == nil && tr.Album.PicURL != "" {
		shown = a.npArt
	}
	a.npArt = shown
	tint := ui.RGB(120, 120, 130)
	if shown != nil && !shown.failed {
		tint = shown.tint
	}
	accent := tint.Mix(white, 0.45)
	// The bars the window leaves out are this layer's to paint, and its to
	// keep the controls out of: it reaches the edges the page does not.
	root := ui.Box(c.Key("now-playing")).Absolute().
		Top(0).Left(0).Right(0).Bottom(0).
		Background(a.npBase()).TextColor(white)
	// A swipe down on it takes it away, and pulls it down as it goes.
	root.Translate(0, a.npDrag.Y)
	root.Children(func() {
		a.backdrop(c, shown, tint)
		ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Padding(top+6, 16+left, bottom+36, 16+left).Children(func() {
			ui.Row(c).Height(npBarHeight).AlignItems(ui.Center).Children(func() {
				if iconButton(c.Key("close"), iconDown, 22, white.Alpha(0.75), "关闭").Clicked() {
					a.nowPlaying = false
				}
				ui.Spacer(c)
				ui.Text(c, "正在播放").FontSize(11.5).FontWeight(600).LetterSpacing(0.6).
					TextColor(white.Alpha(0.45)).SingleLine()
				ui.Spacer(c)
				a.songMenu(c.Key("more"), tr, 20, white.Alpha(0.7))
			})
			// The cover near the top, the sheet of its pages the size of it,
			// and the controls at the foot: what is left over is the air
			// between, which the pages do not take.
			// The cover, and the lyrics a swipe along from it: the controls
			// under them stay where they are as the pages turn.
			_ = mobile.PageView(c, &a.npPage, 2, func(i int) {
				if i == 0 {
					a.npCoverPage(c, tr, art)
					return
				}
				_, ph := c.Size()
				a.lyricsPaneStyled(c, tr, ph, 26, true)
			}).Grow(1)
			ui.Row(c).Height(npMetaHeight).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, tr.Name).FontSize(21).FontWeight(700).LetterSpacing(-0.4).SingleLine()
					a.artistLinks(c, tr, white.Alpha(0.55), white, true).FontSize(13).SingleLine()
				})
				a.likeButton(c.Key("np-like"), tr, 22, white.Alpha(0.6))
			})
			a.npControls(c, accent, 28)
		})
		// The strip under the finger on the bar along the top: a swipe down
		// on it takes Now Playing away, and drags it down as it goes.
		ui.Box(c.Key("np-drag")).Absolute().Top(0).Left(56).Right(56).Height(48).
			Background(white.Alpha(0.004)).
			Draggable(&a.npDrag, ui.DraggableOptions{
				Axis: ui.Vertical,
				Snap: func(p ui.Point) ui.Point {
					if p.Y > 90 {
						a.nowPlaying = false
					}
					return ui.Point{}
				},
			})
	})
}

// npCoverPage is the page of the cover: the artwork in the middle of the
// page, and a tap on it turning to the lyrics.
func (a *app) npCoverPage(c *ui.Context, tr *netease.Track, art *artwork) {
	w, h := c.Size()
	// A square a little inside the page's edges, the air above and under it
	// even: no wider than the room it has.
	size := min(w*0.9, h)
	ui.Column(c).Fill().Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		// Start, not stretched: a square is what it stays.
		a.cover(c, netease.Sized(tr.Album.PicURL, 600), int(size*3), size, 12).AlignSelf(ui.Start)
	})
}

// npIcon is a thing beside the transport: the queue on one side, the
// comments on the other, each opening a sheet over Now Playing.
func (a *app) npIcon(c *ui.Context, icon *ui.SVG, label string, run func()) {
	b := ui.ButtonBase(c).Size(36, 36).Radius(18).AlignItems(ui.Center).Justify(ui.Center).
		Label(label).TextColor(white.Alpha(0.6))
	b.Children(func() {
		ui.Icon(c, icon).Size(21, 21)
	})
	if b.Clicked() {
		run()
	}
}

// npSheets are the queue and the comments, which come up over Now Playing
// rather than taking a page of it.
func (a *app) npSheets(c *ui.Context, tr *netease.Track) {
	_, _, bottom, _ := c.SafeArea()
	// Over a screen that is always dark, whatever the app's theme: the
	// sheets are part of it, and dark text on a dark page would not read.
	t := *ui.DarkTheme()
	c.SetTheme(&t)
	saved := a.pal
	a.pal = skin.Lookup(skin.Native).Tokens(&t)
	defer func() { a.pal = saved }()
	a.phoneQueueSheet(c, &a.queueSheet)
	if phone && tr.ProgramID == 0 {
		a.phonePlaylistSheet(c, bottom)
	}
	bg := a.pal.BG
	mobile.Sheet(c, &a.commentsSheet, mobile.SheetOptions{
		Detents:    []float32{0.6, 0.92},
		Background: &bg,
		Label:      "评论",
	}, func() {
		ui.Column(c).Fill().Padding(0, 0, bottom, 0).Children(func() {
			ui.Row(c).Height(52).AlignItems(ui.Center).Padding(0, 20).Children(func() {
				ui.Text(c, "评论").FontSize(17).FontWeight(700)
				ui.Spacer(c)
				if b := iconButton(c.Key("comments-close"), iconX, 18, a.pal.Muted, "关闭"); b.Clicked() {
					a.commentsSheet = false
				}
			})
			ui.Box(c).Grow(1).Children(func() { a.commentsPane(c, tr) })
		})
	})
}

type phoneQueueOverlayKey struct{ open *bool }

type phoneQueueMotion struct {
	offset                 ui.Point
	height                 float32
	shown, wanted, opening bool
}

func (a *app) phoneQueueSheet(c *ui.Context, open *bool) {
	a.phonePlaybackSheet(c, open, "待播清单", .5, a.pal.BG, func() {
		ui.Column(c).Fill().Children(func() {
			ui.Row(c).Height(52).AlignItems(ui.Center).Padding(0, 20).Children(func() {
				ui.Text(c, "待播清单").FontSize(17).FontWeight(700)
				ui.Spacer(c)
				if b := iconButton(c.Key("queue-close"), iconX, 18, a.pal.Muted, "关闭"); b.Clicked() {
					*open = false
				}
			})
			ui.Box(c).Grow(1).Children(func() { a.queuePane(c) })
		})
	})
}

// phonePlaybackSheet excludes the closed snap point until the opening settles.
// A finger catching a rising drawer must not dismiss it on release.
func (a *app) phonePlaybackSheet(c *ui.Context, open *bool, label string, detent float32, bg ui.Color, content func()) {
	key := phoneQueueOverlayKey{open}
	s := ui.Local(c.Root(), key, func() phoneQueueMotion { return phoneQueueMotion{} })
	if !*open && !s.shown {
		return
	}
	_, h := c.Size()
	height := h * .92
	closed, middle := ui.Point{Y: height}, ui.Point{Y: height - h*detent}
	born := !s.shown
	if born {
		*s = phoneQueueMotion{offset: closed, height: height, shown: true}
		c.AnimationFrame()
	} else {
		if height != s.height && s.height > 0 {
			s.offset.Y *= height / s.height
		}
		s.height = height
		if s.wanted != *open {
			s.wanted, s.opening = *open, *open
			s.offset = closed
			if *open {
				s.offset = middle
			}
		}
	}
	_, _, bottom, _ := c.SafeArea()
	ui.Overlay(c, func() {
		back := ui.Box(c.Key(key)).Absolute().Left(0).Top(0).Right(0).Bottom(0).Modal()
		if back.Clicked() || back.OverlayShortcut(0, ui.KeyEscape) {
			*open = false
			c.AnimationFrame()
		}
		var panel ui.Element
		back.Children(func() {
			panel = ui.Column(c.Key("queue-panel")).Absolute().Left(0).Right(0).Bottom(0).Height(height).
				Background(bg).Radius(24, 24, 0, 0).Shadow(0, -2, 16, 0, ui.RGBA(0, 0, 0, .18)).
				Role(ui.RoleDialog).Label(label)
			panel.Clicked() // Presses inside the panel stay there.
			// A press can catch the rising panel. Until it arrives, releasing
			// that press must not snap it back to the nearby closed stop.
			snap := ui.Nearest(ui.Point{}, middle, closed)
			if s.opening {
				snap = ui.Nearest(ui.Point{}, middle)
			} else if !s.wanted {
				snap = ui.Nearest(closed)
			}
			panel.Draggable(&s.offset, ui.DraggableOptions{Axis: ui.Vertical, Bounds: &ui.Rect{H: height}, Snap: snap})
			panel.Children(func() {
				ui.Box(c).Width(36).Height(5).Radius(2.5).Background(c.Theme().TextMuted.Alpha(.35)).AlignSelf(ui.Center).Margin(8, 0, 4, 0)
				ui.Column(c).Fill().Padding(0, 0, bottom, 0).Children(content)
			})
		})
		y := panel.DragOffset().Y
		back.Background(ui.RGBA(0, 0, 0, .36*max(0, min(1, 1-y/max(height, 1)))))
		if s.opening && y <= middle.Y+.5 && !panel.Dragging() {
			s.opening = false
		} else if s.wanted && !s.opening && s.offset == closed && !panel.Dragging() {
			s.wanted, *open = false, false
		}
		if !born && !*open && y >= height-.5 {
			s.shown = false
			c.AnimationFrame()
		}
	})
}

// npControls is the scrubber, the two times and the transport, on a phone.
func (a *app) npControls(c *ui.Context, accent ui.Color, size float32) {
	pl := a.pl
	ui.Box(c).Margin(0, 14, 2, 6).Children(func() {
		a.scrubber(c.Key("np-scrub"), &a.npScrub, white.Alpha(0.2), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
	})
	ui.Row(c).Height(16).AlignItems(ui.Center).Children(func() {
		ui.Text(c, clock(pl.Position())).FontSize(10.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
		ui.Spacer(c)
		qualityBadge(c, pl.Stream())
		ui.Spacer(c)
		status := "-" + clock(pl.Duration()-pl.Position())
		if pl.Loading() {
			status = pl.LoadingStatus()
		}
		ui.Text(c, status).FontSize(10.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
	})
	ui.Row(c).Height(52).AlignItems(ui.Center).Children(func() {
		a.npIcon(c.Key("np-queue"), iconQueue, "待播清单", func() { a.queueSheet = true })
		ui.Box(c).Grow(1).Children(func() {
			a.transport(c, white, white.Alpha(0.45), accent, size)
		})
		a.npIcon(c.Key("np-comments"), iconComment, "评论", func() { a.commentsSheet = true })
	})
}

// Return directly to the single phone Home root, without a back-loop into My Music.
func (a *app) phoneHome() {
	a.tab = 0
	*a.stack() = nil
	a.show(route{page: pageHome})
}
