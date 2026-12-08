package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
)

const (
	sourceChooserRowH      = 56
	sourceChooserRowLogo   = 24
	sourceChooserRowGap    = 16
	sourceChooserRowInset  = 8
	sourceChooserRowPadX   = 12
	sourceChooserTitlePadX = 20
	sourceChooserTitleH    = 28
)

// phoneSourceChooser is the list form of the source switcher on the Mine
// page. It is the accessible, non-gesture entry that the home no longer
// carries.
func (a *app) phoneSourceChooser(c *ui.Context) {
	if !a.sourceChooser {
		return
	}
	infos := source.DefaultRegistry().EnabledSources()
	if len(infos) < 2 {
		a.sourceChooser = false
		return
	}
	_, h := c.Size()
	_, _, bottom, _ := c.SafeArea()
	head := float32(12 + sourceChooserTitleH + 12)
	foot := 8 + bottom + 10
	content := head + float32(len(infos))*sourceChooserRowH + foot
	height := min(h*.7, content)
	listH := max(1, height-head-foot)
	tok := a.palette(c)
	active := source.DefaultRegistry().ActiveID()

	ui.Overlay(c, func() {
		back := ui.Box(c.Key("source-chooser-back")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Modal().Background(tok.Scrim)
		if back.Clicked() || back.OverlayShortcut(0, ui.KeyEscape) {
			a.closePhoneSourceChooser(c)
		}
		back.Children(func() {
			panel := ui.Column(c.Key("source-chooser")).Absolute().Left(0).Right(0).Bottom(0).Height(height).
				Background(tok.Sheet).Radius(20, 20, 0, 0).Shadow(0, -10, 30, 0, tok.CardShade).
				Role(ui.RoleDialog).Label("选择音源")
			panel.Clicked()
			panel.Children(func() {
				ui.Box(c).Height(12)
				ui.Row(c).Height(sourceChooserTitleH).PaddingX(sourceChooserTitlePadX).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "选择音源").FontSize(15).FontWeight(650).TextColor(tok.Text)
				})
				ui.Box(c).Height(12)
				list := ui.Scroll(c.Key("source-chooser-list")).Height(listH).MinHeight(0).
					TrackScroll(&a.sourceChooserScroll).Padding(4, 0, 4, 0).
					KeepScrollbars(content > height).ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 10, ThumbWidth: 6, Thumb: tok.Scrollbar})
				list.Children(func() {
					group := ui.Column(c).FillWidth().Role(ui.RoleRadioGroup).Label("选择音源").FocusGroup(ui.Vertical)
					group.Children(func() {
						for _, info := range infos {
							a.sourceChooserRow(c, info, active)
						}
					})
				})
				ui.Box(c).Height(8 + bottom + 10)
			})
		})
	})
}

func (a *app) sourceChooserRow(c *ui.Context, info source.SourceInfo, active source.SourceID) {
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
	b := ui.ButtonBase(c.Key("source-chooser:"+string(info.ID))).Label(label).Role(ui.RoleRadio).Checked(on).
		FillWidth().MinHeight(sourceChooserRowH).Padding(0, sourceChooserRowPadX, 0, sourceChooserRowPadX).
		Margin(0, sourceChooserRowInset, 0, sourceChooserRowInset).Gap(sourceChooserRowGap).AlignItems(ui.Center)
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
		sourceMark(c, info.ID, name, sourceChooserRowLogo, tok.Text, opacity)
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
			a.closePhoneSourceChooser(c)
		case on:
			a.closePhoneSourceChooser(c)
		default:
			before := source.DefaultRegistry().ActiveID()
			a.switchMusicSource(info.ID)
			if source.DefaultRegistry().ActiveID() != before {
				a.sourceSwitchToast(info.ID)
				a.closePhoneSourceChooser(c)
			}
		}
	}
}

func (a *app) closePhoneSourceChooser(c *ui.Context) {
	if !a.sourceChooser {
		return
	}
	a.sourceChooser = false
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
