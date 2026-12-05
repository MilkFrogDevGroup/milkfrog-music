package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// phoneMiniClearance is the room the player over a phone's foot takes, and
// the air above it, which the last of a page's content clears.
const phoneMiniClearance = 76

// phoneHome is a phone's home in the classic layout: one column, the day's
// songs as a wide row, and each shelf as rows rather than a grid.
func phoneHome(e *skin.Env, h scene.PhoneStart) ui.Element {
	s := e.Style
	if s.Section == nil {
		s = Default()
	}
	p := e.Page
	tok := e.Tokens
	c := e.Context
	scroll := ui.Scroll(c.Key("phone-home")).TrackScroll(p.Scroll).FillWidth().Grow(1).MinHeight(0).Scrollbars(false)
	scroll.Children(func() {
		ui.Column(c).FillWidth().Padding(14, p.Pad, 24+p.Bottom+phoneMiniClearance, p.Pad).Gap(26).Children(func() {
			if h.Daily.Open.Valid() {
				phoneDaily(e, h.Daily)
			}
			for _, shelf := range h.Shelves {
				if len(shelf.Cards) == 0 {
					continue
				}
				phoneShelf(e, s, shelf)
			}
			if h.Error != "" {
				ui.Button(c.Key("reload"), "重试加载推荐").OnClick(func() { do(e, h.Retry) })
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

// phoneDaily is the day's songs as a wide row: its cover, its name, and what
// waits behind it.
func phoneDaily(e *skin.Env, d scene.Card) {
	tok := e.Tokens
	c := e.Context
	b := ui.ButtonBase(c.Key("daily")).Label(d.Title).FillWidth().Height(104).Radius(20).
		Background(tok.Hover).AlignItems(ui.Center).Padding(10).Gap(14)
	b.OnClick(func() { do(e, d.Open) })
	b.Children(func() {
		e.Thumb(c, skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX}, 76, 14)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, d.Title).FontSize(16).FontWeight(700).SingleLine()
			ui.Text(c, "每天为你更新").FontSize(11).TextColor(tok.Muted).SingleLine()
		})
		ui.Icon(c, e.Icon(skin.IconForward)).Size(19, 19).TextColor(tok.Muted)
	})
}

// phoneShelf is one run of playlists: its name, the way to all of them when
// there is one, and a row for each card.
func phoneShelf(e *skin.Env, s skin.Style, shelf scene.PhoneShelf) {
	tok := e.Tokens
	c := e.Context
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().MinHeight(44).AlignItems(ui.Center).Children(func() {
			s.Section(e, skin.Section{Title: phoneShelfTitle(shelf.Kind), Size: e.Page.Section})
			ui.Spacer(c)
			if shelf.Open.Valid() {
				ui.ButtonBase(c.Key("all")).Label("查看全部").Height(40).PaddingX(8).Center().OnClick(func() {
					do(e, shelf.Open)
				}).Children(func() {
					ui.Icon(c, e.Icon(skin.IconForward)).Size(18, 18).TextColor(tok.Muted)
				})
			}
		})
		limit := 4
		if shelf.Kind == scene.PhoneShelfMine {
			limit = 6
		}
		for _, d := range shelf.Cards[:min(len(shelf.Cards), limit)] {
			card := d
			b := ui.ButtonBase(c.Key(card.Key)).Label(card.Title).FillWidth().MinHeight(68).Padding(4, 6, 4, 6).Radius(14).Gap(12).AlignItems(ui.Center)
			if card.Open.Valid() {
				b.OnClick(func() { do(e, card.Open) })
			}
			b.Children(func() {
				e.Thumb(c, skin.Cover{URL: card.Picture.URL, PX: card.Picture.PX}, 58, 10)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, card.Title).FontSize(14).FontWeight(650).SingleLine()
					if card.Sub != "" {
						ui.Text(c, card.Sub).FontSize(11).TextColor(tok.Muted).SingleLine()
					}
				})
			})
		}
	})
}

func phoneShelfTitle(kind scene.PhoneShelfKind) string {
	switch kind {
	case scene.PhoneShelfMine:
		return "我创建的歌单"
	case scene.PhoneShelfSaved:
		return "收藏的歌单"
	default:
		return "再发现一些喜欢"
	}
}
