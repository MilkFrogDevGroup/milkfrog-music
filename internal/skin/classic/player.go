package classic

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// playerBarHeight is the height of the bar along the foot of the pages.
const playerBarHeight = 84

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume.
func playerBar(e *skin.Env, p scene.Player) ui.Element {
	t := e.Tokens
	ctx := e.Context
	root := ui.Box(ctx).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight)
	root.Children(func() {
		edge := ui.Box(ctx.Key("bottom-edge")).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight).
			Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: t.BG})
		target := float32(0)
		if p.Under {
			target = 1
		}
		edge.Opacity(edge.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond}))
		// The controls keep the middle, between sides that share what is left:
		// narrower, the middle gives up to 140 DIPs, and what plays keeps room
		// for its cover, some of its title and its heart.
		const controls = 3*32 + 2*4 // the comments, the queue and the speaker
		ui.Row(ctx).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight).PaddingX(20).Gap(20).AlignItems(ui.Center).Children(func() {
			// What plays.
			ui.Row(ctx).Grow(1).Basis(0).MinWidth(150).Children(func() {
				if !p.HasTrack {
					ui.Row(ctx).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Box(ctx).Size(48, 48).Radius(8).Background(t.Hover).Center().Children(func() {
							ui.Icon(ctx, e.Icon(skin.IconNote)).Size(18, 18).TextColor(t.Faint)
						})
						ui.Text(ctx, "未在播放").FontSize(13).TextColor(t.Muted)
					})
					return
				}
				info := ui.ButtonBase(ctx.Key("info")).Gap(12).AlignItems(ui.Center).FocusRing(false).Shrink(1).MinWidth(0).Label("打开正在播放")
				hovered := info.Hovered()
				info.Children(func() {
					ui.Box(ctx).Size(48, 48).Shrink(0).Children(func() {
						e.Thumb(ctx, skin.Cover{URL: p.Picture.URL, PX: p.Picture.PX}, 48, 8).Shadow(0, 2, 8, 0, t.CardShade)
						if hovered {
							ui.Box(ctx).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(8).Center().
								Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
								ui.Icon(ctx, e.Icon(skin.IconDown)).Size(18, 18).Rotate(180)
							})
						}
					})
					ui.Column(ctx).Shrink(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(ctx, p.Title).FontSize(13.5).FontWeight(600).SingleLine()
						sub, color := playerSubtitle(e, p)
						if sub != "" {
							ui.Text(ctx, sub).FontSize(12).TextColor(color).SingleLine()
						} else {
							playerArtists(e, p.Artists, t.Muted, t.Text)
						}
					})
				})
				if info.Clicked() && p.Open.Valid() {
					e.Do(p.Open)
				}
				if p.Like.Valid() {
					e.Style.Like(e, skin.Like{On: p.Like.On, Enabled: p.Like.Enabled, Size: 16, Color: t.Muted, Toggle: p.Like.Toggle}).Margin(0, 0, 0, 4).Shrink(0)
				}
			})

			// Controls over the progress.
			ui.Column(ctx).Width(440).Shrink(1).MinWidth(300).Gap(0).AlignItems(ui.Stretch).Children(func() {
				playerControls(e, p, t.Text, t.Muted, t.Selected, 18)
				ui.Row(ctx).Gap(10).AlignItems(ui.Center).Margin(-4, 0, 0, 0).Children(func() {
					ui.Text(ctx, p.Position).FontSize(10.5).FontFeatures("tnum").TextColor(t.Faint).Width(34).TextAlign(ui.End)
					if e.Style.Scrubber != nil {
						e.Style.Scrubber(e, skin.Scrubber{Key: "bar-scrub", Height: 14, Track: t.Press, Fill: t.Text.Alpha(0.75), Smoke: t.Accent, Progress: p.Progress}).Grow(1)
					}
					ui.Text(ctx, p.Duration).FontSize(10.5).FontFeatures("tnum").TextColor(t.Faint).Width(34)
				})
			})

			// The comments, the queue and the volume. The bubble reads as the
			// song's comments, which is what it opens, and the lyrics keep the
			// cover beside it and the menu for their way in.
			ui.Row(ctx).Grow(1).Basis(0).MinWidth(controls).Justify(ui.End).AlignItems(ui.Center).Gap(4).Children(func() {
				heard := t.Muted
				if p.CommentsActive {
					heard = t.Selected
				}
				if playerIconButton(e, "comments", skin.IconComment, 16, heard, "评论").Clicked() && p.Comments.Valid() {
					e.Do(p.Comments)
				}
				if playerIconButton(e, "queue", skin.IconQueue, 16, t.Muted, "播放队列").Clicked() && p.Queue.Valid() {
					e.Do(p.Queue)
				}
				if e.Style.PlayerVolume != nil {
					e.Style.PlayerVolume(e, skin.Volume{Key: "volume-button", Value: p.Volume, Muted: p.Muted, Color: t.Text.Alpha(0.75), Track: t.Press, AccessLabel: "音量"})
				}
			})
		})
	})
	return root
}

