package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

// pageEnv is what a page renderer draws with: the usual environment, the
// frame of the page, and the parts of it the app still draws itself.
func (a *app) pageEnv(c *ui.Context) *skin.Env {
	e := a.env(c)
	top, bottom := a.insets(c)
	m := a.m()
	e.Style = a.styleOf()
	e.Page = skin.Page{
		Scroll:      &a.pageScroll,
		List:        &a.trackList,
		TrackScroll: &a.pageScroll,
		Top:         top,
		Bottom:      bottom,
		Gap:         a.shell().PageGap,
		Pad:         a.pad(),
		Inset:       a.pageInset(),
		Side:        a.sideWidth(),
		Narrow:      a.narrow(c),
		Heading:     m.heading,
		Section:     m.section,
		SectionTop:  m.sectionTop,
		MarkStart:   a.startMark,
		MarkEnd:     a.endMark,
		UnderBars:   func() { a.underTop, a.underBottom = true, true },
		Compact:     func(title string) bool { return phone && strings.Trim(title, "“”") == a.pageTitle() },
	}
	e.Do = a.do
	e.Bars = func(c *ui.Context) { a.nowPlayingBars(c) }
	e.DailyCard = func(c *ui.Context) { a.dailyCard(c, c.Now()) }
	return e
}

// homeScene describes the home page, which a skin draws. A phone has its
// own layout, which reads this the same way once it moves into the skin.
func (a *app) homeScene(c *ui.Context) scene.Home {
	empty := len(a.featured) == 0 && len(a.charts) == 0 && len(a.daily) == 0
	now := c.Now()
	h := scene.Home{
		Hello:   greeting(now),
		Date:    fmt.Sprintf("%d月%d日 %s", now.Month(), now.Day(), weekday(now)),
		Loading: empty && a.homeLoading,
		Error:   a.homeErr,
		Retry:   scene.Action{Kind: scene.Retry},
	}
	if source.DefaultRegistry().ActiveID() == source.SourceQQMusic {
		if a.qqUser != nil {
			h.Hello += "，" + a.qqUser.Name
		}
	} else if a.profile != nil {
		h.Hello += "，" + a.profile.Nickname
	}
	if empty {
		return h
	}
	h.Daily = len(a.daily) > 0
	if len(a.recPlaylists) > 0 {
		// The greeting's band shows two rows of its pick, no more.
		picks := a.recPlaylists
		picks = picks[:min(len(picks), a.columns(c, 168)*2)]
		h.Blocks = append(h.Blocks, scene.Block{Title: "今日为你推荐", Cards: playlistCards(picks)})
	}
	official := a.charts[:min(4, len(a.charts))]
	if len(official) > 0 {
		h.Blocks = append(h.Blocks, scene.Block{Title: "官方榜单", Charts: chartCards(official)})
	}
	h.Blocks = append(h.Blocks, scene.Block{Title: "推荐歌单", Cards: playlistCards(a.featured)})
	return h
}

// chartsScene describes the charts page: the top of the charts, then the
// rest of them.
func (a *app) chartsScene() scene.Charts {
	loading := len(a.charts) == 0 && a.homeLoading
	d := scene.Charts{Loading: loading, Error: a.homeErr, Retry: scene.Action{Kind: scene.Retry}}
	if loading || len(a.charts) == 0 {
		return d
	}
	d.Official = chartCards(a.charts[:min(4, len(a.charts))])
	if len(a.charts) > 4 {
		d.Rest = playlistCards(a.charts[4:])
	}
	return d
}

// trackOf describes a song as the row that lists it: its cover, its credits,
// and the pages its artists and album open. An episode's hosts and podcast
// open the podcast's page.
func trackOf(tr *catalogTrack, number int, covers, wide, playing, playable bool, like scene.Like) skin.Track {
	artists := make([]skin.Link, len(tr.Artists))
	podcastID := podcastIDOf(tr)
	for i, ar := range tr.Artists {
		artists[i] = skin.Link{Name: ar.Name, Page: scene.PageArtist, ID: ar.ID}
		if podcastID != 0 {
			artists[i] = skin.Link{Name: ar.Name, Page: scene.PagePodcast, ID: podcastID}
		}
	}
	album := skin.Link{Name: tr.Album.Name, Page: scene.PageAlbum, ID: tr.Album.ID}
	if podcastID != 0 {
		album = skin.Link{Name: tr.Album.Name, Page: scene.PagePodcast, ID: podcastID}
	}
	alias := ""
	if len(tr.Alias) > 0 {
		alias = tr.Alias[0]
	}
	return skin.Track{
		Number:   number,
		Title:    tr.Name,
		Alias:    alias,
		Artists:  artists,
		Album:    album,
		Cover:    skin.Cover{URL: tr.Album.PicURL, PX: 96},
		Covers:   covers,
		Length:   clock(tr.Length()),
		Playing:  playing,
		Playable: playable,
		Like:     skinLike(like),
		Reason:   tr.Reason,
		Wide:     wide,
	}
}

