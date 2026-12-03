package app

import (
	"runtime"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// openSettings shows the settings window, opening it the first time.
func (a *app) openSettings() {
	if phone {
		a.open(route{page: pageSettings})
		return
	}
	if a.settingsWin != nil {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		a.measureCache()
		return
	}
	a.measureCache()
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "设置",
		Width:           560,
		Height:          720,
		MinWidth:        480,
		MinHeight:       420,
		StateKey:        "settings",
		DisableMaximize: true,
		DisableMinimize: true,
		// The app's menu has nothing for this window: on Linux and
		// Windows it stays out of sight until Alt shows it.
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f4f4f6, #1c1c1f)",
		Content:         ui.View(a.settingsView),
	})
	a.settingsWin.OnClosed(func() {
		a.settingsWin = nil
		a.syncDock()
	})
	a.syncDock()
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	a.configureSourceTools()
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

// Appearance changes update the native mode without restarting source tools or playback.
func (a *app) appearanceChanged() {
	a.settings.applyAppearance()
	a.themeChanged()
}

// Skin-only changes need no native appearance update and repaint both open windows.
func (a *app) themeChanged() {
	a.settings.save()
	a.redraw()
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
	}
}

// youtubeHint summarizes the availability of the YouTube source.
func youtubeHint() string {
	t := detectSourceTools()
	if runtime.GOOS == "android" {
		if len(t.Missing()) > 0 {
			return "未检测到可用的 yt-dlp，当前只使用网易云和酷我"
		}
		return "酷我找不到时，直接获取 YouTube M4A 音轨并在应用内播放"
	}
	if len(t.Missing()) > 0 {
		return "酷我找不到时用 YouTube 补源；请在下方检测或安装缺失工具"
	}
	return "工具已就绪；酷我找不到时，使用 YouTube 补源"
}

type lyricSourceDrag struct{ id string }

func moveLyricSource(s []lyricSourceSetting, from, to int) {
	if from < 0 || to < 0 || from >= len(s) || to >= len(s) || from == to {
		return
	}
	v := s[from]
	if from < to {
		copy(s[from:to], s[from+1:to+1])
	} else {
		copy(s[to+1:from+1], s[to:from])
	}
	s[to] = v
}

func (a *app) settingsView(c *ui.Context) {
	a.applyAppFont(c)
	t := *c.Theme()
	p := a.appPalette(&t)
	if phone || a.milkTheme() {
		applyPalette(&t, p)
	} else {
		t.Accent, t.AccentText = p.accent, p.onAccent
	}
	c.SetTheme(&t)
	c.Root().Background(p.sidebar)
	c.OnShortcut(ui.Cmd, ui.KeyW, func() {
		if a.settingsWin != nil {
			a.settingsWin.Close()
		}
	})
	a.settingsBody(c)
}

const milkToolsSettings = 1

// settingsPage shows the settings as a page of the phone, where a second
// window would be the only thing on its screen.
func (a *app) settingsPage(c *ui.Context) {
	a.measureCache()
	a.settingsBody(c)
}

