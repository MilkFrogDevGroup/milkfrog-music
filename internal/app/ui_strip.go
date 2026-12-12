package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The channel strip is drawn as fixed dark hardware, not from skin tokens:
// a cream milk skin with a black console in its pane is the intended look.
var (
	stripBG           = ui.Hex("#0d0f10")
	stripPanelFill    = ui.Hex("#1b1e20")
	stripPanel2       = ui.Hex("#232729")
	stripLine         = ui.Hex("#34393c")
	stripFG           = ui.Hex("#d9dcd8")
	stripDim          = ui.Hex("#8a918e")
	stripAmber        = ui.Hex("#f0a030")
	stripLime         = ui.Hex("#59d96a")
	stripRed          = ui.Hex("#e0483c")
	stripBlack        = ui.Hex("#050606")
	stripTrack        = ui.Hex("#0a0b0b")
	stripOffLED       = ui.Hex("#26302a")
	stripMeterOn      = ui.Hex("#59d96a")
	stripMeterHi      = ui.Hex("#d7c93a")
	stripMeterRd      = ui.Hex("#e0483c")
	stripNeutralBadge = ui.Hex("#6f8f78")
)

const (
	stripDisplayFont = "\"Arial Narrow\", \"Helvetica Neue\", sans-serif"
	stripMonoFont    = "monospace"
	stripKnobCell    = 52
)

type stripTone struct {
	dial, highlight, needle ui.Color
}

var (
	stripNeutral = stripTone{dial: ui.Hex("#c8cbc6"), highlight: ui.Hex("#fafafa"), needle: ui.Hex("#111111")}
	stripHF      = stripTone{dial: ui.Hex("#d0604c"), highlight: ui.Hex("#e98a76"), needle: ui.RGB(255, 255, 255)}
	stripHMF     = stripTone{dial: ui.Hex("#5fae7c"), highlight: ui.Hex("#8fd0a8"), needle: ui.Hex("#0c1f14")}
	stripLMF     = stripTone{dial: ui.Hex("#5b88d0"), highlight: ui.Hex("#8fb2ec"), needle: ui.RGB(255, 255, 255)}
	stripLF      = stripTone{dial: ui.Hex("#33383a"), highlight: ui.Hex("#52585a"), needle: ui.RGB(255, 255, 255)}
)

type stripKnobSpec struct {
	ID    string
	Label string
	Lo    float32
	Hi    float32
	Def   float32
	Value *float32
	// Value64 binds a knob directly to an effects field, whose parameters are
	// float64, without a lossy display copy that could go stale mid-drag.
	Value64     *float64
	Format      func(float32) string
	Visual      string
	Tone        stripTone
	ValueColor  ui.Color // zero uses the strip's amber readout
	Cell        float32  // column width; 0 uses the 58 px default
	LabelSize   float32  // 0 keeps the hardware 9 px label
	LabelWeight int      // 0 leaves the label at its default weight
	LabelColor  ui.Color // zero uses the strip's dim grey
	TickColor   ui.Color // zero uses the hardware tick grey
}

type stripGestureAt func(key string) *stripGesture

func clamp(v, lo, hi float32) float32 { return min(hi, max(lo, v)) }

func fmtDB(v float32) string {
	if v > 0 {
		return fmt.Sprintf("+%.1f dB", v)
	}
	return fmt.Sprintf("%.1f dB", v)
}

func fmtKnobValue(v float32) string { return fmt.Sprintf("%.2f", v) }

func fmtDB0(v float32) string { return fmt.Sprintf("%.0f dB", v) }

func fmtQ(v float32) string { return fmt.Sprintf("%.2f", v) }

func fmtRatio(v float32) string {
	if v >= 19.5 {
		return "∞"
	}
	return fmt.Sprintf("%.1f:1", v)
}

func fmtSeconds(v float32) string { return fmt.Sprintf("%.2f s", v) }

func fmtGateSeconds(v float32) string {
	return fmt.Sprintf("%.2f s", 0.1*math.Pow(40, float64(v)))
}

func fmtHz(v float32) string { return fmt.Sprintf("%.0f Hz", v) }

func fmtHPF(v float32) string {
	if v < 0.03 {
		return "Out"
	}
	return fmtHz(float32(math.Round(20 * math.Pow(17.5, float64(v)))))
}

func fmtLPF(v float32) string {
	if v > 0.97 {
		return "Out"
	}
	return fmt.Sprintf("%.1f kHz", 3*math.Pow(20.0/3, float64(v)))
}

