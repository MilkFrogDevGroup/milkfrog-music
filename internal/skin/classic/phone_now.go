package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// phoneNowPlaying lays out the phone's Now Playing over the song's colour:
// the way out and the two pages at the top, then whichever page is in front.
// The cover and lyrics keep their own state in the app until they move too.
func phoneNowPlaying(e *skin.Env, p skin.PhoneNow) ui.Element {
	c := e.Context
	white := ui.RGB(255, 255, 255)
	top, right, bottom, left := c.SafeArea()
	root := ui.Box(c.Key("milk-now")).Absolute().Top(0).Right(0).Bottom(0).Left(0).TextColor(white)
	root.Children(func() {
		if p.Background != nil {
			p.Background(c, p.Scene.ShowLyrics, p.Moving)
		}
		ui.Column(c.Key("content")).Absolute().Top(0).Right(0).Bottom(0).Left(0).
			Padding(top+6, 20+right, bottom+10, 20+left).Children(func() {
			phoneNowBar(e, p.Scene.ShowLyrics)
			if p.Pages != nil {
				p.Pages(c)
			}
		})
	})
	return root
}

// phoneNowBar closes Now Playing and turns it between its cover and lyrics;
// the queue waits at the right of the lyrics page.
func phoneNowBar(e *skin.Env, lyrics bool) {
	c := e.Context
	white := ui.RGB(255, 255, 255)
	do := func(a scene.Action) {
		if e.Do != nil {
			e.Do(a)
		}
	}
	ui.Row(c).FillWidth().Height(44).Shrink(0).AlignItems(ui.Center).Children(func() {
		label := "收起播放页面"
		if lyrics {
			label = "关闭歌词"
		}
		phoneNowIconButton(e, "close", skin.IconDown, label, 21, white.Alpha(.8), func() {
			do(scene.Action{Kind: scene.CloseNowPlaying})
		})
		ui.Box(c).Grow(1)
		ui.Row(c).Height(34).Radius(18).Background(white.Alpha(.08)).PaddingX(3).AlignItems(ui.Center).Children(func() {
			for _, tab := range []struct {
				lyrics bool
				text   string
				kind   scene.Kind
			}{{false, "封面", scene.ShowCover}, {true, "歌词", scene.ShowLyrics}} {
				selected := lyrics == tab.lyrics
				fg, bg := white.Alpha(.5), ui.Transparent
				if selected {
					fg, bg = white, white.Alpha(.13)
				}
				ui.ButtonBase(c.Key(tab.lyrics)).Label("切换到" + tab.text).Checked(selected).
					Height(28).PaddingX(15).Radius(14).Background(bg).TextColor(fg).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tab.text).FontSize(12).FontWeight(600)
				}).OnClick(func() { do(scene.Action{Kind: tab.kind}) })
			}
		})
		ui.Box(c).Grow(1)
		if lyrics {
			phoneNowIconButton(e, "queue", skin.IconQueue, "打开播放队列", 21, white.Alpha(.8), func() {
				do(scene.Action{Kind: scene.OpenQueue})
			})
		} else {
			ui.Box(c).Size(44, 44).Shrink(0)
		}
	})
}

func phoneNowIconButton(e *skin.Env, key string, icon skin.Icon, label string, size float32, color ui.Color, fn func()) ui.Element {
	return ui.ButtonBase(e.Context.Key(key)).Size(44, 44).Shrink(0).Radius(22).Label(label).TextColor(color).Center().Children(func() {
		ui.Icon(e.Context, e.Icon(icon)).Size(size, size)
	}).OnClick(fn)
}
