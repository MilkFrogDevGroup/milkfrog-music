package classic

import (
	"github.com/egoist/mygo/ui"
	"time"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// settingsBody draws one section of the settings: its groups of rows, each
// row the setting's name and the control that changes it.
func settingsBody(e *skin.Env, d scene.SettingsBody) ui.Element {
	col := ui.Column(e.Context).FillWidth()
	col.Children(func() {
		for _, group := range d.Groups {
			g := group
			e.Style.SettingsGroup(e, skin.SettingsGroup{
				Title:  g.Title,
				Mobile: d.Mobile,
				Rows: func(*ui.Context) {
					for _, row := range g.Rows {
						r := row
						if r.Block {
							settingsControl(e, r.Label, r.Control)
							continue
						}
						e.Style.SettingsRow(e, skin.SettingsRow{
							Label: r.Label, Desc: r.Desc, Short: r.Short, Mobile: d.Mobile,
							Control: func(*ui.Context) { settingsControl(e, r.Label, r.Control) },
						})
					}
				},
			})
		}
	})
	return col
}

// settingsControl draws the control at the end of a settings row.
func settingsControl(e *skin.Env, label string, d scene.SettingsControl) {
	c := e.Context
	switch d.Kind {
	case scene.SettingsControlSwitch:
		on := d.On
		ui.Switch(c.Key(d.Key), &on).Label("切换：" + label).Disabled(d.Disabled).OnClick(func() {
			act := d.Action
			act.Value = 0
			if on {
				act.Value = 1
			}
			e.Do(act)
		})
	case scene.SettingsControlSelect:
		chosen := ""
		if d.Choice >= 0 && d.Choice < len(d.Options) {
			chosen = d.Options[d.Choice]
		}
		sel := ui.Select(c.Key(d.Key), &chosen, d.Options).Label(label)
		if d.Width > 0 {
			width := d.Width
			if e.Page.Narrow && width > 160 {
				width = 160
			}
			sel.Width(width)
		}
		if sel.Changed() {
			act := d.Action
			for i, option := range d.Options {
				if option == chosen {
					act.Value = float64(i)
				}
			}
			e.Do(act)
		}
	case scene.SettingsControlSegmented:
		se := *e
		se.Context = c.Key(d.Key)
		e.Style.Segmented(&se, skin.Segmented{
			Tabs:   d.Options,
			Active: d.Choice,
			OnPick: func(i int) {
				act := d.Action
				act.Value = float64(i)
				e.Do(act)
			},
		})
	case scene.SettingsControlButton:
		var b ui.Element
		if d.Primary {
			b = ui.PrimaryButton(c.Key(d.Key), d.Text)
		} else {
			b = ui.Button(c.Key(d.Key), d.Text)
		}
		if d.Label != "" {
			b.Label(d.Label)
		}
		b.Disabled(d.Disabled)
		if b.Clicked() {
			e.Do(d.Action)
		}
	case scene.SettingsControlText:
		ui.Text(c, d.Text).FontSize(12).TextColor(e.Tokens.Muted)
	case scene.SettingsControlCluster:
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			for _, child := range d.Children {
				settingsControl(e, label, child)
			}
		})
	case scene.SettingsControlSkinPicker:
		settingsSkinPicker(e, d)
	case scene.SettingsControlList:
		settingsListControl(e, d)
	case scene.SettingsControlAccount:
		settingsAccountControl(e, d)
	}
}

