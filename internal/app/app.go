package app

import (
	"context"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"milkfrog-music/internal/androidmedia"
	"milkfrog-music/internal/desktoplyrics"
	"milkfrog-music/internal/library"
	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/bilibili"
	"milkfrog-music/internal/source/qqmusic"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageFM
	pageArtist
	pageAlbum
	pageUser
	pagePodcast
	pagePodcasts
	// pageMine is the listener's own music, which the sidebar holds on a
	// desktop and the tabs along the foot of a phone.
	pageMine
	pageSettings
	pagePhoneRadio
	pageRecent
	pageLocal
	pageBili
)

type route struct {
	page pageKind
	// ref names the playlist, artist, album, user or podcast the page shows.
	// It carries the source, so a local file and a NetEase object with the
	// same source-local id never share a page.
	ref source.Ref
	// section is the settings section a settings page shows.
	section int64
	// query and kind are what a search page searched for.
	query        string
	searchSource source.SourceID
	kind         netease.SearchType
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	privateEdit     *privateEditor
	privateTransfer *transferPrompt
	private         privateState
	privateStatus   map[source.SourceID]string
	privateLikes    map[source.SourceID]map[privateStarKey]bool
	privatePending  map[privateStarKey]*privateStarChange
	selection       *songSelection
	downloadTab     bool
	downloadList    ui.ListState
	recent          *library.History
	// The channel the queue playing came from, kept apart from the recent
	// plays of the other source: playback outlives a kernel switch. The lock
	// is a pointer so the app can still be copied, as tests copy it.
	historyMu      *sync.Mutex
	historyOf      string
	music          *library.Music
	scanCancel     context.CancelFunc
	scanStatus     string
	scanRunning    bool // a scan is reading the folder right now
	lastMusicScan  time.Time
	musicTimer     *time.Timer
	downloads      *library.Downloads
	libraryIssue   string
	libraryConfirm struct {
		open        bool
		title, body string
		apply       func()
	}
	skinConfirm skinDeletePrompt
	skinPaste   skinPastePrompt
	// The sidebar's tree of local folders: what it was built from, and the
	// folders the listener unfolded.
	folders     folderCache
	foldersOpen map[string]bool
	foldersShut bool
	// downloadsDue asks for the downloads to be checked against the disk,
	// which the local page does once each time it is opened rather than on
	// every frame.
	downloadsDue   bool
	androidMedia   *androidmedia.Session
	win            *mygo.Window
	thumbSet       bool          // whether the window's thumbnail toolbar shows thumbShown
	thumbShown     thumbBarState // what the window's thumbnail toolbar shows
	notch          *notch
	desktop        *desktoplyrics.Overlay
	tray           *mygo.Tray // the icon in the menu bar or notification area, while it shows
	art            *artCache
	pl             *player.Player
	lyricsResolver *lyricsource.Resolver

	islandFont islandFontState // the notch's lyrics font, if downloaded

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to

	stacks  [][]route // on a phone, the pages opened over each tab's own
	barsFor bool      // whether the phone's bars are styled for a dark page

	restoringNetAccount bool
	qqAccountGen        int
	qqAccountLoading    bool
	qqAccountErr        string
	qqUser              *source.User
	qqMine              []netease.Playlist
	qqHearts            map[int64]qqHeart
	netRecordings       map[int64]int64
	qqDailyErr          string
	providerLogin       *qrLoginDialog
	bili                biliState
	netExpired          bool
	profile             *netease.Profile
	mine, saved         []netease.Playlist // the listener's playlists: made, and saved
	savingPl            map[int64]bool     // the playlists whose saving or its end is on its way
	recPlaylists        []netease.Playlist // the day's playlists picked for the listener
	login               loginState
	accountOpen         bool           // the dropdown of the account row shows
	naming              nameDialog     // the name of a playlist asked for
	dirNaming           dirNameDialog  // the name of a scanned folder asked for
	deleting            deleteDialog   // whether to delete a playlist, asked
	liked               map[int64]bool // the songs the listener likes
	toast               string         // a message to show once
	picked              pickedUp       // the song a login picked up, waiting to play

	// The episodes the listener likes, and doesn't, as far as NetEase has
	// answered, and those asked about: see ui_like.go. liking counts the
	// likes and unlikes still on their way, and likeErrs says which failed.
	likedPrograms, askedPrograms map[int64]bool
	liking                       map[likeKey]int
	likeErrs                     map[likeKey]string

	daily       []netease.Track
	dailySpin   spinState // the record on the daily card
	dailyBars   barState  // the bars on its play button
	featured    []netease.Playlist
	charts      []netease.Playlist
	homeErr     string
	homeLoading bool
	homeAt      time.Time // when what the home page shows was asked for
	catalogGen  int       // changes when the active source does, discarding its old loads

	playlists  map[source.Ref]*netease.Playlist
	loadingPl  map[source.Ref]bool
	plErr      map[source.Ref]string
	artists    map[source.Ref]*artistData
	artistTab  int // what an artist's page lists: artistHot, artistLatest, artistAlbums or artistEvents
	albums     map[source.Ref]*albumData
	users      map[source.Ref]*userData
	podcasts   map[source.Ref]*podcastData
	podcastTab *podcastTab // the podcasts tab's lists
	trackList  ui.ListState
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll ui.ScrollState
	navScroll  ui.ScrollState
	scrolled   route // the page trackList and pageScroll are of

	mineCollapsed, savedCollapsed bool

	query       string
	searchBox   ui.Handle
	searches    map[route]*searchData // the results of each search, by its page
	searched    route                 // the search last shown, which the sidebar goes back to
	suggestions suggestState          // what the search field's query may be after

	nowPlaying bool
	// fullscreen is immersive playback: the window fills the screen and Now
	// Playing keeps the pane it was on. Not read from win.IsFullScreen(),
	// which answers only after the system's own animation.
	fullscreen bool
	// pendingFullScreen is a screen the window state remembered, waiting for
	// the session to bring back what played on it: that lands after the state.
	pendingFullScreen bool
	npOpen            bool      // Now Playing as it last showed: open or not
	npChangedAt       time.Time // when it last opened or closed
	npPane            int       // paneLyrics, paneQueue, paneStage, paneAnalysis, paneStems, paneComments, paneProgram or paneCaptions
	npPaneTop         float32   // how far the cover beside the pane starts below its top
	lyricScroll       ui.ScrollState
	lyricGlide        lyricGlide
	lyricAt           int
	lyricTrack        int64
	lyricsView        skin.LyricsState // the lyric pane's scroll and glide
	queueView         skin.QueueState  // the queue pane's scroll and rows, -1 row while hidden
	comments          commentState
	analysis          analysisView     // the analysis pane of what plays: what was heard of it, and its spectrum
	effects           stripState       // the effects page's chain and local control values
	effectsOpen       bool             // the effects page is open, or its close is still animating
	effectsClose      bool             // the effects page was asked to close
	effectsShown      bool             // the effects layer was open on the last frame
	effectsChangedAt  time.Time        // when the effects layer last opened or closed
	effectsPull       effectsPullState // the top strip's drag as the page is pulled down
	effectsWire       stripWiring      // what the player and settings already hold from that pane
	effectsSaveTimer  *time.Timer      // the debounced write of a changed chain
	spectrum          spectrumState    // the EQ page's analyzer bars and capture state
	tabCount          rollState        // the count on the comments' tab, as it rolls

	fmMode        int    // the FM mode chosen, in fmModes
	radioStarting string // the radio asked for its first songs, or ""

	scrub     float64
	scrubbing bool
	volume    float64
	mutedFrom float64

	rowBars barState
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom bool
	barScrub              scrubState
	npScrub               scrubState
	backdropCache         backdropCache  // the backdrop of Now Playing, as last painted
	npArt                 *artwork       // the cover whose colors Now Playing shows
	npCoverState          coverState     // the cover of Now Playing, as it is tilted and flicked
	wallState             skin.WallState // the wall of the queue's covers, as it is dragged
	quiet                 quietState     // the quiet parts of the song playing, for its hot comments
	captions              captionState   // the episode playing's captions, and the model that writes them
	sig                   playerSig
	quitting              bool

	artistHotExpanded   bool
	collectionExpanded  bool               // the current collection description; reset on navigation
	tab                 int                // the tab of the phone chosen
	phoneSearch         bool               // the bar along the top of the phone searches
	phoneSearchDue      time.Time          // debounce for the mobile search field
	phoneFocus          bool               // its field comes up focused, its keyboard with it
	sourceSwitch        sourceSwitchState  // the source switcher over a page's top bar
	sourceDrawer        sourceDrawerMotion // the phone's source drawer, pulled from the left
	phoneSourceWipe     phoneSourceWipeState
	sourceChooser       bool             // the phone's list of sources on the Mine page
	sourceChooserScroll ui.ScrollState   // where that list is scrolled
	npDrag              ui.Point         // how far a swipe pulls Now Playing down
	npPage              mobile.PageState // original phone layout: cover or lyrics
	phoneNow            phoneNowState
	phoneMini           phoneMiniState
	miniQueueSheet      bool // the queue over the phone browser
	queueSheet          bool // the queue, up over Now Playing on a phone
	commentsSheet       bool // the comments, up over it too

	settings        settings
	// The system-wide shortcuts registered now, by action, and why the
	// others could not be: see shortcuts.go.
	shortcutRegs map[string]string
	shortcutErrs map[string]string
	shortcutRec  *shortcutRecorder
	systemFontScale float32 // last observed system TextScale, for settings display
	stems           stemsState
	settingsWin     *mygo.Window
	// stopSkinWatch ends the watch on the external skins directory, when
	// one was started.
	stopSkinWatch func()
	// skinWatchGen invalidates queued reloads from a replaced watch.
	skinWatchGen uint64
	// windowAlpha records that the windows were made with an alpha channel.
	// Desktop windows always are, so a transparent skin can be added or
	// selected at runtime without a relaunch; the phone keeps opaque ones.
	windowAlpha bool
	// settingsSection is the section the settings window shows.
	settingsSection int64
	// settingsBack says the phone is leaving a section for the list, so
	// the section slides out the way it came in.
	settingsBack bool
	cacheUsed    int64        // the bytes the song cache takes, -1 until measured
	updates      bool         // the update plugin is used (useUpdater)
	release      releaseState // the phone's last check of the release feed
	upd          updatePrompt // the release it found, asked about

	restored     bool   // playback picked up where it was left
	savedSession string // the session as last kept
	sessionDue   bool   // a save of the session is due
	mediaDue     bool   // one Windows media timeline update is due

	androidOutputDue        bool // one Android output status check is due
	androidOutputRecovering bool // state last shown to the Android media session
}

