package app

import (
	"runtime"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// openSettings shows the settings window, opening it the first time.
func (a *app) openSettings() {
	if phone {
		a.measureCache()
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
		Width:           760,
		Height:          720,
		MinWidth:        700,
		MinHeight:       480,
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

// What the 补源顺序 row calls the two fallbacks.
const (
	sourceOrderKuwo    = "酷我优先"
	sourceOrderYouTube = "YouTube 优先"
)

// youtubeHint says what the YouTube source does; nothing needs installing.
func youtubeHint() string {
	return "补源时也用 YouTube"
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
	p := a.paintTheme(&t)
	c.SetTheme(&t)
	c.Root().Background(p.BG)
	c.OnShortcut(ui.Cmd, ui.KeyW, func() {
		if a.settingsWin != nil {
			a.settingsWin.Close()
		}
	})
	a.settingsLayout(c, p)
}

// The settings sections, as the window's sidebar and the phone's list show
// them. The numbers are the phone's route IDs.
const (
	settingsAppearance = iota + 1
	settingsFont
	settingsPlayback
	settingsLyrics
	settingsSources
	settingsCache
	settingsNotch
	settingsPodcast
	settingsAccount
	settingsExperimental
	settingsUpdates
	settingsAbout
)

// settingsSectionInfo is a section of the settings: its ID, the title and
// lead its pane shows, and the group of the sidebar it sits in.
type settingsSectionInfo struct {
	id    int64
	title string
	lead  string
	group string
}

// settingsSections is the sections this build shows, in order: a phone has
// no notch player, and no updater plugin to configure.
func (a *app) settingsSections() []settingsSectionInfo {
	all := []settingsSectionInfo{
		{settingsAppearance, "外观", "皮肤与颜色模式，桌面和手机各存一份。", "通用"},
		{settingsFont, "字体", "主界面、设置与歌词共用的字体。", "通用"},
		{settingsPlayback, "播放", "音质、热评与切歌方式。", "播放"},
		{settingsLyrics, "歌词来源", "按顺序使用第一个可用的词源。", "播放"},
		{settingsSources, "音源", "灰色歌曲的补源。", "播放"},
		{settingsCache, "缓存", "听过的歌曲保存在本机。", "播放"},
		{settingsNotch, "刘海播放器", "在屏幕顶部显示播放状态。", "设备"},
		{settingsPodcast, "播客", "播客的转写与字幕。", "设备"},
		{settingsAccount, "账号", "登录后，每日推荐与歌单按你的口味生成。", "其他"},
		{settingsExperimental, "实验性功能", "还在打磨的效果，会多用一些电量。", "其他"},
		{settingsUpdates, "更新", "检查并安装新版本。", "其他"},
		{settingsAbout, "关于", "版本与项目信息。", "其他"},
	}
	out := make([]settingsSectionInfo, 0, len(all))
	for _, s := range all {
		switch s.id {
		case settingsNotch:
			if a.notch == nil {
				continue
			}
		case settingsPodcast:
			if !a.captionsShown() {
				continue
			}
		case settingsExperimental:
			if phone {
				continue
			}
		case settingsUpdates:
			if phone || a.updates == false {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// settingsSectionInfo returns the section asked for, or 外观 when it is not
// one of the sections this build shows.
func (a *app) settingsSectionFor(id int64) settingsSectionInfo {
	sections := a.settingsSections()
	for _, s := range sections {
		if s.id == id {
			return s
		}
	}
	return sections[0]
}

// settingsSectionKey is the section the window shows now.
func (a *app) settingsSectionKey() int64 {
	return a.settingsSectionFor(a.settingsSection).id
}

// settingsLayout is the window: the sections along the left, the one chosen
// filling the rest.
func (a *app) settingsLayout(c *ui.Context, p skin.Tokens) {
	ui.Row(c).FillWidth().FillHeight().Children(func() {
		nav := ui.Scroll(c.Key("settings-nav")).Width(180).FillHeight().Background(p.Sidebar).Padding(10, 10, 12, 10)
		nav.Scrollbars(false)
		nav.Children(func() {
			a.settingsNav(c, p)
		})
		ui.Column(c).Grow(1).FillHeight().MinWidth(0).Children(func() {
			id := a.settingsSectionKey()
			// A section fades in a touch higher than where it lands, so
			// picking one does not cut to a new page.
			ui.Box(c.Key("settings-pane-" + strconv.FormatInt(id, 10))).Fill().
				Transition(ui.ElementTransition{
					Duration: 180 * time.Millisecond,
					Enter:    &ui.Motion{Y: 6, Opacity: 0},
					Exit:     &ui.Motion{Y: -4, Opacity: 0},
				}).
				Children(func() {
					a.settingsPane(c, p)
				})
		})
	})
}

// settingsNav lists the sections in the window's sidebar, grouped as the
// settings of the system are.
func (a *app) settingsNav(c *ui.Context, p skin.Tokens) {
	chosen := a.settingsSectionKey()
	last := ""
	for _, s := range a.settingsSections() {
		if s.group != last {
			top := float32(15)
			if last == "" {
				top = 4
			}
			ui.Text(c, s.group).FontSize(11).FontWeight(600).TextColor(p.Muted).Margin(top, 8, 5, 8)
			last = s.group
		}
		on := s.id == chosen
		item := ui.ButtonBase(c.Key("section-" + strconv.FormatInt(s.id, 10))).Height(32).PaddingX(9).Radius(7).Gap(9).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(s.title)
		bg := ui.Transparent
		if on {
			bg = p.Press
		} else if item.Hovered() {
			bg = p.Hover
		}
		item.Background(bg)
		weight := 400
		color := p.Text
		if on {
			weight = 500
			color = p.Selected
		}
		item.Children(func() {
			icon := color
			if !on {
				icon = color.Alpha(0.72)
			}
			ui.Icon(c, settingsIcons[s.id]).Size(17, 17).TextColor(icon)
			ui.Text(c, s.title).FontSize(13.5).FontWeight(weight).TextColor(color)
		})
		if item.Clicked() {
			a.settingsSection = s.id
			if a.settingsWin != nil {
				a.settingsWin.Invalidate()
			}
		}
	}
}

// settingsPane shows the section chosen, titled and scrolled on its own so
// that each keeps the place it was left at.
func (a *app) settingsPane(c *ui.Context, p skin.Tokens) {
	id := a.settingsSectionKey()
	info := a.settingsSectionFor(id)
	ui.Scroll(c.Key("pane-"+strconv.FormatInt(id, 10))).Fill().Padding(26, 26, 44, 26).Children(func() {
		ui.Text(c, info.title).FontSize(19).FontWeight(600)
		ui.Text(c, info.lead).FontSize(12.5).TextColor(p.Muted).Margin(5, 0, 0, 0)
		a.settingsSectionBody(c, p, id, a.settingsGroupTitled(c, false, info.title), a.settingsRow(c, false))
	})
}

// settingsPage shows the settings as a page of the phone: the sections as a
// list, or the one opened as a page of its own.
func (a *app) settingsPage(c *ui.Context) {
	if a.route.id == 0 && a.cacheUsed < 0 {
		a.measureCache()
	}
	e := a.pageEnv(c)
	e.SettingsBody = func(c *ui.Context, id int64) {
		a.settingsSectionBody(c, a.tokens(c.Theme()), id, a.settingsGroupTitled(c, true, a.settingsSectionFor(id).title), a.settingsRow(c, true))
	}
	a.pages().Settings(e, a.settingsScene())
}

// settingsScene describes the settings page: the sections grouped as the
// window groups them, with what each holds now.
func (a *app) settingsScene() scene.Settings {
	d := scene.Settings{Section: a.route.id, Back: a.settingsBack}
	if d.Section != 0 {
		return d
	}
	for _, sec := range a.settingsSections() {
		if len(d.Groups) == 0 || d.Groups[len(d.Groups)-1].Title != sec.group {
			d.Groups = append(d.Groups, scene.SettingsGroup{Title: sec.group})
		}
		g := &d.Groups[len(d.Groups)-1]
		g.Links = append(g.Links, scene.SettingsLink{
			ID: sec.id, Title: sec.title, Value: a.settingsSummary(sec.id),
			Open: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageSettings, ID: sec.id}},
		})
	}
	return d
}

// settingsSummary is the value the phone's list shows beside a section.
func (a *app) settingsSummary(id int64) string {
	s := &a.settings
	switch id {
	case settingsAppearance:
		return a.skinLabel()
	case settingsFont:
		if s.FontFamily != "" {
			return s.FontFamily
		}
		return "系统默认"
	case settingsPlayback:
		for _, q := range qualityLevels {
			if q.level == s.Quality {
				return q.label
			}
		}
	case settingsLyrics:
		return strconv.Itoa(len(s.LyricsSources)) + " 个"
	case settingsCache:
		for _, l := range cacheLimits {
			if l.mb == s.CacheMB {
				return l.label
			}
		}
	case settingsNotch:
		if s.Notch {
			return "开"
		}
		return "关"
	case settingsAccount:
		if a.profile != nil {
			return a.profile.Nickname
		}
		return "未登录"
	case settingsAbout:
		return mygo.App.Version()
	}
	return ""
}

// skinLabel is the name of the skin the layout wears.
func (a *app) skinLabel() string {
	return a.skinOf().Name
}

// settingsGroup builds a group of rows: a card with a title above it, in
// the window; rounded rows with a label above them, on the phone.
func (a *app) settingsGroup(c *ui.Context, mobile bool) func(string, func()) {
	return func(title string, rows func()) {
		a.styleOf().SettingsGroup(a.env(c), skin.SettingsGroup{Title: title, Mobile: mobile, Rows: func(*ui.Context) { rows() }})
	}
}

// settingsGroupTitled is settingsGroup without the label when the section's
// own title is the group's: the pane above already says it.
func (a *app) settingsGroupTitled(c *ui.Context, mobile bool, title string) func(string, func()) {
	group := a.settingsGroup(c, mobile)
	return func(label string, rows func()) {
		if label == title {
			label = ""
		}
		group(label, rows)
	}
}

// settingsRow is a setting: what it is, what it does, and the control that
// changes it.
func (a *app) settingsRow(c *ui.Context, mobile bool) func(string, string, func()) {
	return func(label, desc string, control func()) {
		d := skin.SettingsRow{Label: label, Desc: desc, Mobile: mobile}
		if control != nil {
			d.Control = func(*ui.Context) { control() }
		}
		a.styleOf().SettingsRow(a.env(c), d)
	}
}

// settingsSectionBody is the rows of one section.
func (a *app) settingsSectionBody(c *ui.Context, p skin.Tokens, id int64, group func(string, func()), row func(string, string, func())) {
	s := &a.settings
	appearanceRow := func() {
		row("颜色模式", "随系统切换浅色和深色。", func() {
			modes := []string{"system", "light", "dark"}
			i := 0
			for k, mode := range modes {
				if mode == s.Appearance {
					i = k
				}
			}
			if a.segmented(c.Key("appearance"), &i, "跟随系统", "浅色", "深色") {
				s.Appearance = modes[i]
				a.appearanceChanged()
			}
		})
	}

	switch id {
	case settingsAppearance:
		group("皮肤", func() {
			a.themePicker(c)
		})
		group("", appearanceRow)
		// Only on macOS: elsewhere the icon is always in the notification
		// area.
		if runtime.GOOS == "darwin" {
			group("", func() {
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

	case settingsFont:
		group("字体", func() {
			row("全局字体", "主界面、设置与歌词统一使用；词岛可单独覆盖，缺少的字形自动回退", func() {
				a.appFontPicker(c)
			})
		})

	case settingsPlayback:
		group("播放", func() {
			row("音质", "无损与 Hi-Res 需要黑胶 VIP，没有时播放所能播放的最高音质，下一首生效；补源的多为 320k，无损音质下优先 FLAC", func() {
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

	case settingsLyrics:
		group("歌词来源", func() { a.lyricSourcesView(c, p) })

	case settingsSources:
		group("音源", func() {
			row("解锁灰色歌曲", "网易云没有版权的歌，换平台播放", func() {
				if ui.Switch(c.Key("unlock"), &s.Unlock).Label("解锁灰色歌曲").Changed() {
					a.pl.PlaybackSettingsChanged()
					a.changed()
				}
			})
			row("YouTube 音源", youtubeHint(), func() {
				if ui.Switch(c.Key("youtube"), &s.YouTube).Label("YouTube 音源").Changed() {
					a.pl.PlaybackSettingsChanged()
					a.changed()
				}
			})
			if !s.Unlock || !s.YouTube {
				return
			}
			row("补源顺序", "", func() {
				labels := []string{sourceOrderKuwo, sourceOrderYouTube}
				chosen := labels[0]
				if s.SourceOrder == "youtube" {
					chosen = labels[1]
				}
				if ui.Select(c.Key("source-order"), &chosen, labels).Label("补源顺序").Width(120).Changed() {
					s.SourceOrder = ""
					if chosen == labels[1] {
						s.SourceOrder = "youtube"
					}
					a.pl.PlaybackSettingsChanged()
					a.changed()
				}
			})
		})

	case settingsCache:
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

	case settingsNotch:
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
					if a.segmented(c.Key("island-font"), &i, "跟随全局", "系统字体", extendedIslandFont.name) {
						s.IslandFont = []string{"", "system", "wenkai"}[i]
						// Not a.changed: the font changes nothing the windows
						// are themed by.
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

	case settingsPodcast:
		group("播客", func() { a.captionSettings(row, c) })

	case settingsAccount:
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
				a.avatar(c, prof.AvatarURL, 36, p.Press)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, prof.Nickname).FontSize(13.5).FontWeight(600)
					ui.Text(c, "已登录网易云音乐").FontSize(12).TextColor(p.Muted)
				})
				if ui.Button(c.Key("logout"), "退出登录").Clicked() {
					a.signOut()
				}
			})
		})

	case settingsExperimental:
		// The smoke and the fog show on a desktop only: the phone's player
		// draws neither, so its settings offer no switches for them.
		group("特效", func() {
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

	case settingsUpdates:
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

	case settingsAbout:
		if phone {
			a.releaseGroup(c, p, group, row)
			return
		}
		group("关于", func() {
			row("版本", mygo.App.Version(), nil)
			row("MilkFrog Music", "网易云音乐客户端，桌面端与安卓端共用一份播放器与界面", nil)
		})
	}
}

// lyricSourcesView uses stable provider IDs for rows and drag payloads. Mutations
// commit after rendering so moving one row cannot duplicate the other row's key.
func (a *app) lyricSourcesView(c *ui.Context, p skin.Tokens) {
	ui.Box(c).Padding(12, 16, 8, 16).Children(func() {
		ui.Text(c, "按顺序使用第一个可用词源；不会自动优先选择逐字歌词").FontSize(12).TextColor(p.Muted)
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
			handle.Children(func() { ui.Text(c, "⠿").FontSize(16).TextColor(p.Muted) })
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, name).FontSize(13.5).FontWeight(500)
				ui.Text(c, "优先级 "+strconv.Itoa(i+1)).FontSize(12).TextColor(p.Muted)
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
				marker := ui.Box(c).Absolute().Left(12).Right(12).Height(2).Background(p.Accent)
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
