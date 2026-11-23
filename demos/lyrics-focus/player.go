package main

import "github.com/egoist/mygo/ui"

var iconPrevious = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M19 4 7 12l12 8Z" fill="currentColor"/><rect x="4" y="4" width="3" height="16" rx="1" fill="currentColor"/></svg>`))
var iconQueue = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M3 5h18M3 11h12M3 17h9m5-3 5 4-5 4Z" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
var iconLoop = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="m17 2 4 4-4 4M3 10V8a2 2 0 0 1 2-2h16M7 22l-4-4 4-4m14 0v2a2 2 0 0 1-2 2H3" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
var iconRepeatOne = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="m17 2 4 4-4 4M3 10V8a2 2 0 0 1 2-2h16M7 22l-4-4 4-4m14 0v2a2 2 0 0 1-2 2H3m7-7 2-1v6" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
var iconPlus = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" stroke-width="1.7"/><path d="M12 7v10M7 12h10" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/></svg>`))
var iconCheck = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" stroke-width="1.7"/><path d="m7.5 12 3 3 6-6" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
var iconLiveUpdates = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><rect x="3" y="7" width="18" height="10" rx="5" fill="none" stroke="currentColor" stroke-width="1.7"/><path d="M7 12h2m3-2v4m3-3v2m3-1h.1" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/></svg>`))
var iconDown = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="m6 9 6 6 6-6" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>`))

func (a *demo) playerNavigation(c *ui.Context) {
	ui.Row(c).FillWidth().Height(44).Shrink(0).AlignItems(ui.Center).Children(func() {
		label := "关闭歌词"
		if a.playerPage == "cover" {
			label = "收起播放页面"
		}
		iconButton(c.Key("close"), label, iconDown, 21, white.Alpha(.8)).OnClick(func() {
			a.closed = true
			if a.page == "" {
				a.openPage("artist")
			}
		})
		ui.Box(c).Grow(1)
		ui.Row(c).Height(34).Radius(18).Background(white.Alpha(.08)).PaddingX(3).AlignItems(ui.Center).Children(func() {
			for _, tab := range []struct{ id, title string }{{"cover", "封面"}, {"lyrics", "歌词"}} {
				selected := a.playerPage == tab.id || (a.playerPage == "" && tab.id == "lyrics")
				col, bg := white.Alpha(.5), ui.Color{}
				if selected {
					col, bg = white, white.Alpha(.13)
				}
				ui.ButtonBase(c.Key(tab.id)).Label("切换到" + tab.title).Checked(selected).Height(28).PaddingX(15).Radius(14).Background(bg).TextColor(col).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tab.title).FontSize(12).FontWeight(600)
				}).OnClick(func() {
					if tab.id == "cover" {
						a.openCover()
					} else {
						a.openLyrics()
					}
				})
			}
		})
		ui.Box(c).Grow(1)
		if a.playerPage == "cover" && a.media != nil {
			iconButton(c.Key("live-updates"), "系统实时通知 Live Updates", iconLiveUpdates, 22, white.Alpha(.8)).OnClick(a.media.ShowLiveUpdates)
		} else if a.playerPage == "cover" {
			ui.Box(c).Size(44, 44)
		} else {
			iconButton(c.Key("nav-queue"), "打开播放队列", iconQueue, 21, white.Alpha(.8)).OnClick(func() { a.queueOpen = true })
		}
	})
}
func (a *demo) playControl(c *ui.Context, size float32) {
	icon := iconPlay
	if a.playing {
		icon = iconPause
	}
	iconButton(c, "播放/暂停", icon, size, white).OnClick(func() { a.toggle(c.Now()) })
}
func (a *demo) modeButton(c *ui.Context) {
	icon := iconLoop
	if a.mode == shuffleQueue {
		icon = iconShuffle
	}
	if a.mode == repeatTrack {
		icon = iconRepeatOne
	}
	iconButton(c, "播放模式："+a.mode.String(), icon, 21, white.Alpha(.8)).OnClick(func() { a.mode = (a.mode + 1) % 3 })
}
func (a *demo) coverPlayer(c *ui.Context, pos float64) {
	w, h := c.Size()
	_, right, _, left := c.SafeArea()
	size := min(w-40-left-right, h*.43, max(120, h-425), 420)
	t := a.current()
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Box(c).Height(24).Shrink(0)
		ui.ButtonBase(c.Key("cover-art")).Label("查看歌词").Size(size, size).AlignSelf(ui.Center).Radius(12).Shrink(0).OnClick(a.openLyrics).Children(func() {
			ui.Image(c, t.cover).Size(size, size).Radius(12)
		})
		ui.Box(c).Grow(1).MinHeight(18)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(7).Children(func() {
				ui.Text(c, t.title).FontSize(24).FontWeight(750).LineHeight(1.18)
				ui.ButtonBase(c.Key("cover-artist")).FillWidth().Justify(ui.Start).Label("查看歌手").OnClick(func() {
					a.closed = true
					if a.page == "" {
						a.openPage("artist")
					}
				}).Children(func() {
					ui.Text(c, t.artist).FontSize(16).LineHeight(1.35).TextColor(white.Alpha(.67))
				})
			})
			iconButton(c.Key("add-playlist"), "添加到歌单", iconPlus, 29, white).Shrink(0).OnClick(func() { a.playlistsOpen = true })
		})
		ui.Box(c).Height(14).Shrink(0)
		ui.Column(c).FillWidth().Shrink(0).Children(func() {
			a.progress(c, pos)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				display := pos
				if a.held {
					display = a.scrub
				}
				ui.Text(c, clockText(display)).FontSize(12).TextColor(white.Alpha(.64))
				ui.Box(c).Grow(1)
				ui.Text(c, clockText(t.duration)).FontSize(12).TextColor(white.Alpha(.64))
			})
		})
		ui.Row(c).FillWidth().Height(92).Shrink(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			a.modeButton(c.Key("cover-mode"))
			iconButton(c.Key("cover-previous"), "上一首", iconPrevious, 28, white).OnClick(func() { a.skip(-1, c.Now()) })
			icon := iconPlay
			if a.playing {
				icon = iconPause
			}
			ui.ButtonBase(c.Key("cover-play")).Label("播放/暂停").Size(68, 68).Radius(34).Background(white.Alpha(.94)).TextColor(ui.Hex("#34303e")).Center().Children(func() { ui.Icon(c, icon).Size(30, 30) }).OnClick(func() { a.toggle(c.Now()) })
			iconButton(c.Key("cover-next"), "下一首", iconNext, 28, white).OnClick(func() { a.skip(1, c.Now()) })
			iconButton(c.Key("cover-queue"), "打开播放队列", iconQueue, 23, white.Alpha(.8)).OnClick(func() { a.queueOpen = true })
		})
	})
}
