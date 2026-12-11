package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// The Digital EQ is a fixed warm-brown mastering console, deliberately not
// taking skin tokens (the Milkfrog channel strip next to it is fixed dark for
// the same reason).
var (
	eqBG       = ui.Hex("#0f0d0b")
	eqChassis  = ui.Hex("#1b1714")
	eqConsole  = ui.Hex("#231e19")
	eqScope    = ui.Hex("#120f0c")
	eqSubtle   = ui.Hex("#362e26")
	eqStrong   = ui.Hex("#52463a")
	eqText     = ui.Hex("#f2eadf")
	eqMuted    = ui.Hex("#9c8f7e")
	eqAccent   = ui.Hex("#e69d35")
	eqSecond   = ui.Hex("#52b788")
	eqDanger   = ui.Hex("#df4c43")
	eqGrid     = ui.Hex("#26201a")
	eqGridHead = ui.Hex("#3a3128")
)

const (
	eqDisplayFont = "\"Inter\", \"Helvetica Neue\", Arial, sans-serif"
	eqMonoFont    = "ui-monospace, \"SFMono-Regular\", \"JetBrains Mono\", monospace"
)

// eqPanelView draws the whole Digital EQ for one node. Every edit lifts the
// node's bypass: a listener moving a node asked to hear it.
func eqPanelView(c *ui.Context, key string, n *stripNode) ui.Element {
	return eqPanelViewWidth(c, key, n, effectsContentWidth, nil)
}

// eqPanelViewWidth draws the EQ at width, so the full-screen page can give it
// the room its curve needs while the old fixed 480 px card stays unchanged.
func eqPanelViewWidth(c *ui.Context, key string, n *stripNode, width float32, spec *spectrumState) ui.Element {
	e := &n.EQ
	e.ensure()
	panel := ui.Column(c.Key(key)).FillWidth().MaxWidth(width).Radius(12).
		Background(eqChassis).Border(1, eqStrong)
	panel.Children(func() {
		eqTopbar(c, key, e, spec)
		eqScopeView(c, key+"-scope", e, &n.Bypass, width, spec)
		eqPresetStrip(c, key+"-presets", e, &n.Bypass)
		eqBandStrip(c, key+"-bands", e, &n.Bypass)
		eqEditorDeck(c, key+"-editor", e, &n.Bypass)
	})
	return panel
}

func eqTouch(b *eqPanel, bypass *bool) {
	b.Preset = ""
	*bypass = false
}

func eqTopbar(c *ui.Context, key string, e *eqPanel, spec *spectrumState) {
	_ = e
	bar := ui.Row(c.Key(key+"-topbar")).FillWidth().Padding(11, 16).Background(eqConsole).AlignItems(ui.Center).Gap(12)
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Line(r.X, r.Y+r.H-0.5, r.X+r.W, r.Y+r.H-0.5, 1, eqSubtle)
	})
	bar.Children(func() {
		ui.Column(c.Key(key + "-brand")).AlignItems(ui.Start).Gap(2).Children(func() {
			ui.Text(c.Key(key+"-title"), "FERRITE CURVE").Font(eqDisplayFont).FontSize(16).FontWeight(700).
				LetterSpacing(1.2).TextColor(eqText).SingleLine()
			ui.Text(c.Key(key+"-sub"), "MASTERING PARAMETRIC EQ // 48kHz").Font(eqMonoFont).FontSize(11).
				LetterSpacing(0.4).TextColor(eqMuted).SingleLine()
		})
		ui.Spacer(c)
		ui.Text(c.Key(key+"-rate"), "48 kHz").Font(eqMonoFont).FontSize(10).TextColor(eqMuted.Alpha(0.75))
		if spec != nil {
			spectrumToggle(c, key+"-spec", spec)
		}
	})
}

