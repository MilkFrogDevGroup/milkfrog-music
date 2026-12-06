package classic

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// collection draws a page's header: the artwork on the left, its kind, name
// and credits beside it, the blurb and the controls under them. A phone has
// less room, so its artwork and name shrink and the controls sit closer.
func collection(e *skin.Env, d skin.Collection) ui.Element {
	if d.Compact {
		return compactCollection(e, d)
	}
	size, radius, titleSize, gap := float32(212), float32(14), float32(30), float32(28)
	if e.Platform == skin.Phone {
		size, radius, titleSize, gap = 132, 132*0.07, 22, 16
	}
	if d.Round {
		radius = size / 2
	}
	col := ui.Column(e.Context)
	col.Children(func() {
		ui.Row(e.Context).Gap(gap).AlignItems(ui.End).Padding(0, 0, d.Bottom, 0).Children(func() {
			if d.Art != nil {
				d.Art(e.Context, size, radius)
			} else {
				ui.Box(e.Context).Size(size, size).Radius(radius).Shadow(0, 18, 40, -10, e.Tokens.CardShade).Children(func() {
					e.Cover(e.Context, d.Cover, radius)
				})
			}
			ui.Column(e.Context).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
				ui.Text(e.Context, d.Kind).FontSize(12).FontWeight(600).TextColor(e.Tokens.Selected)
				title := ui.Text(e.Context, d.Title).FontSize(titleSize).FontWeight(800).LetterSpacing(-0.6).LineHeight(1.2)
				if e.Platform == skin.Desktop {
					title.MaxLines(2)
				}
				if d.Meta != nil {
					d.Meta(e.Context)
				}
				if desc := strings.TrimSpace(d.Description); desc != "" {
					ui.Text(e.Context, strings.ReplaceAll(desc, "\n", " ")).FontSize(12.5).TextColor(e.Tokens.Muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
				}
				if d.Actions != nil {
					row := ui.Row(e.Context).Gap(10)
					if e.Platform == skin.Desktop {
						row.Margin(10, 0, 0, 0)
					} else {
						row.Margin(8, 0, 0, 0)
					}
					row.Children(func() { d.Actions(e.Context) })
				}
			})
		})
		if d.Tail != nil {
			d.Tail(e.Context)
		}
	})
	return col
}

// compactCollection is the header a phone shows for a playlist, an album or
// an artist: artwork beside the name, the blurb under them both, and the way
// to read the rest of it.
func compactCollection(e *skin.Env, d skin.Collection) ui.Element {
	size, radius := float32(76), float32(9)
	if d.Round {
		size, radius = 68, 34
	}
	col := ui.Column(e.Context).FillWidth().Padding(20, 16, 16, 16).Gap(13)
	col.Children(func() {
		ui.Row(e.Context).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
			e.Thumb(e.Context, d.Cover, size, radius).Shrink(0)
			ui.Column(e.Context).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(e.Context, d.Kind).FontSize(9).FontWeight(650).LetterSpacing(2).TextColor(e.Tokens.Muted)
				ui.Text(e.Context, d.Title).FontSize(23).FontWeight(750).LineHeight(1.08).MaxLines(3)
				if d.Meta != nil {
					d.Meta(e.Context)
				}
			})
		})
		if desc := strings.TrimSpace(d.Description); desc != "" {
			ui.Row(e.Context).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
				text := ui.Text(e.Context, desc).FontSize(12).LineHeight(1.6).TextColor(e.Tokens.Muted).Grow(1).MinWidth(0)
				if !d.Expanded {
					text.MaxLines(2)
				}
				label := "展开"
				if d.Expanded {
					label = "收起"
				}
				b := ui.ButtonBase(e.Context.Key("description-expand")).Label("展开或收起简介").Checked(d.Expanded).Padding(4).Shrink(0)
				if d.OnExpand != nil {
					b.OnClick(d.OnExpand)
				}
				b.Children(func() { ui.Text(e.Context, label).FontSize(11).TextColor(e.Tokens.Selected) })
			})
		}
	})
	return col
}

// trackHeading is the line over a phone's list: what it lists, how many, and
// the menu and the button that start them.
func trackHeading(e *skin.Env, d skin.TrackHeading) ui.Element {
	row := ui.Row(e.Context).FillWidth().Padding(8, 16, 13, 16).Gap(7).AlignItems(ui.Center)
	row.Children(func() {
		if e.Style.Section != nil {
			e.Style.Section(e, skin.Section{Title: d.Title, Size: 17})
		} else {
			section(e, skin.Section{Title: d.Title, Size: 17})
		}
		ui.Textf(e.Context, "%d", d.Count).FontSize(12).TextColor(e.Tokens.Muted)
		ui.Spacer(e.Context)
		if d.Menu != nil {
			more := roundIconButton(e, 18, e.Tokens.Muted, "更多")
			more.Children(func() { ui.Icon(e.Context, e.Icon(skin.IconMore)).Size(18, 18) })
			more.Menu(d.Menu)
		}
		if d.Play != nil {
			b := ui.ButtonBase(e.Context.Key("play")).Label("播放").Disabled(d.Count == 0).Height(40).PaddingX(16).Radius(22).Background(e.Tokens.Accent).TextColor(e.Tokens.OnAccent).AlignItems(ui.Center).Gap(6)
			b.OnClick(d.Play)
			b.Children(func() {
				ui.Icon(e.Context, e.Icon(skin.IconPlay)).Size(15, 15)
				ui.Text(e.Context, "播放").FontSize(12).FontWeight(650)
			})
		}
	})
	return row
}

// roundIconButton is the platform's small round button, its fill rising under
// the pointer and its box shrinking as it is pressed.
func roundIconButton(e *skin.Env, size float32, color ui.Color, label string) ui.Element {
	b := ui.ButtonBase(e.Context).Size(size+16, size+16).Center().Radius(999).Label(label).TextColor(color)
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
	return b
}
