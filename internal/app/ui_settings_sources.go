package app

import (
	"slices"
	"strconv"

	"milkfrog-music/internal/scene"
)

// settingButton presses a settings action, for the rows built outside the
// section switch.
func settingButton(key, text string) scene.SettingsControl {
	return scene.SettingsControl{Kind: scene.SettingsControlButton, Key: key, Text: text,
		Action: scene.Action{Kind: scene.PressSetting, Target: scene.Target{Query: key}}}
}

// accountSettingRows is the NetEase account, under its source's settings.
func (a *app) accountSettingRows() []scene.SettingsBodyRow {
	if a.profile == nil {
		login := settingButton("login", "扫码登录")
		login.Primary = true
		return []scene.SettingsBodyRow{{Label: "网易云账号", Desc: "登录后，每日推荐与歌单将根据你的口味生成", Control: login}}
	}
	prof := a.profile
	return []scene.SettingsBodyRow{{Block: true, Control: scene.SettingsControl{Kind: scene.SettingsControlAccount, Account: &scene.SettingsAccount{
		Name: prof.Nickname, Sub: "已登录网易云音乐", Avatar: prof.AvatarURL,
		Logout: scene.Action{Kind: scene.PressSetting, Target: scene.Target{Query: "logout"}},
	}}}}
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
