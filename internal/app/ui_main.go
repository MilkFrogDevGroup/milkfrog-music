package app

import (
	"math/rand/v2"
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/resources"
)

const sidebarWidth = 232

func (a *app) view(c *ui.Context) {
	a.applyAppFont(c)
	t := *c.Theme()
	a.pal = a.appPalette(&t)
	p := a.pal
	if phone || a.milkTheme() {
		applyPalette(&t, p)
	} else {
		t.Accent, t.AccentText = p.accent, p.onAccent
		t.Selection = p.accent.Alpha(0.3)
	}
	c.SetTheme(&t)

	a.shortcuts(c)

	if phone {
		// One screen: the page between the bar along the top and what plays
		// and the tabs along the foot, with Now Playing over all of it.
		npOpen, npSettled := a.npState(c)
		a.tickMilkMini(c, !npOpen && !a.nowPlaying)
		// The window's root paints the page's color, which the window keeps
		// showing behind the system's bars, so that they are one with the
		// page rather than the theme's own gray.
		// The cached phone player paints its own edge-to-edge backdrop.
		// Keep the page beneath it stable while the whole player fades.
		page := a.pal.bg
		if a.nowPlaying && !a.milkNowLayout() {
			// Now Playing is its song's color to the edges the window keeps
			// for the system's bars, which paint the window's color: taken
			// from the top of its backdrop, the bar meets the page without
			// a line between them.
			page = a.npBase()
		}
		c.Root().Background(page)
		// The page runs under the system's bars rather than stopping short
		// of them, as an app of the phone's own does: an overlay is laid out
		// against the whole window, and what must keep clear of the bars
		// pads itself with the room they take.
		ui.Overlay(c, func() {
			if !a.milkNowLayout() || !npOpen || !npSettled {
				a.phoneView(c)
			}
			a.nowPlayingLayer(c, npOpen, npSettled)
		})
		a.phoneBars(c)
		a.loginDialog(c)
		a.playlistNameDialog(c)
		a.deletePlaylistDialog(c)
		a.releasePrompt(c)
		if a.toast != "" {
			c.Toast(a.toast)
			a.toast = ""
		}
		a.syncWindows()
		return
	}

	if c.Vibrancy() && !a.milkTheme() {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(p.bg)
	}
	root := ui.Box(c).Fill()
	if !c.Focused(a.searchBox) {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
	}
	npOpen, npSettled := a.npState(c)
	root.Children(func() {
		page := ui.Row(c).Fill().AlignItems(ui.Stretch)
		page.Children(func() {
			if npOpen && npSettled {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageScroll, navScroll,
				// trackList), so it shows again as it was.
				return
			}
			side := ui.Column(c).Width(sidebarWidth)
			if !c.Vibrancy() || a.milkTheme() {
				side.Background(p.sidebar)
			}
			side.Children(func() { a.sidebar(c) })
			// Keyed, so that a popover of the sidebar opening or closing
			// keeps what the page and its bars hold, their edges' fades.
			ui.Box(c.Key("main")).Grow(1).Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(p.hairline).Children(func() {
				a.content(c)
				// The bars float over the page, which scrolls under them:
				// positioned, they paint over it.
				a.pageTop(c)
				a.playerBar(c)
			})
		})
		a.nowPlayingLayer(c, npOpen, npSettled)
	})
	a.loginDialog(c)
	a.playlistNameDialog(c)
	a.deletePlaylistDialog(c)
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	a.syncWindows()
}

func (a *app) shortcuts(c *ui.Context) {
	a.nav().shortcuts(a, c)
	if phone {
		return
	}
	// The keys of Music.
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		a.nowPlaying = false
		a.searchBox.Focus(c)
	})
	// The whole screen: ⌘⇧F on every platform, with the key the system
	// itself uses there: ⌃⌘F on a Mac, F11 elsewhere.
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyF, a.toggleFullscreen)
	if runtime.GOOS == "darwin" {
		c.OnShortcut(ui.Cmd|ui.Ctrl, ui.KeyF, a.toggleFullscreen)
	} else {
		c.OnShortcut(0, ui.KeyF11, a.toggleFullscreen)
	}
	// Escape leaves the screen first, then the view.
	if a.fullscreen || a.nowPlaying {
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.fullscreen {
				a.exitFullscreen()
				return
			}
			a.nowPlaying = false
		})
	}
	if a.nowPlaying {
		// ⌘ and a number choose Now Playing's tab of that place.
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying = false
	if r == a.route {
		return
	}
	if r.page == pageSettings {
		a.settingsBack = false
	}
	a.nav().open(a, r)
}