// settingsSkinPicker offers every registered skin as a card drawn in its own
// colours, the one in use first and marked.
func settingsSkinPicker(e *skin.Env, d scene.SettingsControl) {
	c := e.Context
	p := e.Tokens
	ui.Row(c).FillWidth().Wrap().Padding(6, 12, 12, 12).GapX(10).GapY(10).Children(func() {
		for _, s := range skinsActiveFirst(d.Skin) {
			on := s.ID == d.Skin
			bg, border := p.BG, p.Hairline
			if on {
				border = p.Accent
			}
			preview := s.Tokens(c.Theme())
			ui.ButtonBase(c.Key(s.ID)).Label(s.Name+"主题").Checked(on).Column().Grow(1).Basis(132).MinWidth(0).MaxWidth(200).Padding(12).Gap(10).Radius(17).Background(bg).Border(1, border).OnClick(func() {
				e.Do(scene.Action{Kind: scene.SetSkin, Target: scene.Target{Query: s.ID}})
			}).Children(func() {
				ui.Row(c).FillWidth().Height(52).Radius(12).Background(preview.BG).PaddingX(10).AlignItems(ui.Center).Gap(5).Children(func() {
					if s.Icon != nil {
						ui.Image(c, s.Icon).Size(38, 26).Shrink(0)
					} else {
						ui.Box(c).Size(34, 34).Shrink(0).Radius(17).Background(preview.Accent).Center().Children(func() {
							ui.Icon(c, e.Icon(skin.IconNote)).Size(20, 20).TextColor(preview.OnAccent)
						})
					}
					ui.Column(c).Grow(1).Gap(5).Children(func() {
						ui.Box(c).FillWidth().Height(6).Radius(3).Background(preview.Text.Alpha(.55))
						ui.Box(c).Width(24).Height(5).Radius(3).Background(preview.Selected.Alpha(.65))
					})
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.Name).FontSize(14).FontWeight(700)
					ui.Spacer(c)
					if on {
						ui.Icon(c, e.Icon(skin.IconCheck)).Size(17, 17).TextColor(p.Selected)
					}
				})
				ui.Text(c, s.Hint).FontSize(10).SingleLine().TextColor(p.Muted)
			})
		}
	})
}

// skinsActiveFirst lists the registered skins with the one in use at the
// front, so the picker does not look like another skin is the default. The
// others keep the registration order.
func skinsActiveFirst(active string) []skin.Skin {
	all := skin.All()
	ordered := make([]skin.Skin, 0, len(all))
	for _, s := range all {
		if s.ID == active {
			ordered = append(ordered, s)
		}
	}
	for _, s := range all {
		if s.ID != active {
			ordered = append(ordered, s)
		}
	}
	return ordered
}

type settingsDrag struct{ list, id string }

