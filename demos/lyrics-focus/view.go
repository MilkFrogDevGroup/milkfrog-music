package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

var white = ui.RGB(255, 255, 255)
var iconClose = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="m6 6 12 12M18 6 6 18" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/></svg>`))
var iconPause = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><rect x="5" y="4" width="4" height="16" rx="1.6" fill="currentColor"/><rect x="15" y="4" width="4" height="16" rx="1.6" fill="currentColor"/></svg>`))
var iconPlay = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M7 4 20 12 7 20Z" fill="currentColor"/></svg>`))
var iconNext = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M5 4 17 12 5 20Z" fill="currentColor"/><rect x="17" y="4" width="3" height="16" rx="1" fill="currentColor"/></svg>`))
var iconHeart = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M12 21 3.5 12.5C-3 5.5 7-1 12 6c5-7 15-.5 8.5 6.5Z" fill="currentColor"/></svg>`))
var iconHeartOutline = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="m12 21-8-8C-2 6 7 0 12 6c5-6 14 0 8 7Z" fill="none" stroke="currentColor" stroke-width="1.7"/></svg>`))

func iconButton(c *ui.Context, label string, icon *ui.SVG, size float32, color ui.Color) ui.Element {
	return ui.ButtonBase(c).Size(44, 44).Radius(22).Label(label).TextColor(color).AlignItems(ui.Center).Justify(ui.Center).Children(func() { ui.Icon(c, icon).Size(size, size) })
}

func (a *demo) view(c *ui.Context) {
	theme := *ui.DarkTheme()
	theme.Font = a.font
	c.SetTheme(&theme)
	darkBars := !a.closed || a.palette().dark
	barStyle := "dark-icons"
	if darkBars {
		barStyle = "light-icons"
	}
	if a.setSystemBars != nil && a.systemBarStyle != barStyle {
		a.systemBarStyle = barStyle
		a.setSystemBars(darkBars)
	}
	now := c.Now()
	if a.anchor.IsZero() {
		a.anchor = now
	}
	pos := a.at(now)
	if pos >= a.current().duration && a.playing {
		a.finish(now)
		pos = a.at(now)
	}
	a.syncMedia(now)
	active := a.lineAt(pos)
	top, right, bottom, left := c.SafeArea()
	ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Background(ui.RGB(147, 129, 173)).TextColor(white).Children(func() {
		if a.closed {
			a.glow.tick(now, false)
			if a.page == "home" {
				a.home(c, top, right, bottom, left)
			} else if a.page == "playlist" {
				a.playlistView(c, top, right, bottom, left)
			} else if a.page == "search" {
				a.searchView(c, top, right, bottom, left)
			} else if a.page == "radio" {
				a.radioView(c, top, right, bottom, left)
			} else if a.page == "settings" {
				a.settingsView(c, top, right, bottom, left)
			} else {
				a.browse(c, top, right, bottom, left)
			}
			a.nowPlayingBar(c.Key("mini-player"), right, bottom, left)
			return
		}
		a.background(c, a.playing && c.WindowActive())
		if a.playerPage == "cover" {
			ui.Box(c.Key("cover-shade")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Background(ui.RGB(0, 0, 0).Alpha(.32))
		}
		ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Padding(top+6, 20+right, bottom+10, 20+left).Children(func() {
			a.playerNavigation(c)
			if a.playerPage == "cover" {
				a.coverPlayer(c, pos)
				return
			}
			a.header(c)
			ui.Box(c).Height(18).Shrink(0)
			a.lyrics(c, active)
			a.controls(c, pos)
		})
	})
	if a.playing && !a.closed && c.WindowActive() {
		c.After(250 * time.Millisecond)
	}
	if a.playing && a.closed && c.WindowActive() {
		c.After(time.Duration(max(.01, a.current().duration-pos) * float64(time.Second)))
	}
	a.sheets(c, bottom)
	if !a.closed || a.page != "search" {
		c.OnShortcut(0, ui.KeySpace, func() { a.toggle(c.Now()) })
	}
}
func (a *demo) header(c *ui.Context) {
	t := a.current()
	ui.Row(c).FillWidth().Height(66).Shrink(0).AlignItems(ui.Center).Gap(14).Children(func() {
		ui.Image(c, t.cover).Size(49, 49).Radius(6).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, t.title).FontSize(16).FontWeight(600).SingleLine()
			ui.ButtonBase(c).Justify(ui.Start).Label("查看歌手").OnClick(func() { a.closed = true; a.page = "artist" }).Children(func() {
				ui.Text(c, t.artist).FontSize(12).SingleLine().TextColor(white.Alpha(.60))
			})
		})
		icon, color := iconHeartOutline, white.Alpha(.65)
		if a.saved[a.trackKey()][0] {
			icon, color = iconHeart, ui.RGB(234, 89, 91)
		}
		iconButton(c.Key("like"), "喜欢歌曲", icon, 22, color).Checked(a.saved[a.trackKey()][0]).OnClick(func() { a.toggleSaved(0) })
	})
}
func (a *demo) lyrics(c *ui.Context, active int) {
	width, _ := c.Size()
	_, right, _, left := c.SafeArea()
	width = max(100, width-40-left-right)
	var current ui.Element
	scroll := ui.Scroll(c.Key("lyrics")).Grow(1).FillWidth().MinHeight(0).TrackScroll(&a.scroll).Scrollbars(false).
		MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: white.Alpha(0), At: 0}, {Color: white, At: .08}, {Color: white, At: .80}, {Color: white.Alpha(0), At: 1},
		}})
	scroll.Children(func() {
		ui.Column(c).FillWidth().Gap(24).PaddingY(70).Children(func() {
			for i, l := range a.current().lines {
				color := white.Alpha(.36)
				if i == active {
					color = white
				}
				b := ui.ButtonBase(c.Key(i)).FillWidth().Column().AlignItems(ui.Start).Gap(6).TextColor(color).Label(l.text)
				b.Children(func() {
					a.timedText(c, i, width)
					if a.romanized && l.romaji != "" {
						ui.Text(c, l.romaji).FontSize(13).LineHeight(1.3).TextColor(color.Alpha(.72))
					}
					if a.translated && l.translation != "" {
						ui.Text(c, l.translation).FontSize(17).FontWeight(600).LineHeight(1.35).TextColor(color.Alpha(.78))
					}
				})
				b.OnClick(func() { a.seek(l.at, c.Now()) })
				if i == active {
					current = b
				}
			}
			ui.Box(c).Height(230)
		})
	})
	sig := active + a.song*100
	if a.translated {
		sig += 1000
	}
	if a.romanized {
		sig += 2000
	}
	if sig != a.follow && current.Valid() {
		box, lb := scroll.Bounds(), current.Bounds()
		if box.H > 0 && lb.H > 0 {
			target := max(0, lb.Y-box.Y+a.scroll.Y-box.H*.20)
			a.scroll.ScrollTo(0, target, ui.Animation{Duration: 650 * time.Millisecond})
			a.follow = sig
		} else {
			c.AnimationFrame()
		}
	}
}
func (a *demo) controls(c *ui.Context, pos float64) {
	ui.Column(c).FillWidth().Shrink(0).Gap(10).Children(func() {
		a.progress(c, pos)
		ui.Row(c).FillWidth().Height(58).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Height(54).PaddingX(5).Radius(28).Background(white.Alpha(.12)).AlignItems(ui.Center).Children(func() {
				iconButton(c.Key("previous"), "上一首", iconPrevious, 22, white).OnClick(func() { a.skip(-1, c.Now()) })
				a.playControl(c.Key("play"), 27)
				iconButton(c.Key("next"), "下一首", iconNext, 22, white).OnClick(func() { a.skip(1, c.Now()) })
			})
			ui.Box(c).Grow(1).MinWidth(4)
			a.modeButton(c.Key("mode"))
			if a.current().hasRomaji() {
				a.languageButton(c.Key("romaji"), "罗马音", "音", a.romanized, func() { a.romanized = !a.romanized })
			}
			a.languageButton(c.Key("translation"), "翻译", "译", a.translated, func() { a.translated = !a.translated })
		})
	})
}
func (a *demo) languageButton(c *ui.Context, label, text string, on bool, fn func()) {
	col, bg := white.Alpha(.45), white.Alpha(.05)
	if on {
		col, bg = white.Alpha(.95), white.Alpha(.15)
	}
	ui.ButtonBase(c).Size(44, 44).Radius(14).Label(label).Checked(on).Background(bg).TextColor(col).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, text).FontSize(17).FontWeight(550)
		if on {
			ui.Box(c).Absolute().Top(6).Right(6).Size(3, 3).Radius(2).Background(white.Alpha(.9))
		}
	}).OnClick(fn)
}
func (a *demo) progress(c *ui.Context, pos float64) {
	if !a.held && !a.scrubbed {
		a.scrub = pos
	}
	s := ui.SliderBase(c.Key("progress"), &a.scrub, 0, a.current().duration).FillWidth().Height(24).FocusRing(false).Label("播放进度")
	s.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button == 0 {
				a.held = true
			}
		case ui.InputPointerUp:
			a.held = false
		}
		return false
	})
	switch {
	case a.held:
		a.scrubbed = true
	case a.scrubbed:
		a.scrubbed = false
		a.seek(a.scrub, c.Now())
	case s.Changed():
		a.seek(a.scrub, c.Now())
	}
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		v := pos
		if a.held {
			v = a.scrub
		}
		bar := ui.Rect{X: r.X + 3, Y: r.Y + r.H/2 - 1.5, W: r.W - 6, H: 3}
		p.Fill(bar, white.Alpha(.18), 1)
		bar.W *= float32(v / a.current().duration)
		p.Fill(bar, white.Alpha(.95), 1.5)
		p.Fill(ui.Rect{X: bar.X + bar.W - 3.5, Y: bar.Y - 2, W: 7, H: 7}, white, 3.5)
	})
}
