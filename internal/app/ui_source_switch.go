package app

import (
	"context"
	"log"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// sourceSwitcher shows the enabled music sources as pills, in the listener's
// order, and switches the active one.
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
			b := ui.ButtonBase(c.Key("source:" + string(info.ID))).Label(name).Checked(on).
				Height(28).PaddingX(11).Radius(999).AlignItems(ui.Center).FocusRing(false)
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
				weight := 500
				if on {
					weight = 600
				}
				ui.Text(c, name).FontSize(12.5).FontWeight(weight).TextColor(fg).SingleLine()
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

// sourceSupportsPage reports whether the page still has the data it names
// once id is the active source. Library and settings pages belong to no
// source; a detail page belongs to the source its ref came from.
func sourceSupportsPage(id source.SourceID, r route) bool {
	switch r.page {
	case pageSettings, pageRecent, pageSearch:
		return true
	case pageLocal:
		return id == source.SourceLocal
	case pagePlaylist, pageArtist, pageAlbum:
		return r.ref.Source == id
	case pageHome, pageDaily, pageCharts, pageFM, pageMine, pagePodcasts, pageUser, pagePodcast, pagePhoneRadio:
		return id == source.SourceNetEase
	}
	return true
}

// sourceDefaultPage is the page that represents a source's own catalog.
func sourceDefaultPage(id source.SourceID) route {
	if id == source.SourceLocal {
		return route{page: pageLocal}
	}
	return route{page: pageHome}
}