// show shows the page of r.
func (a *app) show(r route) {
	a.collectionExpanded = false
	a.phoneSearchDue = time.Time{}
	a.route = r
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.loadPlaylist(r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.id)
	case pageAlbum:
		a.loadAlbum(r.id)
	case pageUser:
		a.loadUser(r.id)
	case pagePodcast:
		a.loadPodcast(r.id)
	case pagePodcasts:
		a.loadPodcastTab()
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying && a.milkNowLayout() {
		for _, sheet := range []*bool{&a.milkNow.playlists, &a.commentsSheet, &a.queueSheet} {
			if *sheet {
				*sheet = false
				return
			}
		}
	}
	if a.miniQueueSheet {
		a.miniQueueSheet = false
		return
	}
	if a.nowPlaying {
		a.nowPlaying = false
		return
	}
	if a.route.page == pageSettings && a.route.id != 0 {
		a.settingsBack = true
	}
	a.nav().back(a)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	a.nav().forward(a)
}

func (a *app) sidebar(c *ui.Context) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow().Children(func() {
		if a.milkTheme() {
			ui.Row(c.Key("milk-brand")).Height(40).PaddingX(8).Gap(9).AlignItems(ui.Center).Margin(0, 0, 8, 0).Children(func() {
				ui.Image(c, resources.AppIcon()).Size(32, 32).Fit(ui.Contain).Shrink(0)
				ui.Text(c, "MilkFrog Music").FontSize(15).FontWeight(700).TextColor(a.pal.text)
			})
		}
		a.searchField(c)

		ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Grow(1).Margin(0, -6).Padding(0, 6).Gap(4).Children(func() {
			a.navItem(c, iconHome, "为你推荐", route{page: pageHome})
			a.navItem(c, iconDaily, "每日推荐", route{page: pageDaily})
			a.navItem(c, iconRadio, "私人 FM", route{page: pageFM})
			a.navItem(c, iconCharts, "排行榜", route{page: pageCharts})
			a.navItem(c, iconPodcast, "播客", route{page: pagePodcasts})
			if a.searched.query != "" {
				a.navItem(c, iconSearch, "搜索结果", a.searched)
			}
			a.myPlaylists(c, "我的歌单", a.mine, true, &a.mineCollapsed)
			a.myPlaylists(c, "收藏的歌单", a.saved, false, &a.savedCollapsed)
		})

		// What plays, as a card at the foot of the sidebar, over who listens.
		if tr := a.pl.Current(); tr != nil {
			a.sidebarNowPlaying(c, tr)
		}
		a.accountRow(c)
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying
	b := ui.ButtonBase(c.Key(label)).Height(34).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	switch {
	case selected:
		bg = p.press
	case b.Hovered():
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	color := p.text
	if selected {
		color = a.selectedText()
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(color)
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(p.text)
	})
	if b.Clicked() {
		a.open(r)
	}
}

func (a *app) sidebarNowPlaying(c *ui.Context, tr *netease.Track) {
	p := a.pal
	card := ui.ButtonBase(c.Key("np-card")).Gap(10).Padding(8).Radius(12).AlignItems(ui.Center).FocusRing(false).Label("正在播放")
	bg := p.hover
	if card.Hovered() {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	card.Children(func() {
		a.cover(c, tr.Album.PicURL, 96, 40, 6).Shadow(0, 2, 6, 0, p.cardShade)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, tr.Name).FontSize(12.5).FontWeight(600).SingleLine()
			a.artistLinks(c, tr, p.muted, p.text).FontSize(11.5).SingleLine()
		})
	})
	if card.Clicked() {
		a.nowPlaying = true
	}
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	if phone {
		if _, _, bottom, _ := c.SafeArea(); bottom >= keyboardTakes {
			return 0, 0
		}
		return 0, milkMiniClearance
	}
	top = topBar(c)
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark(c *ui.Context) {
	b := ui.Box(c.Key("end-mark")).Height(0).Bounds()
	if b.W > 0 {
		_, h := c.Size()
		_, bottom := a.insets(c)
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, frosting what scrolls under
// it as macOS 26's hard scroll edge does: it drags the window, and holds
// the back button once there is a page to go back to.
func (a *app) pageTop(c *ui.Context) {
	top, _ := a.insets(c)
	edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow().
		Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
	edge.Opacity(edgeShown(edge, a.underTop))
	if len(a.history) > 0 || len(a.forward) > 0 {
		ui.Row(c).Absolute().Top(0).Left(20).Height(topBar(c)).AlignItems(ui.Center).Children(func() {
			back := iconButton(c.Key("back"), iconBack, 18, a.pal.muted, "返回").Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				back.Opacity(0.35)
			}
			if back.Clicked() {
				a.back()
			}
			if len(a.forward) > 0 && iconButton(c.Key("forward"), iconForward, 18, a.pal.muted, "前进").Clicked() {
				a.goForward()
			}
		})
	}
	a.windowControls(c, a.pal.muted)
}

func (a *app) content(c *ui.Context) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	if a.scrolled != a.route {
		a.trackList, a.pageScroll, a.scrolled = ui.ListState{}, ui.ScrollState{}, a.route
	}
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	switch a.route.page {
	case pageHome:
		if phone {
			a.milkHome(c)
		} else {
			a.homePage(c)
		}
	case pageDaily:
		a.dailyPage(c)
	case pageCharts:
		a.chartsPage(c)
	case pagePlaylist:
		a.playlistPage(c)
	case pageSearch:
		if phone || a.route.kind == 0 {
			a.milkSearch(c)
		} else {
			a.searchPage(c)
		}
	case pageFM:
		a.fmPage(c)
	case pagePhoneRadio:
		a.milkRadioPage(c)
	case pageArtist:
		a.artistPage(c)
	case pageAlbum:
		a.albumPage(c)
	case pageUser:
		a.userPage(c)
	case pagePodcast:
		a.podcastPage(c)
	case pagePodcasts:
		a.podcastsPage(c)
	case pageMine:
		a.minePage(c)
	case pageSettings:
		a.settingsPage(c)
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(13)
		if retry != nil && ui.Button(c, "重试").Clicked() {
			retry()
		}
	})
}

