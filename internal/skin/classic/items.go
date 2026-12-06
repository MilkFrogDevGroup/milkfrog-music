package classic

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// segmented is a segmented control as AppKit draws one: segments of one
// width in a small gray track, divided by hairlines, the one chosen raised
// on a capsule that slides to the next as it changes.
func segmented(e *skin.Env, d skin.Segmented) ui.Element {
	c := e.Context
	const height, inset, radius = 24, 2, 6
	width := float32(0)
	for _, l := range d.Tabs {
		w, _ := c.MeasureText(0, ui.Span{Text: l, Size: 13})
		width = max(width, w+26)
	}
	track, capsule, divider := ui.RGBA(0, 0, 0, 0.06), ui.RGB(255, 255, 255), ui.RGBA(0, 0, 0, 0.13)
	if c.Theme().Dark {
		track, capsule, divider = ui.RGBA(255, 255, 255, 0.08), ui.RGBA(255, 255, 255, 0.24), ui.RGBA(255, 255, 255, 0.13)
	}
	active := d.Active
	parts := ui.SegmentedBase(c, &active, len(d.Tabs))
	at := parts.Track.AnimateTo("at", float32(active), ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	n := len(d.Tabs)
	dark := c.Theme().Dark
	parts.Track.Height(height).Padding(inset).Radius(radius).Background(track).Draw(func(p *ui.Painter, r ui.Rect) {
		// Hairlines between segments, but beside the capsule.
		for i := 1; i < n; i++ {
			if d := float32(i) - at; d > -1 && d < 2 {
				continue
			}
			x := r.X + inset + float32(i)*width
			p.Fill(ui.Rect{X: x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, divider, 0)
		}
		pill := ui.Rect{X: r.X + inset + at*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !dark {
			p.Shadow(pill, radius-1, 0, 0.5, 1, 0, ui.RGBA(0, 0, 0, 0.2))
			p.Shadow(pill, radius-1, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.06))
		}
		p.Fill(pill, capsule, radius-1)
	}).Children(func() {
		for i, l := range d.Tabs {
			seg := parts.Segment(i).Width(width).Height(height - 2*inset).Center().Radius(radius - 1)
			if seg.Pressed() && i != active {
				seg.Background(divider)
			}
			seg.Children(func() { ui.Text(c, l).FontSize(13).TextColor(e.Tokens.Text).SingleLine() })
		}
	})
	// The control moves the choice itself; the page hears it once, here.
	if active != d.Active && d.OnPick != nil {
		d.OnPick(active)
	}
	return parts.Track
}

// artistCard is an artist's round portrait over their name.
func artistCard(e *skin.Env, d skin.ArtistCard) ui.Element {
	c := e.Context
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(d.Name)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(999)
		if hovered {
			art.Shadow(0, 12, 28, -6, e.Tokens.CardShade)
		} else {
			art.Shadow(0, 2, 8, -2, e.Tokens.CardShade)
		}
		art.Children(func() { e.Cover(c, d.Cover, 999) })
		ui.Text(c, d.Name).FontSize(13).FontWeight(500).SingleLine().AlignSelf(ui.Center)
	})
	return card
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and what the page says of it.
func albumCard(e *skin.Env, d skin.AlbumCard) ui.Element {
	c := e.Context
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(d.Name)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(10)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, e.Tokens.CardShade)
		} else {
			art.Shadow(0, 2, 8, -2, e.Tokens.CardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() { e.Cover(c, d.Cover, 10) })
		ui.Text(c, d.Name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		ui.Text(c, d.Meta).FontSize(12).TextColor(e.Tokens.Muted).SingleLine().Margin(-6, 0, 0, 0)
	})
	return card
}

// userRow is a listener in a list, with what they say of themselves.
func userRow(e *skin.Env, d skin.UserRow) ui.Element {
	c := e.Context
	row := ui.ButtonBase(c).Padding(10, 12).Gap(14).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(d.Name)
	if row.Hovered() {
		row.Background(e.Tokens.Hover)
	}
	row.Children(func() {
		e.Thumb(c, d.Cover, 48, 24)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, d.Name).FontSize(14).FontWeight(600).SingleLine()
			if d.Signature != "" {
				ui.Text(c, d.Signature).FontSize(12.5).TextColor(e.Tokens.Muted).SingleLine()
			}
		})
	})
	return row
}

// podcastRow is a podcast in a list, with who makes it and what it is about.
func podcastRow(e *skin.Env, d skin.PodcastRow) ui.Element {
	c := e.Context
	row := ui.ButtonBase(c).Padding(10, 12).Gap(14).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(d.Name)
	if row.Hovered() {
		row.Background(e.Tokens.Hover)
	}
	row.Children(func() {
		e.Thumb(c, d.Cover, 64, 8)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, d.Name).FontSize(14).FontWeight(600).SingleLine()
			meta := strings.TrimSpace(d.Meta)
			if meta != "" {
				ui.Text(c, meta).FontSize(12.5).TextColor(e.Tokens.Muted).SingleLine()
			}
			if d.Description != "" {
				ui.Text(c, d.Description).FontSize(12.5).TextColor(e.Tokens.Muted).SingleLine()
			}
		})
	})
	return row
}

// empty says a list has nothing in it.
func empty(e *skin.Env, msg string) ui.Element {
	return ui.Text(e.Context, msg).FontSize(13).TextColor(e.Tokens.Muted).Padding(40, 0).AlignSelf(ui.Center)
}
