package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

var fmWhite = ui.RGB(255, 255, 255)

// fmPage is the personal FM: what it plays, large, over its cover's
// colours, with the FM's own controls, and heart mode below.
func fmPage(e *skin.Env, d scene.FM) ui.Element {
	p := e.Page
	return ui.Scroll(e.Context.Key("fm")).TrackScroll(p.Scroll).Grow(1).
		Padding(p.Top+p.Gap, p.Pad, p.Bottom+48, p.Pad).ScrollbarInsets(p.Top, 0, p.Bottom, 0).
		Children(func() {
			p.MarkStart(e.Context)
			defer p.MarkEnd(e.Context)
			fmHeader(e, d)
			fmCard(e, d)
			e.Style.Section(e, skin.Section{Title: "心动模式", Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
			heartCard(e, d.Heart)
		})
}

// fmHeader is the page's name and the modes it plays in.
func fmHeader(e *skin.Env, d scene.FM) {
	labels := make([]string, len(d.Modes))
	for i, tab := range d.Modes {
		labels[i] = tab.Label
	}
	ui.Row(e.Context).AlignItems(ui.End).Children(func() {
		ui.Box(e.Context).Grow(1).Children(func() {
			e.Style.Heading(e, skin.Heading{Title: d.Title, Sub: d.Sub, Size: e.Page.Heading})
		})
		ui.Box(e.Context).Margin(0, 0, 22, 0).Children(func() {
			e.Style.Segmented(e, skin.Segmented{Tabs: labels, Active: d.Active, OnPick: func(i int) {
				if i >= 0 && i < len(d.Modes) {
					do(e, d.Modes[i].Open)
				}
			}})
		})
	})
}

// fmCard shows the song the FM plays, or how to start it.
func fmCard(e *skin.Env, d scene.FM) {
	card := ui.Box(e.Context.Key("fm-card")).Height(320).Radius(24).Background(ui.Hex("#232328")).
		TextColor(fmWhite).Shadow(0, 18, 44, -16, e.Tokens.CardShade)
	var art string
	if d.Track != nil {
		art = d.Track.Picture.URL
	}
	in := float32(0)
	if art != "" && e.Backdrop != nil {
		in = e.Backdrop(e.Context, card, art)
	}
	card.Children(func() {
		if in < 1 {
			ui.Box(e.Context).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(24).
				LinearGradient(ui.LinearGradient{Angle: 135, Oklab: true, From: ui.Oklch(0.42, 0.14, 20), To: ui.Oklch(0.3, 0.1, 300)})
		}
		if art != "" && e.BackdropArt != nil {
			e.BackdropArt(e.Context, art, 24, in)
		}
		ui.Box(e.Context).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(24).
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.35), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0.1), At: 1},
			}})
		ui.Row(e.Context).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(36, 40).Gap(40).AlignItems(ui.Center).Children(func() {
			fmCovers(e, d)
			fmInfo(e, d)
		})
	})
}

// fmCovers stacks the cover playing over the next one's, which peeks out
// behind it, tilted, as the FM's own player shows them.
func fmCovers(e *skin.Env, d scene.FM) {
	const size = float32(232)
	ui.Box(e.Context).Size(size+36, size).Shrink(0).Children(func() {
		if d.Track != nil && d.Track.HasNext {
			back := ui.Box(e.Context.Key(d.Track.NextID)).Absolute().Top(16).Left(36).Size(size-32, size-32).Radius(14).Opacity(0.55).Background(fmWhite.Alpha(0.12)).
				Shadow(0, 10, 24, -8, ui.RGBA(0, 0, 0, 0.4))
			back.AnimatePose(ui.Pose{Rotate: 6, X: 14}, ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}})
			back.Children(func() { e.Cover(e.Context, skin.Cover{URL: d.Track.Next.URL, PX: d.Track.Next.PX}, 14) })
		}
		front := ui.Box(e.Context.Key("front")).Absolute().Top(0).Left(0).Size(size, size).Radius(16).
			Background(fmWhite.Alpha(0.12)).Shadow(0, 20, 44, -10, ui.RGBA(0, 0, 0, 0.55))
		if d.Track == nil {
			front.Center().Children(func() {
				if icon := e.Icon(skin.IconRadio); icon != nil {
					ui.Icon(e.Context, icon).Size(64, 64).TextColor(fmWhite.Alpha(0.85))
				}
			})
			return
		}
		scale := float32(1)
		if !d.Track.Playing {
			scale = 0.94
		}
		front.AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
		front.Children(func() {
			ui.Box(e.Context.Key(d.Track.ID)).Fill().Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.92}}).
				Children(func() { e.Cover(e.Context, skin.Cover{URL: d.Track.Picture.URL, PX: d.Track.Picture.PX}, 16) })
		})
	})
}

