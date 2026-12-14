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

// The switcher's artwork weights: the current source, the others, and one
// that cannot be chosen.
const (
	sourceLogoOn       = 1.00
	sourceLogoOther    = 0.78
	sourceLogoDisabled = 0.35

	sourceEnterDuration  = 120 * time.Millisecond
	sourceExitDuration   = 100 * time.Millisecond
	sourceExitStagger    = 20 * time.Millisecond
	sourceEnterStagger   = 30 * time.Millisecond
	sourceEnterStaggerAt = 60 * time.Millisecond
	sourceLeaveGrace     = 200 * time.Millisecond
	sourceLogoFade       = 90 * time.Millisecond
)

// sourceSwitchState is the desktop switcher's one open row. order is the
// row as it was when it opened, so a tile switched while open stays where
// the pointer clicked it rather than jumping to the current end.
type sourceSwitchState struct {
	open      bool
	closing   bool
	leaveAt   time.Time
	closeAt   time.Time
	order     []source.SourceID
	total     int
	refocus   bool
	suppress  bool // Escape closed the row; do not reopen on the focus it left
	focusHold bool // the focus left by Escape opens again only after it changes
}

type sourceSwitchMetrics struct {
	hit, visual, logo, radius, gap float32
}

var (
	desktopSourceSwitch = sourceSwitchMetrics{hit: 32, visual: 32, logo: 20, radius: 8, gap: 8}
)

// sourceSwitcher is the row at the top right of a page: the current source
// alone at rest, and the others laid out to its left while the pointer or
// the keyboard is on it.
func (a *app) sourceSwitcher(c *ui.Context) {
	a.sourceSwitcherRow(c, desktopSourceSwitch)
}

func (a *app) sourceSwitcherRow(c *ui.Context, m sourceSwitchMetrics) {
	infos := source.DefaultRegistry().EnabledSources()
	st := &a.sourceSwitch
	if len(infos) == 0 {
		st.open, st.closing, st.order, st.total = false, false, nil, 0
		return
	}
	active := source.DefaultRegistry().ActiveID()
	_, ok := sourceInfo(infos, active)
	if !ok {
		active = infos[0].ID
	}
	right, top, height, reserve := a.sourceSwitchPlace(c, m)
	limit := a.sourceSwitchLimit(c, m, right, reserve, len(infos))

	row := ui.Row(c.Key("source-switch")).Absolute().Top(top).Right(right).Height(height).
		AlignItems(ui.Center).Role(ui.RoleRadioGroup).Label("音源").FocusGroup(ui.Horizontal)

	now := c.Now()
	justOpened := false
	hovered := row.Hovered() || row.FocusWithin()
	if st.suppress {
		if !row.Hovered() {
			st.suppress, st.focusHold = false, true
		}
		hovered = false
	} else if st.focusHold {
		if !row.FocusWithin() {
			st.focusHold = false
		} else {
			hovered = row.Hovered()
		}
	}
	switch {
	case st.open:
		if hovered {
			st.leaveAt = time.Time{}
		} else if st.leaveAt.IsZero() {
			st.leaveAt = now.Add(sourceLeaveGrace)
			c.After(sourceLeaveGrace)
		} else if !now.Before(st.leaveAt) {
			a.closeSourceSwitch(c)
		}
	case st.closing:
		if hovered {
			st.open, st.closing, st.leaveAt = true, false, time.Time{}
		} else if !now.Before(st.closeAt) {
			st.closing, st.order, st.total = false, nil, 0
		} else {
			c.After(st.closeAt.Sub(now))
		}
	case hovered:
		st.open, st.closing, st.leaveAt = true, false, time.Time{}
		st.suppress, st.focusHold = false, false
		st.order = sourceSwitchOrder(infos, active, limit)
		st.total = len(infos)
		justOpened = true
	}
	if st.open && (st.total != len(infos) || !sourceOrderHas(st.order, active)) {
		st.order = sourceSwitchOrder(infos, active, limit)
		st.total = len(infos)
	}

	if row.FocusWithin() && row.Shortcut(0, ui.KeyEscape) {
		a.closeSourceSwitch(c)
		st.refocus = true
		st.suppress = true
	}

	showExtras := st.open || st.closing
	order := st.order
	if !showExtras || len(order) == 0 {
		order = []source.SourceID{active}
	}
	more := showExtras && limit > 1 && len(order) < len(infos)
	activeAt := sourceIndex(order, active)
	if activeAt < 0 {
		activeAt = len(order) - 1
	}
	var activeTile ui.Element
	row.Children(func() {
		first := true
		if more {
			delay := sourceSwitchDelay(activeAt+1, st.open)
			a.sourceMoreTile(c, m, delay, first, st.open, justOpened)
			first = false
		}
		for i, id := range order {
			info, found := sourceInfo(infos, id)
			if !found {
				continue
			}
			on := id == active
			show := float32(1)
			if !on && !st.open {
				show = 0
			}
			delay := time.Duration(0)
			if !on {
				delay = sourceSwitchDelay(abs(i-activeAt), st.open)
			}
			tile := a.sourceTile(c, m, info, on, st.open, show, delay, first, justOpened)
			if on {
				activeTile = tile
			}
			first = false
		}
	})
	if st.refocus && st.open {
		st.refocus = false
	} else if st.refocus && activeTile != (ui.Element{}) {
		st.refocus = false
		activeTile.Focus()
	}
}