// settingsBody is the rows of the settings, in whichever window or page
// shows them.
func (a *app) settingsBody(c *ui.Context) {
	t := *c.Theme()
	p := a.appPalette(&t)
	s := &a.settings

	pad, top := float32(28), float32(24)
	if phone {
		pad, top = 16, 14
	}
	bottom := float32(32)
	mobile := phone
	if mobile {
		top = 8
		_, clearance := a.insets(c)
		bottom += clearance
	}
	scroll := ui.Scroll(c)
	if phone {
		scroll = scroll.TrackScroll(&a.pageScroll)
	}
	scroll.Fill().Padding(top, pad, bottom, pad).Gap(8)
	if mobile {
		scroll.Scrollbars(false)
	}
	scroll.Children(func() {
		group := func(title string, rows func()) {
			if mobile {
				ui.Column(c.Key(title)).FillWidth().Gap(9).Margin(0, 0, 12, 0).Children(func() {
					ui.Text(c, title).FontSize(12).FontWeight(650).TextColor(p.muted).PaddingX(5)
					ui.Column(c).FillWidth().PaddingY(8).Radius(22).Background(p.sidebar).Children(rows)
				})
				return
			}
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(p.muted).Margin(14, 4, 4, 4)
			ui.Column(c).Radius(12).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(rows)
		}
		row := func(label, desc string, control func()) {
			height := float32(48)
			if mobile {
				height = 66
			}
			ui.Row(c).Padding(12, 16).Gap(12).AlignItems(ui.Center).MinHeight(height).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, label).FontSize(13.5).FontWeight(500)
					if desc != "" {
						ui.Text(c, desc).FontSize(12).TextColor(p.muted).LineHeight(1.4)
					}
				})
				if control != nil {
					control()
				}
			})
		}

		toolControls := func() {
			if runtime.GOOS != "android" {
				row("音源工具目录", "系统未找到工具时，再从此目录查找 yt-dlp、Deno / Node 和可选的 FFmpeg", func() {
					if ui.TextInput(c.Key("tool-dir"), &s.ToolDir).Placeholder("自动查找").Label("音源工具目录").Width(150).Changed() {
						a.changed()
					}
				})
			}
			a.sourceToolsView(c, p)
		}
		if mobile && a.route.id == milkToolsSettings {
			group("音源与工具", toolControls)
			return
		}
		appearanceRow := func() {
			row("颜色模式", "", func() {
				modes := []string{"system", "light", "dark"}
				i := 0
				for k, mode := range modes {
					if mode == s.Appearance {
						i = k
					}
				}
				if segmented(c.Key("appearance"), &i, "跟随系统", "浅色", "深色") {
					s.Appearance = modes[i]
					a.appearanceChanged()
				}
			})
		}
		group("外观", func() {
			a.themePicker(c)
			if mobile {
				dark := c.Theme().Dark
				row("深色模式", "使用当前主题的深色配色", func() {
					if ui.Switch(c.Key("milk-dark"), &dark).Label("深色模式").Changed() {
						s.Appearance = "light"
						if dark {
							s.Appearance = "dark"
						}
						a.appearanceChanged()
					}
				})
			} else {
				appearanceRow()
			}
		})

		// Only on macOS: elsewhere the icon is always in the notification
		// area.
		if runtime.GOOS == "darwin" {
			group("通用", func() {
				row("应用图标", "显示在菜单栏时，关闭窗口后可从菜单栏图标打开", func() {
					labels := make([]string, len(appIcons))
					chosen := appIcons[0].label
					for i, ic := range appIcons {
						labels[i] = ic.label
						if ic.id == s.AppIcon {
							chosen = ic.label
						}
					}
					if ui.Select(c.Key("app-icon"), &chosen, labels).Label("应用图标").Width(150).Changed() {
						for _, ic := range appIcons {
							if ic.label == chosen {
								s.AppIcon = ic.id
							}
						}
						a.changed()
						a.changeAppIcon()
					}
				})
			})
		}

		// Both platforms use the same compact/expanded player.
		if a.notch != nil {
			group("刘海播放器", func() {
				row("显示刘海播放器", "在屏幕顶部的刘海处显示迷你播放器，鼠标悬停即可展开", func() {
					if ui.Switch(c.Key("notch"), &s.Notch).Label("显示刘海播放器").Changed() {
						a.changed()
					}
				})
				row("词岛歌词", "在同一个刘海播放器中显示逐字歌词；悬停隐藏、移开恢复，macOS 仍覆盖状态栏", func() {
					if ui.Switch(c.Key("notch-lyrics"), &s.NotchLyrics).Label("词岛歌词").Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
				row("词岛字体", a.islandFontDesc(), func() {
					i := 0
					if s.IslandFont == "system" {
						i = 1
					}
					if s.IslandFont == "wenkai" {
						i = 2
					}
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if segmented(c.Key("island-font"), &i, "跟随全局", "系统字体", extendedIslandFont.name) {
							s.IslandFont = []string{"", "system", "wenkai"}[i]
							// Not a.changed: the font changes nothing the
							// windows are themed by.
							s.save()
							a.applyIslandFont()
							a.redraw()
						}
						switch a.islandFontAction() {
						case "取消":
							if ui.Button(c.Key("island-font-cancel"), "取消").Clicked() {
								a.cancelIslandFontDownload()
							}
						case "删除":
							if ui.Button(c.Key("island-font-delete"), "删除").Clicked() {
								a.deleteIslandFont()
							}
						case "重试":
							if ui.Button(c.Key("island-font-retry"), "重试").Clicked() {
								a.startIslandFontDownload()
							}
						}
					})
				})
				row("播放时显示实时活动", "在刘海两侧显示封面与音频波形，可能遮挡刘海旁的菜单栏图标", func() {
					if ui.Switch(c.Key("activity"), &s.NotchActivity).Label("播放时显示实时活动").Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
				if runtime.GOOS == "darwin" {
					row("在无刘海的屏幕上常驻显示", "关闭时，将鼠标移至屏幕顶部中央即可唤出，不会遮挡菜单栏", func() {
						if ui.Switch(c.Key("virtual"), &s.NotchVirtual).Label("在无刘海的屏幕上常驻显示").Disabled(!s.Notch).Changed() {
							a.changed()
						}
					})
				}
			})
		}

		sourceRows := func() {
			row("解锁灰色歌曲", "VIP、付费专辑或已下架的歌曲，从酷我音乐寻找同一首歌播放：多为 320k，无损音质下优先 FLAC；找不到时跳过", func() {
				if ui.Switch(c.Key("unlock"), &s.Unlock).Label("解锁灰色歌曲").Changed() {
					a.pl.PlaybackSettingsChanged()
					a.changed()
				}
			})
			row("YouTube 音源（yt-dlp）", youtubeHint(), func() {
				if ui.Switch(c.Key("youtube"), &s.YouTube).Label("YouTube 音源").Changed() {
					a.pl.PlaybackSettingsChanged()
					a.changed()
				}
			})
			if !mobile {
				toolControls()
			}
		}
		if mobile {
			group("音源与工具", func() {
				ui.ButtonBase(c.Key("source-tools-link")).Label("补源工具").FillWidth().MinHeight(74).Padding(10, 16).Gap(8).AlignItems(ui.Center).OnClick(func() { a.open(route{page: pageSettings, id: milkToolsSettings}) }).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
						ui.Text(c, "补源工具").FontSize(14).FontWeight(650)
						tools := "yt-dlp / FFmpeg / JavaScript"
						if runtime.GOOS == "android" {
							tools = "yt-dlp"
						}
						ui.Text(c, tools).FontSize(11).TextColor(p.muted)
					})
					ui.Icon(c, iconForward).Size(18, 18).TextColor(p.muted)
				})
				sourceRows()
			})
		}
		group("歌词来源", func() { a.lyricSourcesView(c, p) })

		group("播放", func() {
			row("音质", "无损与 Hi-Res 需要黑胶 VIP，没有时播放所能播放的最高音质；下一首歌曲开始生效", func() {
				labels := make([]string, len(qualityLevels))
				chosen := qualityLevels[2].label
				for i, q := range qualityLevels {
					labels[i] = q.label
					if q.level == s.Quality {
						chosen = q.label
					}
				}
				if ui.Select(c.Key("quality"), &chosen, labels).Label("音质").Width(150).Changed() {
					for _, q := range qualityLevels {
						if q.label == chosen {
							s.Quality = q.level
						}
					}
					a.pl.PlaybackSettingsChanged()
					a.changed()
				}
			})
			if !mobile {
				sourceRows()
			}
			row("间奏时显示热评", "前奏、间奏与尾奏时，歌词处换成这首歌的热门评论", func() {
				if ui.Switch(c.Key("hot-comments"), &s.HotComments).Label("间奏时显示热评").Changed() {
					a.changed()
				}
			})
			row("音量均衡", "预载下一首并按整首响度均衡音量，保留歌曲内部强弱；修改从下一首生效", func() {
				if ui.Switch(c.Key("normalize"), &s.Normalize).Label("音量均衡").Changed() {
					a.pl.PlaybackSettingsChanged()
					a.changed()
				}
			})
			row("智能过渡", "在小节线上把下一首混进来，按速度与调性对齐，像 DJ 换碟；开启后先在后台听出这一首与下一首的速度、小节与调性，调性相差太远时缩短交叉", func() {
				if ui.Switch(c.Key("automix"), &s.AutoMix).Label("智能过渡").Changed() {
					a.pl.PlaybackSettingsChanged()
					a.changed()
				}
			})
		})

		if a.captionsShown() {
			group("播客", func() { a.captionSettings(row, c) })
		}

		group("缓存", func() {
			row("歌曲缓存", "听过的歌曲保存在本机，再次播放无需等待，也不耗流量；"+a.cacheUsage(), func() {
				labels := make([]string, len(cacheLimits))
				chosen := cacheLimits[2].label
				for i, l := range cacheLimits {
					labels[i] = l.label
					if l.mb == s.CacheMB {
						chosen = l.label
					}
				}
				if ui.Select(c.Key("cache"), &chosen, labels).Label("歌曲缓存").Width(150).Changed() {
					for _, l := range cacheLimits {
						if l.label == chosen {
							s.CacheMB = l.mb
						}
					}
					a.changed()
					a.applyCacheLimit()
				}
			})
			row("清除缓存", "删除保存在本机的全部歌曲", func() {
				if ui.Button(c.Key("clear-cache"), "清除").Disabled(a.cacheUsed <= 0).Clicked() {
					a.clearCache()
				}
			})
		})

		group("字体与显示", func() {
			row("全局字体", "主界面、设置与歌词统一使用；词岛可单独覆盖，缺少的字形自动回退", func() { a.appFontPicker(c) })
			if mobile {
				appearanceRow()
			}
		})

		// The smoke and the fog show on a desktop only: the phone's player
		// draws neither, so its settings offer no switches for them.
		if !mobile {
			group("实验性功能", func() {
				row("进度条烟雾特效", "播放时进度条化作拖着烟雾的光点，随音乐起伏；会多用一些电量", func() {
					if ui.Switch(c.Key("smoke"), &s.Smoke).Label("进度条烟雾特效").Changed() {
						a.changed()
					}
				})
				row("烟雾背景", "播放页的背景化作封面色调的烟雾，缓缓升起，随低音起伏；仍在打磨，会多用一些电量", func() {
					if ui.Switch(c.Key("fog"), &s.Fog).Label("烟雾背景").Changed() {
						a.changed()
					}
				})
			})
		}

		group("账号", func() {
			if a.profile == nil {
				row("未登录", "登录后，每日推荐与歌单将根据你的口味生成", func() {
					if ui.PrimaryButton(c.Key("login"), "扫码登录").Clicked() {
						a.showMain()
						a.openLogin()
						a.win.Invalidate()
					}
				})
				return
			}
			prof := a.profile
			ui.Row(c).Padding(12, 16).Gap(12).AlignItems(ui.Center).Children(func() {
				a.avatar(c, prof.AvatarURL, 36, p.press)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, prof.Nickname).FontSize(13.5).FontWeight(600)
					ui.Text(c, "已登录网易云音乐").FontSize(12).TextColor(p.muted)
				})
				if ui.Button(c.Key("logout"), "退出登录").Clicked() {
					a.signOut()
				}
			})
		})

		// A phone installs its updates from an APK, so it checks the release
		// itself instead of the updater plugin, which needs an installed app.
		if phone {
			a.releaseGroup(c, p, group, row)
		}

		if a.updates {
			group("更新", func() {
				// The alpha channel is the builds of main, released as
				// prereleases: turning it off leaves the app on its alpha until
				// a release newer than it comes.
				row("阿尔法更新渠道", "跟随 main 的构建，比正式版新但不保证稳定；关闭后会停留在当前阿尔法版，直到下一个正式版", func() {
					on := a.settings.AlphaUpdates
					if ui.Switch(c.Key("update-alpha"), &on).Label("阿尔法更新渠道").Changed() {
						a.settings.AlphaUpdates = on
						a.applyUpdateChannel()
						a.settings.save()
						if on {
							// Answer the choice now rather than at the next check.
							checkForUpdates()
						}
					}
				})
				desc := "每天检查一次是否有新版本"
				if t := lastUpdateCheck(); !t.IsZero() {
					desc += "；上次检查：" + commentTime(t, time.Now())
				}
				row("自动检查更新", desc, func() {
					on := updateChecks()
					if ui.Switch(c.Key("update-checks"), &on).Label("自动检查更新").Changed() {
						setUpdateChecks(on)
					}
				})
				row("自动下载并安装", "在后台下载新版本，下次打开时生效", func() {
					on := updateDownloads()
					if ui.Switch(c.Key("update-downloads"), &on).Label("自动下载并安装").Disabled(!updateChecks()).Changed() {
						setUpdateDownloads(on)
					}
				})
				row("当前版本 "+mygo.App.Version(), "", func() {
					if ui.Button(c.Key("check-updates"), "检查更新").Clicked() {
						checkForUpdates()
					}
				})
			})
		}
	})
}