// Use fixed drop slots: moving the rows themselves must not move the drop
// boundaries underneath the pointer and make the preview oscillate.
func settingsListControl(e *skin.Env, d scene.SettingsControl) {
	c, list := e.Context, d.Key
	if d.Text != "" {
		ui.Box(c).FillWidth().Padding(12, 16, 8, 16).Children(func() { ui.Text(c, d.Text).FontSize(12).TextColor(e.Tokens.Muted) })
	}
	hasOpen := false
	for _, item := range d.Items {
		if item.Open.Valid() {
			hasOpen = true
			break
		}
	}
	const pitch = 64
	slots := ui.Column(c.Key(list + "-slots")).FillWidth()
	drag, over := ui.DragOver[settingsDrag](slots)
	drop, didDrop := ui.Drop[settingsDrag](slots)
	if didDrop {
		drag = drop
	}
	from, to := -1, -1
	if (over || didDrop) && drag.list == list {
		for i, it := range d.Items {
			if it.Key == drag.id {
				from = i
				break
			}
		}
		_, y, _ := slots.PointerPosition()
		to = min(len(d.Items), max(0, int(y/pitch+0.5)))
		if to > from {
			to--
		}
	}
	var commit func()
	slots.Children(func() {
		for i, it := range d.Items {
			dest := i
			if from >= 0 && !didDrop {
				switch {
				case i == from:
					dest = to
				case i > from && i <= to:
					dest--
				case i >= to && i < from:
					dest++
				}
			}
			row := ui.Row(c.Key(list + "-row-" + it.Key)).FillWidth().Height(pitch).PaddingX(16).Gap(12).AlignItems(ui.Center).Radius(10).Label(d.Label + it.Label)
			payload := settingsDrag{list, it.Key}
			if it.Drag && e.Platform != skin.Phone {
				row.Drag(payload)
			}
			if from >= 0 && !didDrop {
				row.AnimatePose(ui.Pose{Y: float32((dest - i) * pitch)}, ui.Animation{Duration: 130 * time.Millisecond})
				if i == from {
					row.Background(e.Tokens.BG.Mix(e.Tokens.Accent, 0.16)).Border(1, e.Tokens.Accent).Opacity(0.34)
				}
			}
			row.Children(func() {
				if it.Drag {
					grip := ui.Box(c.Key(list+"-drag-"+it.Key)).Size(32, 44).Center().Label("拖动调整" + it.Label + "优先级")
					if e.Platform == skin.Phone {
						grip.Drag(payload)
					}
					grip.Children(func() { ui.Icon(c, e.Icon(skin.IconGrip)).Size(14, 20).TextColor(e.Tokens.Muted) })
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, it.Label).FontSize(13.5).FontWeight(500).SingleLine()
					ui.Text(c, it.Sub).FontSize(12).TextColor(e.Tokens.Muted).SingleLine()
				})
				enabled := it.On
				if it.Toggle.Valid() && ui.Switch(c.Key(list+"-"+it.Key), &enabled).Label("启用"+it.Label).Disabled(it.ToggleDisabled).Changed() {
					act := it.Toggle
					act.Value = 0
					if enabled {
						act.Value = 1
					}
					commit = func() { e.Do(act) }
				}
				if it.Up.Valid() || it.Down.Valid() {
					up := ui.ButtonBase(c.Key(list+"-up-"+it.Key)).Size(32, 32).Radius(8).FocusRing(false).Label("提高" + it.Label + "优先级").Disabled(!it.Up.Valid() || i == 0)
					up.Children(func() { ui.Text(c, "↑").FontSize(16) })
					if up.Clicked() {
						act := it.Up
						commit = func() { e.Do(act) }
					}
					down := ui.ButtonBase(c.Key(list+"-down-"+it.Key)).Size(32, 32).Radius(8).FocusRing(false).Label("降低" + it.Label + "优先级").Disabled(!it.Down.Valid() || i == len(d.Items)-1)
					down.Children(func() { ui.Text(c, "↓").FontSize(16) })
					if down.Clicked() {
						act := it.Down
						commit = func() { e.Do(act) }
					}
				}
				if it.Open.Valid() {
					open := ui.ButtonBase(c.Key(list+"-open-"+it.Key)).Size(30, 32).Radius(7).FocusRing(false).Label("设置" + it.Label)
					open.Children(func() { ui.Text(c, "›").FontSize(17).TextColor(e.Tokens.Muted) })
					if open.Clicked() {
						act := it.Open
						commit = func() { e.Do(act) }
					}
				} else if hasOpen {
					ui.Box(c).Size(30, 32)
				}
			})
		}
	})
	if didDrop && from >= 0 && from != to {
		e.Do(scene.Action{Kind: scene.MoveSetting, Target: scene.Target{Query: list, ID: int64(from)}, Value: float64(to)})
	} else if commit != nil {
		commit()
	}
}

// settingsAccountControl shows who is signed in, with the way out.
func settingsAccountControl(e *skin.Env, d scene.SettingsControl) {
	acc := d.Account
	if acc == nil {
		return
	}
	c := e.Context
	ui.Row(c).Padding(12, 16).Gap(12).AlignItems(ui.Center).Children(func() {
		e.Thumb(c, skin.Cover{URL: acc.Avatar, PX: 108}, 36, 18)
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, acc.Name).FontSize(13.5).FontWeight(600)
			ui.Text(c, acc.Sub).FontSize(12).TextColor(e.Tokens.Muted)
		})
		if ui.Button(c.Key(d.Key), "退出登录").Label(acc.Sub + "，退出登录").Clicked() {
			e.Do(acc.Logout)
		}
	})
}
