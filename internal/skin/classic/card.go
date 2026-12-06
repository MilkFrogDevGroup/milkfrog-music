package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// card is a playlist or a podcast: its cover lifts under the pointer, where
// a play button shows on it, over its name and a line under that.
func card(e *skin.Env, d skin.Card) ui.Element {
	p := e.Tokens
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	b := ui.ButtonBase(e.Context).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(d.Name)
	hovered := b.Hovered()
	b.Children(func() {
		art := ui.Box(e.Context).AspectRatio(1).Radius(10)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.CardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.CardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() {
			e.Cover(e.Context, d.Cover, 10)
			if d.PlayCount != "" {
				ui.Row(e.Context).Absolute().Top(8).Right(8).Padding(2, 7).Radius(999).Gap(3).AlignItems(ui.Center).
					Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
					ui.Icon(e.Context, e.Icon(skin.IconHeadset)).Size(10, 10)
					ui.Text(e.Context, d.PlayCount).FontSize(10.5).FontWeight(600)
				})
			}
			coverPlay(e, hovered, d.Play)
		})
		name := ui.Text(e.Context, d.Name)
		e.Type.Apply(name, skin.TypeHeadline, skin.TextStyle{Size: 13, Weight: 500, LineHeight: 1.35}).MaxLines(2)
		if d.Sub != "" {
			sub := ui.Text(e.Context, d.Sub).TextColor(p.Muted).SingleLine()
			e.Type.Apply(sub, skin.TypeCaption, skin.TextStyle{Size: 12}).Margin(-6, 0, 0, 0)
		}
	})
	return b
}

// coverPlay plays a card from its cover, without opening it.
func coverPlay(e *skin.Env, shown bool, play func()) {
	if play == nil {
		return
	}
	b := ui.ButtonBase(e.Context.Key("play")).Absolute().Bottom(10).Right(10).Size(38, 38).Radius(999).Center().
		Background(e.Tokens.Accent).TextColor(e.Tokens.OnAccent).Label("播放").FocusRing(false).
		Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.3))
	pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6}
	// Keep the action visible on phones, with feedback while touching it.
	hovered := b.Hovered()
	if shown || e.Platform == skin.Phone || hovered {
		pose = ui.Pose{Scale: 1}
		if hovered {
			pose.Scale = 1.08
		}
	}
	b.AnimatePose(pose, e.Motion.PressOr(ui.Snappy))
	b.Children(func() { ui.Icon(e.Context, e.Icon(skin.IconPlay)).Size(15, 15).Margin(0, 0, 0, 2) })
	if b.Clicked() {
		play()
	}
}

// chartCard shows a chart with its top songs beside its cover.
func chartCard(e *skin.Env, d skin.Chart) ui.Element {
	p := e.Tokens
	b := ui.ButtonBase(e.Context).Gap(14).Padding(12).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(d.Name)
	hovered := b.Hovered()
	bg := p.Hover
	if hovered {
		bg = p.Press
	}
	b.Background(b.AnimateColor("bg", bg, e.Motion.HoverOr(ui.Animation{Duration: 140 * time.Millisecond})))
	b.Children(func() {
		ui.Box(e.Context).Size(84, 84).Radius(9).Shadow(0, 3, 10, -2, p.CardShade).Children(func() {
			e.Cover(e.Context, d.Cover, 9)
		})
		ui.Column(e.Context).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(e.Context).Gap(6).AlignItems(ui.Baseline).Children(func() {
				ui.Text(e.Context, d.Name).FontSize(14).FontWeight(700).SingleLine()
				ui.Text(e.Context, d.Freq).FontSize(11).TextColor(p.Faint).SingleLine()
			})
			for i, line := range d.Lines {
				ui.Row(e.Context).Gap(7).Children(func() {
					ui.Textf(e.Context, "%d", i+1).FontSize(12).FontWeight(700).Width(10).FontFeatures("tnum").TextColor(p.Muted)
					ui.RichText(e.Context,
						ui.Span{Text: line.First, Weight: 500},
						ui.Span{Text: "  " + line.Second, Color: p.Muted},
					).FontSize(12).SingleLine().Shrink(1).MinWidth(0)
				})
			}
		})
	})
	return b
}
