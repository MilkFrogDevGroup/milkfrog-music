package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
)

const (
	phoneSourceSheetMax       = .7
	phoneSourceSheetEnter     = 260 * time.Millisecond
	phoneSourceSheetExit      = 180 * time.Millisecond
	phoneSourceSheetHandleW   = 36
	phoneSourceSheetHandleH   = 4
	phoneSourceSheetTitleH    = 28
	phoneSourceSheetRowH      = 56
	phoneSourceSheetRows      = 7
	phoneSourceSheetRowLogo   = 24
	phoneSourceSheetRowGap    = 16
	phoneSourceSheetRowInset  = 8
	phoneSourceSheetRowPadX   = 12
	phoneSourceSheetTitlePadX = 20
)

var (
	phoneSourceSheetEnterEase = ui.CubicBezier(.22, 1, .36, 1)
	phoneSourceSheetExitEase  = ui.CubicBezier(.4, 0, 1, 1)
)

// sourceSheetMotion is the phone's source panel as it rises, rests and
// leaves. The offset is the panel's own drag position: zero is open, its
// height is off the foot of the screen.
type sourceSheetMotion struct {
	shown   bool
	open    bool
	opening bool
	focus   bool
	height  float32
	offset  ui.Point
	anim    ui.Animation
}

// phoneSourceSheet draws the phone's source chooser over the home. The
// marker in the skin's greeting row asks for it; the panel itself is the
// app's, so the page behind it keeps its own coordinate system.
func (a *app) phoneSourceSheet(c *ui.Context) {
	m := &a.sourceSheetMotion
	if !a.sourceSheet && !m.shown {
		return
	}
	infos := source.DefaultRegistry().EnabledSources()
	if len(infos) < 2 {
		a.sourceSheet = false
		if !m.shown {
			return
		}
	}
	_, h := c.Size()
	_, _, bottom, _ := c.SafeArea()
	rows := max(len(infos), 0)
	content := float32(8+20+phoneSourceSheetTitleH+10) + float32(rows)*phoneSourceSheetRowH + 8 + bottom + 10
	height := min(content, h*phoneSourceSheetMax)
	if rows > phoneSourceSheetRows {
		height = min(height, float32(8+20+phoneSourceSheetTitleH+10)+phoneSourceSheetRows*phoneSourceSheetRowH+8+bottom+10)
	}
	if height <= 0 {
		a.sourceSheet = false
		m.shown = false
		return
	}
	closed := ui.Point{Y: height}
	born := false
	if !m.shown {
		m.shown, m.height, m.offset = true, height, closed
		m.open, m.opening, m.focus = false, a.sourceSheet, true
		m.anim = ui.Animation{Duration: phoneSourceSheetEnter, Ease: phoneSourceSheetEnterEase}
		born = true
		c.AnimationFrame()
	} else if m.height != height {
		if m.open {
			m.offset = ui.Point{}
		} else {
			m.offset.Y = height
		}
		m.height = height
	}
	if !born && m.open != a.sourceSheet {
		m.open = a.sourceSheet
		if m.open {
			m.offset = ui.Point{}
			m.opening = true
			m.anim = ui.Animation{Duration: phoneSourceSheetEnter, Ease: phoneSourceSheetEnterEase}
		} else {
			m.offset = closed
			m.opening = false
			m.anim = ui.Animation{Duration: phoneSourceSheetExit, Ease: phoneSourceSheetExitEase}
		}
		c.AnimationFrame()
	}
	anim := m.anim
	if anim.Duration <= 0 {
		anim = ui.Animation{Duration: phoneSourceSheetEnter, Ease: phoneSourceSheetEnterEase}
	}
	tok := a.palette(c)
	active := source.DefaultRegistry().ActiveID()
	ui.Overlay(c, func() {
		back := ui.Box(c.Key("source-sheet-back")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Modal()
		if back.Clicked() || back.OverlayShortcut(0, ui.KeyEscape) {
			a.closePhoneSourceSheet(c)
		}
		var panel ui.Element
		var current, first ui.Element
		back.Children(func() {
			panel = ui.Column(c.Key("source-sheet")).Absolute().Left(0).Right(0).Bottom(0).Height(height).
				Background(tok.Sheet).Radius(20, 20, 0, 0).Shadow(0, -10, 30, 0, tok.CardShade).
				Role(ui.RoleDialog).Label("选择音源")
			panel.Clicked()
			panel.Draggable(&m.offset, ui.DraggableOptions{
				Axis: ui.Vertical, Bounds: &ui.Rect{H: height}, Snap: ui.Nearest(ui.Point{}, closed), Animation: anim,
			})
			panel.Children(func() {
				ui.Box(c).Height(8)
				handle := ui.ButtonBase(c.Key("source-sheet-handle")).Size(44, 20).Center().Label("下拉关闭")
				if handle.DoubleClicked() {
					a.closePhoneSourceSheet(c)
				}
				handle.Children(func() {
					ui.Box(c).Size(phoneSourceSheetHandleW, phoneSourceSheetHandleH).Radius(999).Background(tok.Muted.Alpha(.30))
				})
				ui.Row(c).Height(phoneSourceSheetTitleH).PaddingX(phoneSourceSheetTitlePadX).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "选择音源").FontSize(15).FontWeight(650).TextColor(tok.Text)
				})
				ui.Box(c).Height(10)
				list := ui.Scroll(c.Key("source-sheet-list")).Grow(1).MinHeight(0).TrackScroll(&a.sourceSheetScroll).Padding(4, 0, 4, 0)
				list.Children(func() {
					group := ui.Column(c).FillWidth().Role(ui.RoleRadioGroup).Label("选择音源").FocusGroup(ui.Vertical)
					group.Children(func() {
						for _, info := range infos {
							row, on := a.sourceSheetRow(c, info, active)
							if first == (ui.Element{}) {
								first = row
							}
							if on {
								current = row
							}
						}
					})
				})
				ui.Box(c).Height(8 + bottom + 10)
			})
		})
		y := panel.DragOffset().Y
		back.Background(tok.Scrim.Alpha(max(0, min(1, 1-y/max(height, 1)))))
		if panel.Dragging() && y > 1 {
			m.opening = false
		}
		if m.opening && y <= .5 && !panel.Dragging() {
			m.opening = false
		}
		if !panel.Dragging() && y >= height-.5 && (!a.sourceSheet || !m.opening) {
			if a.sourceSheet {
				a.sourceSheet, m.open = false, false
			}
			m.shown = false
			c.AnimationFrame()
		}
		if a.sourceSheet && m.focus {
			target := current
			if target == (ui.Element{}) {
				target = first
			}
			if target != (ui.Element{}) {
				target.Focus()
			}
			m.focus = false
		}
	})
}