// fmInfo is what the FM card says: how it plays, the song, and the
// controls of it, in a column beside its cover.
func fmInfo(e *skin.Env, d scene.FM) {
	col := ui.Column(e.Context).Gap(8).Grow(1).Shrink(1).MinWidth(0)
	col.Children(func() {
		ui.Row(e.Context).Gap(6).AlignItems(ui.Center).Children(func() {
			if icon := e.Icon(skin.IconRadio); icon != nil {
				ui.Icon(e.Context, icon).Size(14, 14).TextColor(fmWhite.Alpha(0.75))
			}
			ui.Text(e.Context, d.Label).FontSize(12).FontWeight(600).TextColor(fmWhite.Alpha(0.75))
		})
		if d.Track == nil {
			ui.Text(e.Context, d.IdleTitle).FontSize(30).FontWeight(800).LetterSpacing(-0.6)
			ui.Text(e.Context, d.IdleSub).FontSize(13.5).TextColor(fmWhite.Alpha(0.75))
			label := "开始收听"
			if d.Starting {
				label = "正在调频…"
			}
			ui.Row(e.Context).Margin(18, 0, 0, 0).Children(func() {
				if pillButton(e, "start", skin.IconPlay, label, fmWhite, ui.Hex("#1d1d1f")).Clicked() {
					do(e, d.Start)
				}
			})
			return
		}
		ui.Text(e.Context, d.Track.Title).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
		switch {
		case d.Track.Loading:
			ui.Text(e.Context, "正在缓冲…").FontSize(14).TextColor(fmWhite.Alpha(0.7)).SingleLine()
		case d.Track.Err != "":
			ui.Text(e.Context, d.Track.Err).FontSize(14).TextColor(fmWhite).SingleLine()
		default:
			ui.RichText(e.Context).FontSize(14).TextColor(fmWhite.Alpha(0.7)).SingleLine().Children(func() {
				for i, ar := range d.Track.Artists {
					if i > 0 {
						ui.Text(e.Context, ", ")
					}
					if ar.ID != 0 && ar.Page != "" {
						link := ui.Link(e.Context, ar.Name, "").TextColor(fmWhite.Alpha(0.7))
						if link.Hovered() {
							link.TextColor(fmWhite)
						}
						link.OnClick(func() {
							do(e, scene.Action{Kind: scene.Open, Target: scene.Target{Page: ar.Page, ID: ar.ID}})
						})
					} else {
						ui.Text(e.Context, ar.Name)
					}
				}
				if d.Track.Album.Name != "" {
					ui.Text(e.Context, " — ")
					if d.Track.Album.ID != 0 && d.Track.Album.Page != "" {
						link := ui.Link(e.Context, d.Track.Album.Name, "").TextColor(fmWhite.Alpha(0.7))
						if link.Hovered() {
							link.TextColor(fmWhite)
						}
						link.OnClick(func() {
							do(e, scene.Action{Kind: scene.Open, Target: scene.Target{Page: d.Track.Album.Page, ID: d.Track.Album.ID}})
						})
					} else {
						ui.Text(e.Context, d.Track.Album.Name)
					}
				}
			})
		}
		ui.Row(e.Context).Gap(14).AlignItems(ui.Center).Margin(20, 0, 0, -8).Children(func() {
			if d.Track.Trash.Valid() {
				if b := fmIconButton(e, "trash", skin.IconTrash, 20, fmWhite.Alpha(0.8), "不喜欢"); b.Clicked() {
					do(e, d.Track.Trash)
				}
			}
			l := skin.Like{On: d.Track.Liked.On, Enabled: d.Track.Liked.Enabled, Toggle: d.Track.Liked.Toggle, Size: 20, Color: fmWhite.Alpha(0.8)}
			likeHeart(e, l)
			play := ui.ButtonBase(e.Context.Key("play")).Size(56, 56).Center().Radius(999).Background(fmWhite).
				TextColor(ui.Hex("#1d1d1f")).Label("播放/暂停")
			pose := ui.Pose{}
			if play.Pressed() {
				pose.Scale = 0.92
			} else if play.Hovered() {
				pose.Scale = 1.05
			}
			play.AnimatePose(pose, ui.Snappy)
			play.Children(func() {
				if e.PlayIcon != nil {
					e.PlayIcon(e.Context, play, d.Track.Playing, 22)
				}
			})
			if play.Clicked() {
				do(e, d.Track.Toggle)
			}
			if b := fmIconButton(e, "next", skin.IconNext, 20, fmWhite.Alpha(0.8), "下一首"); b.Clicked() {
				do(e, d.Track.NextOne)
			}
		})
	})
}

