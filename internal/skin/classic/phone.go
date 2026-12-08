package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

const (
	phoneMiniHeight = 66
	phoneMiniGap    = 8
)

// phone draws a phone's page the native way: a bar along the top, the page
// under it, and the player docked over the foot.
func phone(e *skin.Env, p skin.PhonePage) ui.Element {
	tok := e.Tokens
	top, right, bottom, left := e.SafeArea()
	box := ui.Box(e.Context).Fill().Background(tok.BG)
	box.Children(func() {
		ui.Column(e.Context).Fill().Padding(top+4, right, bottom, left).Children(func() {
			phoneBar(e, p.Scene)
			if p.Body != nil {
				p.Body(e.Context)
			}
		})
		if !p.Scene.HideMini {
			phoneMini(e, p.Scene.Mini, right, bottom, left)
		}
	})
	return box
}

func phoneBar(e *skin.Env, s scene.Phone) {
	tok := e.Tokens
	c := e.Context
	height := float32(52)
	if s.Home {
		height = 58
	}
	ui.Box(c).FillWidth().Height(height).Shrink(0).PaddingX(12).Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(4).Children(func() {
			if s.Back {
				phoneIcon(e, c.Key("back"), skin.IconBack, "返回").OnClick(func() {
					e.Do(scene.Action{Kind: scene.Back})
				})
			}
			if s.ToHome {
				phoneIcon(e, c.Key("home"), skin.IconBack, "返回首页").OnClick(func() {
					e.Do(scene.Action{Kind: scene.PhoneHome})
				})
			}
			if s.Home {
				ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Text(c, s.Greet).Shrink(1).MinWidth(0).FontSize(22).FontWeight(750).SingleLine()
					if s.Source != nil {
						skin.SourceMarkButton(e, *s.Source)
					}
					ui.Spacer(c)
				})
			} else {
				size := float32(20)
				if s.Page == scene.PagePlaylist || s.Page == scene.PageArtist || s.Page == scene.PageAlbum {
					size = 18
				}
				ui.Text(c, s.Title).FontSize(size).FontWeight(700).SingleLine()
				ui.Spacer(c)
			}
			if s.Search {
				phoneIcon(e, c.Key("search"), skin.IconSearch, "打开搜索").OnClick(func() {
					e.Do(scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageSearch}})
				})
			}
			if s.Settings {
				phoneIcon(e, c.Key("settings"), skin.IconSettings, "打开设置").OnClick(func() {
					e.Do(scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageSettings}})
				})
			}
			if s.Caption != "" {
				ui.Text(c, s.Caption).FontSize(10).FontWeight(700).TextColor(tok.Muted).PaddingX(10)
			}
		})
	})
}

func phoneIcon(e *skin.Env, c *ui.Context, glyph skin.Icon, label string) ui.Element {
	icon := e.Icon(glyph)
	b := ui.ButtonBase(c).Size(38, 38).Center().Radius(19).Label(label).TextColor(e.Tokens.Text)
	bg := ui.Transparent
	if b.Hovered() {
		bg = e.Tokens.Hover
	}
	b.Background(bg)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(21, 21)
		}
	})
	return b
}

// phoneMini docks what plays over the foot of the page, where a native app
// keeps its player.
func phoneMini(e *skin.Env, m scene.PhoneMini, right, bottom, left float32) {
	tok := e.Tokens
	c := e.Context
	ui.Column(c).Absolute().Left(left + 10).Right(right + 10).Bottom(bottom).Height(phoneMiniHeight + phoneMiniGap).Children(func() {
		ui.Box(c).FillWidth().Height(phoneMiniGap)
		ui.Box(c).FillWidth().Height(phoneMiniHeight).Background(tok.Sidebar).PaddingX(14).Children(func() {
			ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.ButtonBase(c.Key("np-open")).Label("打开正在播放").Grow(1).MinWidth(0).Gap(11).AlignItems(ui.Center).OnClick(func() {
					e.Do(scene.Action{Kind: scene.OpenNowPlaying})
				}).Children(func() {
					e.Thumb(c.Key("disc"), skin.Cover{URL: m.Picture.URL, PX: m.Picture.PX}, 44, 8)
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						title := m.Title
						if title == "" {
							title = "未在播放"
						}
						ui.Text(c, title).FontSize(12.5).FontWeight(650).SingleLine()
						if m.Sub != "" {
							ui.Text(c, m.Sub).FontSize(10).TextColor(tok.Muted).SingleLine()
						}
					})
				})
				phoneIcon(e, c.Key("queue"), skin.IconQueue, "打开播放队列").OnClick(func() {
					e.Do(scene.Action{Kind: scene.OpenMiniQueue})
				})
				db := *e
				db.Context = e.Key("play")
				e.Style.PlayButton(&db, skin.PlayButton{Box: 46, Icon: 44, Playing: m.Playing, Color: tok.Text}).
					Disabled(!m.HasTrack).OnClick(func() { e.Do(scene.Action{Kind: scene.TogglePlay}) })
			})
		})
	})
}
