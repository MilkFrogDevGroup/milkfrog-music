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

// Source logo weights, as the switcher states them: unselected, under the
// pointer, pressed, and selected at full strength.
const (
	sourceLogoIdle  = 0.55
	sourceLogoHover = 0.78
	sourceLogoPress = 0.92
)

// sourceSwitcher shows the enabled music sources in the listener's order as
// a single row of logo tiles, and switches the active one. The name is the
// tooltip and the accessible label rather than drawn text, as the sidebar is
// narrow. With one source the tile stays as the way to that source's own
// page, but it has no switching feedback.
func (a *app) sourceSwitcher(c *ui.Context) {
	infos := source.DefaultRegistry().EnabledSources()
	if len(infos) == 0 {
		return
	}
	p := a.palette(c)
	active := source.DefaultRegistry().ActiveID()
	shown := infos
	if len(infos) >= 9 {
		shown = infos[:7]
	}
	ui.Row(c.Key("sources")).FillWidth().Wrap().MinHeight(34).PaddingX(5).Gap(4).AlignItems(ui.Center).Children(func() {
		for _, info := range shown {
			a.sourceTile(c, info, active)
		}
		if len(infos) >= 9 {
			more := ui.ButtonBase(c.Key("source:more")).Label("更多音源").Tooltip("更多音源").
				Size(28, 28).Radius(8).Center().FocusRing(false)
			bg := ui.Transparent
			if more.Hovered() {
				bg = p.Hover
			}
			more.Background(more.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
			more.Children(func() { ui.Icon(c, iconMore).Size(16, 16).TextColor(p.Faint) })
			if more.Clicked() {
				a.settingsSection = settingsSources
				a.openSettings()
			}
		}
	})
}

// sourceTile is one source's logo in the switcher.
func (a *app) sourceTile(c *ui.Context, info source.SourceInfo, active source.SourceID) {
	p := a.palette(c)
	name := info.DisplayName
	if name == "" {
		name = string(info.ID)
	}
	on := info.ID == active
	tip := name
	if on {
		tip = "当前音源：" + name
	}
	b := ui.ButtonBase(c.Key("source:"+string(info.ID))).Label(name).Tooltip(tip).Checked(on).
		Size(28, 28).Radius(8).Center().FocusRing(false)

	opacity, fg, bg := float32(sourceLogoIdle), p.Muted, ui.Transparent
	switch {
	case on:
		opacity, fg, bg = 1, p.Selected, p.Press
	case b.Pressed():
		opacity, fg, bg = sourceLogoPress, p.Text, p.Press
	case b.Hovered():
		opacity, fg, bg = sourceLogoHover, p.Text, p.Hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	weight := b.AnimateTo("logo", opacity, ui.Animation{Duration: 120 * time.Millisecond})
	b.Children(func() {
		sourceMark(c, info.ID, name, 18, fg, weight)
	})
	if b.Clicked() {
		a.switchMusicSource(info.ID)
	}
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