// playlistCards describes playlists as the cards that open and play them.
func playlistCards(playlists []catalogPlaylist) []scene.Card {
	cards := make([]scene.Card, len(playlists))
	for i := range playlists {
		pl := &playlists[i]
		count := ""
		if pl.PlayCount > 0 {
			count = plays(pl.PlayCount)
		}
		cards[i] = scene.Card{
			Key:     pl.ID,
			Title:   pl.Name,
			Sub:     pl.UpdateFreq,
			Picture: scene.Picture{URL: pl.Cover(), PX: 400},
			Count:   count,
			Open:    scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PagePlaylist, ID: pl.ID}},
			Play:    scene.Action{Kind: scene.Play, Target: scene.Target{Page: scene.PagePlaylist, ID: pl.ID}},
		}
	}
	return cards
}

// chartCards describes charts as the cards that open them.
func chartCards(charts []catalogPlaylist) []scene.Chart {
	out := make([]scene.Chart, len(charts))
	for i := range charts {
		pl := &charts[i]
		lines := make([]scene.Line, len(pl.Preview))
		for j, line := range pl.Preview {
			lines[j] = scene.Line{First: line.First, Second: line.Second}
		}
		out[i] = scene.Chart{
			Key:     pl.ID,
			Title:   pl.Name,
			Sub:     pl.UpdateFreq,
			Picture: scene.Picture{URL: pl.Cover(), PX: 200},
			Lines:   lines,
			Open:    scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PagePlaylist, ID: pl.ID}},
		}
	}
	return out
}

// podcastsScene describes the page of podcasts: the listener's
// subscriptions, then what NetEase picks and the most popular.
func (a *app) podcastsScene() scene.Podcasts {
	t := a.podcastTab
	d := scene.Podcasts{
		Loading: !t.hotPage.loaded && t.loading,
		Error:   t.err,
		Retry:   scene.Action{Kind: scene.Retry, Target: scene.Target{Page: scene.PagePodcasts}},
	}
	if !t.hotPage.loaded {
		return d
	}
	bands := []struct {
		title string
		pods  []catalogPodcast
	}{{"我的订阅", t.subs}, {"精选播客", t.picks}, {"热门播客", t.hot}}
	for _, b := range bands {
		if len(b.pods) == 0 {
			continue
		}
		d.Blocks = append(d.Blocks, scene.Block{Title: b.title, Cards: podcastCards(b.pods)})
	}
	return d
}

// podcastCards describes podcasts as the cards that open and play them.
func podcastCards(pods []catalogPodcast) []scene.Card {
	cards := make([]scene.Card, len(pods))
	for i := range pods {
		pod := &pods[i]
		sub := pod.LastProgram
		if sub == "" {
			sub = pod.RcmdText
		}
		if sub == "" {
			sub = pod.DJ.Nickname
		}
		count := ""
		if pod.PlayCount > 0 {
			count = plays(pod.PlayCount)
		}
		cards[i] = scene.Card{
			Key:     pod.ID,
			Title:   pod.Name,
			Sub:     sub,
			Picture: scene.Picture{URL: pod.PicURL, PX: 400},
			Count:   count,
			Open:    scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PagePodcast, ID: pod.ID}},
			Play:    scene.Action{Kind: scene.Play, Target: scene.Target{Page: scene.PagePodcast, ID: pod.ID}},
		}
	}
	return cards
}