// sourceSheetRow is one source in the phone's chooser: its artwork, name,
// capability summary and the check that says it is the one playing.
func (a *app) sourceSheetRow(c *ui.Context, info source.SourceInfo, active source.SourceID) (ui.Element, bool) {
	tok := a.palette(c)
	name := sourceDisplayName(info)
	sub := sourceSubtitle(info.ID)
	signedOut := a.sourceSignedOut(info.ID)
	if signedOut {
		sub = "未登录"
	}
	on := info.ID == active
	label := name + "，" + sub
	if on {
		label += "，已选中"
	}
	b := ui.ButtonBase(c.Key("source-row:"+string(info.ID))).Label(label).Role(ui.RoleRadio).Checked(on).
		FillWidth().MinHeight(phoneSourceSheetRowH).Padding(0, phoneSourceSheetRowPadX, 0, phoneSourceSheetRowPadX).
		Margin(0, phoneSourceSheetRowInset, 0, phoneSourceSheetRowInset).Gap(phoneSourceSheetRowGap).AlignItems(ui.Center)
	bg := ui.Transparent
	if b.Pressed() {
		bg = tok.Press
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		opacity := float32(1)
		if signedOut {
			opacity = .35
		}
		sourceMark(c, info.ID, name, phoneSourceSheetRowLogo, tok.Text, opacity)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			weight := 500
			if on {
				weight = 650
			}
			ui.Text(c, name).FontSize(16).FontWeight(weight).TextColor(tok.Text).SingleLine()
			color := tok.Muted
			if signedOut {
				color = tok.Danger
			}
			ui.Text(c, sub).FontSize(12).FontWeight(400).TextColor(color).SingleLine()
		})
		if on {
			ui.Icon(c, iconCheck).Size(20, 20).TextColor(tok.Selected)
		}
	})
	if b.Clicked() {
		switch {
		case signedOut:
			a.openLogin()
			a.closePhoneSourceSheet(c)
		case on:
			a.closePhoneSourceSheet(c)
		default:
			reg := source.DefaultRegistry()
			before := reg.ActiveID()
			a.switchMusicSource(info.ID)
			if reg.ActiveID() != before {
				a.toast = "已切换到「" + name + "」"
				a.closePhoneSourceSheet(c)
			}
		}
	}
	return b, on
}

func (a *app) closePhoneSourceSheet(c *ui.Context) {
	m := &a.sourceSheetMotion
	a.sourceSheet = false
	if !m.shown || !m.open {
		return
	}
	m.open, m.opening = false, false
	m.offset = ui.Point{Y: m.height}
	m.anim = ui.Animation{Duration: phoneSourceSheetExit, Ease: phoneSourceSheetExitEase}
	c.AnimationFrame()
}

// sourceSignedOut says a source cannot play until the listener signs in. The
// app knows NetEase's account state directly; other sources need their own
// auth status before they can report this.
func (a *app) sourceSignedOut(id source.SourceID) bool {
	return id == source.SourceNetEase && a.profile == nil
}

func sourceSubtitle(id source.SourceID) string {
	switch id {
	case source.SourceNetEase, source.SourceID("qqmusic"):
		return "在线音乐"
	case source.SourceLocal:
		return "本机文件"
	case source.SourceSubsonic:
		return "私有服务器"
	default:
		return "音乐源"
	}
}
