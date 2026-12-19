package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

var phoneTabMotion = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.CubicBezier(.25, .10, .25, 1)}

type phoneNowState struct {
	lyrics, hideTranslation, playlists bool
	glow                               phoneGlowState
	scroll                             ui.ScrollState
	lines                              ui.ListState
	playlistTrack                      catalogTrack
	browseHeld                         bool
	browseUntil                        time.Time
	first                              *lyrics.Line
	follow, reveal                     int
	tabOffset                          ui.Point
	tabWidth                           float32
	tabLyrics                          bool
	tabSliding                         bool
	lastTap, burst                     time.Time
	tapID, burstID                     int64
	tapSource                          source.SourceID
	tapPos                             ui.Point
	coverScrub, lyricsScrub            scrubState
}

func (s *phoneNowState) open() {
	s.lyrics, s.playlists = false, false
	s.lastTap, s.burst = time.Time{}, time.Time{}
	s.follow = -2
}

func (s *phoneNowState) resetLyrics(first *lyrics.Line) {
	s.scroll, s.lines = ui.ScrollState{}, ui.ListState{}
	s.first, s.follow, s.reveal = first, -2, -2
	s.browseHeld, s.browseUntil = false, time.Time{}
}

var (
	phoneNPPlus  = strokeIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 7v10M7 12h10"/>`)
	phoneNPPrev  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M19 4 7 12l12 8Z" fill="currentColor"/><rect x="4" y="4" width="3" height="16" rx="1" fill="currentColor"/></svg>`))
	phoneNPNext  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M5 4 17 12 5 20Z" fill="currentColor"/><rect x="17" y="4" width="3" height="16" rx="1" fill="currentColor"/></svg>`))
	phoneNPPlay  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M7 4 20 12 7 20Z" fill="currentColor"/></svg>`))
	phoneNPPause = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><rect x="5" y="4" width="4" height="16" rx="1.6" fill="currentColor"/><rect x="15" y="4" width="4" height="16" rx="1.6" fill="currentColor"/></svg>`))
)

func phoneNPIcon(c *ui.Context, icon *ui.SVG, label string, size float32, color ui.Color, fn func()) ui.Element {
	return ui.ButtonBase(c).Size(44, 44).Shrink(0).Radius(22).Label(label).TextColor(color).Center().Children(func() {
		ui.Icon(c, icon).Size(size, size)
	}).OnClick(fn)
}

func (a *app) phoneNowStage(c *ui.Context, open, settled bool) {
	tr := a.pl.Current()
	art := a.art.get(artworkSize(tr.Album.PicURL, 600), false)
	if art != nil || tr.Album.PicURL == "" {
		a.npArt = art
	}
	tint := ui.RGB(120, 120, 130)
	if a.npArt != nil && !a.npArt.failed {
		tint = a.npArt.tint
	}
	moving := open && a.pl.Playing() && !a.pl.Loading() && c.WindowActive()
	// The position still comes from the player. Don't run decorative loops
	// or rebuild lyrics underneath a moving page or a modal sheet.
	moving = moving && settled && !a.phoneNow.tabSliding && !a.queueSheet && !a.commentsSheet && !a.phoneNow.playlists
	if moving {
		c.After(250 * time.Millisecond)
	}
	a.phoneNowShell(c, moving,
		func(c *ui.Context, showLyrics, moving bool) {
			a.phoneNow.glow.background(c, tint, moving)
			shade := ui.Pose{}
			if showLyrics {
				shade.Fade = 1
			}
			ui.Box(c.Key("shade")).Absolute().Top(0).Right(0).Bottom(0).Left(0).PassThrough().
				Background(ui.RGB(0, 0, 0).Alpha(.32)).AnimatePose(shade, phoneTabMotion)
		},
		func(c *ui.Context) {
			a.phonePlayerPages(c, tr, art, open, moving)
		})
}

// phoneNowShell draws the phone's Now Playing frame from the skin, with the
// song's glow behind it and the cover and lyrics filling the page.
func (a *app) phoneNowShell(c *ui.Context, moving bool, background func(*ui.Context, bool, bool), pages func(*ui.Context)) {
	e := a.env(c)
	e.Do = a.do
	a.pages().PhoneNowPlaying(e, skin.PhoneNow{
		Scene:      scene.PhoneNowPlaying{ShowLyrics: a.phoneNow.lyrics},
		Moving:     moving,
		Background: background,
		Pages:      pages,
	})
}

// Both pages keep their layout and local widget state on a single track. Only
// the track moves: no per-page fades, remounts or DragOffset reads rebuilding
// the lyric list on every animation frame.
func (a *app) phonePlayerPages(c *ui.Context, tr *catalogTrack, art *artwork, open, moving bool) {
	s := &a.phoneNow
	viewport := ui.Box(c.Key("tab-viewport")).FillWidth().Grow(1).MinHeight(0).Clip()
	width := viewport.Bounds().W
	if width <= 0 {
		w, _ := c.Size()
		_, right, _, left := c.SafeArea()
		width = max(1, w-40-left-right)
	}
	if s.tabWidth != width || s.tabLyrics != s.lyrics {
		// Retain both pages across orientation changes and move only the track.
		s.tabWidth, s.tabLyrics = width, s.lyrics
		s.tabOffset = ui.Point{}
		if s.lyrics {
			s.tabOffset.X = -width
		}
	}
	viewport.Children(func() {
		track := ui.Row(c.Key("pages")).Absolute().Left(0).Top(0).Bottom(0).Width(2*width).
			IgnoreInput(!open).Draggable(&s.tabOffset, ui.DraggableOptions{
			Axis: ui.Horizontal, Bounds: &ui.Rect{X: -width, W: width}, Rigid: true,
			Animation: phoneTabMotion,
			Snap: func(p ui.Point) ui.Point {
				// MyGo projects release velocity. Require real travel as well,
				// so a short, fast flick cannot turn a page.
				distance := min(float32(72), width*.20)
				lyricsPage := s.lyrics
				if s.lyrics {
					lyricsPage = s.tabOffset.X < -width+distance || p.X <= -width
				} else {
					lyricsPage = s.tabOffset.X <= -distance && p.X < 0
				}
				s.lastTap = time.Time{}
				if s.lyrics != lyricsPage {
					s.lyrics, s.tabLyrics = lyricsPage, lyricsPage
					c.AnimationFrame()
				}
				if lyricsPage {
					return ui.Point{X: -width}
				}
				return ui.Point{}
			},
		})
		sliding := track.Transitioning() || track.Dragging()
		if sliding && !track.Dragging() {
			// Draggable finishes in paint-only frames. Wake the view once to
			// restore input and playback effects, including while paused.
			c.After(phoneTabMotion.Duration)
		}
		if s.tabSliding != sliding {
			s.tabSliding = sliding
			// Freeze the ambient background and playback ticks for the whole
			// slide, then resume once at rest, not on every animation frame.
			c.AnimationFrame()
		}
		track.Children(func() {
			for _, lyricsPage := range []bool{false, true} {
				selected := s.lyrics == lyricsPage
				page := ui.Column(c.Key(lyricsPage)).Width(width).Shrink(0).FillHeight().MinHeight(0).Clip().
					IgnoreInput(!open || !selected || sliding).AccessHidden(!open || !selected).Cache()
				page.Children(func() {
					active := open && selected && !sliding
					if lyricsPage {
						a.phoneLyricsPage(c, tr, art, moving && active, active)
					} else {
						a.phoneCoverPage(c, tr, art, moving && active)
					}
				})
			}
		})
	})
}

// A drag or a track change must never complete a pending double tap.
func (a *app) tapPhoneCover(tr *catalogTrack, now time.Time, x, y float32) {
	s := &a.phoneNow
	dest := a.heartDestination(tr)
	dx, dy := x-s.tapPos.X, y-s.tapPos.Y
	if s.lastTap.IsZero() || s.tapSource != dest || s.tapID != tr.ID || now.Sub(s.lastTap) > 320*time.Millisecond || dx*dx+dy*dy > 48*48 {
		s.tapSource = dest
		s.lastTap, s.tapID, s.tapPos = now, tr.ID, ui.Point{X: x, Y: y}
		return
	}
	s.lastTap = time.Time{}
	if dest == source.SourceBilibili || dest == "" {
		a.toast = "当前音源暂不支持收藏"
		return
	}
	liked := a.isLiked(tr)
	a.toggleLike(tr)
	if liked == a.isLiked(tr) {
		return
	}
	if liked {
		s.burst = time.Time{}
		a.toast = "已取消收藏"
	} else {
		s.burst, s.burstID = now, tr.ID
	}
}

func phonePlayerArt(c *ui.Context, art *artwork, size, radius float32) {
	phonePlayerArtwork(c, art, size, radius)
}

// phonePlayerArtwork is phonePlayerArt as an element, for a skin that lays
// the cover page out itself.
func phonePlayerArtwork(c *ui.Context, art *artwork, size, radius float32) ui.Element {
	if bmp := bitmap(art); bmp != nil {
		return ui.Image(c, bmp).Size(size, size).Fit(ui.Cover).Radius(radius).Shrink(0)
	}
	return ui.Box(c).Size(size, size).Radius(radius).Shrink(0).Background(white.Alpha(.10)).Center().Children(func() {
		ui.Icon(c, iconNote).Size(size*.3, size*.3).TextColor(white.Alpha(.45))
	})
}

func (a *app) phoneCoverPage(c *ui.Context, tr *catalogTrack, art *artwork, moving bool) {
	e := a.env(c)
	e.Do = a.do
	a.pages().PhoneCover(e, a.phoneCoverScene(tr, art, moving))
}

// phoneCoverScene is the cover page of a phone's Now Playing: what the song
// is, where it has got to, and the parts of the page only the app can draw.
func (a *app) phoneCoverScene(tr *catalogTrack, art *artwork, moving bool) skin.PhoneCover {
	burst := a.phoneNow.burst
	if tr.ID != a.phoneNow.burstID || a.phoneNow.lyrics || !a.isLiked(tr) {
		burst = time.Time{}
	}
	pos := a.pl.Position()
	if a.phoneNow.coverScrub.held {
		pos = secs(a.phoneNow.coverScrub.v)
	}
	return skin.PhoneCover{
		Title:     tr.Name,
		Artists:   phoneCoverLinks(tr),
		Album:     tr.Album.Name,
		AlbumLink: phoneCoverAlbumLink(tr),
		Position:  clock(pos),
		Duration:  clock(a.pl.Duration()),
		Playing:   a.pl.Playing(),
		Moving:    moving,
		Artwork:   func(c *ui.Context, size, radius float32) ui.Element { return phonePlayerArtwork(c, art, size, radius) },
		CoverTap:  func(now time.Time, x, y float32) { a.tapPhoneCover(tr, now, x, y) },
		Burst:     burst,
		Comment: func(c *ui.Context) ui.Element {
			if tr.Ref.Source != source.SourceQQMusic && tr.CatalogID() == 0 {
				return ui.Element{}
			}
			return phoneNPIcon(c.Key("comments"), iconComment, "查看评论", 25, white, func() { a.commentsSheet = true })
		},
		Add: func(c *ui.Context) ui.Element {
			id := playlistDestination(tr)
			if id != source.SourceQQMusic && !id.Private() && (id != source.SourceNetEase || !neteaseAccountShown()) {
				return ui.Element{}
			}
			return phoneNPIcon(c.Key("add"), phoneNPPlus, "添加到歌单", 29, white, func() {
				if id == source.SourceQQMusic && !a.qqAccountLoading && a.qqUser == nil && a.qqAccountErr == "" {
					a.openQQLogin()
					return
				}
				if id == source.SourceNetEase && tr.CatalogID() == 0 && !needsNetRecording(tr) && !isEpisode(tr) {
					a.toast = "未匹配到网易云歌曲"
					return
				}
				if id == source.SourceNetEase && a.profile == nil {
					a.openLogin()
					return
				}
				a.phoneNow.playlistTrack = *tr
				a.phoneNow.playlists = true
			})
		},
		Menu: func(m *ui.Menu) {
			if (tr.CatalogID() > 0 || tr.Ref.Source == source.SourceQQMusic) && m.Item("查看评论").Chosen() {
				a.commentsSheet = true
			}
			m.Separator()
			a.songItems(tr, 0)(m)
		},
		Progress: func(c *ui.Context, moving bool) { a.phoneProgress(c.Key("progress"), &a.phoneNow.coverScrub, moving) },
		Mode:     func(c *ui.Context) ui.Element { return a.phoneMode(c.Key("mode")) },
		Icons:    skin.PhoneCoverIcons{Play: phoneNPPlay, Pause: phoneNPPause, Prev: phoneNPPrev, Next: phoneNPNext},

		TogglePlay: scene.Action{Kind: scene.TogglePlay},
		Previous:   scene.Action{Kind: scene.Previous},
		Next:       scene.Action{Kind: scene.Next},
		Queue:      scene.Action{Kind: scene.OpenQueue},
	}
}

// phoneCoverAlbumLink opens the album under the artists, or the podcast when
// the song is an episode.
func phoneCoverAlbumLink(tr *catalogTrack) skin.Link {
	link := skin.Link{Name: tr.Album.Name}
	podcastID := podcastIDOf(tr)
	switch {
	case podcastID != 0:
		link.Page, link.ID = scene.PagePodcast, podcastID
	case tr.Album.ID != 0:
		link.Page, link.ID = scene.PageAlbum, tr.Album.ID
	}
	return link
}

// phoneCoverLinks names the artists under the cover. A podcast's whole row
// opens the podcast, as its episode's artists do elsewhere.
func phoneCoverLinks(tr *catalogTrack) []skin.Link {
	links := make([]skin.Link, 0, len(tr.Artists))
	podcastID := podcastIDOf(tr)
	for _, ar := range tr.Artists {
		link := skin.Link{Name: ar.Name}
		switch {
		case podcastID != 0:
			link.Page, link.ID = scene.PagePodcast, podcastID
		case ar.ID != 0:
			link.Page, link.ID = scene.PageArtist, ar.ID
		}
		links = append(links, link)
	}
	return links
}

func (a *app) phonePlayIcon() *ui.SVG {
	if a.pl.Playing() {
		return phoneNPPause
	}
	return phoneNPPlay
}

func (a *app) phoneMode(c *ui.Context) ui.Element {
	pl := a.pl
	icon, label, tint := iconRepeat, "列表循环", white.Alpha(.8)
	switch {
	case pl.Shuffle():
		icon, label = iconShuffle, "随机播放"
	case pl.Repeat() == player.RepeatOne:
		icon, label = iconRepeat1, "单曲循环"
	case pl.Repeat() == player.RepeatOff:
		label, tint = "关闭循环", white.Alpha(.46)
	}
	return phoneNPIcon(c, icon, "播放模式："+label, 21, tint, func() {
		switch {
		case pl.Shuffle():
			pl.SetMode(false, player.RepeatOne)
		case pl.Repeat() == player.RepeatAll:
			pl.ToggleShuffle()
		default:
			pl.CycleRepeat()
		}
	})
}

func (a *app) phonePlaylistSheet(c *ui.Context, bottom float32) {
	tr := a.phoneNow.playlistTrack
	dark := a.skinOf().Dark
	a.phoneSheet(c, skin.PhoneSheet{
		Key: "milk-playlists", Open: &a.phoneNow.playlists, Label: "选择要添加的歌单", Detent: .53,
		Background: dark.Sheet,
		Content: func(c *ui.Context) {
			a.onDarkSheet(c, func() {
				ui.Column(c).Fill().Padding(12, 20, 10, 20).TextColor(dark.Text).Children(func() {
					qq := playlistDestination(&tr) == source.SourceQQMusic
					var owner string
					if qq && a.qqUser != nil {
						owner = a.qqUser.Ref.ID
					}
					title := "添加到歌单"
					if qq {
						title = "添加到 QQ 音乐歌单"
					}
					ui.Text(c, title).FontSize(20).Bold().Margin(8, 0, 12, 0)
					ui.Scroll(c).Grow(1).Children(func() {
						lists := a.playlistTargets(&tr, 0)
						switch {
						case !qq:
							ui.Button(c.Key("new"), "新建歌单…").OnClick(func() { a.phoneNow.playlists = false; a.newPlaylist(&tr) })
						case a.qqAccountLoading && len(lists) == 0:
							ui.Text(c, "正在加载歌单…")
						case a.qqAccountErr != "":
							ui.Button(c.Key("retry"), "重新加载歌单").OnClick(a.loadQQAccount)
						case a.qqUser == nil:
							ui.Button(c.Key("login"), "登录 QQ 音乐").OnClick(func() { a.phoneNow.playlists = false; a.openQQLogin() })
						case len(lists) == 0:
							ui.Text(c, "暂无可添加的歌单，请先在 QQ 音乐中创建歌单。")
						}
						for i := range lists {
							p := &lists[i]
							a.playlistRow(c.Key(p.ID), p).OnClick(func() { a.phoneNow.playlists = false; a.addTo(p.ID, &tr, owner) })
						}
					})
				})
			})
		},
	})
}
