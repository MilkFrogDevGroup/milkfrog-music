package main

import "github.com/egoist/mygo/ui"

var iconFM = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M4 14v-2a8 8 0 0 1 16 0v2M4 13h2a2 2 0 0 1 2 2v3a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-3a2 2 0 0 1 1-2Zm16 0h-2a2 2 0 0 0-2 2v3a2 2 0 0 0 2 2h1a2 2 0 0 0 2-2v-3a2 2 0 0 0-1-2Z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/></svg>`))
var iconRadio = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M9 15a4 4 0 0 1 0-6m6 0a4 4 0 0 1 0 6M6 18a8.5 8.5 0 0 1 0-12m12 0a8.5 8.5 0 0 1 0 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/><circle cx="12" cy="12" r="1.7" fill="currentColor"/></svg>`))
var radioRipple = ui.MustParseSVG([]byte(`<svg viewBox="0 0 76 66"><g fill="none" stroke="currentColor" stroke-width="1.35"><circle cx="57" cy="33" r="17"/><circle cx="57" cy="33" r="26"/><circle cx="57" cy="33" r="35"/></g><circle cx="57" cy="33" r="4" fill="currentColor"/></svg>`))

func (a *demo) homeDiscovery(c *ui.Context, p demoPalette) {
	milk := a.settings.theme == themeMilk
	radioBG := p.container
	if milk && !p.dark {
		radioBG = ui.Hex("#edf0dc")
	}
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		for i, card := range []struct {
			title, sub string
			bg, ink    ui.Color
			icon       *ui.SVG
			onClick    func()
		}{
			{"私人 FM", "随心听一首", p.container, p.onPrimary, iconFM, func() { a.playDemoSong((a.song+1)%len(a.tracks), c.Now()); a.openCover() }},
			{"电台", "按心情找声音", radioBG, p.green, iconRadio, func() { a.openPage("radio") }},
		} {
			ui.ButtonBase(c.Key(i)).Label(card.title).Grow(1).MinWidth(0).Height(64).Radius(17).Background(card.bg).Clip().AlignItems(ui.Center).PaddingX(10).Gap(7).OnClick(card.onClick).Children(func() {
				if i == 1 {
					ui.Icon(c, radioRipple).Absolute().Top(0).Right(0).Size(72, 64).TextColor(card.ink.Alpha(.22)).PassThrough()
				}
				ui.Box(c).Size(31, 31).Radius(11).Shrink(0).Background(card.ink.Alpha(.09)).Center().Children(func() {
					ui.Icon(c, card.icon).Size(18, 18).TextColor(p.green)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, card.title).FontSize(13).FontWeight(700).SingleLine()
					ui.Text(c, card.sub).FontSize(9).TextColor(p.muted).SingleLine()
				})
				if i == 0 && milk {
					ui.Image(c, a.mascot).Size(30, 37).Fit(ui.Contain).Shrink(0).PassThrough()
				}
			})
		}
	})
}

func (a *demo) radioView(c *ui.Context, top, right, bottom, left float32) {
	p := a.palette()
	c.SetTheme(p.theme(a.font))
	ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Padding(top+4, right, bottom, left).Background(p.background).TextColor(p.text).Children(func() {
		ui.Row(c).FillWidth().Height(54).PaddingX(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			iconButton(c.Key("back"), "返回首页", iconBack, 22, p.text).OnClick(a.openHome)
			ui.Text(c, "电台").FontSize(23).FontWeight(750)
		})
		ui.Scroll(c.Key("radio-scroll")).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(12, 20, 12+miniPlayerClearance, 20).Gap(12).Children(func() {
				ui.Text(c, "选个心情，跟着声音走").FontSize(13).TextColor(p.muted)
				for i, title := range []string{"睡莲边", "星夜漫游", "晒晒太阳"} {
					ui.ButtonBase(c.Key(i)).Label("收听" + title).FillWidth().Height(72).PaddingX(10).Radius(17).Background(p.container).AlignItems(ui.Center).Gap(12).OnClick(func() { a.playDemoSong(i, c.Now()); a.openCover() }).Children(func() {
						ui.Image(c, a.homeArt[i]).Size(48, 48).Fit(ui.Cover).Radius(10).Shrink(0)
						ui.Text(c, title).FontSize(15).FontWeight(700).Grow(1)
						ui.Icon(c, iconPlay).Size(17, 17).TextColor(p.green)
					})
				}
			})
		})
	})
	c.OnShortcut(0, ui.KeyEscape, a.openHome)
}
