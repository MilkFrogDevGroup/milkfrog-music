package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

type privateEditor struct {
	open, busy, remove bool
	original, form     subsonic.Config
	secret, status     string
}

func (a *app) editPrivate(id source.SourceID) {
	d := &privateEditor{open: true}
	for _, cfg := range a.settings.Private {
		if cfg.ID == id {
			d.original = cfg
			d.form = cfg
			break
		}
	}
	a.privateEdit = d
	a.invalidateSettings()
	a.redraw()
}

func (a *app) privateDialog(c *ui.Context) {
	d := a.privateEdit
	if d == nil {
		return
	}
	if !d.open {
		a.privateEdit = nil
		return
	}
	p := a.palette(c)
	w, h := c.Size()
	a.styleOf().Dialog(a.env(c), skin.Dialog{Key: "private-server", Open: &d.open, Label: "私人音乐库", Width: min(420, w-36), Radius: 22, Gap: 16, Padding: skin.Edges{Top: 20, Right: 18, Bottom: 18, Left: 18}, Content: func(c *ui.Context) {
		title := "添加私人音乐库"
		if d.original.ID != "" {
			title = "编辑私人音乐库"
		}
		ui.Text(c, title).FontSize(19).Bold()
		ui.Scroll(c.Key("server-fields")).FillWidth().MaxHeight(max(90, h-220)).Children(func() {
			ui.Column(c).Gap(12).Padding(3).FillWidth().Children(func() {
				field := func(name string, v *string, secret bool) {
					in := ui.TextInput(c.Key(name), v).Label(name).Placeholder(name).FillWidth().Height(43).FontSize(14).Disabled(d.busy).OnChange(func() { d.status = "" })
					if secret {
						in.Password()
					}
				}
				ui.Text(c, "服务器").FontSize(12).TextColor(p.Muted)
				field("音乐库名称", &d.form.Name, false)
				field("服务器地址 https://…", &d.form.Base, false)
				if strings.HasPrefix(strings.TrimSpace(d.form.Base), "http://") {
					ui.Checkbox(c, &d.form.AllowHTTP, "允许局域网 HTTP（未加密）").Disabled(d.busy)
				}
				ui.Text(c, "登录方式").FontSize(12).TextColor(p.Muted).Margin(4, 0, 0, 0)
				ui.Row(c).FillWidth().Padding(3).Background(p.Hover).Radius(12).Children(func() {
					for i, label := range []string{"账号密码", "API Key"} {
						selected := d.form.Key == (i == 1)
						b := ui.ButtonBase(c.Key(label)).Label(label).Basis(0).Grow(1).Height(36).Center().Radius(10).Disabled(d.busy).OnClick(func() {
							if !selected {
								d.form.Key = i == 1
								d.secret = ""
								d.status = ""
							}
						})
						if selected {
							b.Background(p.BG).TextColor(p.Selected)
						}
						b.Children(func() { ui.Text(c, label).FontSize(14).FontWeight(600) })
					}
				})
				if !d.form.Key {
					field("用户名", &d.form.Username, false)
				}
				label := "密码"
				if d.form.Key {
					label = "API Key"
				}
				if d.original.ID != "" {
					label += "（留空沿用原凭据）"
				}
				field(label, &d.secret, true)
				if d.status != "" {
					ui.Text(c, d.status).FontSize(12).TextColor(p.Muted)
				}
				if d.original.ID != "" {
					label := "移除音乐库"
					if d.remove {
						label = "确认移除，保留已下载歌曲"
					}
					ui.Button(c.Key("remove"), label).Disabled(d.busy).OnClick(func() {
						if d.remove {
							a.savePrivate(d, subsonic.Config{})
						} else {
							d.remove = true
						}
					})
				}
			})
		})
		ui.Row(c).FillWidth().Wrap().Gap(6).Justify(ui.End).Children(func() {
			ui.Button(c, "取消").OnClick(func() { d.open = false; d.secret = "" })
			ui.Button(c, "测试连接").Disabled(d.busy).OnClick(func() { a.probePrivate(d, false) })
			ui.PrimaryButton(c, "保存").Disabled(d.busy).OnClick(func() { a.probePrivate(d, true) })
		})
	}})
}

