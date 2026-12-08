package milk

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

const (
	phoneMiniHeight = 66
	phoneMiniGap    = 8
)

// The sliders the phone's bar opens the settings with, in place of the
// native gear.
var phoneSettingsIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M4 7h16M4 17h16" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/><circle cx="9" cy="7" r="3" fill="currentColor"/><circle cx="15" cy="17" r="3" fill="currentColor"/></svg>`))

// phone lays a MilkFrog page out the way the reviewed prototype did: a
// greeting instead of a title bar, the page under it, and the floating pill
// that plays over its foot.
func phone(e *skin.Env, p skin.PhonePage) ui.Element {
	tok := e.Tokens
	top, right, bottom, left := e.SafeArea()
	box := ui.Box(e.Context).Fill().Background(tok.BG)
	box.Children(func() {
		ui.Column(e.Context).Fill().Padding(top+4, right, bottom, left).Children(func() {
			phoneHead(e, p.Scene)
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

func phoneHead(e *skin.Env, s scene.Phone) {
	tok := e.Tokens
	c := e.Context
	if s.Home {
		ui.Row(c).FillWidth().Height(62).PaddingX(20).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Text(c, s.Greet).Shrink(1).MinWidth(0).FontSize(25).FontWeight(750).SingleLine()
				if s.Source != nil {
					skin.SourceMarkButton(e, *s.Source)
				}
				ui.Spacer(c)
			})
			phoneIcon(e, c.Key("search"), e.Icon(skin.IconSearch), 22, "打开搜索").OnClick(func() {
				e.Do(scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageSearch}})
			})
			phoneIcon(e, c.Key("settings"), phoneSettingsIcon, 23, "打开设置").OnClick(func() {
				e.Do(scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageSettings}})
			})
		})
		return
	}
	height := float32(53)
	switch s.Page {
	case scene.PagePlaylist, scene.PageArtist, scene.PageAlbum, scene.PageSettings:
		height = 48
	}
	ui.Row(c).FillWidth().Height(height).PaddingX(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		if s.ToHome {
			phoneIcon(e, c.Key("home"), e.Icon(skin.IconBack), 22, "返回首页").OnClick(func() {
				e.Do(scene.Action{Kind: scene.PhoneHome})
			})
		} else if s.Back {
			phoneIcon(e, c.Key("back"), e.Icon(skin.IconBack), 22, "返回").OnClick(func() {
				e.Do(scene.Action{Kind: scene.Back})
			})
		}
		size := float32(23)
		switch s.Page {
		case scene.PagePlaylist, scene.PageArtist, scene.PageAlbum:
			size = 19
		case scene.PageSettings:
			size = 21
		}
		ui.Text(c, s.Title).FontSize(size).FontWeight(750).SingleLine()
		ui.Spacer(c)
		switch s.Page {
		case scene.PagePlaylist, scene.PageArtist, scene.PageAlbum:
			phoneIcon(e, c.Key("settings"), phoneSettingsIcon, 22, "打开设置").OnClick(func() {
				e.Do(scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageSettings}})
			})
		case scene.PageSettings:
			if s.Caption != "" {
				ui.Text(c, s.Caption).FontSize(10).FontWeight(700).TextColor(tok.Muted).PaddingX(12)
			}
		}
	})
}

func phoneIcon(e *skin.Env, c *ui.Context, icon *ui.SVG, size float32, label string) ui.Element {
	b := ui.ButtonBase(c).Size(size+16, size+16).Center().Radius(999).Label(label).TextColor(e.Tokens.Text)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(size, size)
		}
	})
	return b
}

func phoneMini(e *skin.Env, m scene.PhoneMini, right, bottom, left float32) {
	tok := e.Tokens
	c := e.Context
	ui.Row(c).Absolute().Left(left+10).Right(right+10).Bottom(bottom+phoneMiniGap).
		Height(phoneMiniHeight).Radius(30).Background(tok.Hover.Alpha(.90)).TextColor(tok.Text).
		Shadow(0, 3, 12, 0, ui.Hex("#211a0e").Alpha(.17)).PaddingX(9).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.ButtonBase(c.Key("np-open")).Label("打开正在播放").Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Center).OnClick(func() {
			e.Do(scene.Action{Kind: scene.OpenNowPlaying})
		}).Children(func() {
			if e.PhoneMiniCover != nil {
				e.PhoneMiniCover(c.Key("disc"), skin.Cover{URL: m.Picture.URL, PX: m.Picture.PX})
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				title := m.Title
				if title == "" {
					title = "未在播放"
				}
				ui.Text(c, title).FontSize(12).FontWeight(650).SingleLine()
				if m.Sub != "" {
					ui.Text(c, m.Sub).FontSize(10).TextColor(tok.Muted).SingleLine()
				}
			})
		})
		phoneIcon(e, c.Key("queue"), e.Icon(skin.IconQueue), 22, "打开播放队列").TextColor(tok.Text.Alpha(.8)).OnClick(func() {
			e.Do(scene.Action{Kind: scene.OpenMiniQueue})
		})
		db := *e
		db.Context = c.Key("play")
		e.Style.PlayButton(&db, skin.PlayButton{Box: 48, Icon: 46, Playing: m.Playing, Color: tok.Text}).
			Disabled(!m.HasTrack).OnClick(func() { e.Do(scene.Action{Kind: scene.TogglePlay}) })
	})
}
