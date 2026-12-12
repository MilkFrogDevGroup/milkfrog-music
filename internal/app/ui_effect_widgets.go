package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// effectPalette keeps a panel's colours in one place. The equalizer passes its
// warm brown palette through these widgets.
type effectPalette struct {
	App, Chassis, Panel, Scope, Subtle, Strong ui.Color
	Text, Muted                                ui.Color
	Accent, Accent2, Danger, Grid, GridHead    ui.Color
	Success                                    ui.Color
	DisplayFont, MonoFont                      string
}

var eqWidgetPalette = effectPalette{
	App: eqBG, Chassis: eqChassis, Panel: eqConsole, Scope: eqScope,
	Subtle: eqSubtle, Strong: eqStrong, Text: eqText, Muted: eqMuted,
	Accent: eqAccent, Accent2: eqSecond, Danger: eqDanger, Grid: eqGrid, GridHead: eqGridHead,
	DisplayFont: eqDisplayFont, MonoFont: eqMonoFont,
}

// numberBox is the palette-aware text field. It commits on Enter or blur,
// rounds to step, and reverts illegal text to the current value.
func numberBox(c *ui.Context, key, label, unit string, v *float32, lo, hi, step float32,
	format func(float32) string, disabled bool, pal effectPalette) (ui.Element, func()) {
	if format == nil {
		format = func(n float32) string { return fmt.Sprintf("%.2f", n) }
	}
	col := ui.Column(c.Key(key)).FillWidth().Gap(3)
	text := ui.Local(col, "text", func() string { return format(*v) })
	shown := ui.Local(col, "shown", func() float32 { return *v })
	wasFocused := ui.Local(col, "focused", func() bool { return false })
	commit := func() {
		raw := strings.TrimSpace(*text)
		n, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", "."), 64)
		if err == nil {
			n = math.Round(n/float64(step)) * float64(step)
		}
		if err != nil || n < float64(lo) || n > float64(hi) {
			*text = format(*v)
			return
		}
		*v = float32(n)
		*shown = *v
		*text = format(*v)
	}
	col.Children(func() {
		row := ui.Row(c.Key(key + "-row")).FillWidth().Gap(5).AlignItems(ui.Center)
		row.Children(func() {
			var ring bool
			in := ui.TextInputBase(c.Key(key+"-field"), text).Height(27).Padding(3, 6).Radius(5).
				Background(pal.Scope).Border(1, pal.Subtle).Font(pal.MonoFont).FontSize(13).FontWeight(600).
				TextColor(pal.Accent).CaretColor(pal.Accent).FocusRing(false).Label(label)
			in.Disabled(disabled)
			if disabled {
				in.TextColor(pal.Muted.Alpha(0.5))
			}
			in.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, pal.Scope, 5)
				border := pal.Subtle
				switch {
				case disabled:
					border = pal.Subtle.Alpha(0.5)
				case ring:
					border = pal.Accent
				case in.Hovered():
					border = pal.Strong
				}
				p.Stroke(r, border, 5, 1)
			})
			focused := in.Focused()
			if !disabled && *wasFocused && !focused {
				commit()
			}
			*wasFocused = focused
			if !disabled && in.Submitted() {
				commit()
			}
			if !focused && *v != *shown {
				*text = format(*v)
				*shown = *v
			}
			ring = in.FocusVisible()
			if unit != "" {
				ui.Text(c.Key(key+"-unit"), unit).Font(pal.MonoFont).FontSize(10).TextColor(pal.Muted)
			}
		})
	})
	sync := func() {
		*text = format(*v)
		*shown = *v
	}
	return col, sync
}

// slider is the horizontal palette-aware control used by the equalizer.
func slider(c *ui.Context, key, label string, v *float32, lo, hi, step float32, disabled bool,
	format func(float32) string, apply, sync func(), pal effectPalette) ui.Element {
	col := ui.Column(c.Key(key + "-wrap")).FillWidth()
	value := ui.Local(col, "value", func() float64 { return float64(*v) })
	var ring bool
	col.Children(func() {
		if format != nil {
			row := ui.Row(c.Key(key + "-head")).FillWidth().AlignItems(ui.Center).Gap(5)
			row.Children(func() {
				ui.Text(c.Key(key+"-label"), strings.ToUpper(label)).Font(pal.DisplayFont).FontSize(10).
					FontWeight(700).LetterSpacing(0.7).TextColor(pal.Muted).SingleLine()
				ui.Spacer(c)
				ui.Text(c.Key(key+"-value"), format(*v)).Font(pal.MonoFont).FontSize(10).TextColor(pal.Accent)
			})
		}
		s := ui.SliderBase(c.Key(key), value, float64(lo), float64(hi)).Height(15).PaddingX(5).FocusRing(false).
			Label(label).Cursor(ui.CursorPointer).Step(float64(step))
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			sv := *value
			f := float32(0)
			if hi > lo {
				f = clamp(float32((sv-float64(lo))/(float64(hi)-float64(lo))), 0, 1)
			}
			cy := r.Y + r.H/2
			p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W, H: 4}, pal.Grid, 2)
			x := r.X + r.W*f
			thumb, track := pal.Text, pal.Accent.Alpha(0.9)
			if disabled {
				thumb, track = pal.Muted, pal.Accent.Alpha(0.35)
			}
			p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W * f, H: 4}, track, 2)
			p.Fill(ui.Rect{X: x - 5, Y: cy - 5, W: 10, H: 10}, thumb, 5)
			p.Stroke(ui.Rect{X: x - 5, Y: cy - 5, W: 10, H: 10}, pal.Subtle, 5, 1)
			if ring {
				p.Stroke(ui.Rect{X: r.X, Y: r.Y + 1, W: r.W, H: r.H - 2}, pal.Accent, 4, 1)
			}
		})
		if s.Changed() {
			*v = float32(*value)
			if apply != nil {
				apply()
			}
			if sync != nil {
				sync()
			}
		}
		if !s.Pressed() && *value != float64(*v) {
			*value = float64(*v)
		}
		s.Disabled(disabled)
		ring = s.FocusVisible()
	})
	return col
}
