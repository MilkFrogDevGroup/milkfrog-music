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

// sourceSwitchState is the switcher's one open row, shared by the desktop's
// hover and a phone's taps. order is the row as it was when it opened, so a
// tile switched while open stays where the pointer clicked it rather than
// jumping to the current end.
type sourceSwitchState struct {
	open      bool
	closing   bool
	leaveAt   time.Time
	closeAt   time.Time
	order     []source.SourceID
	total     int
	refocus   bool
	animate   bool // the next frame opens a phone's row, which has no hover
	mobile    bool
	suppress  bool // Escape closed the row; do not reopen on the focus it left
	focusHold bool // the focus left by Escape opens again only after it changes
}

type sourceSwitchMetrics struct {
	hit, visual, logo, radius, gap float32
}

var (
	desktopSourceSwitch = sourceSwitchMetrics{hit: 32, visual: 32, logo: 20, radius: 8, gap: 8}
	phoneSourceSwitch   = sourceSwitchMetrics{hit: 44, visual: 32, logo: 22, radius: 10, gap: 6}
)

// sourceSwitcher is the row at the top right of a page: the current source
// alone at rest, and the others laid out to its left while the pointer or
// the keyboard is on it.
func (a *app) sourceSwitcher(c *ui.Context) {
	a.sourceSwitcherRow(c, desktopSourceSwitch, false)
}

// phoneSourceSwitcher is the same row on a phone, where tapping the current
// tile opens it and tapping another switches and closes it at once.
func (a *app) phoneSourceSwitcher(c *ui.Context) {
	if a.phoneSearch || a.route.page == pageSettings {
		a.sourceSwitch.open, a.sourceSwitch.closing = false, false
		a.sourceSwitch.order, a.sourceSwitch.total = nil, 0
		return
	}
	a.sourceSwitcherRow(c, phoneSourceSwitch, true)
}