func fmtHighFreq(v float32) string {
	return fmt.Sprintf("%.1f kHz", 1.5*math.Pow(16.0/1.5, float64(v)))
}

func fmtHighMidFreq(v float32) string {
	return fmt.Sprintf("%.1f kHz", 0.6*math.Pow(7.0/0.6, float64(v)))
}

func fmtLowMidFreq(v float32) string {
	return fmt.Sprintf("%.2f kHz", 0.2*math.Pow(12.5, float64(v)))
}

func fmtLowFreq(v float32) string {
	return fmtHz(float32(math.Round(30 * math.Pow(15, float64(v)))))
}

func fmtMs(v float32) string { return fmt.Sprintf("%.0f ms", v*1000) }

// stripKnob is one 44 px dial with its tick ring, value and label. A vertical
// drag moves it relative to where the press began: 160 px is the whole range,
// Shift makes that five times finer, a double click restores the default,
// the wheel steps a sixtieth of the range, and the arrows a fortieth.
func stripKnob(c *ui.Context, spec stripKnobSpec, gestures stripGestureAt) ui.Element {
	if spec.Tone.dial.A == 0 {
		spec.Tone = stripNeutral
	}
	if spec.Format == nil {
		spec.Format = fmtKnobValue
	}
	if spec.Value == nil && spec.Value64 == nil {
		spec.Value = new(float32)
	}
	key := spec.ID
	value := func() float32 {
		if spec.Value64 != nil {
			return float32(*spec.Value64)
		}
		return *spec.Value
	}
	set := func(n float32) {
		n = clamp(n, spec.Lo, spec.Hi)
		if spec.Value64 != nil {
			*spec.Value64 = float64(n)
			return
		}
		*spec.Value = n
	}
	cell := spec.Cell
	if cell <= 0 {
		cell = stripKnobCell
	}
	var ring bool
	col := ui.Column(c.Key(key + "-cell")).Width(cell).AlignItems(ui.Center).Gap(1)
	col.Children(func() {
		var focus ui.Handle
		dial := ui.Box(c.Key(key)).Size(52, 52).Bind(&focus).
			Role(ui.RoleSlider).Label(spec.Label).Range(float64(spec.Lo), float64(spec.Hi), float64(value())).
			Orientation(ui.Vertical).Focusable().FocusRing(false)
		dial.Draw(func(p *ui.Painter, r ui.Rect) {
			f := float32(0)
			if spec.Hi > spec.Lo {
				f = clamp((value()-spec.Lo)/(spec.Hi-spec.Lo), 0, 1)
			}
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			tick := spec.TickColor
			if tick.A == 0 {
				tick = ui.Hex("#6a716e")
			}
			for i := 0; i <= 10; i++ {
				a := float64(-135+i*27) * math.Pi / 180
				x, y := cx+22.5*float32(math.Sin(a)), cy-22.5*float32(math.Cos(a))
				p.Fill(ui.Rect{X: x - 1.4, Y: y - 1.4, W: 2.8, H: 2.8}, tick, 1.4)
			}
			const d = 40
			dr := ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}
			p.Shadow(dr, d/2, 0, 3, 6, 0, ui.RGBA(0, 0, 0, 0.6))
			p.FillRadialGradient(dr, ui.RadialGradient{
				Center: ui.Point{X: 0.35, Y: 0.30},
				Stops:  []ui.GradientStop{{Color: spec.Tone.highlight, At: 0}, {Color: spec.Tone.dial, At: 0.7}},
			}, d/2)
			p.Stroke(dr, ui.RGBA(255, 255, 255, 0.18), d/2, 1)
			p.Clip(dr, d/2, func() {
				rim := (&ui.Path{}).MoveTo(dr.X+8, dr.Y+12).QuadTo(cx, dr.Y+1, dr.X+d-8, dr.Y+12)
				p.StrokePath(rim, 1, ui.RGBA(255, 255, 255, 0.35))
				shade := (&ui.Path{}).MoveTo(dr.X+6, dr.Y+d-10).QuadTo(cx, dr.Y+d+2, dr.X+d-6, dr.Y+d-10)
				p.StrokePath(shade, 2, ui.RGBA(0, 0, 0, 0.35))
			})
			// The needle turns around a point 16 px from the dial's top.
			angle := (-135 + f*270) * math.Pi / 180
			px, py := cx, dr.Y+16
			ex, ey := px+14*float32(math.Sin(float64(angle))), py-14*float32(math.Cos(float64(angle)))
			needle := (&ui.Path{}).MoveTo(px, py).LineTo(ex, ey)
			p.StrokePath(needle, 3, spec.Tone.needle)
			if ring {
				p.Stroke(ui.Rect{X: cx - 24, Y: cy - 24, W: 48, H: 48}, stripAmber, 24, 2)
			}
		})
		dial.HandleInput(func(ev ui.InputEvent) bool {
			g := gestures(key)
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				focus.Focus(c)
				if ev.Clicks >= 2 {
					g.held = false
					set(spec.Def)
					return true
				}
				g.held, g.startY, g.startValue = true, ev.Y, value()
				return true
			case ui.InputPointerMove:
				if !g.held {
					return false
				}
				scale := float32(1)
				if ev.Mods&ui.Shift != 0 {
					scale = 0.2
				}
				set(g.startValue + (g.startY-ev.Y)/160*(spec.Hi-spec.Lo)*scale)
				return true
			case ui.InputPointerUp:
				if !g.held {
					return false
				}
				g.held = false
				return true
			case ui.InputScroll:
				if ev.DY == 0 {
					return false
				}
				sign := float32(1)
				if ev.DY > 0 {
					sign = -1
				}
				set(value() + sign*(spec.Hi-spec.Lo)/60)
				return true
			case ui.InputKeyDown:
				step := (spec.Hi - spec.Lo) / 40
				if ev.Mods&ui.Shift != 0 {
					step *= 0.2
				}
				switch ev.Key {
				case ui.KeyUp, ui.KeyRight:
					set(value() + step)
				case ui.KeyDown, ui.KeyLeft:
					set(value() - step)
				case ui.KeyHome:
					set(spec.Lo)
				case ui.KeyEnd:
					set(spec.Hi)
				default:
					return false
				}
				return true
			}
			return false
		})
		ring = dial.FocusVisible()
		valueColor := spec.ValueColor
		if valueColor.A == 0 {
			valueColor = stripAmber
		}
		ui.Text(c.Key(key+"-value"), spec.Format(value())).Font(stripMonoFont).FontSize(10).
			TextColor(valueColor).FillWidth().TextAlign(ui.Center).Height(14).SingleLine()
		visual := spec.Visual
		if visual == "" {
			visual = spec.Label
		}
		labelSize := spec.LabelSize
		if labelSize <= 0 {
			labelSize = 9
		}
		labelColor := spec.LabelColor
		if labelColor.A == 0 {
			labelColor = stripDim
		}
		label := ui.Text(c.Key(key+"-label"), strings.ToUpper(visual)).FontSize(labelSize).LetterSpacing(1.2).
			TextColor(labelColor).Width(cell + 30).TextAlign(ui.Center).Height(15).SingleLine()
		if spec.LabelWeight > 0 {
			label.FontWeight(spec.LabelWeight)
		}
	})
	return col
}