// do runs what a scene asks for.
func (a *app) do(act scene.Action) scene.Receipt {
	r := scene.Receipt{Action: act}
	if !act.Valid() {
		return r
	}
	switch act.Kind {
	case scene.BrowsePrivate:
		a.goPrivateCategory(act.Target.Query)
	case scene.DownloadPrivate:
		a.startPrivateDownload(act.Target)
	case scene.Retry:
		switch act.Target.Page {
		case scene.PagePodcasts:
			a.loadPodcastTab()
		case scene.PageArtist:
			a.loadLatest(a.viewRef(act.Target.ID))
		default:
			a.loadHome()
		}
	case scene.Play:
		switch act.Target.Page {
		case scene.PagePlaylist:
			a.loadPlaylist(a.viewRef(act.Target.ID), true)
		case scene.PagePodcast:
			a.playPodcast(a.viewRef(act.Target.ID))
		case scene.PageAlbum:
			if d := a.albums[a.viewRef(act.Target.ID)]; d != nil && d.album != nil {
				if a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.playQueue(d.album.Songs)
			}
		}
	case scene.PlayProgram:
		if d := a.podcasts[a.viewRef(act.Target.ID)]; d != nil {
			a.playProgram(d, act.Target.Index)
		}
	case scene.PickTab:
		if act.Target.Index < 0 || act.Target.Index >= len(searchKinds) {
			return r
		}
		a.show(route{page: pageSearch, query: act.Target.Query, searchSource: a.route.searchSource, kind: searchKinds[act.Target.Index].kind})
	case scene.PickArtistTab:
		if act.Target.Index < 0 || act.Target.Index >= len(artistTabLabels) {
			return r
		}
		a.artistTab = act.Target.Index
		if act.Target.ID != 0 {
			a.loadArtist(a.viewRef(act.Target.ID))
		}
	case scene.PlayTrack:
		r := route{page: pageSearch, query: act.Target.Query, searchSource: a.route.searchSource, kind: catalogSearchSongs}
		if d := a.searches[r]; d != nil && act.Target.Index >= 0 && act.Target.Index < len(d.res.Songs) {
			a.pl.PlayQueueTrack(d.res.Songs, act.Target.Index)
		}
	case scene.PlayAt:
		switch act.Target.Page {
		case scene.PageArtist:
			if d := a.artists[a.viewRef(act.Target.ID)]; d != nil && d.profile != nil {
				songs := a.artistSongs(d)
				if act.Target.Index >= 0 && act.Target.Index < len(songs) {
					a.pl.PlayQueueTrack(songs, act.Target.Index)
				}
			}
		case scene.PageDaily:
			if act.Target.Index >= 0 && act.Target.Index < len(a.daily) {
				a.pl.PlayQueueTrack(a.daily, act.Target.Index)
			}
		case scene.PageAlbum:
			if d := a.albums[a.viewRef(act.Target.ID)]; d != nil && d.album != nil && act.Target.Index >= 0 && act.Target.Index < len(d.album.Songs) {
				a.pl.PlayQueueTrack(d.album.Songs, act.Target.Index)
			}
		case scene.PageRecent:
			rows := a.libraryTracks(false)
			if act.Target.Index >= 0 && act.Target.Index < len(rows) {
				a.pl.PlayQueueTrack(rows, act.Target.Index)
			}
		case scene.PagePlaylist:
			if pl := a.playlists[a.viewRef(act.Target.ID)]; pl != nil && act.Target.Index >= 0 && act.Target.Index < len(pl.Tracks) {
				a.pl.PlayQueueTrack(pl.Tracks, act.Target.Index)
			}
		}
	case scene.PlayList, scene.ShuffleList:
		want := act.Kind == scene.ShuffleList
		switch act.Target.Page {
		case scene.PageArtist:
			if d := a.artists[a.viewRef(act.Target.ID)]; d != nil && d.profile != nil {
				if songs := a.artistSongs(d); len(songs) > 0 {
					if a.pl.Shuffle() != want {
						a.pl.ToggleShuffle()
					}
					a.playQueue(songs)
				}
			}
		case scene.PageDaily:
			if len(a.daily) > 0 {
				if a.pl.Shuffle() != want {
					a.pl.ToggleShuffle()
				}
				a.playQueue(a.daily)
			}
		default:
			if pl := a.playlists[a.viewRef(act.Target.ID)]; pl != nil {
				if a.pl.Shuffle() != want {
					a.pl.ToggleShuffle()
				}
				a.playQueue(pl.Tracks)
			}
		}
	case scene.SavePlaylist:
		if pl := a.playlists[a.viewRef(act.Target.ID)]; pl != nil {
			a.toggleSaved(*pl)
		}
	case scene.HeartRadio:
		if a.pl.Radio() == heartRadio {
			a.exitRadio()
		} else {
			a.startHeartMode()
		}
	case scene.RenamePlaylist:
		if mine := a.editable(act.Target.ID); mine != nil {
			a.startRename(mine)
		}
	case scene.DeletePlaylist:
		if mine := a.editable(act.Target.ID); mine != nil {
			a.confirmDelete(mine)
		}
	case scene.Subscribe:
		if d := a.podcasts[a.viewRef(act.Target.ID)]; d != nil {
			a.toggleSubscribe(d)
			r.Pending, r.Error = d.subscribing, d.subErr
			r.Undo = &act
		}
	case scene.TogglePlay:
		a.pl.TogglePlay()
	case scene.Previous:
		a.pl.Prev()
	case scene.Next:
		a.pl.Next()
	case scene.CycleRepeat:
		a.pl.CycleRepeat()
	case scene.ToggleShuffle:
		a.pl.ToggleShuffle()
	case scene.OpenNowPlaying:
		a.nowPlaying, a.npPane = true, a.lyricsPaneChosen()
	case scene.Back:
		a.back()
	case scene.PhoneHome:
		a.phoneHome()
	case scene.OpenMiniQueue:
		a.miniQueueSheet = true
	case scene.OpenSourceSheet:
		a.sourceChooser = true
		a.sourceChooserScroll = ui.ScrollState{}
	case scene.OpenComments:
		a.nowPlaying, a.npPane = true, paneComments
	case scene.OpenQueue:
		// A phone's queue is a sheet over Now Playing; the desktop's is a
		// pane inside it.
		if phone {
			a.queueSheet = true
			return r
		}
		a.nowPlaying, a.npPane = true, paneQueue
	case scene.ShowPane:
		a.choosePane(act.Target.Index)
	case scene.CloseNowPlaying:
		a.nowPlaying = false
		a.exitFullscreen()
	case scene.ToggleLyricTranslation, scene.ToggleLyricRomanization:
		if act.Kind == scene.ToggleLyricTranslation {
			a.settings.LyricSubtitles.ToggleTranslation()
		} else {
			a.settings.LyricSubtitles.ToggleRomanization()
		}
		a.subtitlesChanged()
	case scene.ToggleFullscreen:
		if a.pl.Current() != nil {
			a.toggleFullscreen()
		}
	case scene.OpenEffects:
		a.toggleEffectsPage()
	case scene.QueueJump:
		if a.pl.QueueRevision() != act.Revision {
			return r
		}
		if tr, ok := a.queueTrack(act.Entry); ok && a.canPlay(&tr) {
			a.pl.JumpEntry(act.Entry)
		}
	case scene.QueueRemove:
		if a.pl.QueueRevision() == act.Revision {
			a.pl.RemoveQueueEntry(act.Entry, act.Revision)
		}
	case scene.QueueMove:
		if a.pl.QueueRevision() == act.Revision {
			a.pl.MoveQueueEntry(act.Entry, act.Target.Index, act.Revision)
		}
	case scene.Seek:
		a.pl.Seek(act.At)
	case scene.SetSetting:
		a.setSetting(act.Target.Query, act.Value)
	case scene.PressSetting:
		a.pressSetting(act.Target.Query)
	case scene.SetSkin:
		if phone {
			a.settings.MobileTheme = act.Target.Query
		} else {
			a.settings.DesktopTheme = act.Target.Query
		}
		a.themeChanged()
	case scene.MoveSetting:
		if act.Target.Query == "music-source" {
			a.reorderMusicSource(int(act.Target.ID), int(act.Value))
		} else {
			a.moveSetting(int(act.Target.ID), int(act.Value))
		}
	case scene.ExitRadio:
		a.exitRadio()
	case scene.PickFM:
		if act.Target.Index >= 0 && act.Target.Index < len(fmModes) {
			a.fmMode = act.Target.Index
			if strings.HasPrefix(a.pl.Radio(), "fm:") {
				a.playFM()
			}
		}
	case scene.StartFM:
		a.playFM()
	case scene.TrashFM:
		a.trashFM()
	case scene.SetVolume:
		a.volume = min(1, max(0, act.Value))
		a.pl.SetVolume(a.volume)
	case scene.ToggleMute:
		if a.volume > 0 {
			a.mutedFrom, a.volume = a.volume, 0
		} else {
			a.volume = max(a.mutedFrom, 0.5)
		}
		a.pl.SetVolume(a.volume)
	case scene.ToggleFollow:
		a.toggleFollow(act.Target.ID)
	case scene.ToggleLike:
		if act.Target.Song != 0 {
			if tr, ok := a.trackByID(act.Target.Song); ok && playlistDestination(&tr) == source.SourceID(act.Target.Query) {
				a.toggleLike(&tr)
				r.Pending = a.likePending(likeKey{id: tr.ID})
			}
			break
		}
		a.toggleLikeID(act.Target.ID, act.Target.Program)
		r.Pending = a.likePending(likeKey{act.Target.ID, act.Target.Program})
		r.Undo = &act
	case scene.CopyText:
		if act.Target.Query != "" {
			_ = copyText(act.Target.Query)
		}
	case scene.PickDirectory:
		a.pickDownloadDirectory()
	case scene.DeleteAudio, scene.ForgetAudio:
		a.confirmRemoveAudio(act.Target.ID, act.Kind == scene.DeleteAudio)
	case scene.SelectSongs:
		a.beginSelection(act.Target)
	case scene.DownloadSong:
		if t, ok := a.trackByID(act.Target.ID); ok {
			a.enqueue(t)
		}
	case scene.PlayNext:
		if tr, ok := a.trackByID(act.Target.ID); ok && a.canPlay(&tr) {
			a.pl.PlayNext(tr)
			a.toast = "已添加到下一首播放"
		}
	case scene.NewPlaylist:
		if tr, ok := a.trackByID(act.Target.Song); ok {
			a.newPlaylist(&tr)
		}
	case scene.AddToPlaylist:
		if tr, ok := a.trackByID(act.Target.Song); ok {
			a.addTo(act.Target.ID, &tr, act.Target.Query)
		}
	case scene.RemoveFromPlaylist:
		if ref := catalogRef(act.Target.ID); ref.Source.Private() {
			if pl := a.playlists[ref]; pl != nil && act.Target.Index >= 0 && act.Target.Index < len(pl.Tracks) && pl.Tracks[act.Target.Index].ID == act.Target.Song {
				a.removePrivate(ref, pl, []int{act.Target.Index})
			}
			return r
		}
		if tr, ok := a.trackByID(act.Target.Song); ok {
			a.removeFrom(act.Target.ID, &tr)
		}
	case scene.Open:
		if phone && act.Target.Page == scene.PageSettings && act.Target.ID == 0 {
			a.openSettings()
			return r
		}
		page, ok := pageOf(act.Target.Page)
		if !ok {
			return r
		}
		r := route{page: page, query: act.Target.Query}
		if page == pageSettings {
			r.section = act.Target.ID
		} else if act.Target.ID != 0 {
			r.ref = a.viewRef(act.Target.ID)
		}
		a.open(r)
	}
	return r
}