func eqScopeView(c *ui.Context, key string, e *eqPanel, bypass *bool, width float32, spec *spectrumState) ui.Element {
	var scope ui.Rect
	// The well keeps the design's 2.35:1 proportion as the page widens.
	inner := max(float32(120), width-24)
	height := float32(math.Round(float64(inner) / 2.35))
	wrap := ui.Row(c.Key(key+"-wrap")).FillWidth().Padding(12, 12, 0, 12)
	var box ui.Element
	wrap.Children(func() {
		box = ui.Box(c.Key(key)).FillWidth().Height(height).Radius(8).
			Border(1, eqStrong).Label("数字 EQ 频响曲线").Role(ui.RoleGroup)
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		scope = r
		showSpectrum := spec != nil && !spec.off
		var spectrum [spectrumPoints]float32
		if showSpectrum {
			spectrum = spec.points
		}
		drawEQScope(p, r, e, *bypass, spectrum, showSpectrum)
	})
	box.HandleInput(func(ev ui.InputEvent) bool {
		if scope.W <= 0 || scope.H <= 0 {
			return false
		}
		switch ev.Kind {
		case ui.InputPointerDown:
			hit := eqHitNode(e, ev.X, ev.Y, scope.W, scope.H)
			if hit < 0 {
				return false
			}
			b := &e.Bands[hit]
			if ev.Clicks >= 2 {
				b.On = !b.On
				e.Drag.Active = false
				eqTouch(e, bypass)
				return true
			}
			e.Selected = hit
			b.On = true
			e.Drag = eqDragState{Active: true, Index: hit, X: ev.X, Y: ev.Y}
			eqTouch(e, bypass)
			return true
		case ui.InputPointerMove:
			if e.Drag.Active {
				i := e.Drag.Index
				if i < 0 || i >= len(e.Bands) {
					e.Drag.Active = false
					return false
				}
				scale := float32(1)
				if ev.Mods&ui.Shift != 0 {
					scale = 0.2
				}
				effX := e.Drag.X + (ev.X-e.Drag.X)*scale
				effY := e.Drag.Y + (ev.Y-e.Drag.Y)*scale
				e.Drag.X, e.Drag.Y = ev.X, ev.Y
				b := &e.Bands[i]
				b.Freq = float32(math.Round(float64(clamp(eqXToFreq(effX, scope.W), eqFMin, eqFMax))))
				if b.Type.hasGain() {
					b.Gain = float32(math.Round(float64(clamp(eqYToGain(effY, scope.H), -eqMaxDB, eqMaxDB))*10)) / 10
				}
				e.Hover = i
				eqTouch(e, bypass)
				return true
			}
			e.Hover = eqHitNode(e, ev.X, ev.Y, scope.W, scope.H)
			return false
		case ui.InputPointerUp:
			if !e.Drag.Active {
				return false
			}
			e.Drag.Active = false
			return true
		case ui.InputScroll:
			if ev.DY == 0 {
				return false
			}
			hit := eqHitNode(e, ev.X, ev.Y, scope.W, scope.H)
			if hit < 0 {
				return false
			}
			b := &e.Bands[hit]
			factor := float32(1.1)
			if ev.Mods&ui.Shift != 0 {
				factor = 1.03
			}
			if ev.DY < 0 {
				b.Q *= factor
			} else {
				b.Q /= factor
			}
			b.Q = clamp(b.Q, eqQMin, eqQMax)
			e.Selected, e.Hover = hit, hit
			eqTouch(e, bypass)
			return true
		}
		return false
	})
	return wrap
}