// fmIconButton is a small glyph that asks for what it draws.
func fmIconButton(e *skin.Env, key any, icon skin.Icon, size float32, color ui.Color, label string) ui.Element {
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
	b.Children(func() {
		if ic := e.Icon(icon); ic != nil {
			ui.Icon(e.Context, ic).Size(size, size)
		}
	})
	return b
}

// heartCard starts heart mode: songs like those the listener likes.
func heartCard(e *skin.Env, d scene.HeartCard) {
	p := e.Tokens
	icon := func(c *ui.Context, size float32) {
		ui.Box(c).Size(size, size).Radius(16).Center().Shrink(0).
			LinearGradient(ui.LinearGradient{Angle: 135, Oklab: true, From: ui.Oklch(0.72, 0.17, 10), To: ui.Oklch(0.58, 0.22, 350)}).
			TextColor(fmWhite).Children(func() {
			if ic := e.Icon(skin.IconHeartFill); ic != nil {
				ui.Icon(c, ic).Size(size*0.46, size*0.46)
			}
		})
	}
	words := func(c *ui.Context) {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, "从你喜欢的音乐出发").FontSize(15).FontWeight(700)
			ui.Text(c, "根据你红心过的歌曲，智能推荐风格相似的音乐，与你的喜欢穿插播放").FontSize(12.5).TextColor(p.Muted)
		})
	}
	buttons := func(c *ui.Context) {
		if d.On {
			if pillButton(e, "exit-heart", skin.IconX, "退出心动模式", p.Press.Over(p.BG), p.Text).Clicked() {
				do(e, d.Exit)
			}
		}
		label := "开启心动模式"
		switch {
		case !d.Enabled:
			label = "登录后开启"
		case d.On:
			label = "正在播放"
		case d.Starting:
			label = "正在开启…"
		}
		if pillButton(e, "heart", skin.IconHeartFill, label, p.Accent, p.OnAccent).Clicked() {
			do(e, d.Start)
		}
	}
	ui.Row(e.Context).Padding(22, 26).Gap(20).Radius(18).AlignItems(ui.Center).Background(p.Hover).Children(func() {
		icon(e.Context, 56)
		words(e.Context)
		buttons(e.Context)
	})
}
