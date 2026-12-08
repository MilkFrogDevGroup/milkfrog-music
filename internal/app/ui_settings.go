package app

import (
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
		BackgroundColor: a.shell().SettingsWindow,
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
	a.syncShellBackgrounds()
	a.redraw()
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
	}
}

// syncShellBackgrounds paints the native windows' own colour from the
// chosen skin, which shows at their edges and while a page loads.
func (a *app) syncShellBackgrounds() {
	sh := a.shell()
	if a.win != nil {
		a.win.SetBackgroundColor(sh.Window)
	}
	if a.settingsWin != nil {
		a.settingsWin.SetBackgroundColor(sh.SettingsWindow)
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
	a.applyAbilitiesFont(c, &t)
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
	settingsStart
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
		{settingsStart, "启动", "打开应用时先看到哪个页面。", "通用"},
		{settingsPlayback, "播放", "音质、热评与切歌方式。", "播放"},
		{settingsLyrics, "歌词来源", "按顺序使用第一个可用的词源。", "播放"},
		{settingsSources, "音源", "启用并排序音乐源，网易云默认排在最前；灰色歌曲的补源也在这里。", "播放"},
		{settingsCache, "缓存与下载", "管理播放缓存和下载歌曲的保存位置。", "播放"},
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
		e := a.env(c)
		e.Do = a.do
		e.Style.SettingsBody(e, a.settingsBody(id, false))
	})
}

// settingsPage shows the settings as a page of the phone: the sections as a
// list, or the one opened as a page of its own.
func (a *app) settingsPage(c *ui.Context) {
	if a.route.section == 0 && a.cacheUsed < 0 {
		a.measureCache()
	}
	a.pages().Settings(a.pageEnv(c), a.settingsScene())
}

// settingsScene describes the settings page: the sections grouped as the
// window groups them, with what each holds now.
func (a *app) settingsScene() scene.Settings {
	d := scene.Settings{Section: a.route.section, Back: a.settingsBack}
	if d.Section != 0 {
		d.Body = a.settingsBody(d.Section, true)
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
		return a.skinOf().Name
	case settingsFont:
		if s.FontFamily != "" {
			return s.FontFamily
		}
		return "系统默认"
	case settingsStart:
		if s.startPage() == startPagePlayer {
			return "播放页"
		}
		return "首页"
	case settingsPlayback:
		for _, q := range qualityLevels {
			if q.level == s.Quality {
				return q.label
			}
		}
	case settingsLyrics:
		return strconv.Itoa(len(s.LyricsSources)) + " 个"
	case settingsSources:
		return strconv.Itoa(enabledSourceCount()) + " 个"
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