// lyricSourcesView uses stable provider IDs for rows and drag payloads. Mutations
// commit after rendering so moving one row cannot duplicate the other row's key.
func (a *app) lyricSourcesView(c *ui.Context, p palette) {
	ui.Box(c).Padding(12, 16, 8, 16).Children(func() {
		ui.Text(c, "按顺序使用第一个可用词源；不会自动优先选择逐字歌词").FontSize(12).TextColor(p.muted)
	})
	var commit func()
	indexOf := func(id string) int {
		for i, s := range a.settings.LyricsSources {
			if s.ID == id {
				return i
			}
		}
		return -1
	}
	for i, src := range a.settings.LyricsSources {
		name := map[string]string{"netease": "网易云音乐", "qqmusic": "QQ 音乐"}[src.ID]
		row := ui.Row(c.Key("lyric-row-"+src.ID)).Padding(12, 16).Gap(12).AlignItems(ui.Center).MinHeight(56).Label("歌词来源" + name)
		drag, over := ui.DragOver[lyricSourceDrag](row)
		drop, didDrop := ui.Drop[lyricSourceDrag](row)
		_, y, _ := row.PointerPosition()
		after := y >= row.LayoutBounds().H/2
		row.Children(func() {
			handle := ui.ButtonBase(c.Key("lyric-drag-"+src.ID)).Size(30, 32).Radius(7).FocusRing(false).Label("拖动调整" + name + "优先级").Drag(lyricSourceDrag{id: src.ID})
			handle.Children(func() { ui.Text(c, "⠿").FontSize(16).TextColor(p.muted) })
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, name).FontSize(13.5).FontWeight(500)
				ui.Text(c, "优先级 "+strconv.Itoa(i+1)).FontSize(12).TextColor(p.muted)
			})
			enabled := src.Enabled
			if ui.Switch(c.Key("lyric-source-"+src.ID), &enabled).Label("启用" + name + "歌词").Changed() {
				commit = func() { a.settings.LyricsSources[i].Enabled = enabled }
			}
			up := ui.ButtonBase(c.Key("lyric-up-"+src.ID)).Size(32, 32).Radius(8).FocusRing(false).Label("提高" + name + "优先级").Disabled(i == 0)
			up.Children(func() { ui.Text(c, "↑").FontSize(16) })
			if up.Clicked() {
				commit = func() { moveLyricSource(a.settings.LyricsSources, i, i-1) }
			}
			down := ui.ButtonBase(c.Key("lyric-down-"+src.ID)).Size(32, 32).Radius(8).FocusRing(false).Label("降低" + name + "优先级").Disabled(i == len(a.settings.LyricsSources)-1)
			down.Children(func() { ui.Text(c, "↓").FontSize(16) })
			if down.Clicked() {
				commit = func() { moveLyricSource(a.settings.LyricsSources, i, i+1) }
			}
			if over && drag.id != src.ID {
				marker := ui.Box(c).Absolute().Left(12).Right(12).Height(2).Background(p.accent)
				if after {
					marker.Bottom(0)
				} else {
					marker.Top(0)
				}
			}
		})
		if didDrop && drop.id != src.ID {
			from := indexOf(drop.id)
			to := i
			if after {
				to++
			}
			if from >= 0 && from < to {
				to--
			}
			if from >= 0 && from != to {
				commit = func() { moveLyricSource(a.settings.LyricsSources, from, to) }
			}
		}
	}
	if commit != nil {
		commit()
		a.lyricSourcesChanged()
	}
}
