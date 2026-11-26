package main

import (
	"fmt"
	"github.com/egoist/mygo/ui"
)

type demoSettings struct {
	theme                                  themeChoice
	dark                                   bool
	sources                                [2]string
	sourceEnabled                          [2]bool // follows source identity when reordered
	quality                                int
	unlock, youtube, normalize, transition bool
	scroll                                 ui.ScrollState
	toolsOpen                              bool
	mirror                                 bool
 audioURL string
}
type toolState struct {
	Busy     bool   `json:"busy"`
	Ready    bool   `json:"ready"`
	Stage    string `json:"stage"`
	Error    string `json:"error"`
	Done     int64  `json:"done"`
	Total    int64  `json:"total"`
	Versions string `json:"versions"`
	Size     int64  `json:"size"`
 AudioResult string `json:"audio_result,omitempty"`
}

func defaultDemoSettings() demoSettings {
	return demoSettings{theme: themeMilk, sources: [2]string{"网易云音乐", "QQ 音乐"}, sourceEnabled: [2]bool{true, true}, quality: 2, unlock: true, mirror: true, audioURL: "https://www.youtube.com/watch?v=jNQXAC9IVRw"}
}

var iconSettings = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24"><path d="M4 7h16M4 17h16" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/><circle cx="9" cy="7" r="3" fill="currentColor"/><circle cx="15" cy="17" r="3" fill="currentColor"/></svg>`))

func (a *demo) openSettings() {
	a.closed = true
	if a.page != "settings" {
		a.settingsReturn = a.page
	}
	a.page = "settings"
	a.settings.scroll = ui.ScrollState{}
	if a.platformRefresh != nil {
		a.platformRefresh()
	}
}
func (a *demo) swapSources() {
	a.settings.sources[0], a.settings.sources[1] = a.settings.sources[1], a.settings.sources[0]
	a.settings.sourceEnabled[0], a.settings.sourceEnabled[1] = a.settings.sourceEnabled[1], a.settings.sourceEnabled[0]
}