func (a *app) sourceSwitchPlace(c *ui.Context, m sourceSwitchMetrics) (right, top, height, reserve float32) {
	right = 20
	if a.drawsWindowControls() && !a.nowPlaying && !a.npOpen {
		right += 3*32 + 2*2 + 8
	}
	height = a.topBar(c)
	reserve = 96 + 8
	return right, 0, height, reserve
}

// sourceSwitchLimit is how many source logos fit before the row has to end
// in the more tile: the design's five on a desktop, and fewer where the
// window leaves no room.
func (a *app) sourceSwitchLimit(c *ui.Context, m sourceSwitchMetrics, right, reserve float32, total int) int {
	width, _ := c.Size()
	width -= a.shell().SidebarWidth
	avail := width - right - reserve
	slots := int((avail + m.gap) / (m.hit + m.gap))
	if slots > 6 {
		slots = 6
	}
	if slots < 1 {
		slots = 1
	}
	if total <= slots {
		return total
	}
	if slots == 1 {
		return 1
	}
	return slots - 1
}

func sourceSwitchOrder(infos []source.SourceInfo, active source.SourceID, limit int) []source.SourceID {
	if limit < 1 {
		limit = 1
	}
	if limit > len(infos) {
		limit = len(infos)
	}
	chosen := append([]source.SourceInfo(nil), infos[:min(limit, len(infos))]...)
	if !sourceInfosHave(chosen, active) && len(chosen) > 0 {
		activeInfo, ok := sourceInfo(infos, active)
		if ok {
			chosen[len(chosen)-1] = activeInfo
		}
	}
	order := make([]source.SourceID, 0, len(chosen))
	for _, info := range chosen {
		if info.ID != active {
			order = append(order, info.ID)
		}
	}
	if len(order) < len(chosen) || !sourceInfosHave(chosen, active) {
		order = append(order, active)
	}
	return order
}

func sourceSwitchDelay(distance int, opening bool) time.Duration {
	if opening {
		if distance <= 1 {
			return 0
		}
		return min(time.Duration(distance-1)*sourceEnterStagger, sourceEnterStaggerAt)
	}
	// The current tile leaves at once and each one further left follows,
	// so the row folds from the right.
	return time.Duration(distance) * sourceExitStagger
}

func (a *app) closeSourceSwitch(c *ui.Context) {
	st := &a.sourceSwitch
	if !st.open && st.closing {
		return
	}
	st.open, st.closing = false, true
	st.leaveAt = time.Time{}
	st.closeAt = c.Now().Add(sourceExitDuration + sourceSwitchDelay(max(len(st.order)-1, 0), false))
	c.After(st.closeAt.Sub(c.Now()))
}

func (a *app) sourceSwitchRelease(c *ui.Context) {
	st := &a.sourceSwitch
	if !st.open && !st.closing {
		return
	}
	a.closeSourceSwitch(c)
}

