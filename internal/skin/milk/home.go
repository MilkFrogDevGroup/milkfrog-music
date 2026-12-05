package milk

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// The radio's rings, and the set that plays it.
var phoneRadioRipple = ui.MustParseSVG([]byte(`<svg viewBox="0 0 76 66"><g fill="none" stroke="currentColor" stroke-width="1.35"><circle cx="57" cy="33" r="17"/><circle cx="57" cy="33" r="26"/><circle cx="57" cy="33" r="35"/></g><circle cx="57" cy="33" r="4" fill="currentColor"/></svg>`))
var phoneRadioIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M9 15a4 4 0 0 1 0-6m6 0a4 4 0 0 1 0 6M6 18a8.5 8.5 0 0 1 0-12m12 0a8.5 8.5 0 0 1 0 12"/><circle cx="12" cy="12" r="1.7" fill="currentColor" stroke="none"/></svg>`))

// phoneHome is the reviewed phone prototype's home: the day's card and the
// two ways into the radio, then the shelves, each cover rounded like a
// pebble.
func phoneHome(e *skin.Env, h scene.PhoneStart) ui.Element {
	tok := e.Tokens
	c := e.Context
	p := e.Page
	scroll := ui.Scroll(c.Key("home-scroll")).TrackScroll(p.Scroll).FillWidth().Grow(1).MinHeight(0).Scrollbars(false)
	scroll.Children(func() {
		ui.Column(c).FillWidth().Padding(10, 20, 24+p.Bottom, 20).Gap(24).Children(func() {
			ui.Column(c.Key("discover")).FillWidth().Gap(10).Children(func() {
				phoneDailyCard(e, h.Daily)
				phoneDiscovery(e)
			})
			for _, shelf := range h.Shelves {
				if len(shelf.Cards) == 0 {
					continue
				}
				phoneShelf(e, shelf)
			}
			if h.Error != "" {
				ui.Button(c.Key("reload"), "重试加载推荐").OnClick(func() {
					do(e, h.Retry)
				})
			}
			ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
				for _, link := range []struct {
					page  scene.Page
					label string
				}{{scene.PageMine, "我的音乐"}, {scene.PagePodcasts, "播客"}, {scene.PageCharts, "排行榜"}} {
					page, label := link.page, link.label
					ui.ButtonBase(c.Key(string(page))).Label(label).Grow(1).Height(42).PaddingX(10).Radius(14).
						Background(tok.Sidebar).Center().OnClick(func() {
						do(e, scene.Action{Kind: scene.Open, Target: scene.Target{Page: page}})
					}).Children(func() {
						ui.Text(c, label+"  ›").FontSize(12).FontWeight(600)
					})
				}
			})
			if h.Account && e.Account != nil {
				e.Account(c)
			}
		})
	})
	return scroll
}

func phoneDailyCard(e *skin.Env, d scene.Card) {
	tok := e.Tokens
	c := e.Context
	w, _ := c.Size()
	artWidth := min(float32(132), w*.37)
	ui.ButtonBase(c.Key("daily")).Label(d.Title).FillWidth().Height(154).Radius(24).Background(tok.Hover).OnClick(func() {
		do(e, d.Open)
	}).Children(func() {
		ui.Row(c).Fill().Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Padding(18, 0, 18, 18).Gap(8).Justify(ui.Center).Children(func() {
				ui.Text(c, "给你的每日推荐").FontSize(10).FontWeight(650).TextColor(tok.Selected)
				ui.Text(c, "让好心情\n慢慢发芽").FontSize(24).FontWeight(750).LineHeight(1.22)
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, e.Icon(skin.IconPlay)).Size(13, 13)
					ui.Text(c, "今日漫游  ·  现在出发").FontSize(10).TextColor(tok.Muted).SingleLine()
				})
			})
			ui.Box(c).Width(artWidth).FillHeight().Shrink(0).Children(func() {
				e.Cover(c, skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX}, 0, 24, 24, 0)
			})
		})
	})
}

