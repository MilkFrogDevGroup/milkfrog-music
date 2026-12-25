package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// dialog draws a panel over a scrim; the app says what it holds and whether
// it is open.
func dialog(e *skin.Env, d skin.Dialog) {
	if d.Open == nil {
		return
	}
	width, radius, gap := d.Width, d.Radius, d.Gap
	if width <= 0 {
		width = 360
	}
	if radius <= 0 {
		radius = 18
	}
	if gap <= 0 {
		gap = 8
	}
	pad := d.Padding
	if pad == (skin.Edges{}) {
		pad = skin.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24}
	}
	ui.DialogBase(e.Context.Key(d.Key), d.Open, func(backdrop, panel ui.Element) {
		anim := e.Motion.OverlayOr(ui.Snappy)
		backdrop.Background(e.Tokens.Scrim)
		// The overlay covers the whole window, so center the panel inside the
		// safe area to keep it clear of system bars and the open keyboard.
		top, right, bottom, left := e.Context.SafeArea()
		backdrop.Padding(top, right, bottom, left)
		panel.Width(width).Radius(radius).Gap(gap).
			Background(e.Tokens.BG).Border(1, e.Tokens.Hairline).
			Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &anim, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		if d.Label != "" {
			panel.Label(d.Label)
		}
		if d.Center {
			panel.AlignItems(ui.Center)
		}
		pad.Fill(panel)
		if d.Content != nil {
			d.Content(e.Context)
		}
	})
}

// popover draws a menu attached to the row that opened it, as wide as that
// row, in the skin's raised surface.
func popover(e *skin.Env, p skin.Popover) {
	if p.Open == nil {
		return
	}
	ui.PopoverBase(e.Context.Key(p.Key), p.Anchor, p.Open, func(panel ui.Element) {
		anim := e.Motion.OverlayOr(ui.Snappy)
		width := p.Width
		if width <= 0 {
			width = p.Anchor.Bounds().W
		}
		panel.AttachTo(p.Anchor, ui.AnchorTopStart, ui.AnchorBottomStart).Margin(0, 0, 6, 0).Padding(5).Gap(1).
			Radius(12).Background(e.Tokens.Sheet).Border(0.5, e.Tokens.Hairline).
			Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.2)).
			Role(ui.RoleMenu).FocusGroup(ui.Vertical).TransformOrigin(0.5, 1).
			Transition(ui.ElementTransition{Animation: &anim, Enter: &ui.Motion{Scale: 0.96, Y: 4}, Exit: &ui.Motion{Scale: 0.98}})
		if p.Label != "" {
			panel.Label(p.Label)
		}
		if width > 0 {
			panel.Width(width)
		}
		if p.Content != nil {
			p.Content(e.Context)
		}
	})
}

// toast draws the window's toasts near the bottom, in the skin's inverse
// surface: the app still owns their time and their text.
func toast(e *skin.Env) {
	const fade = 200 * time.Millisecond
	ui.ToastViewportBase(e.Context, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Bottom(24).AlignItems(ui.Center).Gap(8)
		for _, t := range toasts {
			p := ui.ToastBase(e.Context, t)
			box := p.Root.Row().AlignItems(ui.Center).Gap(16).Padding(10, 16).Radius(8).
				MaxWidth(520).Background(e.Tokens.Inverse).TextColor(e.Tokens.InverseText)
			box.Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, 0.25))
			opacity := float32(1)
			if left := p.Left(); left > 0 {
				if left < fade {
					opacity = float32(left) / float32(fade)
					e.Context.AnimationFrame()
				} else {
					e.Context.After(left - fade)
				}
			}
			box.Opacity(opacity)
			box.Children(func() {
				if t.Description == "" {
					ui.Text(e.Context, t.Title)
				} else {
					ui.Column(e.Context).Shrink(1).Gap(2).Children(func() {
						ui.Text(e.Context, t.Title).FontWeight(600)
						ui.Text(e.Context, t.Description).TextColor(e.Tokens.InverseText.Alpha(0.75))
					})
				}
			})
		}
	})
}
