package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/scene"
)

var white = ui.RGB(255, 255, 255)

var npSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond, Bounce: 0.08}}

// npSettle is how long Now Playing takes to come or go, its spring at rest.
const npSettle = 600 * time.Millisecond

const (
	phoneNPOpen  = 330 * time.Millisecond
	phoneNPClose = 270 * time.Millisecond
)

var (
	phoneNPIn  = ui.Animation{Duration: phoneNPOpen, Ease: ui.CubicBezier(.25, .05, .22, 1)}
	phoneNPOut = ui.Animation{Duration: phoneNPClose, Ease: ui.CubicBezier(.42, 0, .77, .70)}
)

func (a *app) phoneNowLayout() bool {
	cur := a.pl.Current()
	return phone && cur != nil && !isEpisode(cur)
}

// npState tracks Now Playing opening and closing, and reports whether it is
// open and whether it has come to rest, open or closed. Call it once a
// build, before the window's content.
func (a *app) npState(c *ui.Context) (open, settled bool) {
	open = a.nowPlaying && a.pl.Current() != nil
	if !open {
		a.resetEffectsPage()
	}
	now := c.Now()
	settle := npSettle
	if a.phoneNowLayout() {
		settle = phoneNPClose
		if open {
			settle = phoneNPOpen
		}
		if c.Preferences().ReduceMotion {
			settle = 0
		}
	}
	if open != a.npOpen {
		a.npOpen, a.npChangedAt = open, now
		// A phone opens on the cover and the lyrics under it.
		if open && phone {
			a.npPage.Page, a.npPane = 0, paneQueue
			a.queueSheet, a.commentsSheet = false, false
			a.phoneNow.open()
		}
		// A build once it is at rest: to stop painting what it covers, or
		// itself once gone.
		c.After(settle)
		// The window buttons light over its dark backdrop, and as the
		// theme over the pages (Windows).
		if a.win != nil {
			buttons := mygo.ThemeSystem
			if open {
				buttons = mygo.ThemeDark
			}
			a.win.SetWindowButtonsTheme(buttons)
		}
	}
	return open, now.Sub(a.npChangedAt) >= settle
}

// nowPlayingLayer holds Now Playing over the whole window, rising into
// view as it opens and sinking away as it closes. The layer moves itself,
// staying on top all the way, rather than leaving as an exit transition
// would, under the rest of the window: that would show it going over the
// sidebar's material while the page above it hid it at once. Its pose
// moves it in frames that only paint, building nothing.
func (a *app) nowPlayingLayer(c *ui.Context, open, settled bool) {
	if phone {
		// A page of its own, not a layer over the window: a window's layers
		// take taps but not the drags a finger makes, and the cover is a
		// page to turn. The window's own background paints what the bars
		// leave, in the dark Now Playing is.
		a.nowPlayingLayerIn(c, open, settled)
		if tr := a.pl.Current(); open && tr != nil {
			a.npSheets(c, tr)
		}
		return
	}
	a.nowPlayingLayerIn(c, open, settled)
}

