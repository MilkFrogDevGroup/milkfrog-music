package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// effectsPage is the full-screen effects page's content. The sheet, its
// slide and its scrim are drawn by effectsLayer.
func (a *app) effectsPage(c *ui.Context) {
	a.effects.ensure()
	live := a.syncSpectrum(c.Now())
	w, _ := c.Size()
	contentW := effectsPageWidth(w)
	meter := a.stripMeterSource(c.Now())
	if live {
		// The analyzer's state advances in the build, so ask for another
		// build at display rate rather than a paint-only AnimationFrame.
		c.After(spectrumFrame)
	} else if a.pl.Playing() && a.effectsOpen && !a.effectsClose && a.nowPlaying {
		if n := a.effects.selectedNode(); n != nil && n.Kind == stripChannelStrip {
			// The channel strip's meters are a separate, slower loop.
			c.After(50 * time.Millisecond)
		}
	}
	ui.Column(c).Fill().TextColor(stripFG).Children(func() {
		a.effectsPageTopbar(c, contentW)
		scroll := ui.Scroll(c.Key("effects-page-scroll")).Grow(1).TrackScroll(&a.effects.Scroll).
			Padding(6, 0, 48, 0)
		scroll.Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				content := ui.Column(c.Key("effects-page-content")).Width(contentW).Gap(16)
				content.Children(func() {
					a.effectsPageChain(c, contentW)
					a.effectsPagePanel(c, meter, contentW)
				})
			})
		})
	})
	a.syncEffectsAudio()
}

// effectsPullState is the top strip being pulled down to close the page.
type effectsPullState struct {
	active   bool
	startY   float32
	y        float32
	lastY    float32
	lastAt   time.Time
	velocity float32 // DIPs per second, downward positive
	releaseY float32 // where a closing drag let go, so it keeps sinking
}

// resetEffectsPage puts the page away at once, for when Now Playing itself
// closes under it.
func (a *app) resetEffectsPage() {
	a.setSpectrumCapture(false)
	a.spectrum.clear()
	a.effectsOpen, a.effectsClose, a.effectsShown = false, false, false
	a.effectsPull = effectsPullState{}
}

// requestEffectsClose starts the slide-out. effectsOpen stays true until the
// motion settles, so the page keeps painting on the way out instead of
// flashing the view underneath it.
func (a *app) requestEffectsClose() {
	if !a.effectsOpen || a.effectsClose {
		return
	}
	a.effectsClose = true
	a.setSpectrumCapture(false)
	a.redraw()
}

// effectsState tracks the page opening and closing, as npState does for Now
// Playing, and reports whether it is open and whether it has settled. Once a
// close settles, effectsOpen is cleared, exactly when the layer has finished
// leaving.
func (a *app) effectsState(c *ui.Context) (open, settled bool) {
	open = a.effectsOpen && !a.effectsClose && a.nowPlaying
	now := c.Now()
	settle := npSettle
	if c.Preferences().ReduceMotion {
		settle = 0
	}
	if open != a.effectsShown {
		a.effectsShown = open
		a.effectsChangedAt = now
		c.After(settle)
	}
	settled = now.Sub(a.effectsChangedAt) >= settle
	if !open && settled && a.effectsOpen {
		a.effectsOpen, a.effectsClose = false, false
		a.effectsPull = effectsPullState{}
		a.setSpectrumCapture(false)
	}
	return open, settled
}

