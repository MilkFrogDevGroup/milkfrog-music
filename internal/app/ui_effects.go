package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const effectsContentWidth float32 = 480

// effectsPageMaxWidth is the full-screen page's content width. Each kind's
// panel width lives in the metadata table: the channel strip keeps its dense
// 480 px console, while the EQ and the three new editors take the whole page.
const effectsPageMaxWidth float32 = 960

// effectsPageWidth fits the page's content between the window's sides.
func effectsPageWidth(w float32) float32 {
	return min(effectsPageMaxWidth, max(320, w-96))
}

func (a *app) effectsHeading(c *ui.Context) {
	connected := len(a.effects.Chain) > 0
	state, stateColor := "未接线", stripDim
	if connected {
		state, stateColor = "已接线", stripLime
	}
	ui.Row(c.Key("effects-heading")).FillWidth().AlignItems(ui.End).Gap(10).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, "效果器").FontSize(22).FontWeight(700).LetterSpacing(-0.3).TextColor(stripFG)
			ui.Text(c, "本地效果器链 · 实时处理").FontSize(11.5).TextColor(stripDim)
		})
		ui.Spacer(c)
		ui.Text(c, state).Font(stripMonoFont).FontSize(10).TextColor(stateColor).
			Padding(2, 7).Radius(4).Border(1, stateColor.Alpha(0.45))
	})
}

// effectChain is the input → nodes → output row. Its drop target covers the
// whole row, and the insertion point is measured from each card's untransformed
// slot, as the queue does, so a card displaced for the preview cannot move the
// target under the pointer.
//
// The row renders from a snapshot of the chain: a card's remove, bypass or
// select click is recorded and applied after the whole row has been built, so
// no loop or drop index ever sees the slice shrink underneath it.
func (a *app) effectChain(c *ui.Context) {
	nodes := append([]stripNode(nil), a.effects.Chain...)
	connected := len(nodes) > 0
	var ops stripChainOps
	card := ui.Column(c.Key("effects-chain-card")).FillWidth().Padding(12, 14, 14, 14).
		Radius(12).Background(stripPanelFill).Border(1, stripLine)
	card.Children(func() {
		head := ui.Row(c.Key("effects-chain-head")).FillWidth().AlignItems(ui.Center).Margin(0, 0, 8, 0)
		head.Children(func() {
			ui.Text(c, "效果器链").FontSize(12).FontWeight(700).LetterSpacing(1.3).TextColor(stripDim)
			ui.Spacer(c)
			n := len(nodes)
			label := fmt.Sprintf("%d 个节点", n)
			if n == 0 {
				label = "空链"
			}
			ui.Text(c, label).Font(stripMonoFont).FontSize(10).TextColor(stripDim)
		})

		justify := ui.Center
		if len(nodes) >= 2 {
			// Two or more cards fill the card's width: the ports go to the
			// edges instead of leaving equal empty bands on both sides.
			justify = ui.SpaceBetween
		}
		row := ui.Row(c.Key("effects-chain")).FillWidth().MinWidth(0).Padding(4).Gap(10).
			AlignItems(ui.Center).Justify(justify).Wrap().Label("效果器链")
		drag, over := ui.DragOver[stripDrag](row)
		dropped, didDrop := ui.Drop[stripDrag](row)
		to := len(nodes)
		from := -1
		if over || didDrop {
			x, y, _ := row.PointerPosition()
			b := row.LayoutBounds()
			to = stripDropAt(nodes, b.X+x, b.Y+y)
		}
		if over && drag.From == stripDragChain {
			from = stripNodeIndex(nodes, drag.Node)
		}
		var inEl, outEl, emptyEl ui.Element
		var empty ui.Rect
		// The links read this frame's snapshot slots, so a chain changed by
		// this frame's ops draws them one frame late. Known and deliberately
		// left as is.
		row.DrawOver(func(p *ui.Painter, r ui.Rect) {
			in := inEl.LayoutBounds()
			out := outEl.LayoutBounds()
			if len(nodes) == 0 {
				empty = emptyEl.LayoutBounds()
				stripLink(p, in, empty)
				stripLink(p, empty, out)
			} else {
				prev := in
				for i := range nodes {
					stripLink(p, prev, nodes[i].slot)
					prev = nodes[i].slot
				}
				stripLink(p, prev, out)
			}
			if over {
				a.drawStripDropMarker(p, to, empty, nodes)
			}
		})

		row.Children(func() {
			inEl = stripPort(c, "effect-input", "INPUT", "输入", connected)
			if len(nodes) == 0 {
				emptyEl = a.stripEmptySlot(c, over)
			}
			for i := range nodes {
				shift := float32(0)
				if over && drag.From == stripDragChain {
					shift = stripPreviewOffset(i, from, to)
				}
				n := &nodes[i]
				e := a.stripNodeCard(c, n, shift, &ops)
				n.slot = e.LayoutBounds()
			}
			outEl = stripPort(c, "effect-output", "OUTPUT", "输出", connected)
		})

		if didDrop {
			ops.dropped, ops.at, ops.hasDrop = dropped, to, true
		}

		// Keep the cards' layout handles alive across frames; the snapshot is
		// only this frame's render copy.
		for i := range nodes {
			if j := stripNodeIndex(a.effects.Chain, nodes[i].ID); j >= 0 {
				a.effects.Chain[j].anchor = nodes[i].anchor
				a.effects.Chain[j].slot = nodes[i].slot
			}
		}
		ops.apply(a)
	})
}

