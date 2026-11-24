package main

import "github.com/egoist/mygo/ui"

const (
	miniPlayerHeight = 66
	miniPlayerGap    = 8
	// Leave room to scroll the final item above the floating control.
	miniPlayerClearance = miniPlayerHeight + miniPlayerGap
)

func (a *demo) nowPlayingBar(c *ui.Context, right, bottom, left float32) {
	p := a.palette()
	milk := a.settings.theme != themeSystem
	radius, artRadius := float32(15), float32(7)
	if milk {
		radius, artRadius = 30, 17
	}
	ui.Row(c).Absolute().Left(left+10).Right(right+10).Bottom(bottom+miniPlayerGap).
		Height(miniPlayerHeight).Radius(radius).Background(p.container.Alpha(.90)).TextColor(p.text).
		Shadow(0, 3, 12, 0, ui.Hex("#211a0e").Alpha(.17)).PaddingX(9).AlignItems(ui.Center).Gap(5).Children(func() {
		c.SetTheme(p.theme(a.font))
		ui.ButtonBase(c.Key("nowplaying")).Label("打开播放页面").Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Center).OnClick(a.openCover).Children(func() {
			art, title, artist := a.current().cover, a.current().title, a.current().artist
			ui.Image(c, art).Size(42, 42).Radius(artRadius).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, title).FontSize(12).FontWeight(650).SingleLine()
				ui.Text(c, artist).FontSize(10).TextColor(p.muted).SingleLine()
			})
		})
		iconButton(c.Key("queue"), "打开播放队列", iconQueue, 22, p.text.Alpha(.8)).OnClick(func() { a.queueOpen = true })
		icon := iconPlay
		if a.playing {
			icon = iconPause
		}
		if milk {
			ui.ButtonBase(c.Key("barplay")).Label("播放/暂停").Size(48, 48).Shrink(0).Radius(24).Center().OnClick(func() { a.toggle(c.Now()) }).Children(func() {
				milkBellyControl(c, icon, 46)
			})
		} else {
			iconButton(c.Key("barplay"), "播放/暂停", icon, 22, p.text).OnClick(func() { a.toggle(c.Now()) })
		}
	})
}
