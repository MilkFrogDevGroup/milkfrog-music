package app

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
	"milkfrog-music/resources"
)

func (a *app) view(c *ui.Context) {
	if a.art != nil {
		defer a.art.finishFrame()
	}
	a.applyAppTypography(c)
	t := *c.Theme()
	p := a.paintTheme(c, &t)
	a.applyAbilitiesFont(c, &t)
	c.SetTheme(&t)

	if phone || !a.sourceSwitch.busy() {
		a.shortcuts(c)
	}

	if phone {
		// One screen: the page between the bar along the top and what plays
		// and the tabs along the foot, with Now Playing over all of it.
		npOpen, npSettled := a.npState(c)
		a.tickPhoneMini(c, !npOpen && !a.nowPlaying)
		// The window's root paints the page's color, which the window keeps
		// showing behind the system's bars, so that they are one with the
		// page rather than the theme's own gray.
		// The cached phone player paints its own edge-to-edge backdrop.
		// Keep the page beneath it stable while the whole player fades.
		page := p.BG
		if a.nowPlaying && !a.phoneNowLayout() {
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
			if !a.phoneNowLayout() || !npOpen || !npSettled {
				a.phoneView(c)
			}
			a.nowPlayingLayer(c, npOpen, npSettled)
		})
		a.phoneBars(c)
		a.loginDialog(c)
		a.playlistNameDialog(c)
		a.askDirName(c)
		a.presetNameDialog(c)
		a.privateDialog(c)
		a.deletePlaylistDialog(c)
		a.skinPasteDialog(c)
		a.skinDeleteDialog(c)
		a.libraryDialog(c)
		a.transferDialog(c)
		a.releasePrompt(c)
		a.toastLayer(c)
		a.syncWindows()
		return
	}

	translucent := a.windowAlpha && (p.BG.A < 255 || p.Sidebar.A < 255)
	if (c.Vibrancy() && !a.skinOf().PaintsSurfaces()) || translucent {
		// The page paints its own surfaces over the window's background, so
		// the root leaves it unpainted for them, or for the system's material.
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(p.BG)
	}
	a.advanceSourceSwitch(c)
	blocked := a.sourceSwitch.busy()
	root := ui.Box(c).Fill().IgnoreInput(blocked)
	if !blocked && !c.Focused(a.searchBox) {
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
	if !a.sourceSwitch.covered(c.Now()) {
		root.Children(func() {
			a.pages().Desktop(a.env(c), skin.DesktopPage{
				// Covered by Now Playing: not built, which would cost each of
				// its frames as much again as the stage itself. Where it is
				// scrolled is the app's (pageScroll, navScroll, trackList), so
				// it shows again as it was.
				Covered:    npOpen && npSettled,
				Sidebar:    a.sidebar,
				Content:    a.content,
				PageTop:    a.pageTop,
				Player:     a.playerBar,
				NowPlaying: func(c *ui.Context) { a.nowPlayingLayer(c, npOpen, npSettled) },
			})
		})
	}
	a.sourceOverlay(c)
	a.loginDialog(c)
	a.playlistNameDialog(c)
	a.presetNameDialog(c)
	a.deletePlaylistDialog(c)
	a.skinPasteDialog(c)
	a.skinDeleteDialog(c)
	a.libraryDialog(c)
	a.transferDialog(c)
	a.toastLayer(c)
	a.syncWindows()
}