// stripChainOps collects one frame's card clicks so structural changes wait
// until the chain row has finished building.
type stripChainOps struct {
	hasRemove, hasSelect, hasBypass, hasDrop bool
	remove, selectID, bypassID               uint64
	dropped                                  stripDrag
	at                                       int
}

func (o *stripChainOps) apply(a *app) {
	if o.hasBypass {
		if n := a.effects.node(o.bypassID); n != nil {
			n.Bypass = !n.Bypass
		}
	}
	if o.hasSelect {
		a.effects.Selected = o.selectID
	}
	if o.hasDrop {
		switch o.dropped.From {
		case stripDragLibrary:
			a.effects.insert(o.dropped.Kind, o.at)
		case stripDragChain:
			if from := stripNodeIndex(a.effects.Chain, o.dropped.Node); from >= 0 {
				a.effects.move(from, o.at)
			}
		}
	}
	if o.hasRemove {
		a.effects.remove(o.remove)
		// Drop the removed node from the saved chain on the click's own frame,
		// even when there is no player to hand it to yet. The debounced write
		// then only ever sees the shortened chain.
		a.syncEffectsAudio()
	}
}

// stripLink joins two pieces on the same row, or folds down to the next row
// when the chain wraps.
func stripLink(p *ui.Painter, from, to ui.Rect) {
	if from.W <= 0 || to.W <= 0 {
		return
	}
	y0, y1 := from.Y+from.H/2, to.Y+to.H/2
	if math.Abs(float64(y0-y1)) <= 1 {
		stripConnector(p, from, to)
		return
	}
	stripWrapConnector(p, from, to)
}

// stripConnector joins two adjacent chain pieces on the same row with a short
// hardware line and an amber arrow. The line is capped instead of stretching
// across a SpaceBetween gap.
func stripConnector(p *ui.Painter, from, to ui.Rect) {
	if from.W <= 0 || to.W <= 0 {
		return
	}
	y0, y1 := from.Y+from.H/2, to.Y+to.H/2
	if math.Abs(float64(y0-y1)) > 1 {
		return
	}
	x0, x1 := from.X+from.W, to.X
	if x1-x0 < 2 {
		return
	}
	const maxSpan = 34
	if span := x1 - x0; span > maxSpan {
		mid := (x0 + x1) / 2
		x0, x1 = mid-maxSpan/2, mid+maxSpan/2
	}
	y := (y0 + y1) / 2
	p.Line(x0, y, x1, y, 1, stripLine)
	mid := (x0 + x1) / 2
	arrow := (&ui.Path{}).MoveTo(mid-2, y-2.5).LineTo(mid+2.5, y).LineTo(mid-2, y+2.5).Close()
	p.FillPath(arrow, stripAmber)
}