func (a *app) probePrivate(d *privateEditor, save bool) {
	if d.busy {
		return
	}
	d.status = "正在连接…"
	d.busy = true
	cfg, secret, old := d.form, d.secret, d.original
	go func() {
		base, err := subsonic.Normalize(cfg.Base, cfg.AllowHTTP)
		if err == nil && secret == "" && old.ID != "" && base == old.Base && old.Username == cfg.Username && cfg.Key == old.Key {
			secret, err = old.Secret()
		}
		if err == nil {
			cfg, err = subsonic.Probe(context.Background(), cfg, secret)
		}
		a.post(func() {
			if a.privateEdit != d || !d.open {
				return
			}
			d.busy = false
			if err != nil {
				d.status = err.Error()
				a.invalidateSettings()
				return
			}
			features := []string{"曲库", "播放"}
			if cfg.Extensions["songLyrics"] > 0 {
				features = append(features, "同步歌词")
			}
			if cfg.Extensions["songLyrics"] >= 2 {
				features = append(features, "逐字与翻译")
			}
			d.status = fmt.Sprintf("%s %s · API %s · %s\n%s", cfg.Server, cfg.Version, cfg.Protocol, cfg.Username, strings.Join(features, " · "))
			if save {
				if old.ID == "" || cfg.Base != old.Base || cfg.Username != old.Username || cfg.Key && cfg.Username == "" && d.secret != "" {
					cfg.ID = subsonic.NewID()
				}
				if err := cfg.SaveSecret(secret); err != nil {
					d.status = "系统凭据存储不可用，未保存"
				} else {
					a.savePrivate(d, cfg)
				}
			}
			a.invalidateSettings()
		})
	}()
}

func (a *app) savePrivate(d *privateEditor, cfg subsonic.Config) {
	reg := source.DefaultRegistry()
	old := d.original.ID
	previous := reg.ActiveID()
	before := a.settings
	libs := slices.Clone(before.Private)
	libs = slices.DeleteFunc(libs, func(c subsonic.Config) bool { return c.ID == old })
	if cfg.ID != "" {
		libs = append(libs, cfg)
	}
	if previous == old && old != "" && cfg.ID != old {
		next := cfg.ID
		if next == "" {
			for _, info := range reg.EnabledSources() {
				if info.ID != old {
					next = info.ID
					break
				}
			}
		}
		if next == "" {
			d.status = "请先启用另一个音源"
			return
		}
		a.settings.ActiveSource = string(next)
	}
	a.settings.Private = libs
	if old != "" && old != cfg.ID {
		a.settings.Sources = slices.DeleteFunc(slices.Clone(before.Sources), func(x sourceSetting) bool { return x.ID == string(old) })
		order := strings.Split(before.SourceOrder, ",")
		a.settings.SourceOrder = strings.Join(slices.DeleteFunc(order, func(id string) bool { return id == string(old) }), ",")
	}
	if e := a.settings.save(); e != nil {
		a.settings = before
		d.status = "保存音乐库失败"
		if cfg.ID != "" && cfg.ID != old {
			_ = cfg.Forget()
		}
		return
	}
	if cfg.ID != "" {
		if err := source.ReplacePrivate(reg, cfg.ID, cfg); err != nil {
			d.status = err.Error()
			return
		}
	}
	if previous == old && old != "" && cfg.ID != old {
		if err := reg.SetActive(context.Background(), source.SourceID(a.settings.ActiveSource)); err != nil {
			d.status = err.Error()
			return
		}
	}
	if old != "" && old != cfg.ID {
		if err := source.ReplacePrivate(reg, old, nil); err != nil {
			d.status = err.Error()
			return
		}
		delete(a.privateStatus, old)
		delete(a.privateLikes, old)
		for k := range a.privatePending {
			if k.ref.Source == old {
				delete(a.privatePending, k)
			}
		}
		if err := d.original.Forget(); err != nil {
			a.toast = "未能移除旧凭据"
		}
	}
	if cfg.ID != "" {
		if a.privateStatus == nil {
			a.privateStatus = make(map[source.SourceID]string)
		}
		a.privateStatus[cfg.ID] = "已连接"
	}
	d.open = false
	d.secret = ""
	a.privateEdit = nil
	a.activeSourceChanged(previous)
	if previous == cfg.ID && cfg.ID != "" {
		a.catalogGen++
		a.private = privateState{}
		a.resetSourceCatalog()
		a.loadHome()
	}
	a.configurePlaybackCredentials()
	a.pl.PlaybackSettingsChanged()
	a.invalidateSettings()
	a.redraw()
}