// toastLayer shows what the app has to say in the skin's toast, and hands the
// window's toasts to the skin to draw. A skin without one keeps the
// platform's.
func (a *app) toastLayer(c *ui.Context) {
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	if draw := a.styleOf().Toast; draw != nil {
		draw(a.env(c))
	}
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
	if a.traits().CommandKey {
		c.OnShortcut(ui.Cmd|ui.Ctrl, ui.KeyF, a.toggleFullscreen)
	} else {
		c.OnShortcut(0, ui.KeyF11, a.toggleFullscreen)
	}
	// Escape leaves the effects page first, then the screen, then the view.
	if a.fullscreen || a.nowPlaying {
		c.OnShortcut(0, ui.KeyEscape, func() {
			if a.effectsOpen {
				a.requestEffectsClose()
				return
			}
			if a.fullscreen {
				a.exitFullscreen()
				return
			}
			a.nowPlaying = false
		})
	}
	if a.nowPlaying {
		// ⌘E opens and closes the full-screen effects page.
		c.OnShortcut(ui.Cmd, ui.KeyE, a.toggleEffectsPage)
		// ⌘ and a number choose a pane, by the pane rather than its place
		// in the row, so hiding a tab does not move the others.
		if a.pl.Current() != nil {
			for _, t := range a.npTabs() {
				if t.effects {
					continue
				}
				key, ok := a.npShortcut(t.pane)
				if !ok {
					continue
				}
				pane := t.pane
				c.OnShortcut(ui.Cmd, key, func() { a.choosePane(pane) })
			}
		}
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying = false
	if r == a.route {
		if r.page == pageSearch {
			a.loadSearch(r, true)
		} else if r.page == pageHome && r.query == "" && !a.homeLoading {
			a.loadHome()
		} else {
			a.load(r)
		}
		return
	}
	if r.page == pageSettings {
		a.settingsBack = false
	}
	a.nav().open(a, r)
}

// show shows the page of r.
func (a *app) show(r route) {
	a.selection = nil
	a.downloadTab = false
	a.downloadList = ui.ListState{}
	a.collectionExpanded = false
	a.phoneSearchDue = time.Time{}
	if a.route.page == pageBili && a.bili.list.cancel != nil {
		a.bili.list.cancel()
	}
	a.route = r
	a.resetMusicWatch()
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageBili:
		a.loadBiliPage(true)
	case pageLocal:
		// Rows stay only while their files do, and the folders are read
		// again: the page was opened, so what it shows is asked for anew.
		a.downloadsDue = true
		a.folders.stale = true
	case pageMine:
		if id := source.DefaultRegistry().ActiveID(); id.Private() {
			a.openPrivatePage(id)
		} else if id == source.SourceQQMusic && !a.qqAccountLoading {
			a.loadQQAccount()
		} else if id == source.SourceNetEase && a.profile != nil {
			a.loadMine(a.profile.UserID)
		}
	case pageDaily, pageHome:
		if id := source.DefaultRegistry().ActiveID(); id.Private() {
			if r.query != "" && r.ref.Source == id {
				a.openPrivateCategory(r.query)
				return
			}
			a.openPrivatePage(id)
			return
		}
		if source.DefaultRegistry().ActiveID() == source.SourceQQMusic && a.homeAt.IsZero() && !a.homeLoading {
			a.loadHome()
		} else {
			a.freshenHome()
		}
	case pagePlaylist:
		a.loadPlaylist(r.ref, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.fetchArtist(r.ref, true)
	case pageAlbum:
		a.loadAlbum(r.ref)
	case pageUser:
		a.loadUser(r.ref)
	case pagePodcast:
		a.loadPodcast(r.ref)
	case pagePodcasts:
		a.loadPodcastTab()
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying && a.phoneNowLayout() {
		for _, sheet := range []*bool{&a.phoneNow.playlists, &a.commentsSheet, &a.queueSheet} {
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
	if a.selection != nil {
		a.selection = nil
		return
	}
	if a.route.page == pageSettings && a.route.section != 0 {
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
		top = a.topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow().Children(func() {
		if brand := a.styleOf().Brand; brand != nil {
			brand(a.env(c), skin.Brand{Name: "MilkFrog Music", Art: resources.AppIcon()})
		}
		a.searchField(c)

		ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Grow(1).Margin(0, -6).Padding(0, 6).Gap(4).Children(func() {
			active := source.DefaultRegistry().ActiveID()
			shows := func(page pageKind) bool {
				return sourceSupportsPage(active, route{page: page})
			}
			if shows(pageHome) {
				a.navItem(c, iconHome, "为你推荐", route{page: pageHome})
			}
			if shows(pageDaily) {
				a.navItem(c, iconDaily, "每日推荐", route{page: pageDaily})
			}
			if shows(pageFM) {
				a.navItem(c, iconRadio, "私人 FM", route{page: pageFM})
			}
			if shows(pageCharts) {
				a.navItem(c, iconCharts, "排行榜", route{page: pageCharts})
			}
			if shows(pagePodcasts) {
				a.navItem(c, iconPodcast, "播客", route{page: pagePodcasts})
			}
			if a.searched.query != "" {
				a.navItem(c, iconSearch, "搜索结果", a.searched)
			}
			a.navItem(c, iconRecent, "最近播放", route{page: pageRecent})
			if shows(pageLocal) && !source.DefaultRegistry().ActiveID().Private() {
				// A folder page is the local page too, so the one that lists
				// them all is chosen by its own route.
				a.navItem(c, iconNote, "全部歌曲", route{page: pageLocal})
				a.foldersSection(c)
			}
			made, saved := a.sourcePlaylists(active)
			if active.Private() {
				a.navItem(c, iconUser, "我的音乐", route{page: pageMine})
				a.navItem(c, iconNote, "本地歌曲", route{page: pageLocal})
				a.myPlaylists(c, "我的歌单", made, false, &a.mineCollapsed)
				a.myPlaylists(c, "其他歌单", saved, false, &a.savedCollapsed)
			} else if active == source.SourceQQMusic {
				a.myPlaylists(c, "我的 QQ 歌单", made, false, &a.mineCollapsed)
			} else if neteaseAccountShown() && shows(pageMine) {
				a.myPlaylists(c, "我的歌单", made, true, &a.mineCollapsed)
				a.myPlaylists(c, "收藏的歌单", saved, false, &a.savedCollapsed)
			}
		})

		// What plays, as a card at the foot of the sidebar, over who listens.
		if tr := a.pl.Current(); tr != nil {
			a.sidebarNowPlaying(c, tr)
		}
		a.accountRow(c)
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route) {
	b := a.styleOf().NavItem(a.env(c.Key(label)), skin.Nav{Icon: icon, Label: label, Selected: a.navSelected(r)})
	if b.Clicked() {
		a.open(r)
	}
}

// navSelected reports whether r is the page open. A folder page is the local
// page too, so the one that lists every song is told apart from it by its
// folder.
func (a *app) navSelected(r route) bool {
	if a.nowPlaying || a.route.page != r.page {
		return false
	}
	if r.page == pageLocal {
		return localFolderDir(a.route) == localFolderDir(r)
	}
	return true
}

func (a *app) sidebarNowPlaying(c *ui.Context, tr *catalogTrack) {
	p := a.palette(c)
	card := ui.ButtonBase(c.Key("np-card")).Gap(10).Padding(8).Radius(12).AlignItems(ui.Center).FocusRing(false).Label("正在播放")
	bg := p.Hover
	if card.Hovered() {
		bg = p.Press
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	card.Children(func() {
		a.cover(c, tr.Album.PicURL, 96, 40, 6).Shadow(0, 2, 6, 0, p.CardShade)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, tr.Name).FontSize(12.5).FontWeight(600).SingleLine()
			a.artistLinks(c, tr, p.Muted, p.Text).FontSize(11.5).SingleLine()
		})
	})
	if card.Clicked() {
		a.nowPlaying = true
	}
}

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	if phone {
		if _, _, bottom, _ := c.SafeArea(); bottom >= keyboardTakes {
			return 0, 0
		}
		return 0, phoneMiniClearance
	}
	sh := a.shell()
	top = a.topBar(c)
	if a.traits().TitleBarEdge {
		// The edge reaches a little below the traffic lights' strip.
		top += sh.TopEdge
	}
	return top, sh.PlayerHeight
}

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func (a *app) topBar(c *ui.Context) float32 {
	sh := a.shell()
	if !a.traits().SystemTitleBar {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return sh.WindowButtonsHeight()
	}
	return max(c.TitleBar().Height, sh.TopBarHeight)
}

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+a.shell().PageGap-0.5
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
		Material(glass.ScrollEdge{Hard: true, Background: a.palette(c).BG})
	edge.Opacity(edgeShown(edge, a.underTop))
	if len(a.history) > 0 || len(a.forward) > 0 {
		ui.Row(c).Absolute().Top(0).Left(20).Height(a.topBar(c)).AlignItems(ui.Center).Children(func() {
			back := iconButton(c.Key("back"), iconBack, 18, a.palette(c).Muted, "返回").Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				back.Opacity(0.35)
			}
			if back.Clicked() {
				a.back()
			}
			if len(a.forward) > 0 && iconButton(c.Key("forward"), iconForward, 18, a.palette(c).Muted, "前进").Clicked() {
				a.goForward()
			}
		})
	}
	a.sourceSwitcher(c)
	a.windowControls(c, a.palette(c).Muted)
}

func (a *app) content(c *ui.Context) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	if a.scrolled != a.route {
		a.trackList, a.pageScroll, a.scrolled = ui.ListState{}, ui.ScrollState{}, a.route
	}
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	if a.selection != nil && a.selection.route == a.route {
		a.selectionPage(c)
		return
	}
	if source.DefaultRegistry().ActiveID().Private() && (a.route.page == pageHome || a.route.page == pageMine) {
		a.privatePage(c)
		return
	}
	switch a.route.page {
	case pageHome:
		if phone {
			a.phoneHomePage(c)
		} else if source.DefaultRegistry().ActiveID() == source.SourceBilibili {
			a.pages().Home(a.pageEnv(c), a.biliHomeScene())
		} else {
			a.homePage(c)
		}
	case pageBili:
		a.biliPage(c)
	case pageLocal, pageRecent:
		a.libraryPage(c)
	case pageDaily:
		a.dailyPage(c)
	case pageCharts:
		a.chartsPage(c)
	case pagePlaylist:
		a.playlistPage(c)
	case pageSearch:
		if phone {
			a.phoneSearchPage(c)
		} else if a.route.kind == 0 {
			a.desktopSearchOverview(c)
		} else {
			a.searchPage(c)
		}
	case pageFM:
		a.fmPage(c)
	case pagePhoneRadio:
		a.phoneRadioPage(c)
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
		ui.Text(c, err).TextColor(a.palette(c).Muted).FontSize(13)
		if retry != nil && ui.Button(c, "重试").Clicked() {
			retry()
		}
	})
}

