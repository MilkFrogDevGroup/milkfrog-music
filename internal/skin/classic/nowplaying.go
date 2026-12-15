package classic

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// npMaxWidth is how wide the cover and the pane beside it go, at most.
const npMaxWidth = 1280

// npSideX is how far in from the sides of a view w wide the cover and the
// pane beside it are: in a wide window they keep together in the middle.
func npSideX(w float32) float32 {
	return max(72, (w-npMaxWidth)/2)
}

// npTabsHeight is how tall the row of tabs is, for what is under it to
// start below it.
const npTabsHeight = 28

// nowPlaying draws the view over the window of what plays: its cover and
// what the song is, the controls under it, and the pane beside it.
func nowPlaying(e *skin.Env, p scene.NowPlaying) ui.Element {
	ctx := e.Context
	white := ui.RGB(255, 255, 255)
	root := ui.Box(ctx.Key("now-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.Hex("#0b0b0d")).TextColor(white)
	pointerIn := root.Hovered()
	root.Children(func() {
		if e.NowPlayingBackdrop != nil {
			e.NowPlayingBackdrop(ctx)
		}
		ui.Column(ctx).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() {
			nowPlayingBody(e, p, white, pointerIn)
		})
	})
	return root
}

func nowPlayingBody(e *skin.Env, p scene.NowPlaying, white ui.Color, pointerIn bool) {
	ctx := e.Context
	w, h := ctx.Size()
	dim := white.Alpha(0.7)
	accent := e.NowPlayingAccent

	// The top strip drags the window. Its buttons sit at the right, one row
	// of the same size and the same gaps: the chevron that closes the view,
	// which shows while the pointer is in the window, as the tabs do, and
	// always on the whole screen, and the window's own buttons.
	ui.Row(ctx).Height(p.Top).Justify(ui.Center).AlignItems(ui.Center).DragWindow().Children(func() {
		ui.Row(ctx).Absolute().Right(20).Top(0).Height(p.Top).AlignItems(ui.Center).Gap(2).Children(func() {
			npReveal(ui.Box(ctx.Key("close-reveal")), pointerIn || p.Fullscreen).Children(func() {
				if nowPlayingIconButton(e, "np-close", skin.IconDown, 19, 32, dim, "关闭正在播放").Clicked() {
					e.Do(scene.Action{Kind: scene.CloseNowPlaying})
				}
			})
			screen, screenLabel := skin.IconExpand, "全屏播放"
			if p.Fullscreen {
				screen, screenLabel = skin.IconCollapse, "退出全屏"
			}
			if nowPlayingIconButton(e, "np-fullscreen", screen, 17, 32, dim, screenLabel).Clicked() {
				e.Do(scene.Action{Kind: scene.ToggleFullscreen})
			}
			if e.NowPlayingWindowControls != nil && !p.Fullscreen {
				e.NowPlayingWindowControls(ctx, dim)
			}
		})
	})

	side := float32(math.Min(float64(w)*0.36, 440))
	// The cover leaves room above it for the tabs, starting as far under
	// them as the wall's song does.
	coverSize := min(side, h-436)
	// The column is as wide as the cover, for the cover, what plays and the
	// tabs over it to start at one edge, but wide enough for the controls.
	side = max(coverSize, 280)
	padX := npSideX(w)
	npReveal(ui.Row(ctx.Key("tabs")).Absolute().Top(p.Top).Left(padX).Height(npTabsHeight).Gap(6).AlignItems(ui.Center), pointerIn || p.Fullscreen).Children(func() {
		nowPlayingTabs(e, p)
	})
	ui.Row(ctx).Grow(1).Padding(0, padX, 44, padX).Gap(72).AlignItems(ui.Stretch).Children(func() {
		var coverTop float32
		ui.Column(ctx).Width(side).Justify(ui.Center).Gap(0).Children(func() {
			coverTop = ui.Box(ctx.Key("cover-top")).Height(0).LayoutBounds().Y
			if e.NowPlayingCover != nil {
				e.NowPlayingCover(ctx, coverSize)
			}

			ui.Row(ctx).Gap(8).AlignItems(ui.Center).Margin(36, 0, 18, 0).Children(func() {
				ui.Column(ctx).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
					if e.NowPlayingRadio != nil {
						e.NowPlayingRadio(ctx)
					}
					ui.Text(ctx, p.Title).FontSize(22).FontWeight(700).LetterSpacing(-0.3).SingleLine()
					nowPlayingArtists(e, p.Artists, p.Album, white.Alpha(0.6), white).FontSize(15).SingleLine()
					if p.Source != "" {
						ui.Row(ctx).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(ctx.Key("lyric-source"), p.Source).FontSize(12).TextColor(white.Alpha(0.6)).SingleLine().Shrink(1).MinWidth(0)
							lyricToggle(e, "译", "翻译", p.Translation)
							lyricToggle(e, "音", "音译", p.Romanization)
						})
					}
				})
				if p.Like.Valid() {
					e.Style.Like(e, skin.Like{On: p.Like.On, Enabled: p.Like.Enabled, Size: 22, Color: white.Alpha(0.7), Toggle: p.Like.Toggle})
				}
				if len(p.Menu.Items) > 0 {
					moreButton(e, 22, white.Alpha(0.7), p.Menu).Margin(0, -8, 0, 0)
				}
			})
			if e.Style.Scrubber != nil {
				e.Style.Scrubber(e, skin.Scrubber{
					Key: "np-scrub", Height: 16,
					Track: white.Alpha(0.18), Fill: white.Alpha(0.9),
					Smoke: accent.Mix(white, 0.35), Progress: p.Progress,
				})
			}
			// As tall with the quality's badge as without it: the badge goes
			// while the next song loads, and the column would move with it.
			ui.Row(ctx).Height(16).AlignItems(ui.Center).Children(func() {
				ui.Text(ctx, p.Position).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
				ui.Spacer(ctx)
				nowPlayingQuality(ctx, p.Quality)
				ui.Spacer(ctx)
				status := p.Remaining
				if p.Loading {
					status = "正在缓冲…"
				}
				ui.Text(ctx, status).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			})
			ui.Box(ctx).Margin(14, 0, 18, 0).Children(func() {
				playerControls(e, scene.Player{Playing: p.Playing, Shuffle: p.Shuffle, Repeat: p.Repeat},
					white, white.Alpha(0.45), accent, 28)
			})
			ui.Row(ctx).Justify(ui.Center).Gap(10).Children(func() {
				if e.Style.NowPlayingVolume != nil {
					e.Style.NowPlayingVolume(e, skin.Volume{
						Key: "np-volume", Value: p.Volume, Muted: p.Muted, Width: 180,
						Color: white.Alpha(0.7), Track: white.Alpha(0.18), AccessLabel: "音量",
					})
				}
				if e.ToggleEffects != nil {
					npEffectsButton(e, ui.Hex("#c2c2c4"), p.EffectsOn)
				}
			})
		})

		pane := ui.Column(ctx.Key("pane")).Grow(1).Basis(0).MinWidth(0)
		pane.Children(func() {
			// The pane starts level with the cover beside it, but below the
			// tabs, which sit out of the flow.
			b := pane.LayoutBounds()
			top := float32(0)
			if e.NowPlayingPaneTop != nil {
				top = e.NowPlayingPaneTop(b, coverTop)
			}
			ui.Box(ctx).Height(top)
			if e.NowPlayingPane != nil {
				e.NowPlayingPane(ctx)
			}
		})
	})
}

