package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/player"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

const pagePad = 40

// narrowWidth is the content width below which a page folds from a grid to
// one column.
const narrowWidth = 520

// sideWidth is the room the sidebar takes beside a page, none of it on a
// phone.
func (a *app) sideWidth() float32 {
	return a.m().side
}

// narrow reports whether the page beside the sidebar has room for only one
// column. A phone is always one column and keeps its own layout.
func (a *app) narrow(c *ui.Context) bool {
	if phone {
		return false
	}
	w, _ := c.Size()
	return w-a.sideWidth()-2*a.pad() < narrowWidth
}

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(c *ui.Context, min float32) int {
	if a.narrow(c) {
		return 1
	}
	w, _ := c.Size()
	inner := w - a.sideWidth() - 2*a.pad()
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(c *ui.Context, title, sub string) {
	// A phone holds a heading one step smaller than a desktop does, and it
	// repeats the name the bar along its top already says: the line under
	// it stays, the name goes.
	d := skin.Heading{Title: title, Sub: sub, Size: a.m().heading}
	if phone && strings.Trim(title, "“”") == a.pageTitle() {
		if sub == "" {
			return
		}
		d.Compact = true
	}
	a.styleOf().Heading(a.env(c), d)
}

func (a *app) section(c *ui.Context, title string) ui.Element {
	m := a.m()
	return a.styleOf().Section(a.env(c), skin.Section{Title: title, Size: m.section}).Margin(m.sectionTop, 0, 14, 0)
}

func (a *app) homePage(c *ui.Context) {
	e := a.pageEnv(c)
	e.Skeleton = func(c *ui.Context) { a.homeSkeleton(c, a.pageShimmer(c)) }
	a.pages().Home(e, a.homeScene(c))
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage(c *ui.Context) {
	e := a.pageEnv(c)
	e.Skeleton = func(c *ui.Context) { a.chartsSkeleton(c) }
	a.pages().Charts(e, a.chartsScene())
}

// chartsSkeleton stands in for the charts while they load: the cards of the
// top, then the bands of the rest of them.
func (a *app) chartsSkeleton(c *ui.Context) {
	s := a.pageShimmer(c)
	a.chartCardsSkeleton(c, s)
	a.section(c, "全部榜单")
	a.playlistCardsSkeleton(c, s, a.columns(c, 150)*2, 150, true)
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(c *ui.Context, pl *catalogPlaylist) {
	if a.coverCard(c, pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq, func() { a.loadPlaylist(catalogRef(pl.ID), true) }) {
		a.open(route{page: pagePlaylist, ref: catalogRef(pl.ID)})
	}
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
func (a *app) coverCard(c *ui.Context, name, cover string, playCount float64, sub string, play func()) bool {
	count := ""
	if playCount > 0 {
		count = plays(playCount)
	}
	d := skin.Card{Name: name, Sub: sub, Cover: skin.Cover{URL: cover, PX: 400}, PlayCount: count, Play: play}
	return a.styleOf().PlaylistCard(a.env(c), d).Clicked()
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(c *ui.Context, url string, px int, radius ...float32) {
	bmp := bitmap(a.art.get(artworkSize(url, px), false))
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius...)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.palette(c).Hover)
	}
	box.Children(func() { artImageCorners(c, bmp, in, radius...) })
}

func (a *app) playlistPage(c *ui.Context) {
	ref := a.route.ref
	pl := a.playlists[ref]
	if pl == nil {
		if !a.loadingPl[ref] {
			a.centered(c, a.plErr[ref], func() { a.loadPlaylist(ref, false) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	if phone {
		a.trackRows(c, pl.Tracks, true, func(c *ui.Context) { a.playlistHeader(c, pl) })
		return
	}
	a.pages().Playlist(a.pageEnv(c), a.playlistScene(routeLegacyID(a.route), pl))
}

// playlistScene describes a playlist's page as the skin draws it.
func (a *app) playlistScene(id int64, pl *catalogPlaylist) scene.Playlist {
	kind := "PLAYLIST"
	if pl.UpdateFreq != "" {
		kind = "榜单 · " + pl.UpdateFreq
	}
	var meta []string
	if pl.Creator.Nickname != "" {
		meta = append(meta, pl.Creator.Nickname)
	}
	meta = append(meta, fmt.Sprintf("%d 首", len(pl.Tracks)))
	if pl.PlayCount > 0 {
		meta = append(meta, plays(pl.PlayCount)+" 次播放")
	}
	cur := a.pl.Current()
	songs := make([]scene.Track, len(pl.Tracks))
	for i := range pl.Tracks {
		tr := &pl.Tracks[i]
		songs[i] = scene.Track{
			ID: tr.ID, Number: i + 1, Title: tr.Name, Alias: firstAlias(tr.Alias),
			Artists: sceneLinks(tr, tr.Artists), Album: sceneAlbum(tr),
			Picture: scene.Picture{URL: tr.Album.PicURL, PX: 96}, Covers: true,
			Length: clock(tr.Length()), Playing: cur != nil && cur.ID == tr.ID,
			Playable: a.canPlay(tr), Like: a.likeOf(tr), Reason: tr.Reason,
			Play: scene.Action{Kind: scene.PlayAt, Target: scene.Target{Page: scene.PagePlaylist, ID: id, Index: i}},
			Menu: a.collectionMenu(tr, id),
		}
	}
	return scene.Playlist{
		Upload: a.privateDownloadAction(scene.Target{Page: scene.PagePlaylist, ID: id}, len(pl.Tracks) == 0 || a.route.ref.Source.Private()),
		Kind:   kind, Title: pl.Name, Picture: scene.Picture{URL: pl.Cover(), PX: 600},
		Meta: strings.Join(meta, " · "), Description: strings.TrimSpace(pl.Description), Songs: songs,
		Play:    scene.Action{Kind: scene.PlayList, Target: scene.Target{Page: scene.PagePlaylist, ID: id}},
		Shuffle: scene.Action{Kind: scene.ShuffleList, Target: scene.Target{Page: scene.PagePlaylist, ID: id}},
		Savable: a.savable(pl), Saved: a.isSaved(pl),
		Save:  scene.Action{Kind: scene.SavePlaylist, Target: scene.Target{Page: scene.PagePlaylist, ID: id}},
		Heart: pl.SpecialType == 5 && a.route.ref.Source == source.SourceNetEase, HeartOn: a.pl.Radio() == heartRadio, HeartStarting: a.radioStarting == heartRadio,
		HeartAction: scene.Action{Kind: scene.HeartRadio, Target: scene.Target{Page: scene.PagePlaylist, ID: id}},
		Editable:    a.editable(pl.ID) != nil,
		Rename:      scene.Action{Kind: scene.RenamePlaylist, Target: scene.Target{Page: scene.PagePlaylist, ID: id}},
		Delete:      scene.Action{Kind: scene.DeletePlaylist, Target: scene.Target{Page: scene.PagePlaylist, ID: id}},
	}
}

func (a *app) playlistHeader(c *ui.Context, pl *catalogPlaylist) {
	if phone {
		a.playlistHeaderPhone(c, pl)
		return
	}
	kind := "PLAYLIST"
	if pl.UpdateFreq != "" {
		kind = "榜单 · " + pl.UpdateFreq
	}
	var meta []string
	if pl.Creator.Nickname != "" {
		meta = append(meta, pl.Creator.Nickname)
	}
	meta = append(meta, fmt.Sprintf("%d 首", len(pl.Tracks)))
	if pl.PlayCount > 0 {
		meta = append(meta, plays(pl.PlayCount)+" 次播放")
	}
	// The liked songs keep the artwork NetEase makes for them, as every
	// other playlist does in either skin: a flat heart here hid the covers
	// of the songs just liked.
	a.styleOf().Collection(a.env(c), skin.Collection{
		Kind: kind, Title: pl.Name, Cover: skin.Cover{URL: pl.Cover(), PX: 600}, Bottom: 26,
		Meta:        func(c *ui.Context) { ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(a.palette(c).Muted) },
		Description: strings.TrimSpace(pl.Description),
		Actions:     func(c *ui.Context) { a.playlistActions(c, pl) },
	})
}

// playlistHeaderPhone shares the compact artist and album layout.
func (a *app) playlistHeaderPhone(c *ui.Context, pl *catalogPlaylist) {
	kind := "PLAYLIST"
	if pl.UpdateFreq != "" {
		kind = "榜单 · " + pl.UpdateFreq
	}
	var meta []string
	if pl.Creator.Nickname != "" {
		meta = append(meta, pl.Creator.Nickname)
	}
	meta = append(meta, fmt.Sprintf("%d 首", len(pl.Tracks)))
	if pl.PlayCount > 0 {
		meta = append(meta, plays(pl.PlayCount)+" 次播放")
	}
	a.styleOf().Collection(a.env(c), skin.Collection{
		Kind: kind, Title: pl.Name, Cover: skin.Cover{URL: pl.Cover(), PX: 240}, Compact: true,
		Description: strings.TrimSpace(pl.Description), Expanded: a.collectionExpanded,
		Meta:     func(c *ui.Context) { ui.Text(c, strings.Join(meta, " · ")).FontSize(11).TextColor(a.palette(c).Muted) },
		OnExpand: func() { a.collectionExpanded = !a.collectionExpanded },
	})
	a.phoneTrackHeading(c, "歌曲", pl.Tracks, func(m *ui.Menu) {
		if act := a.privateDownloadAction(scene.Target{Page: scene.PagePlaylist, ID: pl.ID}, len(pl.Tracks) == 0 || a.route.ref.Source.Private()); act.Valid() && m.Item(privateDownloadLabel).Chosen() {
			a.do(act)
		}
		if len(pl.Tracks) > 0 && m.Item("随机播放").Chosen() {
			a.playCollection(pl.Tracks, true)
		}
		if a.savable(pl) {
			label := "收藏"
			if a.isSaved(pl) {
				label = "取消收藏"
			}
			if m.Item(label).Chosen() {
				a.toggleSaved(*pl)
			}
		}
		if pl.SpecialType == 5 && a.route.ref.Source == source.SourceNetEase {
			if a.pl.Radio() == heartRadio {
				if m.Item("退出心动模式").Chosen() {
					a.exitRadio()
				}
			} else if m.Item("心动模式").Chosen() {
				a.startHeartMode()
			}
		}
		if mine := a.editable(pl.ID); mine != nil {
			m.Separator()
			if m.Item("重命名…").Chosen() {
				a.startRename(mine)
			}
			if m.Item("删除歌单…").Chosen() {
				a.confirmDelete(mine)
			}
		}
	})
}

func (a *app) playlistActions(c *ui.Context, pl *catalogPlaylist) {
	p := a.palette(c)
	shuffle, heart := "随机播放", "心动模式"
	if pillButton(c.Key("play"), iconPlay, "播放", p.Accent, p.OnAccent).Clicked() {
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.playQueue(pl.Tracks)
	}
	if pillButton(c.Key("shuffle"), iconShuffle, shuffle, p.Hover.Over(p.BG), p.Text).Clicked() {
		if !a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.playQueue(pl.Tracks)
	}
	if a.savable(pl) {
		icon, label := iconPlus, "收藏"
		if a.isSaved(pl) {
			icon, label = iconCheck, "已收藏"
		}
		if pillButton(c.Key("save"), icon, label, p.Hover.Over(p.BG), p.Text).Clicked() {
			a.toggleSaved(*pl)
		}
	}
	if mine := a.editable(pl.ID); mine != nil {
		more := iconButton(c.Key("more"), iconMore, 18, p.Muted, "更多")
		more.Menu(func(m *ui.Menu) {
			if m.Item("重命名…").Chosen() {
				a.startRename(mine)
			}
			m.Separator()
			if m.Item("删除歌单…").Chosen() {
				a.confirmDelete(mine)
			}
		})
	}
	switch {
	case pl.SpecialType != 5:
	case a.pl.Radio() == heartRadio:
		if pillButton(c.Key("heart"), iconX, "退出"+heart, p.Hover.Over(p.BG), p.Text).Clicked() {
			a.exitRadio()
		}
	default:
		label := heart
		if a.radioStarting == heartRadio {
			label = "正在开启…"
		}
		if pillButton(c.Key("heart"), iconHeartFill, label, p.Hover.Over(p.BG), p.Text).Clicked() {
			a.startHeartMode()
		}
	}
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(c *ui.Context, tracks []catalogTrack, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	a.trackRowsPreview(c, tracks, len(tracks), covers, header, footer...)
}

// A collapsed list limits rendering only. Selecting a row still queues the full collection.
func (a *app) trackRowsPreview(c *ui.Context, tracks []catalogTrack, visible int, covers bool, header func(*ui.Context), footer ...func(*ui.Context)) {
	cur := a.pl.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid int64
	if a.route.page == pagePlaylist {
		pid = routeLegacyID(a.route)
	}
	w, _ := c.Size()
	// An album's page has no column of the album its songs are on.
	wide := w-a.sideWidth() > 820 && a.route.page != pageAlbum
	top, bottom := a.insets(c)
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	var programIDs []int64
	for i := range tracks {
		if tr := &tracks[i]; isEpisode(tr) {
			programIDs = append(programIDs, programIDOf(tr))
		}
	}
	a.askProgramLikes(programIDs)
	rows := visible + 1 + len(footer)
	compact := phone && (a.route.page == pagePlaylist || a.route.page == pageArtist || a.route.page == pageAlbum || a.route.page == pageLocal || a.route.page == pageRecent || a.route.page == pageBili)
	inset, gap := a.pageInset(), a.shell().PageGap
	if compact {
		inset, gap = 0, 0
		// The player floats over the foot of the list; its room is below the
		// safe area the padding was measured from.
		bottom += 56
	}
	list := ui.List(c.Key(a.route), &a.trackList, rows, func(i int) {
		if i == 0 {
			ui.Column(c).Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if i > visible {
			footer[i-visible-1](c)
			return
		}
		i--
		tr := &tracks[i]
		playing := cur != nil && cur.ID == tr.ID
		if a.route.page == pageLocal || a.route.page == pageRecent {
			defer func() { ui.Box(c.Key("song-gap")).Height(4) }()
		}
		if compact {
			a.phoneCollectionSong(c.Key(i), tracks, i, pid, playing)
			return
		}
		e := a.env(c.Key(i))
		e.Do = a.do
		e.Bars = func(c *ui.Context) { a.nowPlayingBars(c) }
		row := a.styleOf().TrackRow(e, trackOf(tr, i+1, covers, wide, playing, a.canPlay(tr), a.likeOf(tr)))
		row.ContextMenu(a.collectionItems(tr, pid))
		if row.Clicked() && (a.canPlay(tr) || a.route.page == pageLocal) {
			a.playLibraryRow(tracks, i)
		}
	}).Grow(1).Padding(top+gap, inset, bottom+32, inset).ScrollbarInsets(top, 0, bottom, 0)
	if phone {
		list.TrackScroll(&a.pageScroll)
	}
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.selectedText(c)
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
