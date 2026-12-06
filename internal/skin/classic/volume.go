package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// volumePopover holds the colors of a popover as the platform draws it.
type volumePopover struct {
	fill, edge, track, knob ui.Color
}

func volumePopoverColors(dark bool) volumePopover {
	if dark {
		return volumePopover{fill: ui.Hex("#2b2b2e"), edge: ui.RGBA(255, 255, 255, 0.14), track: ui.RGBA(255, 255, 255, 0.16), knob: ui.Hex("#ececec")}
	}
	return volumePopover{fill: ui.Hex("#f6f6f6"), edge: ui.RGBA(0, 0, 0, 0.12), track: ui.RGBA(0, 0, 0, 0.12), knob: ui.Hex("#ffffff")}
}

// playerVolume is the speaker, which opens the volume in a popover above it:
// a slider standing up, the volume in percent over it. The wheel over the
// speaker turns it up and down without opening it.
func playerVolume(e *skin.Env, d skin.Volume) ui.Element {
	c := e.Context.Key(d.Key)
	b := roundIconButton(e, 16, d.Color, accessLabel(d.AccessLabel))
	b.Children(func() { ui.Icon(c, e.Icon(volumeGlyph(d, true))).Size(16, 16) })
	open := ui.Local(b, "open", func() bool { return false })
	if b.Clicked() {
		*open = !*open
	}
	b.HandleInput(func(ev ui.InputEvent) bool { return scrollVolume(e, d, ev) })
	pop := volumePopoverColors(e.Tokens.Dark)
	if e.PaintsSurfaces {
		pop = volumePopover{fill: e.Tokens.Sidebar, edge: e.Tokens.Hairline, track: e.Tokens.Press, knob: e.Tokens.Text}
	}
	ui.PopoverBase(c.Key("volume-popover"), b, open, func(panel ui.Element) {
		const arrow = 7
		panel.AttachTo(b, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, arrow+3, 0).Width(52).Padding(11, 0, 12, 0).
			Radius(12).Background(pop.fill).Border(0.5, pop.edge).Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.2)).
			AlignItems(ui.Center).Gap(8).Label(accessLabel(d.AccessLabel))
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			// The arrow pointing at the speaker, its sides edged as the
			// panel is, over the panel's border.
			cx, foot := r.X+r.W/2, r.Y+r.H
			tip := (&ui.Path{}).MoveTo(cx-arrow-1, foot-0.75).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot-0.75).Close()
			p.FillPath(tip, pop.fill)
			edge := (&ui.Path{}).MoveTo(cx-arrow-1, foot).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot)
			p.StrokePath(edge, 0.5, pop.edge)
		})
		ui.Textf(c, "%d%%", int(d.Value*100+0.5)).FontSize(11).FontWeight(500).FontFeatures("tnum").TextColor(e.Tokens.Muted)
		verticalVolumeSlider(e, d, pop, panel)
	})
	return b
}

// verticalVolumeSlider is a vertical slider: a thin track, filled with the
// accent from the foot to a round knob.
func verticalVolumeSlider(e *skin.Env, d skin.Volume, pop volumePopover, panel ui.Element) {
	const knob, track = 20, 4
	v := ui.Local(panel, "volume", func() float64 { return d.Value })
	c := e.Context.Key("volume")
	s := ui.SliderBase(c, v, 0, 1).Vertical().Size(knob+8, 124).PaddingY(knob / 2).
		Step(0.01).AutoFocus().FocusRing(false).Label(accessLabel(d.AccessLabel))
	if !s.Pressed() {
		*v = d.Value
	}
	if s.Changed() {
		e.Do(scene.Action{Kind: scene.SetVolume, Value: *v})
	}
	s.HandleInput(func(ev ui.InputEvent) bool { return scrollVolume(e, d, ev) })
	pressed := s.Pressed()
	val := float32(*v)
	accent := e.Tokens.Accent
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*val
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, ui.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.12))
		fill := pop.knob
		if pressed {
			fill = fill.Mix(ui.RGB(0, 0, 0), 0.06)
		}
		p.Fill(k, fill, knob/2)
		p.Stroke(k, ui.RGBA(0, 0, 0, 0.08), knob/2, 0.5)
	})
}

// nowPlayingVolume is a slim slider with the speaker before it, which
// mutes and unmutes.
func nowPlayingVolume(e *skin.Env, d skin.Volume) ui.Element {
	c := e.Context.Key(d.Key)
	row := ui.Row(c).Gap(4).AlignItems(ui.Center)
	row.Children(func() {
		glyph := skin.IconVolume
		if d.Muted || d.Value == 0 {
			glyph = skin.IconMute
		}
		b := roundIconButton(e, 16, d.Color, "静音")
		b.Children(func() { ui.Icon(c, e.Icon(glyph)).Size(16, 16) })
		if b.Clicked() {
			e.Do(scene.Action{Kind: scene.ToggleMute})
		}
		v := ui.Local(row, "volume", func() float64 { return d.Value })
		sc := c.Key("volume")
		s := ui.SliderBase(sc, v, 0, 1).Width(d.Width).Height(16).FocusRing(false).Label(accessLabel(d.AccessLabel))
		if !s.Pressed() {
			*v = d.Value
		}
		if s.Changed() {
			e.Do(scene.Action{Kind: scene.SetVolume, Value: *v})
		}
		hot := s.Hovered() || s.Pressed()
		thick := float32(4)
		if hot {
			thick = 5
		}
		thick = s.AnimateTo("thick", thick, ui.Snappy)
		val := float32(*v)
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, d.Track, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*val), H: thick}, d.Color, thick/2)
		})
	})
	return row
}

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
func scrollVolume(e *skin.Env, d skin.Volume, ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll {
		return false
	}
	e.Do(scene.Action{Kind: scene.SetVolume, Value: min(1, max(0, d.Value-float64(ev.DY)/400))})
	return true
}

// volumeGlyph is the speaker for the volume: silent, or with one or two
// waves.
func volumeGlyph(d skin.Volume, full bool) skin.Icon {
	switch {
	case d.Muted || d.Value == 0:
		return skin.IconMute
	case d.Value < 0.4 && !full:
		return skin.IconVolumeLow
	default:
		return skin.IconVolume
	}
}

func accessLabel(s string) string {
	if s == "" {
		return "音量"
	}
	return s
}
