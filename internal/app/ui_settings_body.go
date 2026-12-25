package app

import (
	"runtime"
	"strconv"
	"time"

	"github.com/egoist/mygo"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/speech"
)

// settingsBody describes one section of the settings as rows a skin draws:
// what each row is, what it holds now, and what changing it asks for.
func (a *app) settingsBody(id int64, mobile bool) scene.SettingsBody {
	d := scene.SettingsBody{Mobile: mobile}
	title := a.settingsSectionFor(id).title
	group := func(name string, rows ...scene.SettingsBodyRow) {
		if name == title {
			name = ""
		}
		d.Groups = append(d.Groups, scene.SettingsBodyGroup{Title: name, Rows: rows})
	}
	row := func(label, desc string, ctl scene.SettingsControl) scene.SettingsBodyRow {
		return scene.SettingsBodyRow{Label: label, Desc: desc, Control: ctl}
	}
	block := func(ctl scene.SettingsControl) scene.SettingsBodyRow {
		return scene.SettingsBodyRow{Block: true, Control: ctl}
	}
	set := func(key string) scene.Action {
		return scene.Action{Kind: scene.SetSetting, Target: scene.Target{Query: key}}
	}
	press := func(key string) scene.Action {
		return scene.Action{Kind: scene.PressSetting, Target: scene.Target{Query: key}}
	}
	toggle := func(key string, on, disabled bool) scene.SettingsControl {
		return scene.SettingsControl{Kind: scene.SettingsControlSwitch, Key: key, On: on, Disabled: disabled, Action: set(key)}
	}
	selectOf := func(key, label string, options []string, choice int, width float32) scene.SettingsControl {
		return scene.SettingsControl{Kind: scene.SettingsControlSelect, Key: key, Action: set(key), Options: options, Choice: choice, Width: width}
	}
	segment := func(key string, options []string, choice int) scene.SettingsControl {
		return scene.SettingsControl{Kind: scene.SettingsControlSegmented, Key: key, Action: set(key), Options: options, Choice: choice}
	}
	button := func(key, text string, primary, disabled bool) scene.SettingsControl {
		return scene.SettingsControl{Kind: scene.SettingsControlButton, Key: key, Text: text, Primary: primary, Disabled: disabled, Action: press(key)}
	}
	s := &a.settings

	switch id {
	case settingsAppearance:
		group("皮肤", block(scene.SettingsControl{Kind: scene.SettingsControlSkinPicker, Skin: a.skinOf().ID}))
		if mobile {
			rows := []scene.SettingsBodyRow{row("导入皮肤", "从文件选择一份 .toml 皮肤，保存到应用后立即生效。", button("skin-import", "导入", false, false))}
			for _, s := range a.importedSkins() {
				rows = append(rows, row(s.Name, "已导入的皮肤 · "+s.ID+".toml", button("skin-delete:"+s.ID, "删除", false, false)))
			}
			group("导入的皮肤", rows...)
		} else {
			def, _ := skinsDir()
			rows := []scene.SettingsBodyRow{row("默认目录", def+"（始终读取）", scene.SettingsControl{Kind: scene.SettingsControlText})}
			for i, dir := range s.SkinDirs {
				rows = append(rows, row("额外目录", dir, button("skin-dir-remove:"+strconv.Itoa(i), "移除", false, false)))
			}
			rows = append(rows, row("添加目录", "额外读取这些文件夹里的 .toml 皮肤；同名皮肤以靠前的目录为准。", button("skin-dir-add", "添加目录", false, false)))
			group("皮肤目录", rows...)
		}
		modes := []string{"system", "light", "dark"}
		mode := 0
		for i, m := range modes {
			if m == s.Appearance {
				mode = i
			}
		}
		group("", row("颜色模式", "随系统切换浅色和深色。", segment("appearance", []string{"跟随系统", "浅色", "深色"}, mode)))
		// Only on macOS: elsewhere the icon is always in the notification
		// area.
		if runtime.GOOS == "darwin" {
			labels := make([]string, len(appIcons))
			choice := 0
			for i, ic := range appIcons {
				labels[i] = ic.label
				if ic.id == s.AppIcon {
					choice = i
				}
			}
			group("", row("应用图标", "显示在菜单栏时，关闭窗口后可从菜单栏图标打开", selectOf("app-icon", "应用图标", labels, choice, 150)))
		}

	case settingsFont:
		system := "跟随系统字体"
		options := []string{system}
		chosen := s.FontFamily
		if chosen == "" {
			chosen = system
		}
		found := chosen == system
		choice := 0
		for _, f := range availableFontFamilies() {
			options = append(options, f.Name)
			if f.Name == chosen {
				choice = len(options) - 1
				found = true
			}
		}
		if !found {
			options = append(options, chosen)
			choice = len(options) - 1
		}
		sizeOptions, _, sizeChoice := fontScaleOptions(s.FontScale)
		sizeDesc := "默认与系统默认字体大小一致，也可单独修改；桌面歌词可单独覆盖"
		if s.FontScale <= 0 && a.systemFontScale > 0 {
			sizeDesc = "默认与系统默认字体大小一致（当前 " + fontScaleLabel(float64(a.systemFontScale)) + "），也可单独修改；桌面歌词可单独覆盖"
		}
		group("字体",
			row("全局字体", "主界面、设置与歌词统一使用；桌面歌词可单独覆盖，缺少的字形自动回退", selectOf("app-font", "全局字体", options, choice, 200)),
			row("字体大小", sizeDesc, selectOf("app-font-size", "字体大小", sizeOptions, sizeChoice, 200)),
		)

	case settingsStart:
		choice := 0
		if s.startPage() == startPagePlayer {
			choice = 1
		}
		group("启动", row("打开应用时", "选播放页时，从上次播放的歌继续。", segment("start-page", []string{"首页", "播放页"}, choice)))

	case settingsShortcuts:
		rows := make([]scene.SettingsBodyRow, 0, len(s.Shortcuts))
		for _, item := range s.Shortcuts {
			act, ok := shortcutActionByID(item.Action)
			if !ok {
				continue
			}
			keys := item.Action
			desc := act.Desc
			if msg := a.shortcutErrorText(item.Action); msg != "" {
				desc += "（" + msg + "）"
			}
			rows = append(rows, row(act.Label, desc, scene.SettingsControl{
				Kind: scene.SettingsControlCluster,
				Children: []scene.SettingsControl{
					{Kind: scene.SettingsControlText, Text: shortcutDisplay(item.Keys)},
					{Kind: scene.SettingsControlButton, Key: "shortcut-record:" + keys, Text: "录制", Label: "录制" + act.Label + "快捷键", Action: press("shortcut-record:" + keys)},
					{Kind: scene.SettingsControlButton, Key: "shortcut-reset:" + keys, Text: "恢复默认", Label: "恢复" + act.Label + "默认快捷键", Action: press("shortcut-reset:" + keys)},
					toggle("shortcut-on:"+keys, item.Enabled, false),
				},
			}))
		}
		group("", row("使用方式", "按下录制，再按新的组合键；至少带 Ctrl、Alt 或 ⌘ 之一。", scene.SettingsControl{Kind: scene.SettingsControlNone}))
		group("快捷键", rows...)

	case settingsPlayback:
		labels := make([]string, len(qualityLevels))
		choice := 0
		for i, q := range qualityLevels {
			labels[i] = q.label
			if q.level == s.Quality {
				choice = i
			}
		}
		group("播放",
			row("音质", "无损与 Hi-Res 需要黑胶 VIP，没有时播放所能播放的最高音质，下一首生效；补源的多为 320k，无损音质下优先 FLAC", selectOf("quality", "音质", labels, choice, 150)),
			row("间奏时显示热评", "前奏、间奏与尾奏时，歌词处换成这首歌的热门评论", toggle("hot-comments", s.HotComments, false)),
			row("智能过渡", "在小节线上把下一首混进来，按速度与调性对齐，像 DJ 换碟；开启后先在后台听出这一首与下一首的速度、小节与调性，调性相差太远时缩短交叉", toggle("automix", s.AutoMix, false)),
		)

	case settingsLyrics:
		items := make([]scene.SettingsListItem, 0, len(s.LyricsSources))
		for i, src := range s.LyricsSources {
			name := map[string]string{"netease": "网易云音乐", "qqmusic": "QQ 音乐"}[src.ID]
			item := scene.SettingsListItem{
				Key: src.ID, Label: name, Sub: "优先级 " + strconv.Itoa(i+1), On: src.Enabled,
				Toggle: set("lyric-source:" + src.ID), Drag: true,
			}
			if i > 0 {
				item.Up = scene.Action{Kind: scene.MoveSetting, Target: scene.Target{ID: int64(i)}, Value: float64(i - 1)}
			}
			if i < len(s.LyricsSources)-1 {
				item.Down = scene.Action{Kind: scene.MoveSetting, Target: scene.Target{ID: int64(i)}, Value: float64(i + 1)}
			}
			items = append(items, item)
		}
		group("歌词来源", block(scene.SettingsControl{Kind: scene.SettingsControlList, Key: "lyrics",
			Text: "按顺序使用第一个可用词源；不会自动优先选择逐字歌词", Label: "歌词来源",
			Items: items}))

	case settingsSources:
		all := a.musicSources()
		count := len(source.DefaultRegistry().EnabledSources())
		items := make([]scene.SettingsListItem, 0, len(all))
		for i, info := range all {
			id := string(info.ID)
			item := scene.SettingsListItem{Key: id, Label: info.DisplayName, Sub: "优先级 " + strconv.Itoa(i+1),
				On: info.on, Toggle: set("music-source:" + id), Drag: true}
			if streamOnly(info.ID) {
				item.Sub += " · 仅提供音轨"
			} else {
				item.ToggleDisabled = info.on && count == 1
				item.Open = scene.Action{Kind: scene.PressSetting, Target: scene.Target{Query: "source-config:" + id}}
				if info.Isolated {
					item.Sub += " · 独立音乐库"
				}
			}
			items = append(items, item)
		}
		sourceText := "优先使用歌曲所属音源，不可用时按列表顺序尝试。拖动调整优先级，启用即同意提取音轨。"
		if runtime.GOOS == "android" {
			sourceText += "在主页右滑可以切换音源。"
		}
		group("音乐源", block(scene.SettingsControl{Kind: scene.SettingsControlList, Key: "music-source",
			Text: sourceText, Label: "音乐源", Items: items}))
		group("私人音乐库", row("添加私人音乐库", "Navidrome · Subsonic / OpenSubsonic", settingButton("private-add", "添加")))
		if a.settings.PrivateCopy != "" {
			desc := "上传后不保留新下载的歌曲"
			if a.settings.PrivateCopy == "keep" {
				desc = "上传后保留本地副本"
			}
			group("私人库下载", row("本地副本", desc, settingButton("private-copy-reset", "恢复每次询问")))
		}

	case settingsLocal:
		group("扫描目录", a.localSettingRows()...)

	case settingsAccount:
		group("账号", a.accountSettingRows()...)

	case settingsCache:
		dest := s.DownloadDir
		if dest == "" {
			dest = "系统音乐目录"
		}
		group("歌曲下载", row("保存目录", dest, button("download-dir", "选择目录", false, false)), row("恢复默认目录", "更换目录只影响新任务，不移动已下载歌曲。", button("download-default", "恢复默认", false, s.DownloadDir == "")))
		labels := make([]string, len(cacheLimits))
		choice := 0
		for i, l := range cacheLimits {
			labels[i] = l.label
			if l.mb == s.CacheMB {
				choice = i
			}
		}
		group("缓存",
			row("歌曲缓存", "听过的歌曲保存在本机，再次播放无需等待，也不耗流量；"+a.cacheUsage(), selectOf("cache", "歌曲缓存", labels, choice, 150)),
			row("清除缓存", "只删除播放缓存，保留已下载歌曲", button("clear-cache", "清除", false, a.cacheUsed <= 0)),
		)

	case settingsNotch:
		mode := s.overlayMode()
		group("", row("显示模式", "", segment("overlay-mode", overlayNames, mode)))
		if mode == overlayOff {
			break
		}
		if mode == overlayMini {
			rows := []scene.SettingsBodyRow{row("播放时显示实时活动", "在屏幕顶部显示封面与音频波形，悬停展开播放控制", toggle("activity", s.NotchActivity, false))}
			if runtime.GOOS == "darwin" {
				rows = append(rows, row("在无刘海的屏幕上常驻显示", "关闭时，将鼠标移至屏幕顶部中央即可唤出", toggle("virtual", s.NotchVirtual, false)))
			}
			group("迷你播放器", rows...)
			break
		}
		group("歌词字幕",
			row("显示翻译", "播放页、灵动词岛和双排歌词共用此设置", toggle("lyrics-translation", s.LyricSubtitles.Translation, false)),
			row("显示音译", "与翻译二选一，全部关闭时只显示原文", toggle("lyrics-romanization", s.LyricSubtitles.Romanization, false)))
		if mode == overlayPair {
			group("双排歌词",
				row("锁定位置", "锁定后鼠标穿透；双击歌词区域可显示解锁按钮", toggle("pair-lock", s.Pair.Locked, false)),
				row("字号与配色", "调整字号、底色浓度及已唱、未唱和副行的颜色", button("pair-style", "自定义", false, false)),
				row("窗口位置", "将歌词恢复到主屏幕底部和初始大小", button("pair-reset", "重置位置", false, false)))
		}
		font := 0
		if s.IslandFont == "system" {
			font = 1
		}
		if s.IslandFont == "wenkai" {
			font = 2
		}
		parts := []scene.SettingsControl{segment("island-font", []string{"跟随全局", "系统字体", extendedIslandFont.name}, font)}
		switch a.islandFontAction() {
		case "取消":
			parts = append(parts, button("island-font-cancel", "取消", false, false))
		case "删除":
			parts = append(parts, button("island-font-delete", "删除", false, false))
		case "重试":
			parts = append(parts, button("island-font-retry", "重试", false, false))
		}
		group("字体", row("歌词字体", a.islandFontDesc(), scene.SettingsControl{Kind: scene.SettingsControlCluster, Children: parts}))

	case settingsPodcast:
		m := &a.captions.model
		var desc string
		switch {
		case m.downloading:
			desc = "正在下载 " + megabytes(m.done) + " / " + megabytes(m.total)
		case a.modelReady():
			desc = "Qwen3-ASR，已下载，占用 " + megabytes(speech.ModelSize())
		default:
			desc = "Qwen3-ASR，约 " + megabytes(speech.ModelSize()) + "，下载后才能生成字幕"
		}
		label := "下载"
		switch {
		case m.downloading:
			label = "取消"
		case a.modelReady():
			label = "删除"
		}
		group("播客",
			row("播客字幕", "播放节目时在本机转写语音，生成可滚动的字幕；转写时会多用一些电量", toggle("captions", s.Captions, !a.modelReady())),
			row("语音识别模型", desc, button("model", label, false, false)),
		)

	case settingsExperimental:
		group("播放",
			row("音量均衡", "预载下一首并按整首响度均衡音量，保留歌曲内部强弱；修改从下一首生效", toggle("normalize", s.Normalize, false)),
		)
		if mobile {
			break // The phone player has no analysis pane or smoke effects.
		}
		group("特效",
			row("专业模式", "显示歌曲分析、分轨与效果器链", toggle("pro-mode", s.ProMode, false)),
			row("进度条烟雾特效", "播放时进度条化作拖着烟雾的光点，随音乐起伏；会多用一些电量", toggle("smoke", s.Smoke, false)),
			row("烟雾背景", "播放页的背景化作封面色调的烟雾，缓缓升起，随低音起伏；仍在打磨，会多用一些电量", toggle("fog", s.Fog, false)),
		)
		// The stems live in professional mode, so their settings appear only
		// while it is on.
		if s.ProMode && a.stemsAvailable() {
			rows := []scene.SettingsBodyRow{
				row("分轨", "把歌曲拆成几条轨，播放时单独调音量；分轨页在专业模式的播放页里", toggle("stems", !s.StemsOff, false)),
			}
			// Without an NVIDIA driver there is no GPU path to choose, so
			// leave the switch out rather than showing a dead control.
			if a.stemsGPUReady() {
				rows = append(rows, row("GPU 加速（NVIDIA）",
					"用显卡分离，比 CPU 快，首次要另下 CUDA 运行时（约 2 GB）；需要 NVIDIA 显卡驱动，跑不起来会自动退回 CPU",
					toggle("stems-gpu", s.StemsGPU, false)))
			}
			group("分轨", rows...)
		}

	case settingsUpdates:
		desc := "每天检查一次是否有新版本"
		if t := lastUpdateCheck(); !t.IsZero() {
			desc += "；上次检查：" + commentTime(t, time.Now())
		}
		group("更新",
			// The alpha channel is the builds of main, released as
			// prereleases: turning it off leaves the app on its alpha until
			// a release newer than it comes.
			row("阿尔法更新渠道", "跟随 main 的构建，比正式版新但不保证稳定；关闭后会停留在当前阿尔法版，直到下一个正式版", toggle("update-alpha", s.AlphaUpdates, false)),
			row("自动检查更新", desc, toggle("update-checks", updateChecks(), false)),
			row("自动下载并安装", "在后台下载新版本，下次打开时生效", toggle("update-downloads", updateDownloads(), !updateChecks())),
			row("当前版本 "+mygo.App.Version(), "", button("check-updates", "检查更新", false, false)),
		)

	case settingsAbout:
		if mobile {
			s := &a.release
			// The version takes its own line: an alpha's runs to thirty
			// characters, and beside a control it squeezed the label of the
			// row into a column one character wide.
			desc := appVersion()
			ctl := scene.SettingsControl{Kind: scene.SettingsControlButton, Key: "phone-check-update", Text: "检查更新", Action: press("phone-check-update")}
			switch {
			case s.checking:
				ctl = scene.SettingsControl{Kind: scene.SettingsControlText, Text: "检查中…"}
			case s.err != "":
				desc += "\n" + s.err
			case s.checked && s.url == "":
				desc += "\n已是最新版本"
			}
			rows := []scene.SettingsBodyRow{
				row("自动检查更新", "打开应用时检查新版本，发现后提醒", toggle("phone-auto-check", a.settings.CheckUpdates, false)),
				// The desktop's updater has the same row: on a phone the check
				// reads the releases itself, and takes the highest version
				// among them.
				row("阿尔法更新渠道", "跟随 main 的构建，比正式版新但不保证稳定；关闭后会停留在当前阿尔法版，直到下一个正式版", toggle("phone-alpha", a.settings.AlphaUpdates, false)),
			}
			if s.url != "" {
				// What the check found gets a row of its own, so that the
				// button never has to share one with a version string.
				rows = append(rows, row("发现新版本", s.version, button("phone-download", "立即更新", true, false)))
			}
			rows = append(rows, row("当前版本", desc, ctl))
			group("关于", rows...)
			return d
		}
		group("关于",
			row("版本", mygo.App.Version(), scene.SettingsControl{}),
			row("MilkFrog Music", "网易云音乐客户端，桌面端与安卓端共用一份播放器与界面", scene.SettingsControl{}),
		)
	}
	return d
}