// stripFader is the 34 px output fader: a 6 px track and a striped 34x32 cap.
// Its drag follows the travel, like Milkfrog's.
func stripFader(c *ui.Context, key, label string, value *float32, def float32, gestures stripGestureAt) ui.Element {
	const (
		w, h   = 34, 168
		capH   = 32
		lo, hi = -60, 10
	)
	set := func(n float32) { *value = clamp(n, lo, hi) }
	travel := float32(h - capH)
	var focus ui.Handle
	var ring bool
	f := ui.Box(c.Key(key)).Size(w, h).Bind(&focus).
		Role(ui.RoleSlider).Label(label).Range(lo, hi, float64(*value)).
		Orientation(ui.Vertical).Focusable().FocusRing(false)
	f.Draw(func(p *ui.Painter, r ui.Rect) {
		x := r.X + (r.W-6)/2
		track := ui.Rect{X: x, Y: r.Y, W: 6, H: r.H}
		p.Fill(track, stripTrack, 3)
		p.Stroke(track, ui.Hex("#202425"), 3, 1)
		top := (hi - *value) / (hi - lo) * travel
		cap := ui.Rect{X: r.X, Y: r.Y + top, W: r.W, H: capH}
		p.Shadow(cap, 4, 0, 3, 7, 0, ui.RGBA(0, 0, 0, 0.7))
		p.Fill(cap, ui.Hex("#999999"), 4)
		p.Clip(cap, 4, func() {
			for y := cap.Y; y < cap.Y+cap.H; y += 5 {
				p.Fill(ui.Rect{X: cap.X, Y: y, W: cap.W, H: 3}, ui.Hex("#dddddd"), 0)
			}
		})
		p.Stroke(cap, ui.Hex("#6a6d6a"), 4, 1)
		p.Fill(ui.Rect{X: cap.X, Y: cap.Y + capH/2 - 1.5, W: cap.W, H: 3}, ui.Hex("#222222"), 0)
		if ring {
			p.Stroke(ui.Rect{X: r.X + 1, Y: cap.Y - 1, W: r.W - 2, H: cap.H + 2}, stripAmber, 5, 2)
		}
	})
	f.HandleInput(func(ev ui.InputEvent) bool {
		g := gestures(key)
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			focus.Focus(c)
			if ev.Clicks >= 2 {
				g.held = false
				set(def)
				return true
			}
			g.held, g.startY, g.startValue = true, ev.Y, *value
			return true
		case ui.InputPointerMove:
			if !g.held {
				return false
			}
			scale := float32(1)
			if ev.Mods&ui.Shift != 0 {
				scale = 0.2
			}
			set(g.startValue + (g.startY-ev.Y)/travel*(hi-lo)*scale)
			return true
		case ui.InputPointerUp:
			if !g.held {
				return false
			}
			g.held = false
			return true
		case ui.InputScroll:
			if ev.DY == 0 {
				return false
			}
			if ev.DY > 0 {
				set(*value - (hi-lo)/60)
			} else {
				set(*value + (hi-lo)/60)
			}
			return true
		case ui.InputKeyDown:
			switch ev.Key {
			case ui.KeyUp:
				set(*value + 1)
			case ui.KeyDown:
				set(*value - 1)
			case ui.KeyHome:
				set(lo)
			case ui.KeyEnd:
				set(hi)
			default:
				return false
			}
			return true
		}
		return false
	})
	ring = f.FocusVisible()
	return f
}