// trackByID finds the song with id among what the app holds: the song
// playing, the queue, a search's results, a playlist's songs or the daily
// list.
func (a *app) trackByID(id int64) (catalogTrack, bool) {
	for _, ts := range [][]catalogTrack{a.bili.list.tracks, a.private.favorites.Songs, a.private.list.Songs} {
		for _, t := range ts {
			if t.ID == id {
				return t, true
			}
		}
	}
	if tr := a.pl.Current(); tr != nil && tr.ID == id {
		return *tr, true
	}
	for _, tr := range a.pl.Queue() {
		if tr.ID == id {
			return tr, true
		}
	}
	for _, d := range a.searches {
		for _, tr := range d.res.Songs {
			if tr.ID == id {
				return tr, true
			}
		}
	}
	for _, pl := range a.playlists {
		for _, tr := range pl.Tracks {
			if tr.ID == id {
				return tr, true
			}
		}
	}
	for _, tr := range a.daily {
		if tr.ID == id {
			return tr, true
		}
	}
	for _, d := range a.albums {
		if d != nil && d.album != nil {
			for _, t := range d.album.Songs {
				if t.ID == id {
					return t, true
				}
			}
		}
	}
	for _, d := range a.artists {
		if d != nil && d.profile != nil {
			for _, t := range a.artistSongs(d) {
				if t.ID == id {
					return t, true
				}
			}
		}
	}
	for _, local := range []bool{true, false} {
		for _, tr := range a.libraryTracks(local) {
			if tr.ID == id {
				return tr, true
			}
		}
	}
	return catalogTrack{}, false
}

// pageOf names the route a scene's page means.
func pageOf(p scene.Page) (pageKind, bool) {
	switch p {
	case scene.PageHome:
		return pageHome, true
	case scene.PageLocal:
		return pageLocal, true
	case scene.PageBili:
		return pageBili, true
	case scene.PageRecent:
		return pageRecent, true
	case scene.PageDaily:
		return pageDaily, true
	case scene.PageCharts:
		return pageCharts, true
	case scene.PagePlaylist:
		return pagePlaylist, true
	case scene.PageSearch:
		return pageSearch, true
	case scene.PageFM:
		return pageFM, true
	case scene.PageRadio:
		return pagePhoneRadio, true
	case scene.PageArtist:
		return pageArtist, true
	case scene.PageAlbum:
		return pageAlbum, true
	case scene.PageUser:
		return pageUser, true
	case scene.PagePodcast:
		return pagePodcast, true
	case scene.PagePodcasts:
		return pagePodcasts, true
	case scene.PageMine:
		return pageMine, true
	case scene.PageSettings:
		return pageSettings, true
	}
	return 0, false
}