// nowPlayingLayerIn is nowPlayingLayer inside whatever holds it, as it
// holds it.
func (a *app) nowPlayingLayerIn(c *ui.Context, open, settled bool) {
	layer := ui.Box(c.Key("now-playing-layer")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
	pose, motion := layerSlidePose(open)
	milk := a.phoneNowLayout()
	if milk {
		// Fade the whole cached page, not just its decorations. Both the cover
		// and lyrics share this layer and the page underneath stays visible.
		_, h := c.Size()
		pose = ui.Pose{Y: h, Fade: 1}
		motion = phoneNPOut
		if open {
			motion = phoneNPIn
		}
	}
	if open {
		pose = ui.Pose{}
	}
	layer.AnimatePose(pose, motion)
	if !open {
		a.phoneNow.glow.tick(c.Now(), false)
		// A phone that swiped it away starts fresh next time.
		a.npDrag = ui.Point{}
	}
	if (!open && settled && !milk) || a.pl.Current() == nil {
		// Closed: nothing to paint or click.
		layer.Invisible()
		a.queueView.Reset()
		a.wallState.Track = 0
		return
	}
	if milk && !settled {
		layer.Cache() // Composite a single cached texture while the page slides and fades.
	}
	if milk && !open && settled {
		layer.Invisible() // Retain layout/identity offscreen, with no input or animation.
	}
	if !open {
		layer.IgnoreInput(true).AccessHidden(true)
		// On its way out, the window under it takes the clicks.
		layer.PassThrough()
	}
	layer.Children(func() {
		if phone {
			if milk {
				a.phoneNowStage(c, open, settled)
				return
			}
			a.phoneNowPlaying(c)
			return
		}
		a.nowPlayingView(c)
		a.effectsLayer(c)
	})
}

// layerSlidePose is the motion a full-screen layer uses: rising the last
// 60 px into view and fading in as it opens, and sinking back out as it
// closes. The effects page uses the same curve and duration as Now Playing.
func layerSlidePose(open bool) (ui.Pose, ui.Animation) {
	if open {
		return ui.Pose{}, npSpring
	}
	return ui.Pose{Y: 60, Fade: 1}, npSpring
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView(c *ui.Context) {
	pl := a.pl
	tr := pl.Current()
	w, h := c.Size()
	art := a.art.get(artworkSize(tr.Album.PicURL, 600), true)
	// The colors stay the last song's while its cover loads, rather than
	// going gray between the two.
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
	if a.skinOf().PaintsSurfaces() {
		// Like the phone player, keep the immersive artwork dark in either appearance.
		accent = a.skinOf().Tokens(ui.DarkTheme()).Accent
	}
	light := stageLight(shown, accent)

	a.commentsFor(tr)
	a.settleNPPane(tr)
	if a.npPane == paneStage || a.npPane == paneWall {
		root := ui.Box(c.Key("now-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(ui.Hex("#0b0b0d")).TextColor(white)
		// The pointer is over the view whenever it is in the window.
		pointerIn := root.Hovered()
		root.Children(func() {
			a.backdrop(c, shown, tint)
			// Over the backdrop, which is positioned too: positioned elements
			// paint over those in the flow.
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() { a.nowPlayingBody(c, tr, art, accent, light, w, h, pointerIn) })
		})
		return
	}

	e := a.env(c)
	e.Do = a.do
	e.NowPlayingAccent = accent
	e.NowPlayingBackdrop = func(c *ui.Context) { a.backdrop(c, shown, tint) }
	e.NowPlayingCover = func(c *ui.Context, size float32) { a.npCover(c, tr, art, size) }
	e.NowPlayingPane = func(c *ui.Context) { a.nowPlayingPane(c, tr, h) }
	e.NowPlayingPaneTop = func(b ui.Rect, coverTop float32) float32 {
		if b.H > 0 && coverTop > 0 {
			if top := max(coverTop-b.Y, npTabsHeight+8); top != a.npPaneTop {
				a.npPaneTop = top
				c.AnimationFrame()
			}
		} else {
			c.AnimationFrame() // not laid out yet: the next frame places it
		}
		return a.npPaneTop
	}
	e.NowPlayingCount = func(c *ui.Context, n int, text string, fg ui.Color) {
		rollCount(c, &a.tabCount, n, text, fg)
	}
	e.NowPlayingRadio = func(c *ui.Context) {
		if r := a.pl.Radio(); r != "" {
			a.radioChip(c, r)
		}
	}
	e.NowPlayingWindowControls = func(c *ui.Context, color ui.Color) {
		if a.drawsWindowControls() && !a.fullscreen {
			a.windowControlButtons(c, color)
		}
	}
	e.Style.NowPlaying(e, a.nowPlayingScene(c, tr))
}

// settleNPPane puts the pane on what plays: an episode has what it is about
// and its captions in place of lyrics; a song, lyrics in place of those.
func (a *app) settleNPPane(tr *catalogTrack) {
	switch program := isEpisode(tr); {
	case program && a.npPane == paneWall:
		a.npPane = paneQueue
	case program && (a.npPane == paneLyrics || a.npPane == paneStage || a.npPane == paneAnalysis):
		a.npPane = paneProgram
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case program && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions):
		a.npPane = a.lyricsPaneChosen()
	}
	if !a.settings.ProMode && (a.npPane == paneAnalysis || a.npPane == paneStems) {
		a.npPane = a.lyricsPaneChosen()
	}
	// A phone has no stems tab, and no runtime to separate on; the
	// settings may also have taken the tab away.
	if a.npPane == paneStems && (!a.stemsAvailable() || a.settings.StemsOff) {
		a.npPane = a.lyricsPaneChosen()
	}
	if a.npPane != paneQueue {
		a.queueView.Reset()
	}
	if a.npPane != paneWall {
		a.wallState.Track = 0
	}
}

// nowPlayingScene is what Now Playing shows of tr.
func (a *app) nowPlayingScene(c *ui.Context, tr *catalogTrack) scene.NowPlaying {
	p := scene.NowPlaying{
		Top:        a.topBar(c),
		Fullscreen: a.fullscreen,
		Title:      tr.Name,
		Artists:    sceneLinks(tr, tr.Artists),
		Album:      sceneAlbum(tr),
		Like:       a.askLikeOf(tr),
		Position:   clock(a.pl.Position()),
		Playing:    a.pl.Playing(),
		Loading:    a.pl.Loading(),
		Shuffle:    a.pl.Shuffle(),
		Menu:       a.songSceneMenu(tr, 0),
		Progress:   a.progressScene(),
		Volume:     a.volume,
		Muted:      a.volume == 0,
	}
	if !isEpisode(tr) {
		p.Source = a.lyricSourceLabel()
		lines, _ := a.pl.Lyrics()
		available := lyrics.AvailableSubtitles(lines)
		prefs := a.settings.LyricSubtitles
		p.Translation = scene.SubtitleToggle{On: prefs.Translation, Available: available.Translation, Toggle: scene.Action{Kind: scene.ToggleLyricTranslation}}
		p.Romanization = scene.SubtitleToggle{On: prefs.Romanization, Available: available.Romanization, Toggle: scene.Action{Kind: scene.ToggleLyricRomanization}}
	}
	p.Remaining = "-" + clock(a.pl.Duration()-a.pl.Position())
	if st := a.pl.Stream(); st != nil && st.Type == "flac" {
		p.Quality = "无损"
		if st.Level == "hires" {
			p.Quality = "Hi-Res"
		}
	}
	switch a.pl.Repeat() {
	case player.RepeatAll:
		p.Repeat = scene.RepeatAll
	case player.RepeatOne:
		p.Repeat = scene.RepeatOne
	}
	tabs := a.npTabs()
	// Active is the tab's place in Tabs, not the pane's number: the tabs
	// put the stage before the queue and the wall before the comments.
	p.Active = npTabIndex(tabs, a.npPane)
	p.EffectsOpen = a.effectsOpen && !a.effectsClose
	p.EffectsOn = a.settings.EffectsOn
	for _, t := range tabs {
		if t.effects {
			p.Tabs = append(p.Tabs, scene.Tab{
				Label: t.label,
				Entry: true,
				Open:  scene.Action{Kind: scene.OpenEffects},
			})
			continue
		}
		tab := scene.Tab{
			Label: t.label,
			Open:  scene.Action{Kind: scene.ShowPane, Target: scene.Target{Index: t.pane}},
		}
		if t.pane == paneComments {
			tab.Count = a.commentCount()
			if tab.Count > 0 {
				tab.CountText = " " + count(tab.Count)
			}
		}
		p.Tabs = append(p.Tabs, tab)
	}
	return p
}

// nowPlayingPane draws the pane beside the cover.
func (a *app) nowPlayingPane(c *ui.Context, tr *catalogTrack, h float32) {
	switch a.npPane {
	case paneLyrics:
		a.lyricsPane(c, tr, h)
	case paneComments:
		a.commentsPane(c, tr)
	case paneAnalysis:
		a.analysisPane(c, tr, h)
	case paneStems:
		a.stemsPane(c, tr, h)
	case paneProgram:
		a.programPane(c, tr)
	case paneCaptions:
		a.captionsPane(c, tr, h)
	default:
		a.queuePane(c)
	}
}

func (a *app) nowPlayingBody(c *ui.Context, tr *catalogTrack, art *artwork, accent, light ui.Color, w, h float32, pointerIn bool) {
	pl := a.pl
	a.commentsFor(tr)
	// An episode has what it is about and its captions in place of lyrics;
	// a song, lyrics in place of those.
	switch program := isEpisode(tr); {
	case program && a.npPane == paneWall:
		a.npPane = paneQueue
	case program && (a.npPane == paneLyrics || a.npPane == paneStage || a.npPane == paneAnalysis):
		a.npPane = paneProgram
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case program && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions):
		a.npPane = a.lyricsPaneChosen()
	}
	if a.npPane != paneQueue {
		a.queueView.Reset()
	}
	if a.npPane != paneWall {
		a.wallState.Track = 0
	}
	{
		// The top strip drags the window. Its buttons sit at the right, one
		// row of the same size and the same gaps: the chevron that closes the
		// view, which shows while the pointer is in the window, as the pane
		// tabs do, and always on the whole screen, the whole screen, and the
		// window's own buttons, where the window has the app's. The whole
		// screen has no window to move, so they go then.
		ui.Row(c).Height(a.topBar(c)).Justify(ui.Center).AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Row(c).Absolute().Right(20).Top(0).Height(a.topBar(c)).AlignItems(ui.Center).Gap(2).Children(func() {
				reveal(ui.Box(c.Key("close-reveal")), pointerIn || a.fullscreen).Children(func() {
					if iconButtonIn(c, iconDown, 19, 32, white.Alpha(0.7), "关闭正在播放").Clicked() {
						a.nowPlaying = false
						a.exitFullscreen()
					}
				})
				screen, screenLabel := iconExpand, "全屏播放"
				if a.fullscreen {
					screen, screenLabel = iconCollapse, "退出全屏"
				}
				if iconButtonIn(c, screen, 17, 32, white.Alpha(0.7), screenLabel).Clicked() && tr != nil {
					a.toggleFullscreen()
				}
				if a.drawsWindowControls() && !a.fullscreen {
					a.windowControlButtons(c, white.Alpha(0.7))
				}
			})
		})
		if a.npPane == paneStage {
			// The stage takes the whole view: the lyrics are the show, the
			// controls a slim bar at the foot.
			reveal(npTabsRow(c, a.topBar(c), w), pointerIn || a.fullscreen).Children(func() {
				a.paneTabs(c)
				a.stageStyleButton(c)
			})
			a.stagePane(c, tr, art, accent)
			return
		}
		if a.npPane == paneWall {
			// The wall takes the whole view too, under the song playing.
			a.wallPane(c, tr, art, accent, w, h, pointerIn)
			return
		}

		side := float32(math.Min(float64(w)*0.36, 440))
		// The cover leaves room above it for the tabs, starting as far
		// under them as the wall's song does.
		coverSize := min(side, h-436)
		// The column is as wide as the cover, for the cover, what plays
		// and the tabs over it to start at one edge, but wide enough for
		// the controls.
		side = max(coverSize, 280)
		padX := npSideX(w)
		reveal(npTabsRow(c, a.topBar(c), w), pointerIn || a.fullscreen).Children(func() { a.paneTabs(c) })
		ui.Row(c).Grow(1).Padding(0, padX, 44, padX).Gap(72).AlignItems(ui.Stretch).Children(func() {
			var coverTop float32
			ui.Column(c).Width(side).Justify(ui.Center).Gap(0).Children(func() {
				coverTop = ui.Box(c.Key("cover-top")).Height(0).LayoutBounds().Y
				a.npCover(c, tr, art, coverSize)

				ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(36, 0, 18, 0).Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
						if r := pl.Radio(); r != "" {
							a.radioChip(c, r)
						}
						ui.Text(c, tr.Name).FontSize(22).FontWeight(700).LetterSpacing(-0.3).SingleLine()
						a.artistLinks(c, tr, white.Alpha(0.6), white, true).FontSize(15).SingleLine()
						if !isEpisode(tr) {
							ui.Text(c.Key("lyric-source"), a.lyricSourceLabel()).FontSize(12).TextColor(white.Alpha(0.6)).SingleLine()
						}
					})
					a.likeHeart(c.Key("like"), tr, 22, white.Alpha(0.7))
					a.songMenu(c.Key("more"), tr, 22, white.Alpha(0.7)).Margin(0, -8, 0, 0)
				})
				a.scrubber(c.Key("np-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
				// As tall with the quality's badge as without it: the badge goes
				// while the next song loads, and the column would move with it.
				ui.Row(c).Height(16).AlignItems(ui.Center).Children(func() {
					ui.Text(c, clock(pl.Position())).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
					ui.Spacer(c)
					qualityBadge(c, pl.Stream())
					ui.Spacer(c)
					status := "-" + clock(pl.Duration()-pl.Position())
					if pl.Loading() {
						status = "正在缓冲…"
					}
					ui.Text(c, status).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
				})
				ui.Box(c).Margin(14, 0, 18, 0).Children(func() {
					a.transport(c, white, white.Alpha(0.45), accent, 28)
				})
				ui.Row(c).Justify(ui.Center).Children(func() {
					a.volumeSlider(c, white.Alpha(0.7), white.Alpha(0.18), 180)
				})
			})

			pane := ui.Column(c.Key("pane")).Grow(1).Basis(0).MinWidth(0)
			pane.Children(func() {
				// The pane starts level with the cover beside it, but below the
				// tabs, which start level with the pane's top: they come and go
				// with the pointer, so they sit out of the flow, never over it.
				b := pane.LayoutBounds()
				if b.H > 0 && coverTop > 0 {
					if top := max(coverTop-b.Y, npTabsHeight+8); top != a.npPaneTop {
						a.npPaneTop = top
						c.AnimationFrame()
					}
				} else {
					c.AnimationFrame() // not laid out yet: the next frame places it
				}
				ui.Box(c).Height(a.npPaneTop)
				switch a.npPane {
				case paneLyrics:
					a.lyricsPane(c, tr, h)
				case paneComments:
					a.commentsPane(c, tr)
				case paneAnalysis:
					a.analysisPane(c, tr, h)
				case paneProgram:
					a.programPane(c, tr)
				case paneCaptions:
					a.captionsPane(c, tr, h)
				default:
					a.queuePane(c)
				}
			})
		})
	}
}