// stripWrapConnector draws the fold from the right side of a wrapped row down
// to the left side of the next row.
func stripWrapConnector(p *ui.Painter, from, to ui.Rect) {
	y0 := from.Y + from.H/2
	y1 := to.Y + to.H/2
	x0 := from.X + from.W + 4
	x1 := to.X - 4
	foldX := x0 + 12
	backX := x1 - 12
	foldY := (from.Y + from.H + to.Y) / 2
	path := (&ui.Path{}).MoveTo(x0, y0).
		LineTo(foldX, y0).LineTo(foldX, foldY).
		LineTo(backX, foldY).LineTo(backX, y1).LineTo(x1, y1)
	// A wrapped link is easy to lose against the card's own border. Draw the
	// fold in the chain's amber so it reads as one continuous signal path.
	p.StrokePath(path, 1.2, stripAmber.Alpha(0.55))
	arrow := (&ui.Path{}).MoveTo(x1-4, y1-2.5).LineTo(x1, y1).LineTo(x1-4, y1+2.5).Close()
	p.FillPath(arrow, stripAmber)
}

func stripNodeIndex(nodes []stripNode, id uint64) int {
	for i := range nodes {
		if nodes[i].ID == id {
			return i
		}
	}
	return -1
}

// stripDropAt measures the untransformed cards on the row under the pointer,
// so a chain that wrapped still drops where it reads.
func stripDropAt(nodes []stripNode, x, y float32) int {
	rowY, best := float32(0), float32(math.Inf(1))
	for _, n := range nodes {
		b := n.slot
		if b.W <= 0 {
			continue
		}
		d := float32(0)
		switch {
		case y < b.Y:
			d = b.Y - y
		case y > b.Y+b.H:
			d = y - (b.Y + b.H)
		}
		if d < best {
			rowY, best = b.Y, d
		}
	}
	to := -1
	for i, n := range nodes {
		b := n.slot
		if b.W <= 0 || math.Abs(float64(b.Y-rowY)) > 1 {
			continue
		}
		if to < 0 {
			to = i
		}
		if x < b.X+b.W/2 {
			break
		}
		to = i + 1
	}
	if to < 0 {
		return len(nodes)
	}
	return min(to, len(nodes))
}

func stripPreviewOffset(i, from, to int) float32 {
	const pitch = 206 // card 196 + gap 10
	if from < 0 || i == from {
		return 0
	}
	if to > from {
		to--
	}
	switch {
	case i > from && i <= to:
		return -pitch
	case i >= to && i < from:
		return pitch
	}
	return 0
}

func (a *app) drawStripDropMarker(p *ui.Painter, to int, empty ui.Rect, nodes []stripNode) {
	if len(nodes) == 0 {
		if empty.W <= 0 {
			return
		}
		x, y := empty.X+empty.W/2, empty.Y+empty.H/2
		p.Fill(ui.Rect{X: x - 1, Y: y - 20, W: 2, H: 40}, stripAmber, 1)
		p.Fill(ui.Rect{X: x - 4, Y: y - 23, W: 8, H: 8}, stripAmber, 4)
		return
	}
	to = min(max(to, 0), len(nodes))
	var x, y float32
	switch {
	case to <= 0:
		b := nodes[0].slot
		if b.W <= 0 {
			return
		}
		x, y = b.X-6, b.Y+b.H/2
	case to >= len(nodes):
		b := nodes[len(nodes)-1].slot
		if b.W <= 0 {
			return
		}
		x, y = b.X+b.W+6, b.Y+b.H/2
	default:
		b := nodes[to].slot
		if b.W <= 0 {
			return
		}
		x, y = b.X-6, b.Y+b.H/2
	}
	p.Fill(ui.Rect{X: x - 1, Y: y - 20, W: 2, H: 40}, stripAmber, 1)
	p.Fill(ui.Rect{X: x - 4, Y: y - 23, W: 8, H: 8}, stripAmber, 4)
}