// stripMeter is one 12x168, 20-segment meter, filled from the foot.
func stripMeter(c *ui.Context, key, label string, db float32) ui.Element {
	const w, h = 12, 168
	e := ui.Box(c.Key(key)).Size(w, h).Role(ui.RoleMeter).Label(label).
		Range(-60, 0, float64(clamp(db, -60, 0)))
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		const segs, gap = 20, 2
		segH := (r.H - (segs-1)*gap) / segs
		lit := int(math.Round(float64(clamp((db+60)/60, 0, 1) * segs)))
		p.Fill(r, ui.Hex("#0a0b0b"), 2)
		for i := 0; i < segs; i++ {
			y := r.Y + r.H - float32(i+1)*segH - float32(i)*gap
			box := ui.Rect{X: r.X + 3, Y: y, W: r.W - 6, H: segH}
			col := ui.Hex("#1a2a1d")
			switch {
			case i >= 18:
				col = ui.Hex("#2a1513")
			case i >= 15:
				col = ui.Hex("#2c2212")
			}
			if i < lit {
				switch {
				case i >= 18:
					col = stripMeterRd
				case i >= 15:
					col = stripMeterHi
				default:
					col = stripMeterOn
				}
			}
			if i < lit {
				p.Shadow(box, 1.5, 0, 0, 5, 0, col.Alpha(0.6))
			}
			p.Fill(box, col, 1.5)
		}
		p.Stroke(r, stripLine, 2, 1)
	})
	return e
}

func stripMeterScale(c *ui.Context) ui.Element {
	e := ui.Box(c.Key("meter-scale")).Width(26).Height(168)
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		for _, db := range []float32{0, -6, -12, -20, -30, -40, -50, -60} {
			y := r.Y + (0-db)/60*r.H
			txt := fmt.Sprintf("%.0f", math.Abs(float64(db)))
			p.Text(r.X+2, y-5, txt, 10, stripDim)
		}
	})
	return e
}

// stripLED is an indicator; on adds Milkfrog's glow.
func stripLED(c *ui.Context, key string, size float32, on bool, color ui.Color, offs ...ui.Color) ui.Element {
	off := stripOffLED
	if len(offs) > 0 {
		off = offs[0]
	}
	e := ui.Box(c.Key(key)).Size(size, size)
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		if on {
			p.Shadow(r, size/2, 0, 0, 7, 0, color.Alpha(0.55))
			p.Fill(r, color, size/2)
		} else {
			p.Fill(r, off, size/2)
		}
		p.Stroke(r, ui.RGBA(0, 0, 0, 0.55), size/2, 1)
	})
	return e
}