func drawEQScope(p *ui.Painter, r ui.Rect, e *eqPanel, bypass bool, spectrum [spectrumPoints]float32, showSpectrum bool) {
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.5, Y: 0.42},
		Stops:  []ui.GradientStop{{Color: ui.Hex("#1a1510"), At: 0}, {Color: eqScope, At: 0.78}},
	}, 8)
	p.Clip(r, 8, func() {
		h := r.H
		// The analyzer sits under the grid, so the grid, envelopes, total
		// curve and nodes all stay readable on top of it. With SPEC off we
		// skip it entirely: a zero curve would still draw a floor line and
		// look exactly like silence.
		if showSpectrum {
			drawEQSpectrum(p, r, spectrum)
		}
		// Horizontal dB grid.
		for db := float32(-18); db <= 18; db += 6 {
			y := r.Y + eqGainToY(db, h)
			col := eqGrid
			if db == 0 {
				col = eqGridHead
			}
			p.Line(r.X, y, r.X+r.W, y, 1, col)
			label := fmt.Sprintf("%+.0f", db)
			if db == 0 {
				label = "0"
			}
			p.Text(r.X+5, y-11, label, 9.5, eqMuted.Alpha(0.62))
		}
		// Log frequency grid, labeled at the decades.
		for _, f := range []float32{
			20, 30, 40, 50, 60, 70, 80, 90, 100,
			200, 300, 400, 500, 600, 700, 800, 900, 1000,
			2000, 3000, 4000, 5000, 6000, 7000, 8000, 9000, 10000,
			20000,
		} {
			x := r.X + eqFreqToX(f, r.W)
			var label string
			switch f {
			case 100:
				label = "100"
			case 1000:
				label = "1k"
			case 10000:
				label = "10k"
			case 20000:
				label = "20k"
			}
			col := eqGrid
			if label != "" {
				col = eqGridHead
			}
			p.Line(x, r.Y, x, r.Y+h, 1, col)
			if label != "" {
				tx := x + 4
				if label == "20k" {
					tx = x - 24
				}
				p.Text(tx, r.Y+h-15, label, 9.5, eqMuted.Alpha(0.72))
			}
		}

		zeroY := r.Y + eqGainToY(0, h)

		total, per := eqCurves(e)
		if !bypass {
			for i := range e.Bands {
				b := &e.Bands[i]
				if !b.On {
					continue
				}
				path := (&ui.Path{})
				for j := 0; j < eqCurveCount; j++ {
					x := r.X + float32(j)/(eqCurveCount-1)*r.W
					y := r.Y + eqGainToY(per[i][j], h)
					if j == 0 {
						path.MoveTo(x, y)
					} else {
						path.LineTo(x, y)
					}
				}
				if i == e.Selected {
					fill := path
					fill.LineTo(r.X+r.W, zeroY).LineTo(r.X, zeroY).Close()
					p.FillPath(fill, eqBandColors[i].Alpha(0.14))
					p.StrokePath(path, 1.5, eqBandColors[i].Alpha(0.8))
				} else {
					p.StrokePath(path, 1, eqBandColors[i].Alpha(0.28))
				}
			}
		}

		curve := (&ui.Path{})
		for i := 0; i < eqCurveCount; i++ {
			db := total[i]
			if bypass {
				db = 0
			} else {
				db += e.Output
			}
			x := r.X + float32(i)/(eqCurveCount-1)*r.W
			y := r.Y + eqGainToY(db, h)
			if i == 0 {
				curve.MoveTo(x, y)
			} else {
				curve.LineTo(x, y)
			}
		}
		col := eqAccent
		if bypass {
			col = eqMuted
		} else {
			// p.Shadow only takes a Rect, so the glow is a second wide,
			// translucent stroke under the solid one, as the design asks.
			p.StrokePath(curve, 6, col.Alpha(0.18))
		}
		p.StrokePath(curve, 2.6, col)

		for i := range e.Bands {
			b := &e.Bands[i]
			nx := r.X + eqFreqToX(b.Freq, r.W)
			ny := r.Y + eqGainToY(eqBandGain(b), h)
			sel := i == e.Selected
			rad := float32(8)
			if sel {
				rad = 10
			}
			// Keep the whole node inside the well's rounded clip; the LP
			// node at 18 kHz otherwise brushes the right edge.
			nx = clamp(nx, r.X+2+rad, r.X+r.W-2-rad)
			ny = clamp(ny, r.Y+2+rad, r.Y+r.H-2-rad)
			if sel && b.On {
				p.FillPath((&ui.Path{}).Circle(nx, ny, 15), eqBandColors[i].Alpha(0.15))
			}
			node := (&ui.Path{}).Circle(nx, ny, rad)
			fill := eqGrid
			stroke := eqGridHead
			if b.On {
				fill = eqBandColors[i]
				stroke = eqScope
			}
			if sel {
				stroke = ui.Hex("#fff8ee")
			}
			p.FillPath(node, fill)
			p.StrokePath(node, 1.5, stroke)
			ink := eqBG
			if !b.On {
				ink = eqMuted
			}
			p.Text(nx-3.5, ny-6, strconv.Itoa(i+1), 10.5, ink)
		}

		if e.Hover >= 0 && e.Hover < len(e.Bands) {
			b := &e.Bands[e.Hover]
			gain := ""
			if b.Type.hasGain() {
				gain = " · " + formatEQGain(b.Gain)
			}
			text := fmt.Sprintf("%s · %s%s · Q %s", eqBandNames[e.Hover], formatEQFreq(b.Freq), gain, formatEQQ(b.Q))
			span := ui.Span{Text: text, Font: eqMonoFont, Size: 11.5, Weight: 600, Color: eqAccent, LetterSpacing: 0.2}
			w, _ := p.MeasureText(0, span)
			p.RichText(r.X+r.W-12-w, r.Y+8, 0, span)
		} else {
			// The readout replaces the hint while a node is hovered, so the
			// two never share the narrow top line.
			p.Text(r.X+12, r.Y+9, "拖拽节点调频/增益 · 滚轮调 Q 值 · 双击开关频段", 10, eqMuted.Alpha(0.8))
		}
	})
}