func stripPort(c *ui.Context, key, label, chinese string, connected bool) ui.Element {
	e := ui.Box(c.Key(key)).Size(74, 86).Radius(8).Background(stripBG).Border(1, stripLine).Center()
	e.Children(func() {
		col := ui.Column(c).AlignItems(ui.Center).Gap(5)
		col.Children(func() {
			stripLED(c, key+"-led", 8, connected, stripLime)
			ui.Text(c, label).FontSize(11).FontWeight(700).LetterSpacing(1.5).TextColor(ui.Hex("#9aa19e"))
			ui.Text(c, chinese).FontSize(10).TextColor(stripDim.Alpha(0.8))
		})
	})
	return e
}

func (a *app) stripEmptySlot(c *ui.Context, over bool) ui.Element {
	e := ui.Box(c.Key("effects-chain-empty")).Width(180).Height(86).Radius(8).Center().Label("空效果器槽")
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		col := stripLine
		if over {
			col = stripAmber
		}
		p.Fill(r, stripBG, 8)
		p.StrokeDashed(r, col, 8, 1)
	})
	e.Children(func() {
		ui.Text(c, "从左侧效果器库拖入").FontSize(10.5).FontWeight(600).LetterSpacing(0.4).
			TextColor(stripDim.Alpha(0.85))
	})
	return e
}

func (a *app) stripNodeCard(c *ui.Context, n *stripNode, shift float32, ops *stripChainOps) ui.Element {
	// Selection is applied after the row is built, so this highlight trails the
	// click by one frame. Known and deliberately left as is.
	selected := a.effects.Selected == n.ID
	card := ui.ButtonBase(c.Key(fmt.Sprintf("effect-node-%d", n.ID))).Width(196).Height(86).
		Padding(9, 11).Radius(10).FocusRing(false).Column().AlignItems(ui.Start).
		Bind(&n.anchor).Label(fmt.Sprintf("%s 效果器节点 %d", n.Kind.label(), n.ID))
	if !phone {
		card.Drag(stripDrag{From: stripDragChain, Kind: n.Kind, Node: n.ID})
	}
	card.AnimatePose(ui.Pose{X: shift}, ui.Animation{Duration: 150 * time.Millisecond})
	switch {
	case card.Dragging():
		card.Background(stripPanel2).Border(1, stripAmber.Alpha(0.75)).Opacity(0.18)
	case selected:
		card.Background(stripPanel2).Border(1, stripAmber.Alpha(0.65))
	case card.Hovered():
		card.Background(ui.Hex("#262b2d")).Border(1, ui.Hex("#4b5255"))
	default:
		card.Background(stripPanel2).Border(1, stripLine)
	}
	if n.Bypass {
		card.Opacity(0.55)
	}
	card.Children(func() {
		top := ui.Row(c).FillWidth().AlignItems(ui.Center)
		top.Children(func() {
			ui.Text(c, strings.ToUpper(n.Kind.label())).FontSize(11.5).FontWeight(700).LetterSpacing(1.2).
				TextColor(stripAmber)
			ui.Spacer(c)
			if phone {
				grip := ui.Box(c.Key("effect-grip")).Size(30, 24).Center().Label("拖动排序：" + n.Kind.label())
				grip.Drag(stripDrag{From: stripDragChain, Kind: n.Kind, Node: n.ID})
				grip.Children(func() { stripGrip(c) })
			} else {
				stripGrip(c)
			}
		})
		subtitle := n.Kind.info().Subtitle
		ui.Text(c, subtitle).FontSize(10).LetterSpacing(0.4).TextColor(stripDim).
			Margin(2, 0, 7, 0)
		bottom := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6)
		bottom.Children(func() {
			if stripButton(c, fmt.Sprintf("effect-bypass-%d", n.ID), "Bypass", n.Bypass).Clicked() {
				ops.hasBypass, ops.bypassID = true, n.ID
			}
			ui.Spacer(c)
			if stripRemoveButton(c, n.ID, n.Kind).Clicked() {
				ops.hasRemove, ops.remove = true, n.ID
			}
		})
	})
	if card.Clicked() {
		ops.hasSelect, ops.selectID = true, n.ID
	}
	return card
}

func stripGrip(c *ui.Context) ui.Element {
	e := ui.Box(c.Key("grip")).Size(14, 20).Center()
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		for _, y := range []float32{4, 10, 16} {
			p.Line(r.X+2, r.Y+y, r.X+r.W-2, r.Y+y, 1.4, stripDim.Alpha(0.75))
		}
	})
	return e
}

