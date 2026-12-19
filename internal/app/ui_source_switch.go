package app

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// sourceInitial is the one-character placeholder while source artwork is not
// installed.
func sourceInitial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return string(r)
	}
	return "?"
}

func sourceDisplayName(info source.SourceInfo) string {
	if name := strings.TrimSpace(info.DisplayName); name != "" {
		return name
	}
	return string(info.ID)
}

func sourceInfo(infos []source.SourceInfo, id source.SourceID) (source.SourceInfo, bool) {
	for _, info := range infos {
		if info.ID == id {
			return info, true
		}
	}
	return source.SourceInfo{}, false
}

func sourceInfosHave(infos []source.SourceInfo, id source.SourceID) bool {
	_, ok := sourceInfo(infos, id)
	return ok
}

// switchMusicSource makes id the source the catalog reads. A page that the
// new source does not have falls back to its first page.
func (a *app) switchMusicSource(id source.SourceID) {
	reg := source.DefaultRegistry()
	previous := reg.ActiveID()
	if id == previous {
		// The active tile is also the source's home entry, so it still gives
		// a way back from a shared page such as Recently Played.
		a.open(sourceDefaultPage(id))
		return
	}
	if err := reg.SetActive(context.Background(), id); err != nil {
		log.Printf("source switch: %v", err)
		a.toast = "切换音源失败"
		return
	}
	a.activeSourceChanged(previous)
}

// switchMusicSourceFromUI switches from a phone chooser, where the copy in
// the toast names the source the listener just picked.
func (a *app) switchMusicSourceFromUI(id source.SourceID) {
	before := source.DefaultRegistry().ActiveID()
	a.switchMusicSource(id)
	if source.DefaultRegistry().ActiveID() != before {
		a.sourceSwitchToast(id)
	}
}

func (a *app) sourceSwitchToast(id source.SourceID) {
	name := string(id)
	if info, ok := sourceInfo(source.DefaultRegistry().EnabledSources(), id); ok {
		name = sourceDisplayName(info)
	}
	a.toast = "已切换到「" + name + "」"
}

// activeSourceChanged drops what the old source loaded and keeps the page
// open only when the new source has it.
func (a *app) activeSourceChanged(previous source.SourceID) {
	reg := source.DefaultRegistry()
	id := reg.ActiveID()
	if id == previous {
		return
	}
	a.catalogGen++
	a.phoneNow.playlists = false
	a.naming, a.deleting = nameDialog{}, deleteDialog{}
	if a.providerLogin != nil {
		a.providerLogin.generation++
		a.providerLogin.cancel()
		a.providerLogin = nil
		a.login.open = false
	}
	a.private = privateState{}
	a.qqDailyErr = ""
	if id == source.SourceQQMusic {
		a.loadQQAccount()
	} else if id == source.SourceBilibili {
		a.loadBiliAccount()
	}
	a.resetSourceCatalog()
	a.selection = nil
	a.pageScroll, a.trackList = ui.ScrollState{}, ui.ListState{}
	if a.route.page == pageSearch {
		a.route.searchSource = ""
		a.searched = a.route
	}
	if id == source.SourceNetEase && a.profile != nil {
		a.loadMine(a.profile.UserID)
	}

	if a.route.page == pageLocal && id.Private() {
		a.show(sourceDefaultPage(id))
	} else if sourceSupportsPage(id, a.route) {
		a.reloadSourcePage(a.route)
	} else {
		r := sourceDefaultPage(id)
		a.show(r)
		if r.page == pageHome {
			a.loadHome()
		}
	}
	a.nav().forget(a, func(r route) bool { return !sourceSupportsPage(id, r) })
	a.redraw()
}

// keepSupportedPage replaces a page the active source does not have with the
// source's own first page, as a restored local source must not open on a
// NetEase home it can never load.
func (a *app) keepSupportedPage() {
	id := source.DefaultRegistry().ActiveID()
	if !sourceSupportsPage(id, a.route) {
		a.route = sourceDefaultPage(id)
	}
}

// resetSourceCatalog forgets the old source's catalog while leaving the
// listener's account and playlists in place.
func (a *app) resetSourceCatalog() {
	a.featured, a.charts, a.daily, a.recPlaylists = nil, nil, nil, nil
	a.homeErr, a.homeLoading, a.homeAt = "", false, time.Time{}
	a.playlists = map[source.Ref]*netease.Playlist{}
	a.loadingPl = map[source.Ref]bool{}
	a.plErr = map[source.Ref]string{}
	a.artists = map[source.Ref]*artistData{}
	a.albums = map[source.Ref]*albumData{}
	a.users = map[source.Ref]*userData{}
	a.podcasts = map[source.Ref]*podcastData{}
	a.podcastTab = &podcastTab{}
	a.searches = map[route]*searchData{}
	a.searched = route{}
}

// reloadSourcePage loads the page that stays open across a source switch.
func (a *app) reloadSourcePage(r route) {
	switch r.page {
	case pageMine:
		if source.DefaultRegistry().ActiveID().Private() {
			a.loadHome()
		}
	case pageDaily, pageHome:
		a.loadHome()
	case pageLocal:
		a.load(r)
	case pageSearch:
		a.loadSearch(r, true)
	case pagePlaylist:
		a.loadPlaylist(r.ref, false)
	case pageArtist:
		a.loadArtist(r.ref)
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

// sourceFeatures reads what id declared at registration. A registry with no
// sources has nothing to consult yet, as in a view built before startup, and
// keeps the old navigation rather than hiding all of it.
func sourceFeatures(id source.SourceID) source.CapabilitySet {
	infos := source.DefaultRegistry().OrderedSources()
	for _, info := range infos {
		if info.ID == id {
			return info.Capabilities.Features
		}
	}
	if len(infos) == 0 {
		return ^source.CapabilitySet(0)
	}
	return 0
}

// sourceSupportsPage reports whether the page still has the data it names
// once id is the active source. Library and settings pages belong to no
// source; a detail page belongs to the source its ref came from. Every
// source-specific page is gated by a capability, not by a source id.
func sourceSupportsPage(id source.SourceID, r route) bool {
	features := sourceFeatures(id)
	switch r.page {
	case pageSettings, pageRecent, pageSearch, pageBili:
		return true
	case pageLocal:
		return id.Private() || features&source.CapLocalFiles != 0
	case pageHome:
		return features&source.CapRecommend != 0 && (r.ref.Source == "" || r.ref.Source == id)
	case pageDaily:
		return features&source.CapDailyRecommend != 0
	case pageCharts:
		return features&source.CapCharts != 0
	case pageFM, pagePhoneRadio:
		return features&source.CapRadio != 0
	case pagePodcasts:
		return features&source.CapPodcast != 0
	case pageMine:
		return features&source.CapPlaylist != 0
	case pagePlaylist, pageArtist, pageAlbum, pageUser, pagePodcast:
		return r.ref.Source == id
	}
	return true
}

// sourceDefaultPage is the page that represents a source's own catalog.
func sourceDefaultPage(id source.SourceID) route {
	features := sourceFeatures(id)
	if features&source.CapLocalFiles != 0 {
		return route{page: pageLocal}
	}
	if features&source.CapRecommend != 0 {
		return route{page: pageHome}
	}
	return route{page: pageRecent}
}