// npMaxWidth is how wide the cover and the pane beside it go, at most.
const npMaxWidth = 1280

// npSideX is how far in from the sides of a view w wide the cover and the
// pane beside it are: in a wide window they keep together in the middle,
// rather than the pane taking all the width the cover leaves.
func npSideX(w float32) float32 {
	return max(72, (w-npMaxWidth)/2)
}

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 28

// npTabsRow is the row of Now Playing's tabs, in the same place for every
// pane, so that they stay put going from one to another: at the top, level
// with the cover's left. They start from the left, so that only the last,
// the comments, moves as its count changes.
func npTabsRow(c *ui.Context, top, w float32) ui.Element {
	return ui.Row(c.Key("tabs")).Absolute().Top(top).Left(npSideX(w)).Height(npTabsHeight).Gap(6).AlignItems(ui.Center)
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown bool) ui.Element {
	pose := ui.Pose{Fade: 1}
	if shown {
		pose = ui.Pose{}
	}
	return e.AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond})
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows an
// episode's in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneProgram
	paneCaptions
	paneWall
	paneAnalysis
	paneStems
)

// npTab is a tab of Now Playing: its pane, and what it says. An effects
// tab is the entrance after the analysis: it opens the full-screen chain
// instead of showing a pane.
type npTab struct {
	pane    int
	label   string
	effects bool
}