func (a *app) sourceSwitcherRow(c *ui.Context, m sourceSwitchMetrics, mobile bool) {
	infos := source.DefaultRegistry().EnabledSources()
	st := &a.sourceSwitch
	st.mobile = mobile
	if len(infos) == 0 {
		st.open, st.closing, st.order, st.total = false, false, nil, 0
		return
	}
	active := source.DefaultRegistry().ActiveID()
	_, ok := sourceInfo(infos, active)
	if !ok {
		active = infos[0].ID
	}
	right, top, height, reserve := a.sourceSwitchPlace(c, m, mobile)
	limit := a.sourceSwitchLimit(c, m, right, reserve, mobile, len(infos))

	row := ui.Row(c.Key("source-switch")).Absolute().Top(top).Right(right).Height(height).
		AlignItems(ui.Center).Role(ui.RoleRadioGroup).Label("音源").FocusGroup(ui.Horizontal)

	now := c.Now()
	justOpened := false
	if mobile {
		// A phone has no hover, so only taps and the outside catcher open
		// and close the row. Its clicks focus a tile, which must not keep
		// it open after a switch has asked for it to close.
		if st.animate {
			st.animate = false
			justOpened = true
		}
		if st.closing && !now.Before(st.closeAt) {
			st.closing, st.order, st.total = false, nil, 0
		} else if st.closing {
			c.After(st.closeAt.Sub(now))
		}
	} else {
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
			delay := sourceSwitchDelay(activeAt+1, st.open, mobile)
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
				delay = sourceSwitchDelay(abs(i-activeAt), st.open, mobile)
			}
			tile := a.sourceTile(c, m, info, on, st.open, show, delay, first, mobile, infos, justOpened)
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

func (a *app) sourceSwitchPlace(c *ui.Context, m sourceSwitchMetrics, mobile bool) (right, top, height, reserve float32) {
	if mobile {
		_, _, _, safeRight := c.SafeArea()
		n := a.phoneSourceActions()
		right = safeRight + 12 + float32(n)*38 + float32(max(n-1, 0))*4
		if n > 0 {
			right += 6
		}
		bar := float32(52)
		_, safeTop, _, _ := c.SafeArea()
		if a.route.page == pageHome {
			bar = 58
		}
		top = safeTop + 4 + (bar-m.hit)/2
		height = m.hit
		reserve = 44 + 8
		return right, top, height, reserve
	}
	right = 20
	if a.drawsWindowControls() && !a.nowPlaying && !a.npOpen {
		right += 3*32 + 2*2 + 8
	}
	height = a.topBar(c)
	reserve = 96 + 8
	return right, 0, height, reserve
}

// phoneSourceActions is how many icons the skin's phone bar holds at its
// right, which the switcher sits just before.
func (a *app) phoneSourceActions() int {
	if a.phoneSearch {
		return 0
	}
	switch a.route.page {
	case pageHome:
		return 2
	case pagePlaylist, pageArtist, pageAlbum:
		return 1
	}
	return 0
}

// sourceSwitchLimit is how many source logos fit before the row has to end
// in the more tile: the design's five on a desktop, four on a phone, and
// fewer where the window leaves no room.
func (a *app) sourceSwitchLimit(c *ui.Context, m sourceSwitchMetrics, right, reserve float32, mobile bool, total int) int {
	width, _ := c.Size()
	if !mobile {
		width -= a.shell().SidebarWidth
	}
	avail := width - right - reserve
	slots := int((avail + m.gap) / (m.hit + m.gap))
	cap := 5
	if mobile {
		cap = 4
	}
	if slots > cap+1 {
		slots = cap + 1
	}
	if slots < 1 {
		slots = 1
	}
	if mobile {
		// Four sources fit on a phone; the fifth case is four plus "more",
		// so even a fifth source leaves the more tile its slot.
		if slots == 1 || total <= slots-1 {
			return min(total, slots)
		}
		return slots - 1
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

func sourceSwitchDelay(distance int, opening, mobile bool) time.Duration {
	if opening {
		if distance <= 1 {
			return 0
		}
		step, cap := sourceEnterStagger, sourceEnterStaggerAt
		if mobile {
			step, cap = step/2, cap/2
		}
		return min(time.Duration(distance-1)*step, cap)
	}
	// The current tile leaves at once and each one further left follows,
	// so the row folds from the right.
	step := sourceExitStagger
	if mobile {
		step /= 2
	}
	return time.Duration(distance) * step
}

func (a *app) closeSourceSwitch(c *ui.Context) {
	st := &a.sourceSwitch
	if !st.open && st.closing {
		return
	}
	st.open, st.closing = false, true
	st.animate = false
	st.leaveAt = time.Time{}
	st.closeAt = c.Now().Add(sourceExitDuration + sourceSwitchDelay(max(len(st.order)-1, 0), false, st.mobile))
	c.After(st.closeAt.Sub(c.Now()))
}

func (a *app) sourceSwitchRelease(c *ui.Context) {
	st := &a.sourceSwitch
	if !st.open && !st.closing {
		return
	}
	a.closeSourceSwitch(c)
}

// sourceTile is one source in the switcher: its 32 square, its logo and its
// state. A phone gives it a 44 hit area around the same 32 square.
func (a *app) sourceTile(c *ui.Context, m sourceSwitchMetrics, info source.SourceInfo, on, expanded bool, show float32, delay time.Duration, first, mobile bool, infos []source.SourceInfo, justOpened bool) ui.Element {
	name := sourceDisplayName(info)
	tip := name
	if on {
		tip = "当前音源：" + name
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
			sourceMark(c, info.ID, name, m.logo, fg, weight)
		})
	})
	if b.Clicked() {
		if mobile && on && !expanded && len(infos) > 1 {
			a.sourceSwitch.order = sourceSwitchOrder(infos, info.ID, len(infos))
			a.sourceSwitch.open, a.sourceSwitch.closing = true, false
			a.sourceSwitch.total = len(infos)
			a.sourceSwitch.animate = true
		} else {
			a.switchMusicSource(info.ID)
			if mobile {
				a.closeSourceSwitch(c)
			}
		}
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