// playerSubtitle is what the bar says under the title: what was picked up,
// what went wrong, or that the next song is still loading.
func playerSubtitle(e *skin.Env, p scene.Player) (string, ui.Color) {
	switch {
	case p.Picked != "":
		return p.Picked, e.Tokens.Muted
	case p.Loading:
		return "正在缓冲…", e.Tokens.Muted
	case p.Error != "":
		return p.Error, e.Context.Theme().Danger
	}
	return "", e.Tokens.Muted
}

// playerArtists is a track's credits, each opening its page.
func playerArtists(e *skin.Env, artists []scene.Link, color, hover ui.Color) {
	ui.RichText(e.Context).TextColor(color).FontSize(12).SingleLine().Children(func() {
		for i, ar := range artists {
			if i > 0 {
				ui.Text(e.Context, ", ")
			}
			if ar.Page == "" || ar.ID == 0 {
				ui.Text(e.Context, ar.Name)
				continue
			}
			link := ui.Link(e.Context, ar.Name, "").TextColor(color)
			if link.Hovered() {
				link.TextColor(hover)
			}
			a := ar
			link.OnClick(func() { e.Do(scene.Action{Kind: scene.Open, Target: scene.Target{Page: a.Page, ID: a.ID}}) })
		}
	})
}

// playerControls is the row of controls: shuffle, previous, play, next,
// repeat.
func playerControls(e *skin.Env, p scene.Player, color, dim, on ui.Color, size float32) {
	ctx := e.Context
	ui.Row(ctx).Gap(size * 0.5).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		shuffle := dim
		if p.Shuffle {
			shuffle = on
		}
		if playerIconButton(e, "shuffle", skin.IconShuffle, size*0.62, shuffle, "随机播放").Clicked() {
			e.Do(scene.Action{Kind: scene.ToggleShuffle})
		}
		if playerIconButton(e, "prev", skin.IconPrev, size*0.85, color, "上一首").Clicked() {
			e.Do(scene.Action{Kind: scene.Previous})
		}
		box, icon := size*1.25+16, size*1.25
		if e.Platform == skin.Phone {
			box, icon = 48, 46
		}
		play := e.Style.PlayButton(e, skin.PlayButton{Box: box, Icon: icon, Playing: p.Playing, Color: color})
		if play.Clicked() {
			e.Do(scene.Action{Kind: scene.TogglePlay})
		}
		if playerIconButton(e, "next", skin.IconNext, size*0.85, color, "下一首").Clicked() {
			e.Do(scene.Action{Kind: scene.Next})
		}
		repeat, ricon := dim, skin.IconRepeat
		switch p.Repeat {
		case scene.RepeatAll:
			repeat = on
		case scene.RepeatOne:
			repeat, ricon = on, skin.IconRepeatOne
		}
		if playerIconButton(e, "repeat", ricon, size*0.62, repeat, "循环").Clicked() {
			e.Do(scene.Action{Kind: scene.CycleRepeat})
		}
	})
}

// playerIconButton is a glyph in a round button that lights under the
// pointer and gives under the press.
func playerIconButton(e *skin.Env, key string, icon skin.Icon, size float32, color ui.Color, label string) ui.Element {
	b := ui.ButtonBase(e.Context.Key(key)).Size(size+16, size+16).Center().Radius(999).Label(label).TextColor(color)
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
	b.Children(func() { ui.Icon(e.Context, e.Icon(icon)).Size(size, size) })
	return b
}