func eqPresetStrip(c *ui.Context, key string, e *eqPanel, bypass *bool) ui.Element {
	wrap := ui.Row(c.Key(key+"-wrap")).FillWidth().Padding(12, 12, 0, 12)
	wrap.Children(func() {
		bar := ui.Row(c.Key(key)).FillWidth().Padding(9, 12).
			Background(eqConsole).Border(1, eqSubtle).Radius(8).Gap(6).AlignItems(ui.Center).Wrap()
		bar.Children(func() {
			ui.Text(c.Key(key+"-label"), "预设").Font(eqDisplayFont).FontSize(11).FontWeight(700).
				LetterSpacing(1.1).TextColor(eqMuted).Margin(0, 4, 0, 0)
			for _, preset := range eqPresetList() {
				item := preset
				active := e.Preset == item.Name
				b := ui.ButtonBase(c.Key(key+"-"+item.Name)).Height(22).Padding(3, 9).Radius(4).
					Grow(1).FocusRing(false).Label("预设 " + item.Label).Role(ui.RoleButton)
				b.Draw(func(p *ui.Painter, r ui.Rect) {
					if active {
						p.Fill(r, eqAccent, 4)
					} else {
						p.Fill(r, eqChassis, 4)
						p.Stroke(r, eqSubtle, 4, 1)
					}
				})
				if b.Hovered() && !active {
					b.Border(1, eqStrong)
				}
				b.Children(func() {
					col := eqMuted
					if active {
						col = ui.Hex("#17120c")
					}
					ui.Text(c.Key(key+"-"+item.Name+"-text"), item.Label).Font(eqDisplayFont).FontSize(11.5).
						FontWeight(600).LetterSpacing(0.4).TextColor(col).SingleLine()
				})
				if b.Clicked() {
					e.applyPreset(item.Name)
					*bypass = false
				}
			}
		})
	})
	return wrap
}

func eqBandStrip(c *ui.Context, key string, e *eqPanel, bypass *bool) ui.Element {
	wrap := ui.Row(c.Key(key+"-wrap")).FillWidth().Padding(10, 12, 0, 12)
	wrap.Children(func() {
		row := ui.Row(c.Key(key)).FillWidth().Gap(6).AlignItems(ui.Stretch)
		row.Children(func() {
			for i := range e.Bands {
				eqBandChip(c, key+"-"+strconv.Itoa(i), e, i, bypass)
			}
		})
	})
	return wrap
}