// stripButton is the hardware button: pale when off, amber when on.
func stripButton(c *ui.Context, key, label string, on bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(14).Padding(1, 4).Radius(2).
		FocusRing(false).Label(label).Role(ui.RoleToggleButton).Checked(on)
	var ring bool
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		g := ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.Hex("#e4e6e2"), At: 0}, {Color: ui.Hex("#b9bcb7"), At: 1},
		}}
		if on {
			g.Stops = []ui.GradientStop{{Color: ui.Hex("#c88418"), At: 0}, {Color: ui.Hex("#f0a030"), At: 1}}
		}
		p.Shadow(r, 3, 0, 2, 3, 0, ui.RGBA(0, 0, 0, 0.55))
		p.FillGradient(r, g, 2)
		if ring {
			p.Stroke(r, stripAmber, 2, 2)
		}
	})
	b.Children(func() {
		ui.Text(c.Key(key+"-text"), label).Font(stripDisplayFont).FontSize(9).FontWeight(600).LetterSpacing(1.1).
			TextColor(ui.Hex("#222222")).SingleLine()
	})
	ring = b.FocusVisible()
	return b
}

func stripPhase(c *ui.Context, key string, on bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Width(34).Height(42).Radius(3).FocusRing(false).
		Label("相位反转").Role(ui.RoleToggleButton).Checked(on)
	var ring bool
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		g := ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.Hex("#b8453a"), At: 0}, {Color: ui.Hex("#8a2e26"), At: 1},
		}}
		if on {
			g.Stops = []ui.GradientStop{{Color: ui.Hex("#ff6a58"), At: 0}, {Color: ui.Hex("#e0483c"), At: 1}}
		}
		p.Shadow(r, 3, 0, 2, 3, 0, ui.RGBA(0, 0, 0, 0.6))
		p.FillGradient(r, g, 3)
		if ring {
			p.Stroke(r, stripAmber, 3, 2)
		}
	})
	b.Children(func() {
		ui.Text(c.Key(key+"-text"), "Ø").Font(stripDisplayFont).FontSize(18).TextColor(ui.RGB(255, 255, 255)).SingleLine()
	})
	ring = b.FocusVisible()
	return b
}

func stripReadout(c *ui.Context, key, label, text string) ui.Element {
	box := ui.Box(c.Key(key)).Padding(2, 6).Radius(3).Background(stripBlack).
		Border(1, stripLine).MinWidth(52).AlignItems(ui.Center).Label(label)
	box.Children(func() {
		ui.Text(c.Key(key+"-text"), text).Font(stripMonoFont).FontSize(10).LetterSpacing(-0.2).
			TextColor(stripLime).SingleLine()
	})
	return box
}

func stripSection(c *ui.Context, key, title string, right func(), body func(), last ...bool) ui.Element {
	sec := ui.Column(c.Key(key)).FillWidth().Padding(3, 5, 5)
	sec.Draw(func(p *ui.Painter, r ui.Rect) {
		if len(last) == 0 || !last[0] {
			p.Line(r.X, r.Y+r.H-0.5, r.X+r.W, r.Y+r.H-0.5, 1, stripLine)
		}
	})
	sec.Children(func() {
		head := ui.Row(c.Key(key+"-head")).FillWidth().Height(14).AlignItems(ui.Center).Margin(0, 0, 2, 0)
		head.Children(func() {
			ui.Text(c.Key(key+"-title"), strings.ToUpper(title)).FontSize(9).LetterSpacing(1.5).TextColor(stripDim)
			ui.Spacer(c)
			if right != nil {
				right()
			}
		})
		body()
	})
	return sec
}

// stripKnobLine puts two knobs side by side.
func stripKnobLine(c *ui.Context, key string, gestures stripGestureAt, specs ...stripKnobSpec) ui.Element {
	row := ui.Row(c.Key(key)).FillWidth().Gap(14).Justify(ui.Center).AlignItems(ui.Start)
	row.Children(func() {
		for _, spec := range specs {
			stripKnob(c, spec, gestures)
		}
	})
	return row
}

// stripKnobTriangle puts two knobs in the left column, one per row, and one
// in the right column, vertically centered between them. The columns sit
// cell-4 apart, tighter than one whole cell.
func stripKnobTriangle(c *ui.Context, key string, gestures stripGestureAt, left [2]stripKnobSpec, right stripKnobSpec) ui.Element {
	cell := float32(stripKnobCell)
	if left[0].Cell > 0 {
		cell = left[0].Cell
	}
	row := ui.Row(c.Key(key)).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(cell - 4)
	row.Children(func() {
		column := ui.Column(c.Key(key + "-left")).Width(cell).Gap(3)
		column.Children(func() {
			stripKnob(c, left[0], gestures)
			stripKnob(c, left[1], gestures)
		})
		middle := ui.Column(c.Key(key + "-right")).Width(cell)
		middle.Children(func() {
			stripKnob(c, right, gestures)
		})
	})
	return row
}