func (a *demo) settingsView(c *ui.Context, top, right, bottom, left float32) {
	p := a.palette()
	c.SetTheme(p.theme(a.font))
	ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Padding(top+4, right, bottom, left).Background(p.background).TextColor(p.text).Children(func() {
		ui.Row(c).FillWidth().Height(52).PaddingX(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			iconButton(c.Key("settings-back"), "返回音乐", iconBack, 22, p.text).OnClick(func() {
				if a.settings.toolsOpen {
					a.settings.toolsOpen = false
					a.settings.scroll = ui.ScrollState{}
				} else {
					a.openPage(a.settingsReturn)
				}
			})
			ui.Text(c, "设置").FontSize(21).FontWeight(700)
			ui.Box(c).Grow(1)
			ui.Text(c, "MILKFROGE").FontSize(10).FontWeight(700).TextColor(p.muted).PaddingX(12)
		})
		ui.Scroll(c.Key("settings-scroll")).FillWidth().Grow(1).MinHeight(0).TrackScroll(&a.settings.scroll).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Padding(8, 16, 24+miniPlayerClearance, 16).Gap(20).Children(func() {
				if !a.settings.toolsOpen {
					a.appearanceSettings(c, p)
				}
				if a.settings.toolsOpen {
					a.toolsSettings(c, p)
				} else {
					a.settingsCard(c, p, "音源与工具", func() {
						status := "安装后可验证 YouTube 独立音轨"
						if a.tools.Ready {
							status = "已安装 · 点击管理"
						} else if a.tools.Busy {
							status = a.tools.Stage
						}
						a.settingsLink(c, p, "补源工具", "Python / yt-dlp / JS", status, func() { a.settings.toolsOpen = true; a.settings.scroll = ui.ScrollState{} })
						a.settingSwitch(c, p, "解锁灰色歌曲", "优先酷我，失败后尝试其他音源", &a.settings.unlock)
						a.settingSwitch(c, p, "YouTube 补源", "需安装工具；网络可用时生效", &a.settings.youtube)
					})
					a.settingsCard(c, p, "歌词来源", func() {
						ui.Text(c, "按顺序使用首个可用歌词，可单独停用来源。").FontSize(11).LineHeight(1.4).TextColor(p.muted).Padding(0, 16, 7, 16)
						for i, source := range a.settings.sources {
							ui.Row(c.Key("source-" + source)).FillWidth().MinHeight(60).PaddingX(14).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, fmt.Sprintf("%02d", i+1)).FontSize(11).FontWeight(700).TextColor(p.green)
								ui.Text(c, source).FontSize(14).Grow(1)
								ui.Switch(c.Key("enabled"), &a.settings.sourceEnabled[i]).Label("启用" + source)
								label, arrow := "下移"+source, "↓"
								if i == 1 {
									label, arrow = "上移"+source, "↑"
								}
								ui.ButtonBase(c.Key("reorder")).Label(label).Size(44, 48).Center().Children(func() { ui.Text(c, arrow).FontSize(20).TextColor(p.muted) }).OnClick(a.swapSources)
							})
						}
					})
					a.settingsCard(c, p, "播放", func() {
						quality := []string{"标准", "较高", "极高 · 320k", "无损", "Hi-Res"}[a.settings.quality]
						a.settingsLink(c, p, "播放音质", "下一首开始生效", quality, func() { a.settings.quality = (a.settings.quality + 1) % 5 })
						a.settingSwitch(c, p, "音量均衡", "减少歌曲之间的音量差异", &a.settings.normalize)
						a.settingSwitch(c, p, "智能过渡", "平滑衔接相邻歌曲", &a.settings.transition)
					})
				}
				ui.Text(c, "Milkfroge Music · 设置预览\n播放与歌词来源选项仅影响本 demo。").FontSize(10).LineHeight(1.6).TextColor(p.muted).PaddingX(4)
			})
		})
	})
	c.OnShortcut(0, ui.KeyEscape, func() {
		if a.settings.toolsOpen {
			a.settings.toolsOpen = false
		} else {
			a.openPage(a.settingsReturn)
		}
	})
}
func (a *demo) settingsCard(c *ui.Context, p demoPalette, title string, content func()) {
	ui.Column(c.Key(title)).FillWidth().Gap(9).Children(func() {
		ui.Text(c, title).FontSize(12).FontWeight(650).TextColor(p.muted).PaddingX(5)
		ui.Column(c).FillWidth().PaddingY(8).Radius(22).Background(p.surface).Children(content)
	})
}
func (a *demo) settingSwitch(c *ui.Context, p demoPalette, title, hint string, value *bool) {
	ui.Row(c.Key(title)).FillWidth().MinHeight(66).Padding(8, 16).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(600)
			ui.Text(c, hint).FontSize(11).LineHeight(1.4).TextColor(p.muted)
		})
		ui.Switch(c.Key("toggle"), value).Label(title)
	})
}
func (a *demo) settingsLink(c *ui.Context, p demoPalette, title, hint, value string, click func()) {
	ui.ButtonBase(c.Key(title)).Label(title).FillWidth().MinHeight(74).Padding(10, 16).Gap(8).AlignItems(ui.Center).OnClick(click).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(650)
			ui.Text(c, hint).FontSize(11).LineHeight(1.4).TextColor(p.muted)
			if value != "" {
				ui.Text(c, value).FontSize(11).FontWeight(600).TextColor(p.green)
			}
		})
		ui.Text(c, "›").FontSize(24).TextColor(p.muted)
	})
}
func (a *demo) appearanceSettings(c *ui.Context, p demoPalette) {
	a.settingsCard(c, p, "外观", func() {
		ui.Row(c).FillWidth().Padding(6, 12, 12, 12).Gap(10).Children(func() {
			for _, choice := range []themeChoice{themeMilk, themeSystem} {
				selected := a.settings.theme == choice
				preview := milkPalette(false)
				title, subtitle := "奶蛙", "暖黄 · 奶油 · 苔绿"
				if choice == themeSystem {
					title, subtitle = "系统取色", "Material You"
					copy := *a
					copy.settings.theme = themeSystem
					preview = copy.palette()
				}
				bg := p.background
				if selected {
					bg = p.container
				}
				ui.ButtonBase(c.Key(string(choice))).Label("主题 "+title).Checked(selected).Column().Grow(1).MinWidth(0).Padding(12, 12).Gap(10).Radius(17).Background(bg).OnClick(func() { a.settings.theme = choice }).Children(func() {
					ui.Row(c).FillWidth().Height(52).Radius(12).Background(preview.background).PaddingX(10).AlignItems(ui.Center).Gap(5).Children(func() {
						if choice == themeMilk {
							ui.Image(c, milkMark).Size(38, 26).Shrink(0)
						} else {
							ui.Box(c).Size(34, 34).Radius(17).Background(preview.primary).Center().Children(func() { ui.Text(c, "••").FontSize(17).FontWeight(800).TextColor(preview.green) })
						}
						ui.Column(c).Grow(1).Gap(5).Children(func() {
							ui.Box(c).FillWidth().Height(6).Radius(3).Background(preview.text.Alpha(.55))
							ui.Box(c).Width(24).Height(5).Radius(3).Background(preview.green.Alpha(.65))
						})
					})
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, title).FontSize(14).FontWeight(700)
						ui.Box(c).Grow(1)
						if selected {
							ui.Icon(c, iconCheck).Size(17, 17).TextColor(p.green)
						}
					})
					ui.Text(c, subtitle).FontSize(10).SingleLine().TextColor(p.muted)
				})
			}
		})
		if a.settings.theme == themeSystem {
			hint := "跟随系统深浅模式与壁纸色，返回应用时自动刷新。"
			if !a.systemColors.Available {
				hint = "当前为 MD3 备用配色；Android 12+ 可读取系统色。"
			}
			ui.Text(c, hint).FontSize(11).LineHeight(1.5).TextColor(p.muted).Padding(0, 16, 8, 16)
		} else {
			a.settingSwitch(c, p, "深色奶蛙", "暖棕底色，保留奶黄与苔绿点缀", &a.settings.dark)
		}
	})
}
func (a *demo) toolsSettings(c *ui.Context, p demoPalette) {
	a.settingsCard(c, p, "补源工具", func() {
		a.settingsLink(c, p, "返回设置", "音源与工具", "", func() { a.settings.toolsOpen = false })
		ui.Column(c).FillWidth().Padding(0, 16, 14, 16).Gap(10).Children(func() {
			ui.Text(c, "在手机里，一次装好").FontSize(20).FontWeight(750)
			ui.Text(c, "安装 Python、yt-dlp、EJS、证书与 QuickJS；直接下载独立音轨，不安装 FFmpeg。").FontSize(12).LineHeight(1.6).TextColor(p.muted)
			for _, name := range []string{"Python 3 · 解析运行环境", "yt-dlp · 音源解析", "EJS · YouTube 签名解析", "certifi · HTTPS 证书", "QuickJS · JavaScript 运行时"} {
				status := "待安装"
				if a.tools.Ready {
					status = "已就绪"
				}
				ui.Row(c).FillWidth().MinHeight(30).AlignItems(ui.Center).Children(func() { ui.Text(c, name).FontSize(12).Grow(1); ui.Text(c, status).FontSize(10).TextColor(p.green) })
			}
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				for _, source := range []struct {
					mirror bool
					label  string
				}{{true, "国内镜像"}, {false, "上游直连"}} {
					bg := p.background
					if a.settings.mirror == source.mirror {
						bg = p.container
					}
					ui.ButtonBase(c.Key(source.label)).Label(source.label).Checked(a.settings.mirror == source.mirror).Grow(1).Height(44).Radius(14).Background(bg).Center().OnClick(func() {
						if !a.tools.Busy {
							a.settings.mirror = source.mirror
						}
					}).Disabled(a.tools.Busy).Children(func() { ui.Text(c, source.label).FontSize(12).FontWeight(600) })
				}
			})
			ui.Text(c, "阿里云 Maven Central 镜像 · 与上游 SHA-256 校验一致\n阿里云 PyPI 镜像 · Python 依赖也校验固定 SHA-256\n完整归档下载约 59.7 MiB，按需保留 ARM64 资源。").FontSize(10).LineHeight(1.5).TextColor(p.muted)
			stage := "点击安装后开始下载，失败可重试。"
			if a.tools.Stage != "" {
				stage = a.tools.Stage
			}
			if a.tools.Total > 0 {
				stage += fmt.Sprintf(" · %.1f / %.1f MiB", float64(a.tools.Done)/(1<<20), float64(a.tools.Total)/(1<<20))
			}
			ui.Text(c, stage).FontSize(12).LineHeight(1.5).TextColor(p.green)
			if a.tools.Error != "" {
				ui.Text(c, a.tools.Error).FontSize(11).LineHeight(1.5).TextColor(p.text)
			}
			if a.tools.Versions != "" {
				ui.Text(c, a.tools.Versions).FontSize(10).LineHeight(1.5).TextColor(p.muted)
			}
			if a.tools.Size > 0 {
				ui.Text(c, fmt.Sprintf("应用内工具占用 %.1f MiB", float64(a.tools.Size)/(1<<20))).FontSize(11).TextColor(p.muted)
			}
			if a.tools.Busy {
				ui.Button(c.Key("cancel-tools"), "取消安装").FillWidth().Height(46).OnClick(func() {
					if a.toolsAction != nil {
						a.toolsAction("cancel", a.settings.mirror)
					}
				})
			} else {
				title := "在线安装补源工具"
				if a.tools.Ready {
					title = "重新校验工具"
				}
				ui.Button(c.Key("install-tools"), title).Label("安装或检测补源工具").FillWidth().Height(48).OnClick(func() { a.startTools() })
			}
			ui.TextInputBase(c.Key("audio-url"), &a.settings.audioURL).FillWidth().Height(44).FontSize(12).Label("YouTube 验证地址").Placeholder("HTTPS YouTube 视频地址").Capitalize(ui.CapitalizeNone)
            ui.Button(c.Key("verify-audio"), "下载并验证独立音轨").Label("下载并验证独立音轨").FillWidth().Height(48).Disabled(!a.tools.Ready || a.tools.Busy).OnClick(func() {
                if a.toolsAction != nil { a.toolsAction("verify-audio", a.settings.mirror) }
            })
            if a.tools.AudioResult != "" { ui.Text(c, a.tools.AudioResult).FontSize(11).LineHeight(1.5).TextColor(p.green) }
            ui.Text(c, "验证会真实下载音轨并用 Android 解码，完成后删除临时音频。网络需能访问 YouTube；不转 MP3，不接入此 demo 的模拟播放器。").FontSize(10).LineHeight(1.5).TextColor(p.muted)
		})
	})
}
func (a *demo) startTools() {
	if a.tools.Busy {
		return
	}
	if a.toolsAction == nil {
		a.tools.Error = "请在 Android ARM64 真机中安装；桌面仅预览入口。"
		return
	}
	op := "install"
	if a.tools.Ready {
		op = "status"
	}
	a.toolsAction(op, a.settings.mirror)
}