// canPlay reports whether the listener may play t: as NetEase lets them,
// or else as another enabled platform has it.
func (a *app) canPlay(t *netease.Track) bool {
	availability := availabilityOf(t)
	return (a.music != nil && a.music.Has(t.ID)) || (a.downloads != nil && a.downloads.Has(t.ID)) ||
		availability.Available() ||
		(!isEpisode(t) && t.Name != "" && availability.Unlockable())
}

// post runs fn on the main thread and redraws both windows. Without a
// window, as in tests, it drops fn.
func (a *app) post(fn func()) {
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.redraw()
	})
}

func (a *app) redraw() {
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.notch != nil && a.notch.win != nil {
		a.notch.win.Invalidate()
	}
	if a.desktop != nil {
		a.desktop.Invalidate()
	}
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// From the menu bar alone the app may be inactive.
		mygo.App.Focus()
	}
}

// desktopWindowsCarryAlpha reports whether the app's windows are made with an
// alpha channel. Desktop windows always are, so a translucent skin added or
// selected at runtime needs no relaunch; the phone paints opaque.
func desktopWindowsCarryAlpha() bool { return !phone }

// Run runs the app until it quits.
func Run() error {
	// Later launches activate the first window without starting another
	// player. A phone starts one, over its window.
	if !phone && !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	clearStaleStemsTemps()
	a := &app{
		playlists:  map[source.Ref]*netease.Playlist{},
		loadingPl:  map[source.Ref]bool{},
		plErr:      map[source.Ref]string{},
		artists:    map[source.Ref]*artistData{},
		albums:     map[source.Ref]*albumData{},
		users:      map[source.Ref]*userData{},
		podcasts:   map[source.Ref]*podcastData{},
		podcastTab: &podcastTab{},
		searches:   map[route]*searchData{},
		lyricAt:    -1,
		queueView:  skin.QueueState{At: -1},
		cacheUsed:  -1,
	}
	// The pages and playback read the active source through the process-wide
	// registry, so restore it before either asks anything.
	a.settings = loadSettings()
	registry, err := newActiveSourceRegistry(&a.settings)
	if err != nil {
		return err
	}
	source.SetDefaultRegistry(registry)
	a.keepSupportedPage()
	// External skins are read before any window is made: the picker offers
	// them on its first frame. Desktop windows always get an alpha channel,
	// even when no skin on offer asks for translucency yet.
	a.windowAlpha = desktopWindowsCarryAlpha()
	a.loadExternalSkins(a.externalSkinDirs()...)
	mygo.App.OnSecondInstance(func([]string, string) { a.showMain() })
	// A phone's app is not quit: the system ends it as it leaves the screen.
	// Keep where playback is then, or a song played and left within the
	// timed save's half minute comes back not at all.
	mygo.App.OnSaveState(func() []byte {
		a.saveSessionNow()
		return nil // session.json is the app's own record of playback.
	})
	// The warning is the last word before the system ends a background app.
	mygo.App.OnMemoryWarning(a.saveSessionNow)
	// The updater's channel comes from the settings, and its first check runs
	// as the app starts: start it before the window opens.
	a.useUpdater()
	mygo.App.WhenReady(func() {
		a.settings.applyAppearance()
		a.npPane = a.lyricsPaneChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		a.pl = player.New(a.post)
		a.configureAndroidMedia()
		a.configureLyricSources()
		a.pl.Quality = func() string { return a.settings.Quality }
		a.pl.Normalize = func() bool { return a.settings.Normalize }
		a.pl.AutoMix = func() bool { return a.settings.AutoMix }
		a.configurePlaybackCredentials()
		a.pl.Cache = newSongCache(a.settings.CacheMB)
		a.pl.Analyses = newAnalysisStore()
		a.pl.Loudness = newLoudnessStore()
		a.pl.Changed = func() {
			a.stemsSync()
			if a.desktop != nil {
				a.desktop.Invalidate()
			}
			a.syncSystemMedia()
			a.syncThumbBar()
			a.keepSession()
			a.syncCaptions()
		}
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
		a.loadEffectsSettings()
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         mygo.App.Name(),
			Width:         1180,
			Height:        780,
			MinWidth:      880,
			MinHeight:     580,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// The window's buttons at the corner are the app's off macOS,
			// drawn with the rest of the page: MyGo's would sit over it,
			// half a page away from the colors it paints.
			HideWindowButtons: a.traits().WindowButtons,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: int(a.shell().WindowButtonsHeight()),
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             a.windowBlur(),
			Transparent:          a.windowAlpha,
			BackgroundColor:      a.shell().Window,
			Content:              ui.View(a.view),
		})
		a.watchExternalSkins(a.externalSkinDirs()...)
		if !phone {
			a.setMenu()
		}
		a.initLibrary()
		if !phone {
			a.scanMusic(false)
		}
		a.boot()
		if phone {
			// A phone has nothing that updates it by itself: the app looks
			// for a new release as it starts, and asks about it.
			a.startAutoReleaseCheck()
		}
		// Keep the existing menu-bar panel on macOS; Windows shares its UI.
		if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
			a.notch = newNotch(a)
			a.syncDesktopLyrics()
		}
		// From the menu bar alone, the Dock icon shows while the window
		// does.
		a.syncDock()
		a.win.OnShow(a.syncDock)
		a.win.OnHide(a.syncDock)
		// Shown or switched to the morning after, it shows the new day's.
		a.win.OnFocus(func() {
			a.freshenHome()
			if a.route.page == pageLocal {
				a.scanMusic(false)
			}
		})
		// The window's buttons are the app's off macOS: they follow it as it
		// is maximized or snapped, which the pointer never tells them of.
		a.win.OnMaximize(a.redraw)
		a.win.OnUnmaximize(a.redraw)
		a.win.OnRestore(a.redraw)
		// The screen plays, whoever asked for it, the green button and the
		// system's key included, and Now Playing keeps its pane there.
		a.win.OnEnterFullScreen(func() {
			a.fullscreen, a.pendingFullScreen = true, false
			if a.pl != nil && a.pl.Current() != nil {
				a.nowPlaying = true
			}
			// The screen is the player: the island steps aside, and comes
			// back with the window.
			if a.notch != nil {
				a.notch.setAside(true)
				a.syncDesktopLyrics()
			}
			a.redraw()
		})
		a.win.OnLeaveFullScreen(func() {
			// Whoever asked, the screen is gone: it waits for no song now.
			a.pendingFullScreen = false
			if a.fullscreen {
				a.fullscreen = false
				a.redraw()
			}
			if a.notch != nil {
				a.notch.setAside(false)
				a.syncDesktopLyrics()
			}
		})
		// The window state remembers full screen: it comes back playing the
		// whole screen, as it was left.
		a.restoredWindowScreen(a.win.IsFullScreen())
		if !phone {
			a.applyTray()
			a.applyShortcuts()
		}
		// The taskbar's preview carries the player's buttons from the
		// moment the window shows, and follows it from there.
		a.syncThumbBar()
		if shotHook != nil {
			shotHook(a)
		}
		// Closing the window hides it: music plays on, and the Dock icon
		// or the tray's brings it back. A Linux desktop without a tray
		// has neither, so there closing it quits.
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			// A phone's window is its app: closed, nothing brings it back.
			if !phone && (runtime.GOOS == "darwin" || a.tray != nil) {
				a.win.Hide()
			} else {
				mygo.App.Quit()
			}
		})
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		a.setSpectrumCapture(false)
		if a.musicTimer != nil {
			a.musicTimer.Stop()
		}
		if a.scanCancel != nil {
			a.scanCancel()
		}
		if a.recent != nil {
			_ = a.recent.Close()
		}
		if a.downloads != nil {
			a.downloads.Stop()
		}
		if a.effectsSaveTimer != nil {
			a.effectsSaveTimer.Stop()
		}
		if a.androidMedia != nil {
			a.androidMedia.Close()
		}
		a.stopExternalSkins()
		if a.notch != nil && a.notch.unwatch != nil {
			a.notch.unwatch()
			a.notch.unwatch = nil
		}
		if a.desktop != nil {
			a.desktop.Hide()
		}
		a.settings.Volume = a.volume
		a.settings.save()
		a.clearShortcuts()
		a.cancelStems()
		a.dropStems()
		a.saveSession()
		if write := a.transcriptWrite(); write != nil {
			write()
		}
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	return mygo.App.Run()
}