// npReveal fades e in while the pointer is in the window, and out when it
// leaves.
func npReveal(e ui.Element, shown bool) ui.Element {
	pose := ui.Pose{Fade: 1}
	if shown {
		pose = ui.Pose{}
	}
	return e.AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond})
}

// nowPlayingTabs draws the tabs of Now Playing, the one showing filled. The
// effects entrance is tab-shaped but not a pane: while its page is open it
// shows an underline instead of filling.
func nowPlayingTabs(e *skin.Env, p scene.NowPlaying) {
	white := ui.RGB(255, 255, 255)
	for i, t := range p.Tabs {
		b := ui.ButtonBase(e.Context.Key(i)).Padding(6, 14).Radius(999).FocusRing(false).Label(t.Label + t.CountText)
		if t.Entry {
			bg, fg := ui.Transparent, white.Alpha(0.55)
			if p.EffectsOpen {
				fg = white
			} else if b.Hovered() {
				bg = white.Alpha(0.06)
			}
			b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
			if p.EffectsOpen {
				b.Draw(func(paint *ui.Painter, r ui.Rect) {
					paint.Fill(ui.Rect{X: r.X + 14, Y: r.Y + r.H - 1.5, W: r.W - 28, H: 1.5}, white.Alpha(0.9), 0.75)
				})
			}
			b.Children(func() { ui.Text(e.Context, t.Label).FontSize(13).FontWeight(600).TextColor(fg) })
			act := t.Open
			if b.Clicked() {
				e.Do(act)
			}
			continue
		}
		bg, fg := ui.Transparent, white.Alpha(0.55)
		if i == p.Active {
			bg, fg = white.Alpha(0.14), white
		} else if b.Hovered() {
			bg = white.Alpha(0.06)
		}
		b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
		b.Children(func() {
			ui.Text(e.Context, t.Label).FontSize(13).FontWeight(600).TextColor(fg)
			if t.Count > 0 && e.NowPlayingCount != nil {
				e.NowPlayingCount(e.Context, t.Count, t.CountText, fg)
			}
		})
		act := t.Open
		if b.Clicked() {
			e.Do(act)
		}
	}
}