func eqBandChip(c *ui.Context, key string, e *eqPanel, i int, bypass *bool) ui.Element {
	b := &e.Bands[i]
	sel := e.Selected == i
	chip := ui.ButtonBase(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Height(54).Padding(7, 3).
		Radius(5).FocusRing(false).Label(fmt.Sprintf("频段 %s %s", eqBandNames[i], formatEQFreq(b.Freq))).
		Role(ui.RoleToggleButton).Checked(b.On).Column().AlignItems(ui.Center).Gap(4)
	chip.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, eqConsole, 5)
		if sel {
			p.Fill(r, ui.Hex("#2b241d"), 5)
			p.Stroke(r, eqBandColors[i], 5, 1)
		} else {
			p.Stroke(r, eqSubtle, 5, 1)
		}
	})
	chip.Children(func() {
		top := ui.Row(c.Key(key + "-top")).AlignItems(ui.Center).Gap(5)
		top.Children(func() {
			jewel := ui.Box(c.Key(key+"-jewel")).Size(9, 9)
			jewel.Draw(func(p *ui.Painter, r ui.Rect) {
				col := ui.Hex("#3a3128")
				if b.On {
					col = eqBandColors[i]
					p.Shadow(r, 4.5, 0, 0, 8, 0, col.Alpha(0.65))
				}
				p.Fill(r, col, 4.5)
			})
			col := eqMuted
			if sel {
				col = eqText
			}
			ui.Text(c.Key(key+"-name"), eqBandNames[i]).Font(eqDisplayFont).FontSize(11.5).FontWeight(600).
				TextColor(col).SingleLine()
		})
		fcol := eqMuted
		if sel {
			fcol = eqText
		}
		ui.Text(c.Key(key+"-freq"), formatEQFreq(b.Freq)).Font(eqMonoFont).FontSize(10).
			TextColor(fcol).SingleLine()
	})
	if chip.Clicked() {
		if e.Selected == i {
			b.On = !b.On
			eqTouch(e, bypass)
		} else {
			e.Selected = i
		}
	}
	return chip
}

func eqEditorDeck(c *ui.Context, key string, e *eqPanel, bypass *bool) ui.Element {
	e.Selected = min(max(e.Selected, 0), len(e.Bands)-1)
	b := &e.Bands[e.Selected]
	// A different band gets a fresh editor, so a focused number field cannot
	// carry the previous band's text into the next one.
	deck := ui.Grid(c.Key(key+"-b"+strconv.Itoa(e.Selected))).FillWidth().Margin(12, 0, 0, 0).Padding(14, 16, 16).
		ColumnTracks(ui.Fr(1.15), ui.Fr(1), ui.Fr(1), ui.Fr(1), ui.Fr(1)).Gap(12).
		Background(eqConsole)
	deck.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Line(r.X, r.Y+0.5, r.X+r.W, r.Y+0.5, 1, eqSubtle)
	})
	deck.Children(func() {
		eqEditorType(c, key+"-type", e, b, bypass)
		eqEditorFreq(c, key+"-freq", e, b, bypass)
		eqEditorGain(c, key+"-gain", e, b, bypass)
		eqEditorQ(c, key+"-q", e, b, bypass)
		eqEditorOutput(c, key+"-output", e, bypass)
	})
	return deck
}

func eqCard(c *ui.Context, key string) ui.Element {
	return ui.Column(c.Key(key)).FillWidth().MinWidth(0).Padding(9, 11).Radius(8).
		Background(eqChassis).Border(1, eqSubtle).Gap(6)
}

func eqParamHead(c *ui.Context, key, label, unit string, right func()) ui.Element {
	head := ui.Row(c.Key(key + "-head")).FillWidth().AlignItems(ui.Center).Gap(5)
	head.Children(func() {
		ui.Text(c.Key(key+"-label"), strings.ToUpper(label)).Font(eqDisplayFont).FontSize(10).
			FontWeight(700).LetterSpacing(0.9).TextColor(eqMuted).SingleLine()
		ui.Spacer(c)
		if right != nil {
			right()
		} else if unit != "" {
			ui.Text(c.Key(key+"-unit"), unit).Font(eqMonoFont).FontSize(10).TextColor(eqMuted)
		}
	})
	return head
}