// Loading what the pages show.

func (a *app) loadHome() {
	if source.DefaultRegistry().ActiveID() == source.SourceBilibili {
		a.loadBiliHome()
		return
	}
	if id := source.DefaultRegistry().ActiveID(); id.Private() {
		a.loadPrivate(id)
		return
	}
	a.homeLoading, a.homeErr = true, ""
	active := source.DefaultRegistry().ActiveID()
	svc := catalogFor(active)
	qq := active == source.SourceQQMusic
	signedIn := a.profile != nil && active == source.SourceNetEase
	at := time.Now()
	gen := a.catalogGen
	go func() {
		featured, err1 := svc.FeaturedPlaylists(context.Background(), 30)
		charts, err2 := svc.Charts(context.Background())
		daily, dailyErr := svc.DailySongs(context.Background())
		var rec []catalogPlaylist
		if signedIn {
			rec, _ = svc.RecommendedPlaylists(context.Background())
		}
		a.post(func() {
			if gen != a.catalogGen || active != source.DefaultRegistry().ActiveID() {
				return
			}
			a.homeLoading = false
			if qq {
				a.qqDailyErr = ""
				if dailyErr != nil {
					a.qqDailyErr = dailyErr.Error()
				}
				if err1 != nil && len(daily) == 0 {
					a.homeErr = "QQ 音乐首页加载失败"
					return
				}
			}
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

func (a *app) loadPlaylist(ref source.Ref, thenPlay bool) {
	// Navigation refreshes the visible copy in place; a direct play can use it now.
	if pl := a.playlists[ref]; pl != nil && thenPlay {
		a.playQueue(pl.Tracks)
		return
	}
	if a.loadingPl[ref] {
		return
	}
	a.loadingPl[ref] = true
	delete(a.plErr, ref)
	gen := a.catalogGen
	go func() {
		pl, err := catalogFor(ref.Source).Playlist(context.Background(), ref)
		a.post(func() {
			if a.catalogGen != gen {
				return
			}
			delete(a.loadingPl, ref)
			if err != nil {
				a.plErr[ref] = "歌单加载失败"
				return
			}
			a.playlists[ref] = pl
			if thenPlay {
				a.playQueue(pl.Tracks)
			}
		})
	}()
}

func (a *app) firstPlayable(tracks []catalogTrack) int {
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
func (a *app) playQueue(tracks []catalogTrack) {
	start := a.firstPlayable(tracks)
	if a.pl.Shuffle() {
		start = a.shuffledStart(tracks)
	}
	a.pl.PlayQueue(tracks, start)
}

// shuffledStart returns the index a shuffled queue starts on: one of those
// NetEase plays, so a random start does not land on a song only another
// platform may have. When there is none, any song unlocking may play will do.
func (a *app) shuffledStart(tracks []catalogTrack) int {
	native := make([]int, 0, len(tracks))
	unlockable := make([]int, 0, len(tracks))
	for i := range tracks {
		if availabilityOf(&tracks[i]).Available() {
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
