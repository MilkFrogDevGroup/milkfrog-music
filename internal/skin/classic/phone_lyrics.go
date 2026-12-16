package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// phoneLikeHeart is the bare heart above the seek bar on a phone's lyrics page:
// no burst, since the page is mostly words.
func phoneLikeHeart(e *skin.Env, l skin.Like) ui.Element {
	color, icon := white.Alpha(.65), skin.IconHeart
	if l.On {
		color, icon = ui.RGB(234, 89, 91), skin.IconHeartFill
	}
	return ui.ButtonBase(e.Context.Key("like")).Size(44, 44).Shrink(0).Radius(22).Label("喜欢歌曲").TextColor(color).Center().Children(func() {
		ui.Icon(e.Context, e.Icon(icon)).Size(22, 22)
	}).OnClick(func() { e.Do(l.Toggle.Action) }).Checked(l.On)
}

// phoneLyricsPage draws the lyrics page of a phone's Now Playing: the song
// above the lyrics, and the progress and controls below them. The lyrics
// keep the app's scroll, follow and word sweep, so they arrive as the body
// between those parts.
func phoneLyricsPage(e *skin.Env, p skin.PhoneLyrics) ui.Element {
	c := e.Context
	return ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Row(c).FillWidth().Height(66).Shrink(0).AlignItems(ui.Center).Gap(14).Children(func() {
			if p.Artwork != nil {
				p.Artwork(c, 49, 6)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, p.Title).FontSize(16).FontWeight(600).SingleLine()
				coverArtists(e, p.Artists, "", skin.Link{}, white.Alpha(.60), white).FontSize(12).SingleLine()
			})

		})
		ui.Box(c).Height(18).Shrink(0)
		if p.Lyrics != nil {
			p.Lyrics(c)
		}
		ui.Row(c.Key("lyric-meta")).FillWidth().Height(44).Shrink(0).AlignItems(ui.Center).Children(func() {
			ui.Text(c, p.Source).Grow(1).MinWidth(0).SingleLine().FontSize(10).TextColor(white.Alpha(.55))
			if p.Like.Valid() {
				phoneLikeHeart(e, heart(p.Like))
			}
		})
		ui.Column(c).FillWidth().Shrink(0).Gap(10).Children(func() {
			if p.Progress != nil {
				p.Progress(c, p.Moving)
			}
			ui.Row(c).FillWidth().Height(58).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Height(54).PaddingX(5).Radius(28).Background(white.Alpha(.12)).AlignItems(ui.Center).Children(func() {
					phoneCoverIconButton(e, "prev", coverIcon(e, p.Icons.Prev, skin.IconPrev), "上一首", 22, white, p.Previous)
					playIcon := coverIcon(e, p.Icons.Play, skin.IconPlay)
					if p.Playing {
						playIcon = coverIcon(e, p.Icons.Pause, skin.IconPause)
					}
					phoneCoverIconButton(e, "play", playIcon, "播放/暂停", 27, white, p.TogglePlay)
					phoneCoverIconButton(e, "next", coverIcon(e, p.Icons.Next, skin.IconNext), "下一首", 22, white, p.Next)
				})
				ui.Box(c).Grow(1).MinWidth(4)
				if p.Mode != nil {
					p.Mode(c)
				}
				if p.Translation != nil {
					p.Translation(c)
				}
			})
		})
	})
}