// nowPlayingArtists is who made what plays, each opening their page.
func nowPlayingArtists(e *skin.Env, artists []scene.Link, album scene.Link, color, hover ui.Color) ui.Element {
	return ui.RichText(e.Context).TextColor(color).Children(func() {
		for i, ar := range artists {
			if i > 0 {
				ui.Text(e.Context, ", ")
			}
			npLink(e, i, ar, color, hover)
		}
		if album.Name != "" {
			ui.Text(e.Context, " — ")
			npLink(e, "album", album, color, hover)
		}
	})
}

// npLink is a name in the line under the title that opens its page.
func npLink(e *skin.Env, key any, l scene.Link, color, hover ui.Color) {
	if l.ID != 0 && l.Page != "" {
		link := ui.Link(e.Context.Key(key), l.Name, "").TextColor(color)
		if link.Hovered() {
			link.TextColor(hover)
		}
		link.OnClick(func() {
			e.Do(scene.Action{Kind: scene.Open, Target: scene.Target{Page: l.Page, ID: l.ID}})
		})
		return
	}
	ui.Text(e.Context, l.Name)
}

func lyricToggle(e *skin.Env, text, name string, t scene.SubtitleToggle) {
	if !t.Toggle.Valid() {
		return
	}
	ctx := e.Context
	hint := "切换" + name
	if !t.Available {
		hint = "本曲暂无" + name
	}
	b := ui.ButtonBase(ctx.Key(name)).Label("切换"+name).Tooltip(hint).Checked(t.On).Size(25, 22).Radius(7).Center()
	bg, fg := white.Alpha(.09), white.Alpha(.75)
	if t.On {
		bg, fg = white.Alpha(.92), ui.RGB(0, 0, 0).Alpha(.86)
	} else if b.Hovered() {
		bg = white.Alpha(.2)
	}
	if !t.Available {
		b.Opacity(.45)
	}
	if t.Available || t.On {
		b.Cursor(ui.CursorPointer).OnClick(func() { e.Do(t.Toggle) })
	} else {
		b.Disabled(true)
	}
	b.Background(bg).Children(func() { ui.Text(ctx, text).FontSize(12).FontWeight(600).TextColor(fg) })
}

// nowPlayingQuality marks a lossless stream, as it plays.
func nowPlayingQuality(c *ui.Context, quality string) {
	if quality == "" {
		return
	}
	ui.Text(c, quality).FontSize(9.5).FontWeight(800).LetterSpacing(0.6).TextColor(ui.Hex("#f5d58a")).
		Padding(1, 6).Radius(4).Border(1, ui.Hex("#f5d58a").Alpha(0.55))
}

func nowPlayingIconButton(e *skin.Env, key string, icon skin.Icon, size, box float32, color ui.Color, label string) ui.Element {
	b := ui.ButtonBase(e.Context.Key(key)).Size(box, box).Center().Radius(999).Label(label).TextColor(color)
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

// npEffectsButton is the square beside the volume that switches the whole
// chain: three faders in one solid colour, dimmed and slashed when off.
func npEffectsButton(e *skin.Env, color ui.Color, on bool) ui.Element {
	label := "效果器 关"
	tint := color.Alpha(0.35)
	if on {
		label, tint = "效果器 开", color
	}
	b := ui.ButtonBase(e.Context.Key("np-effects")).Size(28, 28).Center().Radius(6).
		FocusRing(false).Label(label).Tooltip(label).Role(ui.RoleButton)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		for i, dy := range []float32{-4, 1, -1} {
			x := cx - 5 + float32(i)*5
			p.Fill(ui.Rect{X: x - 0.75, Y: cy - 7, W: 1.5, H: 14}, tint, 1)
			p.Fill(ui.Rect{X: x - 2.5, Y: cy + dy - 2, W: 5, H: 4}, tint, 1)
		}
		if !on {
			slash := (&ui.Path{}).MoveTo(cx-7, cy+7).LineTo(cx+7, cy-7)
			p.StrokePath(slash, 1.5, color.Alpha(0.85))
		}
	})
	if b.Clicked() {
		e.ToggleEffects()
	}
	return b
}