func stripRemoveButton(c *ui.Context, id uint64, kind stripEffectKind) ui.Element {
	b := ui.ButtonBase(c.Key(fmt.Sprintf("effect-remove-%d", id))).Size(22, 22).Radius(11).
		FocusRing(false).Label("移除 " + kind.label()).Center()
	b.Background(ui.Hex("#2c3032"))
	b.Children(func() {
		ui.Text(c, "×").FontSize(16).FontWeight(600).TextColor(stripDim).SingleLine()
	})
	return b
}

func (a *app) effectLibrary(c *ui.Context) {
	card := ui.Column(c.Key("effects-library-card")).FillWidth().Padding(12, 14, 14, 14).
		Radius(12).Background(stripBG).Border(1, stripLine)
	card.Children(func() {
		head := ui.Row(c.Key("effects-library-head")).FillWidth().AlignItems(ui.Center).Margin(0, 0, 8, 0)
		head.Children(func() {
			ui.Text(c, "效果器库").FontSize(12).FontWeight(700).LetterSpacing(1.3).TextColor(stripDim)
			ui.Spacer(c)
			ui.Text(c, "拖到上方链中").FontSize(10).TextColor(stripDim.Alpha(0.7))
		})
		row := ui.Row(c.Key("effects-library")).FillWidth().Wrap().Gap(8)
		row.Children(func() {
			for _, m := range effectKindMetas {
				a.libraryItem(c, effectLibraryEntry{
					Key: string(m.Kind), Kind: m.Kind, Title: m.Label, Subtitle: m.Subtitle,
				})
			}
		})
	})
}

type effectLibraryEntry struct {
	Key, Title, Subtitle string
	Kind                 stripEffectKind
}

func (a *app) libraryItem(c *ui.Context, entry effectLibraryEntry) {
	item := ui.ButtonBase(c.Key("effect-library-"+entry.Key)).Row().Width(280).Height(64).Padding(9, 12).Radius(8).
		Background(stripPanelFill).Border(1, stripLine).AlignItems(ui.Center).Gap(11).
		Label("拖动 " + entry.Title + " 到效果器链")
	item.Drag(stripDrag{From: stripDragLibrary, Kind: entry.Kind})
	if item.Hovered() {
		item.Background(stripPanel2).Border(1, stripAmber.Alpha(0.5))
	}
	if item.Dragging() {
		item.Opacity(0.35)
	}
	item.Children(func() {
		stripLibraryGlyph(c, "library-glyph-"+entry.Key, entry.Kind)
		col := ui.Column(c).Grow(1).MinWidth(0).Gap(2)
		col.Children(func() {
			ui.Text(c, entry.Title).FontSize(13).FontWeight(700).LetterSpacing(0.3).TextColor(stripFG).SingleLine()
			ui.Text(c, entry.Subtitle).FontSize(10.5).TextColor(stripDim).SingleLine()
		})
		ui.Text(c, "拖").FontSize(10).FontWeight(700).TextColor(stripAmber).LetterSpacing(0.8).
			Padding(2, 6).Radius(4).Border(1, stripAmber.Alpha(0.35))
	})
}

func stripLibraryGlyph(c *ui.Context, key string, kind stripEffectKind) ui.Element {
	e := ui.Box(c.Key(key)).Size(34, 38).Center()
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, stripBG, 6)
		p.Stroke(r, stripLine, 6, 1)
		switch kind {
		case stripDigitalEQ:
			curve := (&ui.Path{}).MoveTo(r.X+5, r.Y+27)
			curve.LineTo(r.X+13, r.Y+16).LineTo(r.X+21, r.Y+20).LineTo(r.X+29, r.Y+9)
			p.StrokePath(curve, 1.5, stripAmber)
			for i, y := range []float32{27, 16, 20, 9} {
				x := r.X + 5 + float32(i)*8
				p.Fill(ui.Rect{X: x - 1.5, Y: r.Y + y - 1.5, W: 3, H: 3}, stripLime, 1.5)
			}
			return
		}
		for i, y := range []float32{9, 19, 29} {
			p.Line(r.X+7, r.Y+y, r.X+r.W-7, r.Y+y, 2, stripDim.Alpha(0.6))
			x := r.X + 11 + float32(i)*6
			p.Fill(ui.Rect{X: x - 2.5, Y: r.Y + y - 2.5, W: 5, H: 5}, stripAmber, 2.5)
		}
	})
	return e
}