// npTabIndex is the place in tabs of pane, and the tab Now Playing fills.
func npTabIndex(tabs []npTab, pane int) int {
	for i, t := range tabs {
		if t.pane == pane {
			return i
		}
	}
	return 0
}

// npTabs returns the tabs of Now Playing, in order, for what plays. The
// effects entrance follows the analysis; it is not a pane, and has no ⌘
// number of its own.
func (a *app) npTabs() []npTab {
	if tr := a.pl.Current(); tr != nil && isEpisode(tr) {
		tabs := []npTab{{pane: paneProgram, label: "简介"}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{pane: paneCaptions, label: "字幕"})
		}
		return append(tabs, npTab{pane: paneQueue, label: "待播清单"}, npTab{pane: paneComments, label: "评论"})
	}
	if phone {
		// The stage, the analysis and the wall are rooms of a desktop's Now
		// Playing: a phone shows the lyrics, what plays next and the comments.
		return []npTab{{pane: paneLyrics, label: "歌词"}, {pane: paneQueue, label: "待播清单"}, {pane: paneComments, label: "评论"}}
	}
	tabs := []npTab{{pane: paneLyrics, label: "歌词"}, {pane: paneStage, label: "律动"}}
	if a.settings.ProMode {
		tabs = append(tabs, npTab{pane: paneAnalysis, label: "分析"})
		if !a.settings.StemsOff && a.stemsAvailable() {
			tabs = append(tabs, npTab{pane: paneStems, label: "分轨"})
		}
		tabs = append(tabs, npTab{pane: -1, label: "效果器", effects: true})
	}
	return append(tabs, npTab{pane: paneQueue, label: "待播清单"}, npTab{pane: paneWall, label: "选歌"}, npTab{pane: paneComments, label: "评论"})
}