func eqEditorType(c *ui.Context, key string, e *eqPanel, b *eqBand, bypass *bool) ui.Element {
	card := eqCard(c, key)
	card.Children(func() {
		eqParamHead(c, key, "类型", "", func() {
			on := b.On
			btn := eqMiniButton(c, key+"-enable", map[bool]string{true: "ON", false: "OFF"}[on], on, eqSecond)
			if btn.Clicked() {
				b.On = !b.On
				eqTouch(e, bypass)
			}
		})
		types := ui.Row(c.Key(key + "-types")).FillWidth().Wrap().Gap(3)
		types.Children(func() {
			for _, t := range []eqBandType{eqTypeHP, eqTypeLS, eqTypePK, eqTypeHS, eqTypeLP} {
				typ := t
				active := b.Type == typ
				tb := eqMiniButton(c, key+"-"+typ.short(), strings.ToUpper(typ.short()), active, eqSecond)
				tb.Label(typ.label())
				if tb.Clicked() {
					b.Type = typ
					b.On = true
					if !typ.hasGain() {
						b.Gain = 0
					}
					eqTouch(e, bypass)
				}
			}
		})
	})
	return card
}

func eqEditorFreq(c *ui.Context, key string, e *eqPanel, b *eqBand, bypass *bool) ui.Element {
	card := eqCard(c, key)
	before := b.Freq
	card.Children(func() {
		eqParamHead(c, key, "频率", "Hz", nil)
		_, sync := eqNumberBox(c, key+"-input", "中心频率数值", &b.Freq, eqFMin, eqFMax, 1, formatEQFreqValue, false)
		normalized := eqFreqToNorm(b.Freq)
		eqSlider(c, key+"-slide", "中心频率滑杆", &normalized, 0, 1, 0.001, false, func() {
			b.Freq = float32(math.Round(float64(eqNormToFreq(normalized))))
		}, sync)
	})
	if b.Freq != before {
		b.On = true
		eqTouch(e, bypass)
	}
	return card
}

func eqEditorGain(c *ui.Context, key string, e *eqPanel, b *eqBand, bypass *bool) ui.Element {
	card := eqCard(c, key)
	disabled := !b.Type.hasGain()
	before := b.Gain
	card.Children(func() {
		eqParamHead(c, key, "增益", "dB", nil)
		_, sync := eqNumberBox(c, key+"-input", "频段增益数值", &b.Gain, -eqMaxDB, eqMaxDB, 0.1, formatEQGainValue, disabled)
		v := b.Gain
		eqSlider(c, key+"-slide", "频段增益滑杆", &v, -eqMaxDB, eqMaxDB, 0.1, disabled, func() {
			b.Gain = v
		}, sync)
	})
	if !disabled && b.Gain != before {
		b.On = true
		eqTouch(e, bypass)
	}
	return card
}

func eqEditorQ(c *ui.Context, key string, e *eqPanel, b *eqBand, bypass *bool) ui.Element {
	card := eqCard(c, key)
	before := b.Q
	card.Children(func() {
		eqParamHead(c, key, "Q", "带宽", nil)
		_, sync := eqNumberBox(c, key+"-input", "品质因数数值", &b.Q, eqQMin, eqQMax, 0.01, formatEQQ, false)
		normalized := eqQToNorm(b.Q)
		eqSlider(c, key+"-slide", "品质因数滑杆", &normalized, 0, 1, 0.001, false, func() {
			b.Q = float32(math.Round(float64(eqNormToQ(normalized))*100)) / 100
		}, sync)
	})
	if b.Q != before {
		b.On = true
		eqTouch(e, bypass)
	}
	return card
}

func eqEditorOutput(c *ui.Context, key string, e *eqPanel, bypass *bool) ui.Element {
	card := eqCard(c, key)
	before := e.Output
	card.Children(func() {
		eqParamHead(c, key, "输出", "dB", nil)
		_, sync := eqNumberBox(c, key+"-input", "输出电平数值", &e.Output, -eqMaxDB, eqMaxDB, 0.1, formatEQGainValue, false)
		v := e.Output
		eqSlider(c, key+"-slide", "输出电平滑杆", &v, -eqMaxDB, eqMaxDB, 0.1, false, func() {
			e.Output = v
		}, sync)
	})
	if e.Output != before {
		eqTouch(e, bypass)
	}
	return card
}