// sourceTile is one source in the desktop switcher: its 32 square, its logo
// and its state.
func (a *app) sourceTile(c *ui.Context, m sourceSwitchMetrics, info source.SourceInfo, on, expanded bool, show float32, delay time.Duration, first, justOpened bool) ui.Element {
	name := sourceDisplayName(info)
	tip := name
	if on {
		tip = "当前音源：" + name
	}
	if status := a.privateStatus[info.ID]; status != "" {
		tip += " · " + status
	}
	b := a.sourceSwitchButton(c, m, "source:"+string(info.ID), name, tip, on, expanded, show, delay, first, ui.RoleRadio, justOpened)
	p := a.palette(c)
	b.Children(func() {
		visual := ui.Box(c).Size(m.visual, m.visual).Radius(m.radius).Center()
		bg := ui.Transparent
		switch {
		case b.Pressed():
			bg = p.Press
		case b.Hovered():
			bg = p.Hover
		}
		visual.Background(visual.AnimateColor("bg", bg, ui.Animation{Duration: sourceEnterDuration}))
		visual.Children(func() {
			fg := p.Muted
			opacity := float32(sourceLogoOther)
			if on {
				fg, opacity = p.Text, sourceLogoOn
			} else if b.Hovered() || b.Pressed() {
				fg, opacity = p.Text, sourceLogoOn
			}
			weight := b.AnimateTo("logo", opacity, ui.Animation{Duration: sourceLogoFade, NonMotion: true})
			a.sourceMark(c, info.ID, name, m.logo, fg, weight)
		})
	})
	if b.Clicked() {
		a.switchMusicSource(info.ID)
	}
	return b
}

func (a *app) sourceMoreTile(c *ui.Context, m sourceSwitchMetrics, delay time.Duration, first, expanded, justOpened bool) {
	p := a.palette(c)
	show := float32(1)
	if !expanded {
		show = 0
	}
	b := a.sourceSwitchButton(c, m, "source:more", "更多音源", "更多音源", false, expanded, show, delay, first, ui.RoleButton, justOpened)
	b.Children(func() {
		visual := ui.Box(c).Size(m.visual, m.visual).Radius(m.radius).Center()
		bg := ui.Transparent
		switch {
		case b.Pressed():
			bg = p.Press
		case b.Hovered():
			bg = p.Hover
		}
		visual.Background(visual.AnimateColor("bg", bg, ui.Animation{Duration: sourceEnterDuration}))
		visual.Children(func() {
			ui.Icon(c, iconMore).Size(16, 16).TextColor(p.Muted)
		})
	})
	if b.Clicked() {
		a.settingsSection = settingsSources
		a.openSettings()
		a.sourceSwitchRelease(c)
	}
}

func (a *app) sourceSwitchButton(c *ui.Context, m sourceSwitchMetrics, key, label, tip string, on, expanded bool, show float32, delay time.Duration, first bool, role ui.Role, justOpened bool) ui.Element {
	p := a.palette(c)
	ring := p.Focus
	if ring == ui.Transparent {
		ring = p.Muted
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(tip).Checked(on).Role(role).
		Size(m.hit, m.hit).Center().ClipX().FocusRing(true).FocusRingColor(ring).FocusRingOffset(2)
	if !on && !expanded {
		b.Disabled(true)
	}
	anim := ui.Animation{Duration: sourceEnterDuration, Ease: ui.CubicBezier(.2, .8, .2, 1), Delay: delay}
	if !expanded {
		anim.Duration = sourceExitDuration
		anim.Ease = ui.EaseIn
	}
	if justOpened && !on {
		b.Jump("shown", 0)
	}
	shown := b.AnimateTo("shown", show, anim)
	margin := float32(0)
	if !first && shown > 0 {
		margin = m.gap * shown
	}
	b.Width(m.hit*shown).Height(m.hit).MarginLeft(margin).Opacity(shown).Translate(6*(1-shown), 0)
	return b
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

func sourceOrderHas(order []source.SourceID, id source.SourceID) bool {
	return sourceIndex(order, id) >= 0
}

func sourceIndex(order []source.SourceID, id source.SourceID) int {
	for i, got := range order {
		if got == id {
			return i
		}
	}
	return -1
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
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
	if a.qqLogin != nil {
		a.qqLogin.generation++
		a.qqLogin.cancel()
		a.qqLogin = nil
		a.login.open = false
	}
	a.private = privateState{}
	a.qqDailyErr = ""
	if id == source.SourceQQMusic {
		a.loadQQAccount()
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
	case pageSettings, pageRecent, pageSearch:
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