// configureLyricSources snapshots preferences before starting background requests.
func (a *app) configureLyricSources() {
	if a.lyricsResolver == nil {
		a.lyricsResolver = lyricsource.New()
	}
	var order []string
	for _, src := range a.settings.LyricsSources {
		if src.Enabled {
			order = append(order, src.ID)
		}
	}
	a.pl.ResolveLyrics = func(ctx context.Context, t netease.Track) (lyricsource.Result, error) {
		if t.Ref.Source == source.SourceQQMusic {
			return lyricsource.QQTrackLyrics(ctx, t.ID-netease.QQTrackOffset, t.Ref.ID)
		}
		if t.ID < 0 && a.music != nil {
			if lines := a.music.Lyrics(ctx, t.ID); len(lines) > 0 {
				return lyricsource.Result{Source: lyricsource.Local, Lines: lines}, nil
			}
		}
		meta := trackMetadata(&t)
		if t.Ref.Source.Private() {
			native := privateLyrics(ctx, t.Ref)
			if !source.Linked(t.Ref.Source) {
				return native, nil
			}
			for _, l := range native.Lines {
				if l.Translation != "" {
					return native, nil
				}
			}
			other, e := a.lyricsResolver.Resolve(ctx, meta, order)
			if len(native.Lines) == 0 {
				return other, e
			}
			for _, l := range other.Lines {
				if l.Translation != "" {
					return other, nil
				}
			}
			return native, nil
		}
		return a.lyricsResolver.Resolve(ctx, meta, order)
	}
}

func (a *app) lyricSourcesChanged() {
	a.configureLyricSources()
	// Source ordering does not change appearance, audio or overlay-window settings.
	a.settings.save()
	a.redraw()
	a.pl.RefreshLyrics()
}

// Each worker captures this policy when it starts. Session validity is checked
// separately at lookup time, so logout immediately stops new requests.
func (a *app) configurePlaybackCredentials() {
	policy := a.musicPolicy()
	a.pl.Unlock = func() bool { return true }
	a.pl.YouTube = func() bool { return policy.YouTube }
	a.pl.SourceOrder = func() string { return policy.Order }
	a.pl.PlaybackEnabled = policy.Enabled
	a.pl.PlaybackCredential = func(id source.SourceID) bool {
		switch id {
		case source.SourceNetEase:
			return netease.SessionCookieHeader() != ""
		case source.SourceQQMusic:
			return qqmusic.HasPlaybackSession()
		case source.SourceBilibili:
			return bilibili.Default.HasSession()
		default:
			return true
		}
	}
}