// stripKnobGrid puts four knobs in two rows of two.
func stripKnobGrid(c *ui.Context, key string, gestures stripGestureAt, top, bottom [2]stripKnobSpec) ui.Element {
	col := ui.Column(c.Key(key)).FillWidth().Gap(3).AlignItems(ui.Center)
	col.Children(func() {
		topRow := ui.Row(c.Key(key + "-top")).FillWidth().Gap(8).Justify(ui.Center)
		topRow.Children(func() {
			stripKnob(c, top[0], gestures)
			stripKnob(c, top[1], gestures)
		})
		bottomRow := ui.Row(c.Key(key + "-bottom")).FillWidth().Gap(8).Justify(ui.Center)
		bottomRow.Children(func() {
			stripKnob(c, bottom[0], gestures)
			stripKnob(c, bottom[1], gestures)
		})
	})
	return col
}

// stripPanel draws the whole Milkfrog channel strip for one node. Every
// control is bound to nodeParams, so the chain can hold more nodes later.
func stripPanel(c *ui.Context, key string, p *channelStrip, meter stripMeterFrame, narrow bool, gestures stripGestureAt) ui.Element {
	panel := ui.Column(c.Key(key)).FillWidth().MaxWidth(effectsContentWidth).Radius(10).Background(stripPanelFill).Border(1, stripLine).
		Label("通道条面板").Role(ui.RoleGroup)
	panel.Draw(func(paint *ui.Painter, r ui.Rect) {
		paint.Clip(r, 10, func() {
			for x := r.X - r.H; x < r.X+r.W; x += 5 {
				line := (&ui.Path{}).MoveTo(x, r.Y).LineTo(x+r.H*0.47, r.Y+r.H)
				paint.StrokePath(line, 1.2, ui.RGBA(255, 255, 255, 0.012))
			}
		})
	})
	panel.Children(func() {
		grid := ui.Grid(c.Key(key+"-grid")).FillWidth().ColumnTracks(ui.Fr(1), ui.Fr(1))
		grid.Children(func() {
			left := ui.Column(c.Key(key + "-left")).MinWidth(0)
			if narrow {
				left.ColumnSpan(2)
			}
			left.Children(func() {
				stripSection(c, key+"-filters", "Filters", func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						stripLED(c, key+"-filter-led", 8, !p.FilterSplit, stripLime)
						if stripButton(c, key+"-split", "Split", p.FilterSplit).Clicked() {
							p.FilterSplit = !p.FilterSplit
						}
					})
				}, func() {
					stripKnobLine(c, key+"-filters-row", gestures,
						stripKnobSpec{ID: key + "-hpf", Label: "High-pass", Visual: "High-pass", Lo: 0, Hi: 1, Def: 0.02, Value: &p.HPF, Format: fmtHPF},
						stripKnobSpec{ID: key + "-lpf", Label: "Low-pass", Visual: "Low-pass", Lo: 0, Hi: 1, Def: 1, Value: &p.LPF, Format: fmtLPF},
					)
				})
				stripSection(c, key+"-high", "High", nil, func() {
					stripKnobLine(c, key+"-high-row", gestures,
						stripKnobSpec{ID: key + "-high-gain", Label: "High Gain", Visual: "Gain", Lo: -15, Hi: 15, Def: 3, Value: &p.HighGain, Format: fmtDB, Tone: stripHF},
						stripKnobSpec{ID: key + "-high-freq", Label: "High Freq", Visual: "Freq", Lo: 0, Hi: 1, Def: 0.6, Value: &p.HighFreq, Format: fmtHighFreq, Tone: stripHF},
					)
					bell := ui.Row(c.Key(key+"-high-bell-row")).FillWidth().Justify(ui.Center).Margin(3, 0, 0, 0)
					bell.Children(func() {
						if stripButton(c, key+"-high-bell", "Bell", p.HighBell).Clicked() {
							p.HighBell = !p.HighBell
						}
					})
				})
				stripSection(c, key+"-high-mid", "High-mid", nil, func() {
					stripKnobTriangle(c, key+"-high-mid-row", gestures,
						[2]stripKnobSpec{
							{ID: key + "-high-mid-gain", Label: "High-mid Gain", Visual: "Gain", Lo: -15, Hi: 15, Def: -2, Value: &p.HighMidGain, Format: fmtDB, Tone: stripHMF},
							{ID: key + "-high-mid-q", Label: "High-mid Q", Visual: "Q", Lo: 0.5, Hi: 3, Def: 1.2, Value: &p.HighMidQ, Format: fmtQ, Tone: stripHMF},
						},
						stripKnobSpec{ID: key + "-high-mid-freq", Label: "High-mid Freq", Visual: "Freq", Lo: 0, Hi: 1, Def: 0.55, Value: &p.HighMidFreq, Format: fmtHighMidFreq, Tone: stripHMF},
					)
				})
				stripSection(c, key+"-low-mid", "Low-mid", nil, func() {
					stripKnobTriangle(c, key+"-low-mid-row", gestures,
						[2]stripKnobSpec{
							{ID: key + "-low-mid-gain", Label: "Low-mid Gain", Visual: "Gain", Lo: -15, Hi: 15, Def: 0, Value: &p.LowMidGain, Format: fmtDB, Tone: stripLMF},
							{ID: key + "-low-mid-q", Label: "Low-mid Q", Visual: "Q", Lo: 0.5, Hi: 3, Def: 1, Value: &p.LowMidQ, Format: fmtQ, Tone: stripLMF},
						},
						stripKnobSpec{ID: key + "-low-mid-freq", Label: "Low-mid Freq", Visual: "Freq", Lo: 0, Hi: 1, Def: 0.4, Value: &p.LowMidFreq, Format: fmtLowMidFreq, Tone: stripLMF},
					)
				})
				stripSection(c, key+"-low", "Low", nil, func() {
					stripKnobLine(c, key+"-low-row", gestures,
						stripKnobSpec{ID: key + "-low-gain", Label: "Low Gain", Visual: "Gain", Lo: -15, Hi: 15, Def: 1.5, Value: &p.LowGain, Format: fmtDB, Tone: stripLF},
						stripKnobSpec{ID: key + "-low-freq", Label: "Low Freq", Visual: "Freq", Lo: 0, Hi: 1, Def: 0.35, Value: &p.LowFreq, Format: fmtLowFreq, Tone: stripLF},
					)
					bell := ui.Row(c.Key(key+"-low-bell-row")).FillWidth().Justify(ui.Center).Margin(3, 0, 0, 0)
					bell.Children(func() {
						if stripButton(c, key+"-low-bell", "Bell", p.LowBell).Clicked() {
							p.LowBell = !p.LowBell
						}
					})
				}, true)
				foot := ui.Row(c.Key(key + "-foot")).FillWidth().Grow(1).AlignItems(ui.End).Justify(ui.Center)
				foot.Children(func() {
					ui.Text(c.Key(key+"-foot-text"), "MILKFROG CHANNEL STRIP").FontSize(14).LetterSpacing(1.2).
						TextColor(stripDim).Padding(6, 4, 8, 4).SingleLine()
				})
			})

			right := ui.Column(c.Key(key + "-right")).MinWidth(0)
			if narrow {
				right.ColumnStart(1).ColumnSpan(2).RowStart(2)
			}
			right.Draw(func(paint *ui.Painter, r ui.Rect) {
				if narrow {
					paint.Line(r.X, r.Y, r.X+r.W, r.Y, 1, stripLine)
				} else {
					paint.Line(r.X, r.Y, r.X, r.Y+r.H, 1, stripLine)
				}
			})
			right.Children(func() {
				stripSection(c, key+"-compress", "Compress", nil, func() {
					stripKnobGrid(c, key+"-compress-row", gestures,
						[2]stripKnobSpec{
							{ID: key + "-ratio", Label: "Ratio", Lo: 1, Hi: 20, Def: 4, Value: &p.CompRatio, Format: fmtRatio},
							{ID: key + "-threshold", Label: "Threshold", Visual: "Thresh", Lo: -30, Hi: 0, Def: -14, Value: &p.CompThreshold, Format: fmtDB0},
						},
						[2]stripKnobSpec{
							{ID: key + "-release", Label: "Release", Lo: 0.1, Hi: 4, Def: 0.4, Value: &p.CompRelease, Format: fmtSeconds},
							{ID: key + "-attack", Label: "Attack", Lo: 0.001, Hi: 0.1, Def: 0.01, Value: &p.CompAttack, Format: fmtMs},
						},
					)
					gr := ui.Row(c.Key(key+"-gr")).Padding(6, 10).Background(ui.Hex("#101213")).Border(1, stripLine).
						Radius(6).Gap(4).Justify(ui.Center).Wrap()
					gr.Children(func() {
						for i, th := range []float32{3, 6, 10, 14} {
							col := stripLime
							off := ui.Hex("#1c2a1f")
							switch i {
							case 1, 2:
								col, off = stripAmber, ui.Hex("#2c2212")
							case 3:
								col, off = stripRed, ui.Hex("#2a1513")
							}
							cell := ui.Row(c.Key(key + "-gr-" + fmt.Sprint(th))).Width(96).Gap(8).AlignItems(ui.Center)
							cell.Children(func() {
								stripLED(c, key+"-gr-led-"+fmt.Sprint(th), 12, meter.GR >= th-3, col, off)
								ui.Text(c, fmt.Sprintf("%.0f dB", th)).Font(stripMonoFont).FontSize(11).TextColor(stripDim)
							})
						}
					})
				})
				stripSection(c, key+"-gate", "Expand / Gate", func() {
					if stripButton(c, key+"-gate-button", "Gate", p.Gate).Clicked() {
						p.Gate = !p.Gate
					}
				}, func() {
					stripKnobTriangle(c, key+"-gate-row", gestures,
						[2]stripKnobSpec{
							{ID: key + "-gate-threshold", Label: "Gate Threshold", Visual: "Threshold", Lo: -40, Hi: 0, Def: -28, Value: &p.GateThreshold, Format: fmtDB0, Tone: stripHMF},
							{ID: key + "-gate-release", Label: "Gate Release", Visual: "Release", Lo: 0, Hi: 1, Def: 0.5, Value: &p.GateRelease, Format: fmtGateSeconds, Tone: stripHMF},
						},
						stripKnobSpec{ID: key + "-gate-range", Label: "Gate Range", Visual: "Range", Lo: 0, Hi: 40, Def: 12, Value: &p.GateRange, Format: fmtDB0, Tone: stripHMF},
					)
				})
				stripSection(c, key+"-routing", "Routing", nil, func() {
					btns := ui.Row(c.Key(key + "-routing-buttons")).FillWidth().Gap(8).Wrap().AlignItems(ui.Center)
					btns.Children(func() {
						if stripButton(c, key+"-eq-bypass", "EQ bypass", p.EQBypass).Clicked() {
							p.EQBypass = !p.EQBypass
						}
						if stripButton(c, key+"-dyn-bypass", "Dyn bypass", p.DynBypass).Clicked() {
							p.DynBypass = !p.DynBypass
						}
					})
					seg := ui.Row(c.Key(key+"-routing-row")).FillWidth().Gap(10).Justify(ui.Center).AlignItems(ui.Center).Margin(3, 0, 0, 0)
					seg.Children(func() {
						if stripPhase(c, key+"-phase", p.Phase).Clicked() {
							p.Phase = !p.Phase
						}
						stripKnob(c, stripKnobSpec{ID: key + "-trim", Label: "Input trim", Lo: -18, Hi: 18, Def: 0, Value: &p.InputTrim, Format: fmtDB}, gestures)
					})
				})
				stripSection(c, key+"-level", "Level", func() {
					ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
						if stripButton(c, key+"-meter-in", "In", !p.MeterOut).Clicked() {
							p.MeterOut = false
						}
						if stripButton(c, key+"-meter-out", "Out", p.MeterOut).Clicked() {
							p.MeterOut = true
						}
					})
				}, func() {
					inL, inR := meter.InL, meter.InR
					if p.MeterOut {
						inL, inR = meter.OutL, meter.OutR
					}
					wrap := ui.Row(c.Key(key + "-meter-wrap")).FillWidth().Gap(7).Justify(ui.Center).AlignItems(ui.End)
					wrap.Children(func() {
						stripMeterScale(c)
						stripMeter(c, key+"-meter-l", "左声道电平", inL)
						stripMeter(c, key+"-meter-r", "右声道电平", inR)
						stripFader(c, key+"-fader", "Output fader", &p.OutputFader, 0, gestures)
					})
					ro := ui.Row(c.Key(key+"-readouts")).FillWidth().Justify(ui.Center).Gap(8).Margin(3, 0, 0, 0)
					ro.Children(func() {
						stripReadout(c, key+"-peak", "Peak", fmt.Sprintf("%.1f", meter.Peak))
						out := fmt.Sprintf("%.1f", p.OutputFader)
						if p.OutputFader > 0 {
							out = "+" + out
						}
						stripReadout(c, key+"-fader-value", "Output", out)
					})
				}, true)
			})
		})
	})
	return panel
}