// npShortcut is the ⌘ number that chooses pane. It is fixed to the pane,
// not to its place in the row, so hiding a tab never moves the others. The
// numbers are those of a song's panes, or an episode's four with its
// captions.
func (a *app) npShortcut(pane int) (ui.Key, bool) {
	if tr := a.pl.Current(); tr != nil && isEpisode(tr) {
		switch pane {
		case paneProgram:
			return ui.Key1, true
		case paneCaptions:
			return ui.Key2, true
		case paneQueue:
			return ui.Key3, true
		case paneComments:
			return ui.Key4, true
		}
		return 0, false
	}
	switch pane {
	case paneLyrics:
		return ui.Key1, true
	case paneStage:
		return ui.Key2, true
	case paneAnalysis:
		return ui.Key3, true
	case paneStems:
		return ui.Key7, true
	case paneQueue:
		return ui.Key4, true
	case paneWall:
		return ui.Key5, true
	case paneComments:
		return ui.Key6, true
	}
	return 0, false
}

func (a *app) paneTabs(c *ui.Context) {
	for _, t := range a.npTabs() {
		if t.effects {
			a.npEffectsTab(c)
			continue
		}
		label := t.label
		if t.pane == paneComments {
			label = a.commentsTab()
		}
		a.paneTab(c, t.pane, label)
	}
}

