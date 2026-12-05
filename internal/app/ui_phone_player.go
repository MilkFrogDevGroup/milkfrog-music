package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
)

var phoneTabMotion = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.CubicBezier(.25, .10, .25, 1)}

type phoneNowState struct {
	lyrics, hideTranslation, playlists bool
	glow                               phoneGlowState
	scroll                             ui.ScrollState
	lines                              ui.ListState
	playlistTrack                      netease.Track
	browseHeld                         bool
	browseUntil                        time.Time
	first                              *lyrics.Line
	follow, reveal                     int
	tabOffset                          ui.Point
	tabWidth                           float32
	tabLyrics                          bool
	tabSliding                         bool
}

func (s *phoneNowState) open() {
	s.lyrics, s.playlists = false, false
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
	art := a.art.get(netease.Sized(tr.Album.PicURL, 600), false)
	if art != nil || tr.Album.PicURL == "" {
		a.npArt = art
	}
	tint := ui.RGB(120, 120, 130)
	if a.npArt != nil && !a.npArt.failed {
		tint = a.npArt.tint
	}
	top, right, bottom, left := c.SafeArea()
	moving := open && a.pl.Playing() && !a.pl.Loading() && c.WindowActive()
	// The position still comes from the player. Don't run decorative loops
	// or rebuild lyrics underneath a moving page or a modal sheet.
	moving = moving && settled && !a.phoneNow.tabSliding && !a.queueSheet && !a.commentsSheet && !a.phoneNow.playlists
	if moving {
		c.After(250 * time.Millisecond)
	}
	ui.Box(c.Key("milk-now")).Absolute().Top(0).Right(0).Bottom(0).Left(0).TextColor(white).Children(func() {
		a.phoneNow.glow.background(c, tint, moving)
		shade := ui.Pose{}
		if a.phoneNow.lyrics {
			shade.Fade = 1
		}
		ui.Box(c.Key("shade")).Absolute().Top(0).Right(0).Bottom(0).Left(0).PassThrough().
			Background(ui.RGB(0, 0, 0).Alpha(.32)).AnimatePose(shade, phoneTabMotion)
		// The glow switches between one and two children. Keep the content's
		// identity independent of those siblings so pausing it cannot remount
		// the track (and restart its animation) during a tab switch.
		ui.Column(c.Key("content")).Absolute().Top(0).Right(0).Bottom(0).Left(0).Padding(top+6, 20+right, bottom+10, 20+left).Children(func() {
			a.phonePlayerNav(c)
			a.phonePlayerPages(c, tr, art, open, moving)
		})
	})
}

// Both pages keep their layout and local widget state on a single track. Only
// the track moves: no per-page fades, remounts or DragOffset reads rebuilding
// the lyric list on every animation frame.
func (a *app) phonePlayerPages(c *ui.Context, tr *netease.Track, art *artwork, open, moving bool) {
	s := &a.phoneNow
	viewport := ui.Box(c.Key("tab-viewport")).FillWidth().Grow(1).MinHeight(0).Clip()
	width := viewport.Bounds().W
	if width <= 0 {
		w, _ := c.Size()
		_, right, _, left := c.SafeArea()
		width = max(1, w-40-left-right)
	}
	if s.tabWidth != width || s.tabLyrics != s.lyrics {
		// Resize/orientation changes retain the selected page; a tab click
		// changes only the track's destination, never the pages' identities.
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
				lyricsPage := p.X < -width/2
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
				page := ui.Column(c.Key(lyricsPage)).Width(width).Shrink(0).FillHeight().MinHeight(0).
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

func (a *app) phoneShowLyrics(on bool) {
	a.phoneNow.lyrics = on
}

func (a *app) phonePlayerNav(c *ui.Context) {
	ui.Row(c).FillWidth().Height(44).Shrink(0).AlignItems(ui.Center).Children(func() {
		label := "收起播放页面"
		if a.phoneNow.lyrics {
			label = "关闭歌词"
		}
		phoneNPIcon(c.Key("close"), iconDown, label, 21, white.Alpha(.8), func() { a.nowPlaying = false })
		ui.Box(c).Grow(1)
		ui.Row(c).Height(34).Radius(18).Background(white.Alpha(.08)).PaddingX(3).AlignItems(ui.Center).Children(func() {
			for _, tab := range []struct {
				lyrics bool
				text   string
			}{{false, "封面"}, {true, "歌词"}} {
				selected := a.phoneNow.lyrics == tab.lyrics
				fg, bg := white.Alpha(.5), ui.Transparent
				if selected {
					fg, bg = white, white.Alpha(.13)
				}
				ui.ButtonBase(c.Key(tab.lyrics)).Label("切换到" + tab.text).Checked(selected).Height(28).PaddingX(15).Radius(14).Background(bg).TextColor(fg).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tab.text).FontSize(12).FontWeight(600)
				}).OnClick(func() { a.phoneShowLyrics(tab.lyrics) })
			}
		})
		ui.Box(c).Grow(1)
		if a.phoneNow.lyrics {
			phoneNPIcon(c.Key("queue"), iconQueue, "打开播放队列", 21, white.Alpha(.8), func() { a.queueSheet = true })
		} else {
			ui.Box(c).Size(44, 44).Shrink(0)
		}
	})
}