// effectsLayer slides the page over Now Playing on the same spring and with
// the same last 60 px as Now Playing itself. The layer is built even while
// closed so its keyed sheet keeps the closed pose and rises from it when the
// page opens again.
func (a *app) effectsLayer(c *ui.Context) {
	open, settled := a.effectsState(c)
	pull := a.effectsPull
	closed := !open && settled && !a.effectsOpen

	layer := ui.Box(c.Key("effects-layer")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
	if closed {
		layer.Invisible().IgnoreInput(true).AccessHidden(true)
	} else if !open {
		// On its way out, the page takes no clicks until it has sunk away.
		layer.IgnoreInput(true).AccessHidden(true)
	}
	layer.Children(func() {
		scrim := ui.Box(c.Key("effects-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(ui.RGBA(0, 0, 0, 0.48))
		scrimFade := float32(1)
		switch {
		case open:
			scrimFade = min(float32(0.6), pull.y/320)
		case pull.active:
			scrimFade = min(float32(0.6), pull.y/320)
		}
		scrim.AnimatePose(ui.Pose{Fade: scrimFade}, npSpring)

		sheet := ui.Box(c.Key("effects-sheet")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Background(ui.Hex("#0b0b0d")).Radius(18, 18, 0, 0).
			Shadow(0, -12, 36, 0, ui.RGBA(0, 0, 0, 0.5))
		pose, motion := layerSlidePose(open)
		switch {
		case pull.active:
			pose = ui.Pose{Y: pull.y}
			motion = ui.Animation{Duration: 16 * time.Millisecond}
		case !open:
			pose = ui.Pose{Y: max(60, pull.releaseY), Fade: 1}
		}
		sheet.AnimatePose(pose, motion)
		if !closed {
			sheet.Children(func() { a.effectsPage(c) })
		}
	})
}

// effectsPullInput closes the page when the top strip is dragged down past
// 90 px, or let go with a quick enough downward flick. A shorter pull springs
// back to the top.
func (a *app) effectsPullInput(c *ui.Context, ev ui.InputEvent) bool {
	p := &a.effectsPull
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		p.active, p.startY, p.y = true, ev.Y, 0
		p.lastY, p.lastAt, p.velocity, p.releaseY = ev.Y, ev.Time, 0, 0
		return true
	case ui.InputPointerMove:
		if !p.active {
			return false
		}
		// The grip rides the sheet, so its local Y loses the distance the
		// sheet has already moved. Add that offset back to follow the
		// pointer in window space.
		globalY := ev.Y + p.y
		p.y = max(0, globalY-p.startY)
		if dt := ev.Time.Sub(p.lastAt).Seconds(); dt > 0 {
			p.velocity = (globalY - p.lastY) / float32(dt)
		}
		p.lastY, p.lastAt = globalY, ev.Time
		c.AnimationFrame()
		return true
	case ui.InputPointerUp:
		if !p.active {
			return false
		}
		p.active = false
		dy := max(0, ev.Y+p.y-p.startY)
		if dy > 90 || p.velocity > 900 {
			p.releaseY = dy + 80
			a.requestEffectsClose()
		} else {
			p.y, p.releaseY = 0, 0
		}
		p.velocity = 0
		a.redraw()
		return true
	}
	return false
}

// toggleEffectsPage opens or closes the full-screen effects page. It only has
// meaning over Now Playing, which is where the page belongs.
func (a *app) toggleEffectsPage() {
	if phone || !a.nowPlaying {
		return
	}
	if a.effectsOpen && !a.effectsClose {
		a.requestEffectsClose()
		return
	}
	a.effectsOpen, a.effectsClose = true, false
	a.redraw()
}

func (a *app) effectsPageTopbar(c *ui.Context, contentW float32) {
	connected := len(a.effects.Chain) > 0
	state, stateColor := "未接线", stripDim
	if connected {
		state, stateColor = "已接线", stripLime
	}
	ui.Row(c.Key("effects-page-top")).FillWidth().Height(52).Justify(ui.Center).Children(func() {
		row := ui.Row(c.Key("effects-page-head")).Width(contentW).AlignItems(ui.Center).Gap(8)
		row.Children(func() {
			grip := ui.Row(c.Key("effects-page-grip")).Grow(1).Basis(0).MinWidth(0).FillHeight().
				AlignItems(ui.Center).Cursor(ui.CursorGrab).Label("拖动关闭效果器链")
			grip.HandleInput(func(ev ui.InputEvent) bool { return a.effectsPullInput(c, ev) })
			grip.Children(func() {
				ui.Text(c, "FX CHAIN").Font(stripDisplayFont).FontSize(11).FontWeight(700).
					LetterSpacing(2.4).TextColor(stripDim)
				ui.Spacer(c)
			})
			ui.Text(c, state).Font(stripMonoFont).FontSize(10).TextColor(stateColor).
				Padding(2, 7).Radius(4).Border(1, stateColor.Alpha(0.45))
			if effectsPageClose(c).Clicked() {
				a.requestEffectsClose()
			}
		})
	})
}

func effectsPageClose(c *ui.Context) ui.Element {
	b := ui.ButtonBase(c.Key("effects-page-close")).Size(28, 28).Center().Radius(8).
		FocusRing(false).Label("关闭效果器链").Role(ui.RoleButton)
	press := b.AnimateTo("close-press", b2f(b.Pressed()), ui.Animation{Duration: 120 * time.Millisecond})
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		border := ui.Hex("#34393c")
		if b.Hovered() {
			border = ui.Hex("#4b5255")
		}
		p.Stroke(r, border, 8, 1)
		if press > 0 {
			p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2},
				ui.RGBA(0, 0, 0, 0.4*press), 7)
			p.Line(r.X+2, r.Y+1.5, r.X+r.W-2, r.Y+1.5, 1, ui.RGBA(0, 0, 0, 0.7*press))
		}
		col := stripDim
		if b.Hovered() {
			col = stripFG
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		// A 16 px glyph, the size the Now Playing icon button uses.
		chevron := (&ui.Path{}).MoveTo(cx-8, cy-4).LineTo(cx, cy+4).LineTo(cx+8, cy-4)
		p.StrokePath(chevron, 1.7, col)
	})
	return b
}