// Loading what the pages show.

func (a *app) loadHome() {
	a.homeLoading, a.homeErr = true, ""
	signedIn := a.profile != nil
	at := time.Now()
	go func() {
		featured, err1 := netease.FeaturedPlaylists(30)
		charts, err2 := netease.Charts()
		daily, _ := netease.DailySongs()
		var rec []netease.Playlist
		if signedIn {
			rec, _ = netease.RecommendedPlaylists()
		}
		a.post(func() {
			a.homeLoading = false
			if err1 != nil && err2 != nil {
				// Loading the new day's again, what shows stays, to try
				// once more.
				if len(a.featured) == 0 && len(a.charts) == 0 {
					a.homeErr = "无法连接网易云音乐，请检查网络"
				}
				return
			}
			a.featured, a.charts, a.daily, a.recPlaylists = featured, charts, daily, rec
			a.homeAt = at
		})
	}()
}

// freshenHome loads the home page again once NetEase has picked the day's
// songs anew since it last did: the app may stay open overnight.
func (a *app) freshenHome() {
	if !a.homeLoading && !a.homeAt.IsZero() && dailyRenewed(a.homeAt, time.Now()) {
		a.loadHome()
	}
}

// beijing is NetEase's time, without daylight saving.
var beijing = time.FixedZone("CST", 8*60*60)

// dailyRenewed reports whether NetEase has picked new daily songs between
// loaded and now. It does at 6:00, Beijing time.
func dailyRenewed(loaded, now time.Time) bool {
	b := now.In(beijing)
	six := time.Date(b.Year(), b.Month(), b.Day(), 6, 0, 0, 0, beijing)
	if b.Before(six) {
		six = six.AddDate(0, 0, -1)
	}
	return loaded.Before(six)
}

func (a *app) loadPlaylist(id int64, thenPlay bool) {
	if pl := a.playlists[id]; pl != nil {
		if thenPlay {
			a.playQueue(pl.Tracks)
		}
		return
	}
	if a.loadingPl[id] {
		return
	}
	a.loadingPl[id] = true
	delete(a.plErr, id)
	go func() {
		pl, err := netease.PlaylistDetail(id)
		a.post(func() {
			delete(a.loadingPl, id)
			if err != nil {
				a.plErr[id] = "歌单加载失败"
				return
			}
			a.playlists[id] = pl
			if thenPlay {
				a.playQueue(pl.Tracks)
			}
		})
	}()
}

func (a *app) firstPlayable(tracks []netease.Track) int {
	for i := range tracks {
		if a.canPlay(&tracks[i]) {
			return i
		}
	}
	return 0
}

// playQueue plays tracks from the top, or from somewhere among them when
// shuffle is on: the order was shuffled, but it started on the first song
// every time, so shuffle never changed what played.
func (a *app) playQueue(tracks []netease.Track) {
	start := a.firstPlayable(tracks)
	if a.pl.Shuffle() {
		start = a.shuffledStart(tracks)
	}
	a.pl.PlayQueue(tracks, start)
}

// shuffledStart returns the index a shuffled queue starts on: one of those
// NetEase plays, so a random start does not land on a song only another
// platform may have. When there is none, any song unlocking may play will do.
func (a *app) shuffledStart(tracks []netease.Track) int {
	native := make([]int, 0, len(tracks))
	unlockable := make([]int, 0, len(tracks))
	for i := range tracks {
		if tracks[i].Playable() {
			native = append(native, i)
		} else if a.canPlay(&tracks[i]) {
			unlockable = append(unlockable, i)
		}
	}
	playable := native
	if len(playable) == 0 {
		playable = unlockable
	}
	if len(playable) == 0 {
		return 0
	}
	return playable[shufflePick(len(playable))]
}

// shufflePick chooses among n, as a shuffle does; tests pin it.
var shufflePick = rand.IntN