func phonePlayerArt(c *ui.Context, art *artwork, size, radius float32) {
	if bmp := bitmap(art); bmp != nil {
		ui.Image(c, bmp).Size(size, size).Fit(ui.Cover).Radius(radius).Shrink(0)
	} else {
		ui.Box(c).Size(size, size).Radius(radius).Shrink(0).Background(white.Alpha(.10)).Center().Children(func() {
			ui.Icon(c, iconNote).Size(size*.3, size*.3).TextColor(white.Alpha(.45))
		})
	}
}

func (a *app) phoneCoverPage(c *ui.Context, tr *netease.Track, art *artwork, moving bool) {
	w, h := c.Size()
	_, right, _, left := c.SafeArea()
	size := max(1, min(w-40-left-right, h*.43, max(120, h-425), 420))
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Box(c).Height(24).Shrink(0)
		ui.ButtonBase(c.Key("art")).Label("查看歌词").Size(size, size).AlignSelf(ui.Center).Radius(12).Shrink(0).OnClick(func() { a.phoneShowLyrics(true) }).Children(func() {
			phonePlayerArt(c, art, size, 12)
		})
		ui.Box(c).Grow(1).MinHeight(18)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(7).Children(func() {
				ui.Text(c, tr.Name).FontSize(24).FontWeight(750).LineHeight(1.18).MaxLines(2)
				a.artistLinks(c, tr, white.Alpha(.67), white, true).FontSize(16).LineHeight(1.35).SingleLine()
			})
			phoneNPIcon(c.Key("add"), phoneNPPlus, "添加到歌单", 29, white, func() {
				if a.profile == nil {
					a.openLogin()
					return
				}
				a.phoneNow.playlistTrack = *tr
				a.phoneNow.playlists = true
			}).ContextMenu(func(m *ui.Menu) {
				if m.Item("查看评论").Chosen() {
					a.commentsSheet = true
				}
				m.Separator()
				a.songItems(tr, 0)(m)
			})
		})
		ui.Box(c).Height(14).Shrink(0)
		ui.Column(c).FillWidth().Shrink(0).Children(func() {
			a.phoneProgress(c.Key("progress"), moving)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				pos := a.pl.Position()
				if a.npScrub.held {
					pos = secs(a.npScrub.v)
				}
				ui.Text(c, clock(pos)).FontSize(12).TextColor(white.Alpha(.64))
				ui.Box(c).Grow(1)
				ui.Text(c, clock(a.pl.Duration())).FontSize(12).TextColor(white.Alpha(.64))
			})
		})
		ui.Row(c).FillWidth().Height(92).Shrink(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			a.phoneMode(c.Key("mode"))
			phoneNPIcon(c.Key("prev"), phoneNPPrev, "上一首", 28, white, a.pl.Prev)
			ui.ButtonBase(c.Key("play")).Label("播放/暂停").Size(68, 68).Shrink(0).Radius(34).Background(white.Alpha(.94)).TextColor(ui.Hex("#34303e")).Center().Children(func() {
				ui.Icon(c, a.phonePlayIcon()).Size(30, 30)
			}).OnClick(a.pl.TogglePlay)
			phoneNPIcon(c.Key("next"), phoneNPNext, "下一首", 28, white, a.pl.Next)
			phoneNPIcon(c.Key("queue"), iconQueue, "打开播放队列", 23, white.Alpha(.8), func() { a.queueSheet = true })
		})
	})
}

func (a *app) phonePlayIcon() *ui.SVG {
	if a.pl.Playing() {
		return phoneNPPause
	}
	return phoneNPPlay
}

func (a *app) phoneMode(c *ui.Context) {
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
	phoneNPIcon(c, icon, "播放模式："+label, 21, tint, func() {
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
	bg := ui.Hex("#282631")
	a.phonePlaybackSheet(c.Key("milk-playlists"), &a.phoneNow.playlists, "选择要添加的歌单", .53, bg, func() {
		ui.Column(c).Fill().Padding(12, 20, 10, 20).TextColor(white).Children(func() {
			ui.Text(c, "添加到歌单").FontSize(20).Bold().Margin(8, 0, 12, 0)
			ui.Scroll(c).Grow(1).Children(func() {
				ui.Button(c.Key("new"), "新建歌单…").OnClick(func() { a.phoneNow.playlists = false; a.newPlaylist(&tr) })
				for i := range a.mine {
					p := &a.mine[i]
					if p.SpecialType != 5 {
						a.playlistRow(c.Key(p.ID), p).OnClick(func() { a.phoneNow.playlists = false; a.addTo(p.ID, &tr) })
					}
				}
			})
		})
	})
}
