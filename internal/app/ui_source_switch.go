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

// Source marks drawn in the sidebar. SourceInfo has no artwork field yet, so
// the app owns these marks and falls back to the source's first character.
var (
	iconSourceNetease = strokeIcon(`<path d="M6.9 17.7h9.6a3.9 3.9 0 0 0 .6-7.7 5.8 5.8 0 0 0-11 .8 3.6 3.6 0 0 0 .8 6.9z"/><path d="M13.3 10v4.3"/><circle cx="11.9" cy="14.8" r="1.5"/>`)
	iconSourceLocal   = strokeIcon(`<path d="M3.8 7.8a2 2 0 0 1 2-2H10l1.5 2h6.7a2 2 0 0 1 2 2v7.1a2 2 0 0 1-2 2H5.8a2 2 0 0 1-2-2z"/><path d="M13.6 10.3v5.1"/><circle cx="12" cy="16" r="1.6"/>`)
	iconSourceQQ      = strokeIcon(`<path d="M8.8 5.2v9.9"/><path d="M8.8 5.2l8.3-1.4v3.2L8.8 8.3"/><path d="M17.1 6.8v8.1"/><circle cx="6.8" cy="16.4" r="2.2"/><circle cx="15.1" cy="16.1" r="2.2"/>`)
)

// sourceLogo returns the app's mark for a source, or nil when it has none
// and the pill should show the source's initial.
func sourceLogo(id source.SourceID) *ui.SVG {
	switch strings.ToLower(string(id)) {
	case string(source.SourceNetEase), "neteasecloudmusic":
		return iconSourceNetease
	case string(source.SourceLocal):
		return iconSourceLocal
	case "qq", "qqmusic":
		return iconSourceQQ
	}
	return nil
}

// sourceInitial is the one-character fallback for a source without a mark.
func sourceInitial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return string(r)
	}
	return "?"
}

// sourceSwitcher shows the enabled music sources as logo pills, in the
// listener's order, and switches the active one. The sidebar is narrow, so
// the name is the tooltip and the accessible label rather than drawn text.
func (a *app) sourceSwitcher(c *ui.Context) {
	infos := source.DefaultRegistry().EnabledSources()
	if len(infos) == 0 {
		return
	}
	p := a.palette(c)
	active := source.DefaultRegistry().ActiveID()
	ui.Row(c.Key("sources")).FillWidth().Wrap().Gap(6).Padding(2, 0, 2, 0).Children(func() {
		for _, info := range infos {
			name := info.DisplayName
			if name == "" {
				name = string(info.ID)
			}
			on := info.ID == active
			b := ui.ButtonBase(c.Key("source:"+string(info.ID))).Label(name).Tooltip(name).Checked(on).
				Size(28, 28).Radius(999).Center().FocusRing(false)
			bg := ui.Transparent
			switch {
			case on:
				bg = p.Press
			case b.Hovered():
				bg = p.Hover
			}
			b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
			fg := p.Text
			if on {
				fg = p.Selected
			}
			b.TextColor(fg).Children(func() {
				if icon := sourceLogo(info.ID); icon != nil {
					ui.Icon(c, icon).Size(16, 16).TextColor(fg)
				} else {
					weight := 500
					if on {
						weight = 600
					}
					ui.Text(c, sourceInitial(name)).FontSize(12).FontWeight(weight).TextColor(fg).SingleLine()
				}
			})
			if b.Clicked() {
				a.switchMusicSource(info.ID)
			}
		}
	})
}

// switchMusicSource makes id the source the catalog reads. A page that the
// new source does not have falls back to its first page.
func (a *app) switchMusicSource(id source.SourceID) {
	reg := source.DefaultRegistry()
	previous := reg.ActiveID()
	if id == previous {
		// The active pill is also the source's home entry, so it still gives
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

// activeSourceChanged drops what the old source loaded and keeps the page
// open only when the new source has it.
func (a *app) activeSourceChanged(previous source.SourceID) {
	reg := source.DefaultRegistry()
	id := reg.ActiveID()
	if id == previous {
		return
	}
	a.catalogGen++
	a.resetSourceCatalog()
	a.selection = nil

	if sourceSupportsPage(id, a.route) {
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
	case pageHome:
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
	case pageSettings, pageRecent, pageSearch:
		return true
	case pageLocal:
		return features&source.CapLocalFiles != 0
	case pageHome:
		return features&source.CapRecommend != 0
	case pageDaily:
		return features&source.CapDailyRecommend != 0
	case pageCharts:
		return features&source.CapCharts != 0
	case pageFM, pagePhoneRadio:
		// The NetEase adapter has a working radio without declaring the bit
		// yet; recommendation is the fallback until the engine does.
		return features&(source.CapRadio|source.CapRecommend) != 0
	case pagePodcasts:
		// Likewise, its podcast pages work today while only podcast search is
		// declared.
		return features&(source.CapPodcast|source.CapSearchPodcasts) != 0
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