// npEffectsTab is the entrance after the analysis: it looks like a tab,
// but opens the effects page and leaves the pane alone. While that page is
// open it keeps an underline under its label.
func (a *app) npEffectsTab(c *ui.Context) {
	b := ui.ButtonBase(c.Key("effects-entry")).Padding(6, 14).Radius(999).FocusRing(false).Label("效果器")
	bg, fg := ui.Transparent, white.Alpha(0.55)
	open := a.effectsOpen && !a.effectsClose
	if open {
		fg = white
	} else if b.Hovered() {
		bg = white.Alpha(0.06)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	if open {
		b.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + 14, Y: r.Y + r.H - 1.5, W: r.W - 28, H: 1.5}, white.Alpha(0.9), 0.75)
		})
	}
	b.Children(func() { ui.Text(c, "效果器").FontSize(13).FontWeight(600).TextColor(fg) })
	if b.Clicked() {
		a.toggleEffectsPage()
	}
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(c *ui.Context, name string) {
	icon, exit := iconRadio, "退出私人 FM"
	if name == heartRadio {
		icon, exit = iconHeartFill, "退出心动模式"
	}
	chip := ui.ButtonBase(c.Key("radio-chip")).Gap(5).Padding(3, 6, 3, 8).Margin(0, 0, 4, -8).Radius(999).
		AlignItems(ui.Center).AlignSelf(ui.Start).FocusRing(false).Label(exit).Tooltip(exit)
	bg, fg, cross := ui.Transparent, white.Alpha(0.6), float32(0.5)
	if chip.Hovered() {
		bg, fg, cross = white.Alpha(0.12), white.Alpha(0.85), 1
	}
	chip.Background(chip.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).TextColor(fg)
	chip.Children(func() {
		ui.Icon(c, icon).Size(12, 12)
		ui.Text(c, radioLabel(name)).FontSize(11.5).FontWeight(700).LetterSpacing(0.3)
		ui.Icon(c, iconX).Size(11, 11).Opacity(cross)
	})
	if chip.Clicked() {
		a.exitRadio()
	}
}

// qualityBadge marks a lossless stream, as it plays.
func qualityBadge(c *ui.Context, st *netease.Stream) {
	if st == nil || st.Type != "flac" {
		return
	}
	label := "无损"
	if st.Level == "hires" {
		label = "Hi-Res"
	}
	ui.Text(c, label).FontSize(9.5).FontWeight(800).LetterSpacing(0.6).TextColor(ui.Hex("#f5d58a")).
		Padding(1, 6).Radius(4).Border(1, ui.Hex("#f5d58a").Alpha(0.55))
}

func (a *app) paneTab(c *ui.Context, i int, label string) {
	b := ui.ButtonBase(c.Key(i)).Padding(6, 14).Radius(999).FocusRing(false).Label(label)
	bg, fg := ui.Transparent, white.Alpha(0.55)
	if a.npPane == i {
		bg, fg = white.Alpha(0.14), white
	} else if b.Hovered() {
		bg = white.Alpha(0.06)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		if i != paneComments {
			ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg)
			return
		}
		// The count rolls as it changes, from one song's to the next.
		n, text := a.commentCount(), ""
		if n > 0 {
			text = " " + count(n)
		}
		ui.Text(c, "评论").FontSize(13).FontWeight(600).TextColor(fg)
		rollCount(c, &a.tabCount, n, text, fg)
	})
	if b.Clicked() {
		a.choosePane(i)
	}
}

