package app

import (
	"slices"
	"strconv"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/source/bilibili"
)

// settingButton presses a settings action, for the rows built outside the
// section switch.
func settingButton(key, text string) scene.SettingsControl {
	return scene.SettingsControl{Kind: scene.SettingsControlButton, Key: key, Text: text,
		Action: scene.Action{Kind: scene.PressSetting, Target: scene.Target{Query: key}}}
}

// Accounts are managed independently of the source being browsed.
func (a *app) accountSettingRows() []scene.SettingsBodyRow {
	signedIn := func(provider, name, avatar, logout string) scene.SettingsBodyRow {
		return scene.SettingsBodyRow{Block: true, Control: scene.SettingsControl{Key: logout, Kind: scene.SettingsControlAccount, Account: &scene.SettingsAccount{
			Name: name, Sub: "已登录" + provider, Avatar: avatar, Logout: scene.Action{Kind: scene.PressSetting, Target: scene.Target{Query: logout}},
		}}}
	}
	net := scene.SettingsBodyRow{Label: "网易云音乐", Desc: "未登录", Control: settingButton("login", "扫码登录")}
	if p := a.profile; p != nil {
		net = signedIn("网易云音乐", p.Nickname, p.AvatarURL, "logout")
	} else if a.netExpired {
		net.Desc, net.Control = "登录已失效", settingButton("login", "重新登录")
	} else if a.restoringNetAccount {
		net.Desc, net.Control = "正在读取账号", scene.SettingsControl{}
	}
	qq := scene.SettingsBodyRow{Label: "QQ 音乐", Desc: "未登录", Control: settingButton("qq-login", "扫码登录")}
	switch {
	case a.qqAccountErr != "":
		qq.Desc, qq.Control = a.qqAccountErr, settingButton("qq-login", "重新登录")
	case a.qqUser != nil:
		qq = signedIn("QQ 音乐", a.qqUser.Name, a.qqUser.AvatarURL, "qq-logout")
	case a.qqAccountLoading:
		qq.Desc, qq.Control = "正在读取账号", scene.SettingsControl{}
	}
	b := scene.SettingsBodyRow{Label: "哔哩哔哩", Desc: "未登录", Control: settingButton("bili-login", "扫码登录")}
	switch {
	case a.bili.loading:
		b.Desc, b.Control = "正在读取账号", scene.SettingsControl{}
	case bilibili.Default.Expired() || a.bili.failed:
		b.Desc, b.Control = "登录状态不可用", settingButton("bili-login", "重新登录")
	case a.bili.user != nil:
		b = signedIn("哔哩哔哩", a.bili.user.Name, a.bili.user.AvatarURL, "bili-logout")
	}
	rows := []scene.SettingsBodyRow{net, qq, b}
	for _, cfg := range a.settings.Private {
		desc := cfg.Server + " · " + cfg.Username
		if status := a.privateStatus[cfg.ID]; status != "" {
			desc += " · " + status
		}
		rows = append(rows, scene.SettingsBodyRow{Label: cfg.Name, Desc: desc, Control: settingButton("source-config:"+string(cfg.ID), "管理")})
	}
	return rows
}

// localSettingRows are the folders the local source scans, under its own
// settings.
func (a *app) localSettingRows() []scene.SettingsBodyRow {
	var rows []scene.SettingsBodyRow
	if root := musicRoot(); root != "" {
		label := "系统音乐目录"
		if a.settings.MusicDefaultName != "" {
			label = a.settings.MusicDefaultName
		}
		rows = append(rows, scene.SettingsBodyRow{Label: label, Desc: root, Short: true,
			Control: scene.SettingsControl{Kind: scene.SettingsControlCluster, Children: []scene.SettingsControl{
				settingSwitch("music-default", !a.settings.MusicDefaultOff),
				settingButton("music-dir-rename:-1", "重命名"),
			}}})
	} else {
		// A phone reads the media library, which is always there.
		rows = append(rows, scene.SettingsBodyRow{Label: "系统媒体库", Desc: "设备的音乐库，始终收录", Short: true,
			Control: scene.SettingsControl{Kind: scene.SettingsControlText, Text: "始终收录"}})
	}
	for i, dir := range a.settings.MusicDirs {
		on := !slices.Contains(a.settings.MusicOff, dir.Path)
		rows = append(rows, scene.SettingsBodyRow{Label: dir.Display(), Desc: dir.Path, Short: true,
			Control: scene.SettingsControl{Kind: scene.SettingsControlCluster, Children: []scene.SettingsControl{
				settingSwitch("music-dir-on:"+strconv.Itoa(i), on),
				settingButton("music-dir-rename:"+strconv.Itoa(i), "重命名"),
				settingButton("music-dir-remove:"+strconv.Itoa(i), "移除"),
			}}})
	}
	return append(rows, scene.SettingsBodyRow{Label: "添加目录", Desc: "递归扫描其中的音频，可添加多个。",
		Control: settingButton("music-dir-add", "添加目录")})
}

// settingSwitch is a row's switch, sending what it turns to.
func settingSwitch(key string, on bool) scene.SettingsControl {
	return scene.SettingsControl{Kind: scene.SettingsControlSwitch, Key: key, On: on,
		Action: scene.Action{Kind: scene.SetSetting, Target: scene.Target{Query: key}}}
}