func phoneDiscovery(e *skin.Env) {
	tok := e.Tokens
	c := e.Context
	radioBG := tok.Hover
	if !tok.Dark {
		radioBG = ui.Hex("#edf0dc")
	}
	ui.Row(c).FillWidth().Gap(10).Children(func() {
		for i, card := range []struct {
			title, sub string
			bg, ink    ui.Color
			icon       *ui.SVG
			page       scene.Page
		}{
			{"私人 FM", "随心听一首", tok.Hover, tok.Text, e.Icon(skin.IconHeadset), scene.PageFM},
			{"电台", "按心情找声音", radioBG, tok.Selected, phoneRadioIcon, scene.PageRadio},
		} {
			card := card
			ui.ButtonBase(c.Key(i)).Label(card.title).Grow(1).Basis(0).MinWidth(0).Height(64).Radius(17).Background(card.bg).
				AlignItems(ui.Center).PaddingX(10).Gap(7).OnClick(func() {
				do(e, scene.Action{Kind: scene.Open, Target: scene.Target{Page: card.page}})
			}).Children(func() {
				if i == 1 {
					ui.Icon(c, phoneRadioRipple).Absolute().Top(2).Right(12).Size(68, 60).TextColor(card.ink.Alpha(.22)).PassThrough()
				}
				ui.Box(c).Size(31, 31).Radius(11).Shrink(0).Background(card.ink.Alpha(.09)).Center().Children(func() {
					ui.Icon(c, card.icon).Size(18, 18).TextColor(tok.Selected)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, card.title).FontSize(13).FontWeight(700).SingleLine()
					ui.Text(c, card.sub).FontSize(9).TextColor(tok.Muted).SingleLine()
				})
				if i == 0 {
					ui.Image(c, Mascot).Size(30, 37).Fit(ui.Contain).Shrink(0).PassThrough()
				}
			})
		}
	})
}

func phoneShelf(e *skin.Env, shelf scene.PhoneShelf) {
	tok := e.Tokens
	c := e.Context
	title, kicker, columns := phoneShelfCopy(shelf.Kind)
	h, px := float32(128), 400
	if columns == 3 {
		h, px = 100, 240
	}
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, kicker).FontSize(9).FontWeight(700).TextColor(tok.Selected)
			if shelf.Open.Valid() {
				ui.ButtonBase(c.Key("open")).Label(title).FillWidth().MinHeight(44).AlignItems(ui.Center).OnClick(func() {
					do(e, shelf.Open)
				}).Children(func() {
					e.Style.Section(e, skin.Section{Title: title, Size: e.Page.Section})
					ui.Spacer(c)
					ui.Icon(c, e.Icon(skin.IconForward)).Size(20, 20).TextColor(tok.Muted)
				})
			} else {
				e.Style.Section(e, skin.Section{Title: title, Size: e.Page.Section})
			}
		})
		ui.Grid(c).Columns(columns).Gap(12).Children(func() {
			for _, d := range shelf.Cards[:min(len(shelf.Cards), columns*2)] {
				card := d
				ui.ButtonBase(c.Key(card.Key)).Label(card.Title).Column().FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Start).OnClick(func() {
					do(e, card.Open)
				}).Children(func() {
					ui.Box(c).FillWidth().Height(h).Radius(17).Background(tok.Accent).Center().Children(func() {
						e.Cover(c, skin.Cover{URL: card.Picture.URL, PX: px}, 17)
					})
					ui.Text(c, card.Title).FontSize(12).FontWeight(650).SingleLine()
					ui.Text(c, card.Sub).FontSize(10).TextColor(tok.Muted).SingleLine()
				})
			}
		})
	})
}

func phoneShelfCopy(kind scene.PhoneShelfKind) (title, kicker string, columns int) {
	switch kind {
	case scene.PhoneShelfMine:
		return "我创建的歌单", "YOUR COLLECTION", 3
	case scene.PhoneShelfSaved:
		return "收藏的歌单", "SAVED FOR LATER", 2
	default:
		return "再发现一些喜欢", "MADE FOR YOU", 2
	}
}

// do runs what a scene asks for; a nil Do draws without acting.
func do(e *skin.Env, a scene.Action) {
	if e.Do != nil && a.Valid() {
		e.Do(a)
	}
}