// lyricSourceLabel describes the displayed result, not the preferred provider.
func (a *app) lyricSourceLabel() string {
	lines, loaded := a.pl.Lyrics()
	if !loaded {
		return "歌词来源：获取中…"
	}
	if len(lines) == 0 {
		return "歌词来源：暂无歌词"
	}
	switch a.pl.LyricsSource() {
	case lyricsource.Local:
		return "歌词来源：本地文件"
	case lyricsource.NetEase:
		return "歌词来源：网易云音乐"
	case lyricsource.QQMusic:
		return "歌词来源：QQ 音乐"
	default:
		return "歌词来源：未知"
	}
}

func (a *app) lyricsPane(c *ui.Context, tr *catalogTrack, h float32) {
	a.lyricsPaneSized(c, tr, h, 30)
}

// lyricsPaneSized is lyricsPane with the size of its type given: the phone
// shows them smaller, in the room under its controls.
func (a *app) lyricsPaneSized(c *ui.Context, tr *catalogTrack, h, size float32) {
	a.lyricsPaneStyled(c, tr, h, size, false)
}

// lyricsPaneStyled is lyricsPaneSized with the lines laid out as asked: a
// phone centers them, over the width it has.
func (a *app) lyricsPaneStyled(c *ui.Context, tr *catalogTrack, h, size float32, center bool) {
	pl := a.pl
	lines, loaded := pl.Lyrics()
	pos := pl.Position()
	cur := lyrics.Index(lines, pos)
	// Redraw as the next line begins.
	if pl.Playing() && cur+1 < len(lines) {
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	e := a.env(c)
	e.Do = a.do
	e.LyricsView = &a.lyricsView
	d := a.lyricsScene(lines, loaded, tr.ID, pos, cur, size, center, h)
	d.Quiet = a.hotComment(c, tr, lines, loaded, pos)
	a.styleOf().Lyrics(e, d)
}

// lyricsScene converts the words of a song into what a skin draws.
func (a *app) lyricsScene(lines []lyrics.Line, loaded bool, track int64, pos time.Duration, cur int, size float32, center bool, h float32) scene.Lyrics {
	l := scene.Lyrics{Track: track, Loaded: loaded, Position: pos, Active: cur, Size: size, Center: center, Height: h}
	subtitles := a.settings.LyricSubtitles
	if phone {
		subtitles = lyrics.Subtitles{Translation: true}
	}
	l.Lines = make([]scene.LyricLine, 0, len(lines))
	for _, line := range lines {
		row := scene.LyricLine{Text: line.Text, Translation: subtitles.Text(line), At: line.At, End: line.End}
		for _, w := range line.Words {
			row.Words = append(row.Words, scene.LyricWord{Text: w.Text, Start: w.Start, End: w.End})
		}
		l.Lines = append(l.Lines, row)
	}
	return l
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	quiet      bool
	// center sets the lines centered, as a phone shows them, rather than
	// against the left edge over a whole window.
	center bool
}

// timedLines fills scroll with lines that follow the track playing at
// pos: the line at cur lit, and brought to a third of the way down once
// it changes, but none with cur -1 before the first; a click on one seeks
// to it. The lines are held back by lag, how far the glide to the line
// lit has still to go (lyricGlide). foot, if set, follows the lines.
func (a *app) timedLines(c *ui.Context, scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, lag float32, st linesStyle, foot func()) {
	pl := a.pl
	var active ui.Element
	scroll.Children(func() {
		col := ui.Column(c).Gap(6).Translate(0, -lag)
		if st.center {
			col.AlignItems(ui.Center)
		}
		col.Children(func() {
			for i, l := range lines {
				line := ui.ButtonBase(c.Key(i)).Column().AlignItems(ui.Start).Padding(10, 12).Radius(12).Gap(6).FocusRing(false).Label(l.Text)
				if st.center {
					line.AlignItems(ui.Center)
				}
				on := i == cur
				alpha := float32(0.28)
				if on {
					alpha = 1
				} else if line.Hovered() {
					alpha = 0.55
				}
				if st.quiet {
					// Nearly gone under a hot comment.
					alpha *= quietFaded
				}
				if line.Hovered() {
					line.Background(white.Alpha(0.06))
				}
				scale := float32(0.94)
				if on {
					scale = 1
				}
				line.TransformOrigin(0, 0.5).AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})
				line.Children(func() {
					// The line fades as a pose, in frames that only paint, rather
					// than building the view at the display's rate as it does.
					text := ui.Column(c).AlignItems(ui.Start).Gap(6)
					text.AnimatePose(ui.Pose{Fade: 1 - alpha}, ui.Animation{Duration: 380 * time.Millisecond})
					text.Children(func() {
						if on && len(l.Words) > 0 {
							// The line sung lights up word by word as it is sung,
							// on the times spread over it when the source has
							// none.
							ui.RichText(c.Key("words")).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(-0.4).Children(func() {
								for wi, wd := range l.Words {
									lit := clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
									ui.Text(c.Key(wi), wd.Text).TextColor(white.Alpha(0.38 + 0.62*lit))
								}
							})
							if pl.Playing() {
								// Words brighten smoothly enough at 25 frames a second.
								c.After(40 * time.Millisecond)
							}
						} else {
							ui.Text(c, l.Text).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(-0.4).TextColor(white)
						}
						if l.Translation != "" {
							ui.Text(c, l.Translation).FontSize(17).FontWeight(600).TextColor(white.Alpha(0.7))
						}
					})
				})
				if line.Clicked() {
					pl.Seek(l.At)
				}
				if on {
					active = line
				}
			}
		})
		if foot != nil {
			foot()
		}
	})
	// Bring the line sung to a third of the way down, once it changed.
	if cur != a.lyricAt {
		box := scroll.Bounds()
		target := float32(0)
		if active.Valid() {
			// Where the glide is going, without where it still is.
			if lb := active.LayoutBounds(); lb.H > 0 && box.H > 0 {
				target = lb.Y - box.Y + a.lyricScroll.Y - box.H*0.3
			} else {
				return // not laid out yet: the next frame scrolls
			}
		}
		a.lyricAt = cur
		a.lyricGlide.to(c, &a.lyricScroll, min(max(0, target), a.lyricScroll.MaxY))
	}
}