func eqMiniButton(c *ui.Context, key, label string, active bool, accent ui.Color) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(15).Padding(1, 3).Radius(2).FocusRing(false).
		Label(label).Role(ui.RoleButton).Center()
	var ring bool
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if active {
			p.Fill(r, accent.Alpha(0.17), 2)
			p.Stroke(r, accent, 2, 1)
		} else {
			p.Fill(r, eqConsole, 2)
			p.Stroke(r, eqSubtle, 2, 1)
		}
		if ring {
			p.Stroke(r, eqAccent, 2, 1.5)
		}
	})
	b.Children(func() {
		col := eqMuted
		if active {
			col = accent
		}
		ui.Text(c.Key(key+"-text"), label).Font(eqMonoFont).FontSize(9).FontWeight(600).
			LetterSpacing(0.2).TextColor(col).SingleLine()
	})
	ring = b.FocusVisible()
	return b
}

// eqNumberBox is a TextInputBase that commits on Enter or blur. Illegal
// text reverts to the current value's formatted form; a valid value is
// rounded to step and clamped by the caller's range.
func eqNumberBox(c *ui.Context, key, label string, v *float32, lo, hi, step float32, format func(float32) string, disabled bool) (ui.Element, func()) {
	col := ui.Column(c.Key(key)).FillWidth()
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
		var ring bool
		in := ui.TextInputBase(c.Key(key+"-field"), text).Height(27).Padding(3, 6).Radius(5).
			Background(eqScope).Border(1, eqSubtle).Font(eqMonoFont).FontSize(13).FontWeight(600).
			TextColor(eqAccent).CaretColor(eqAccent).FocusRing(false).Label(label)
		in.Disabled(disabled)
		if disabled {
			in.TextColor(eqMuted.Alpha(0.5))
		}
		in.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, eqScope, 5)
			col := eqSubtle
			switch {
			case disabled:
				col = ui.Hex("#2a241e")
			case ring:
				col = eqAccent
			case in.Hovered():
				col = eqStrong
			}
			p.Stroke(r, col, 5, 1)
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
	})
	sync := func() {
		*text = format(*v)
		*shown = *v
	}
	return col, sync
}

func eqSlider(c *ui.Context, key, label string, v *float32, lo, hi, step float32, disabled bool, apply func(), sync func()) ui.Element {
	col := ui.Column(c.Key(key + "-wrap")).FillWidth()
	// The slider's own value lives in an element local, not a fresh stack
	// copy per build: a pointer drag writes it between frames, and a new
	// local each build would lose the moved value until the pointer let go.
	value := ui.Local(col, "value", func() float64 { return float64(*v) })
	var ring bool
	col.Children(func() {
		s := ui.SliderBase(c.Key(key), value, float64(lo), float64(hi)).Height(15).PaddingX(5).FocusRing(false).
			Label(label).Cursor(ui.CursorPointer).Step(float64(step))
		if len(label) > 0 && strings.Contains(label, "滑杆") {
			s.Role(ui.RoleSlider)
		}
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			sv := *value
			f := float32(0)
			if hi > lo {
				f = clamp(float32((sv-float64(lo))/(float64(hi)-float64(lo))), 0, 1)
			}
			cy := r.Y + r.H/2
			p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W, H: 4}, eqGrid, 2)
			x := r.X + r.W*f
			thumb, track := eqText, eqAccent.Alpha(0.9)
			if disabled {
				thumb, track = eqMuted, eqAccent.Alpha(0.35)
			}
			p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W * f, H: 4}, track, 2)
			p.Fill(ui.Rect{X: x - 5, Y: cy - 5, W: 10, H: 10}, thumb, 5)
			p.Stroke(ui.Rect{X: x - 5, Y: cy - 5, W: 10, H: 10}, eqSubtle, 5, 1)
			if ring {
				p.Stroke(ui.Rect{X: r.X, Y: r.Y + 1, W: r.W, H: r.H - 2}, eqAccent, 4, 1)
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
