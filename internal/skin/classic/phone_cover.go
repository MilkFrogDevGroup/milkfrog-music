package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// phoneCover draws the cover page of a phone's Now Playing: the artwork, the
// song, the bar, and the controls under it. The artwork and the controls that
// hold the app's own state arrive already drawn.
func phoneCover(e *skin.Env, p skin.PhoneCover) ui.Element {
	c := e.Context
	w, h := c.Size()
	_, right, _, left := c.SafeArea()
	size := max(1, min(w-40-left-right, h*.43, max(120, h-425), 420))
	return ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Box(c).Height(24).Shrink(0)
		art := ui.ButtonBase(c.Key("art")).Label("歌曲封面").Size(size, size).AlignSelf(ui.Center).Radius(12).Shrink(0).Children(func() {
			if p.Artwork != nil {
				p.Artwork(c, size, 12)
			}
		})
		if p.CoverTap != nil && art.Clicked() {
			x, y, _ := art.PointerPosition()
			now := c.Now()
			art.OnClick(func() { p.CoverTap(now, x, y) })
		}
		if !p.Burst.IsZero() && c.Now().Sub(p.Burst) < time.Second {
			start, icon, still := p.Burst, e.Icon(skin.IconHeartFill), c.Preferences().ReduceMotion
			art.DrawOver(func(pt *ui.Painter, r ui.Rect) { drawCoverHearts(pt, r, icon, pt.Now().Sub(start), still) })
		}
		ui.Box(c).Grow(1).MinHeight(18)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(7).Children(func() {
				ui.Text(c, p.Title).FontSize(24).FontWeight(750).LineHeight(1.18).MaxLines(2)
				coverArtists(e, p.Artists, p.Album, p.AlbumLink, white.Alpha(.67), white).FontSize(16).LineHeight(1.35).SingleLine()
			})
			ui.Column(c.Key("actions")).Shrink(0).AlignItems(ui.Center).Children(func() {
				if p.Comment != nil {
					if comment := p.Comment(c); comment.Valid() && p.Menu != nil {
						comment.ContextMenu(p.Menu)
					}
				}
				if p.Add != nil {
					if add := p.Add(c); add.Valid() {
						if p.Menu != nil {
							add.ContextMenu(p.Menu)
						}
					}
				}
			})
		})
		ui.Box(c).Height(14).Shrink(0)
		ui.Column(c).FillWidth().Shrink(0).Children(func() {
			if p.Progress != nil {
				p.Progress(c, p.Moving)
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.Position).FontSize(12).TextColor(white.Alpha(.64))
				ui.Box(c).Grow(1)
				ui.Text(c, p.Duration).FontSize(12).TextColor(white.Alpha(.64))
			})
		})
		ui.Row(c).FillWidth().Height(92).Shrink(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			if p.Mode != nil {
				p.Mode(c)
			}
			phoneCoverIconButton(e, "prev", coverIcon(e, p.Icons.Prev, skin.IconPrev), "上一首", 28, white, p.Previous)
			playIcon := coverIcon(e, p.Icons.Play, skin.IconPlay)
			if p.Playing {
				playIcon = coverIcon(e, p.Icons.Pause, skin.IconPause)
			}
			ui.ButtonBase(c.Key("play")).Label("播放/暂停").Size(68, 68).Shrink(0).Radius(34).
				Background(white.Alpha(.94)).TextColor(ui.Hex("#34303e")).Center().Children(func() {
				ui.Icon(c, playIcon).Size(30, 30)
			}).OnClick(func() { e.Do(p.TogglePlay) })
			phoneCoverIconButton(e, "next", coverIcon(e, p.Icons.Next, skin.IconNext), "下一首", 28, white, p.Next)
			phoneCoverIconButton(e, "queue", e.Icon(skin.IconQueue), "打开播放队列", 23, white.Alpha(.8), p.Queue)
		})
	})
}

// coverArtists names who wrote the song, each opening its page, and the
// album it is on.
func coverArtists(e *skin.Env, artists []skin.Link, album string, albumLink skin.Link, color, hover ui.Color) ui.Element {
	return ui.RichText(e.Context).TextColor(color).Children(func() {
		for i, ar := range artists {
			if i > 0 {
				ui.Text(e.Context, ", ")
			}
			if ar.ID != 0 && ar.Page != "" {
				trackLink(e, i, ar, color, hover)
			} else {
				ui.Text(e.Context, ar.Name)
			}
		}
		if album != "" {
			ui.Text(e.Context, " — ")
			if albumLink.ID != 0 && albumLink.Page != "" {
				trackLink(e, "album", albumLink, color, hover)
			} else {
				ui.Text(e.Context, album)
			}
		}
	})
}

// phoneCoverIconButton is a control of the cover page: 44 points, the glyph
// centered, and what pressing it asks the scene for.
func phoneCoverIconButton(e *skin.Env, key any, icon *ui.SVG, label string, size float32, color ui.Color, act scene.Action) ui.Element {
	return ui.ButtonBase(e.Context.Key(key)).Size(44, 44).Shrink(0).Radius(22).Label(label).TextColor(color).Center().
		Children(func() {
			ui.Icon(e.Context, icon).Size(size, size)
		}).OnClick(func() { e.Do(act) })
}

// coverIcon is the app's artwork for a control, or the skin's if the app
// leaves it out.
func coverIcon(e *skin.Env, icon *ui.SVG, fallback skin.Icon) *ui.SVG {
	if icon != nil {
		return icon
	}
	return e.Icon(fallback)
}

// Draw in paint-only frames so the lyric list stays asleep during the burst.
func drawCoverHearts(pt *ui.Painter, r ui.Rect, icon *ui.SVG, elapsed time.Duration, still bool) {
	if elapsed < 0 || elapsed >= time.Second {
		return
	}
	for i, dx := range []float32{0, -.17, .17} {
		t := float32(elapsed-time.Duration(i)*80*time.Millisecond) / float32(820*time.Millisecond)
		if t < 0 || t >= 1 {
			continue
		}
		rise := 1 - (1-t)*(1-t)
		if still {
			rise = .55
		}
		size := r.W * []float32{.23, .15, .13}[i] * min(1, t*7)
		x := r.X + r.W*(.5+dx*rise) - size/2
		y := r.Y + r.H*(.68-.4*rise) - size/2
		pt.Icon(icon, ui.Rect{X: x, Y: y, W: size, H: size}, ui.RGB(250, 60, 91).Alpha(min(1, (1-t)*3)))
	}
	pt.AnimationFrame()
}