// lyricGlide scrolls the lyrics to the line sung, as a critically damped
// spring, as ScrollTo's would. ScrollTo moves the offset in every frame,
// and MyGo builds the view again in the frame after each that moved it,
// and its spring creeps over the last pixel for half a second: with a line
// following another every second or two, most of a song. So the offset
// goes to the line at once, in one frame, and the lines are held back by
// what the glide has still to go, its lag, which settles to nothing within
// half a pixel.
type lyricGlide struct {
	on bool
	// The lag t after start: (a + b·t)·e^(−ωt), in DIPs.
	a, b  float64
	start time.Time
	// The offset it goes to, set in the next frame (pending), with the lag
	// that holds the lines back from it: the layout of the frame that
	// chose it takes the offset too, the lines built without the lag.
	target  float32
	pending bool
	set     float32 // the offset it set
}

// lyricOmega is the spring's ω: a line or two away, it comes within half a
// pixel in about 800 ms.
const lyricOmega = 10

// at returns the lag at now, and how fast it changes, in DIPs a second.
func (g *lyricGlide) at(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	t := now.Sub(g.start).Seconds()
	e := math.Exp(-lyricOmega * t)
	return (g.a + g.b*t) * e, (g.b - lyricOmega*(g.a+g.b*t)) * e
}

// to scrolls s to target from the next frame, gliding from where it
// shows, at the speed it went if it was on its way.
func (g *lyricGlide) to(c *ui.Context, s *ui.ScrollState, target float32) {
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y) + lag
	g.target, g.pending = target, true
	g.on = !c.Preferences().ReduceMotion
	g.start, g.a = now, shown-float64(target)
	g.b = v + lyricOmega*g.a
	c.AnimationFrame()
}

// step returns the lag of the lines in this frame, and asks for the next
// while there is one. The listener scrolling stops the glide where it
// shows.
func (g *lyricGlide) step(c *ui.Context, s *ui.ScrollState) float32 {
	if g.pending {
		s.Y, g.set, g.pending = g.target, g.target, false
	}
	if !g.on {
		return 0
	}
	lag, v := g.at(c.Now())
	if s.Y != g.set {
		// The listener took over: the offset takes what showed.
		s.Y, g.on = max(0, min(s.Y+float32(lag), s.MaxY)), false
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	c.AnimationFrame()
	return float32(lag)
}