// effectsPageChain is the row above the panel: the library on the left, a
// hairline divider, then the chain itself. Both cards are drawn with the same
// hardware palette as the strip.
func (a *app) effectsPageChain(c *ui.Context, width float32) {
	row := ui.Row(c.Key("effects-page-chain-row")).Width(width).AlignItems(ui.Stretch).Gap(16)
	row.Children(func() {
		a.effectsPageLibrary(c)
		ui.Box(c.Key("effects-page-divider")).Width(1).FillHeight().Background(stripLine)
		ui.Box(c.Key("effects-page-chain")).Grow(1).Basis(0).MinWidth(0).Children(func() {
			a.effectChain(c)
		})
	})
}

// effectsPageLibrary is the compact library beside the chain: one small card
// per effect, each a drag source for the chain.
func (a *app) effectsPageLibrary(c *ui.Context) ui.Element {
	card := ui.Column(c.Key("effects-page-library")).Width(176).Padding(12).Radius(12).
		Background(stripBG).Border(1, stripLine).Gap(8)
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "效果器库").FontSize(11).FontWeight(700).LetterSpacing(1.2).TextColor(stripDim)
			ui.Spacer(c)
			ui.Text(c, "拖").FontSize(9).FontWeight(700).TextColor(stripAmber).LetterSpacing(0.8)
		})
		a.libraryItemSmall(c, effectLibraryEntry{
			Key: "channel", Kind: stripChannelStrip, Title: "Channel Strip",
			Subtitle: "EQ · 动态 · 电平表",
		})
		a.libraryItemSmall(c, effectLibraryEntry{
			Key: "eq", Kind: stripDigitalEQ, Title: "Digital EQ",
			Subtitle: "7 段参量 · 频响曲线",
		})
	})
	return card
}

func (a *app) libraryItemSmall(c *ui.Context, entry effectLibraryEntry) {
	item := ui.ButtonBase(c.Key("effect-library-"+entry.Key)).Row().Width(150).Height(52).Padding(6, 8).Radius(8).
		Background(stripPanelFill).Border(1, stripLine).AlignItems(ui.Center).Gap(8).
		Label("拖动 " + entry.Title + " 到效果器链")
	item.Drag(stripDrag{From: stripDragLibrary, Kind: entry.Kind})
	if item.Hovered() {
		item.Background(stripPanel2).Border(1, stripAmber.Alpha(0.5))
	}
	if item.Dragging() {
		item.Opacity(0.35)
	}
	item.Children(func() {
		stripLibraryGlyph(c, "library-glyph-"+entry.Key, entry.Kind == stripDigitalEQ)
		col := ui.Column(c).Grow(1).MinWidth(0).Gap(2)
		col.Children(func() {
			ui.Text(c, entry.Title).FontSize(11).FontWeight(700).LetterSpacing(0.2).TextColor(stripFG).SingleLine()
			ui.Text(c, entry.Subtitle).FontSize(9).TextColor(stripDim).SingleLine()
		})
	})
}

// effectsPagePanel is the selected effect's editor under the chain. A channel
// strip keeps its 480 px console and stays centered; the Digital EQ takes the
// whole 960 px page.
func (a *app) effectsPagePanel(c *ui.Context, meter stripMeterFrame, contentW float32) {
	n := a.effects.selectedNode()
	if n == nil {
		w := min(effectsContentWidth, contentW)
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			empty := ui.Column(c.Key("effects-page-panel-empty")).Width(w).Height(112).Center().Gap(6).
				Label("效果器面板占位").Role(ui.RoleGroup).
				Radius(10).Background(stripBG).Border(1, stripLine)
			empty.Children(func() {
				ui.Text(c, "从效果器库拖入效果器").FontSize(12).TextColor(stripDim)
				ui.Text(c, "节点进入链后，这里显示它的参数").FontSize(10).TextColor(stripDim.Alpha(0.7))
			})
		})
		return
	}
	width := min(effectsPanelWidth(n.Kind), contentW)
	ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
		a.effectStrip(c, meter, false, width)
	})
}