func (a *app) effectStrip(c *ui.Context, meter stripMeterFrame, narrow bool, width float32) {
	n := a.effects.selectedNode()
	if n == nil {
		empty := ui.Column(c.Key("effects-strip-empty")).FillWidth().MaxWidth(width).Padding(18, 20).
			Radius(10).Background(stripBG).Border(1, stripLine).Center()
		empty.Children(func() {
			ui.Text(c, "拖入效果器后在这里编辑").FontSize(12).TextColor(stripDim)
		})
		return
	}
	head := ui.Row(c.Key("effects-strip-head")).FillWidth().MaxWidth(width).AlignItems(ui.Center).Padding(0, 2, 0, 2)
	head.Children(func() {
		ui.Text(c, strings.ToUpper(n.Kind.label())).FontSize(11).FontWeight(700).LetterSpacing(2.2).TextColor(stripDim)
		ui.Spacer(c)
		actions := ui.Row(c.Key("effects-strip-actions")).Gap(6).AlignItems(ui.Center)
		actions.Children(func() {
			if stripResetButton(c, "effects-strip-reset").Clicked() {
				n.resetToNeutral()
			}
			state, color := "ACTIVE", stripLime
			switch {
			case n.Bypass:
				state, color = "BYPASSED", stripDim
			case n.isNeutral():
				state, color = "NEUTRAL", stripNeutralBadge
			}
			if state == "BYPASSED" {
				ui.Text(c, state).Font(stripMonoFont).FontSize(10).TextColor(color).
					Padding(2, 6).Radius(4).Border(1, color.Alpha(0.45))
			} else {
				ui.Text(c, state).Font(stripMonoFont).FontSize(10).TextColor(color)
			}
		})
	})
	if n.Kind == stripDigitalEQ {
		eqPanelViewWidth(c, fmt.Sprintf("eq-%d", n.ID), n, width, &a.spectrum, a)
		return
	}
	a.stripPresetStrip(c, fmt.Sprintf("strip-%d-presets", n.ID), n)
	eqBypassed, dynBypassed := n.Params.EQBypass, n.Params.DynBypass
	stripPanel(c, fmt.Sprintf("strip-%d", n.ID), &n.Params, meter, narrow, a.effects.gesture)
	// The saved default node is bypassed as a whole while both stages are
	// also bypassed. Turning either stage on is the listener asking to hear
	// it, so lift the node-level bypass too; otherwise the controls and the
	// meter stay dead until the card's own Bypass is found.
	if (eqBypassed && !n.Params.EQBypass) || (dynBypassed && !n.Params.DynBypass) {
		n.Bypass = false
	}
}

// stripResetButton is the neutral-outline RESET control in the strip header.
// It stays quieter than the hardware buttons so ACTIVE remains the only bright
// focus: a transparent face, a grey border and a soft press rebound.
func stripResetButton(c *ui.Context, key string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(14).Padding(1, 4).Radius(2).
		FocusRing(false).Label("恢复默认参数").Role(ui.RoleButton)
	press := b.AnimateTo("reset-press", b2f(b.Pressed()), ui.Animation{Duration: 150 * time.Millisecond})
	border := ui.Hex("#4b5255")
	if b.Hovered() {
		border = ui.Hex("#6a716e")
	}
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if press > 0 {
			p.Fill(r, ui.RGBA(10, 12, 13, 0.85*press), 2)
			p.Line(r.X+1, r.Y+1, r.X+r.W-1, r.Y+1, 1, ui.RGBA(0, 0, 0, 0.7*press))
		}
		p.Stroke(r, border, 2, 1)
	})
	b.Children(func() {
		ui.Text(c.Key(key+"-text"), "RESET").Font(stripDisplayFont).FontSize(9).FontWeight(600).
			LetterSpacing(1.1).TextColor(ui.Hex("#9aa19e")).SingleLine()
	})
	return b
}
