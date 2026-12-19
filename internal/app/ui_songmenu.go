package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// songMenu is three dots that open the menu of tr.
func (a *app) songMenu(c *ui.Context, tr *netease.Track, size float32, color ui.Color) ui.Element {
	b := iconButton(c, iconMore, size, color, "更多")
	b.Menu(a.songItems(tr, 0))
	return b
}

// songItems builds the menu of what can be done with tr, for the parts of
// the app that still fill a menu themselves.
func (a *app) songItems(tr *netease.Track, pid int64) func(m *ui.Menu) {
	d := a.songSceneMenu(tr, pid)
	return func(m *ui.Menu) {
		a.styleOf().Menu(&skin.Env{Do: a.do}, m, d)
	}
}

// Row-only actions belong to this collection, never the player's or queue's menu.
func (a *app) collectionMenu(tr *netease.Track, pid int64) scene.Menu {
	menu := a.songSceneMenu(tr, pid)
	index := 0
	if tr.Ref.Source.Private() && pid >= 1<<61 {
		if pl := a.editable(pid); pl != nil {
			for i := range pl.Tracks {
				if &pl.Tracks[i] == tr {
					index = i
					menu.Items = append(menu.Items, scene.MenuItem{Label: "从歌单中移除", Action: scene.Action{Kind: scene.RemoveFromPlaylist, Target: scene.Target{ID: pid, Song: tr.ID, Index: i}}})
					break
				}
			}
		}
	}
	if !isEpisode(tr) && a.canSelectSongs() {
		menu.Items = append([]scene.MenuItem{{Label: "多选", Action: scene.Action{Kind: scene.SelectSongs, Target: scene.Target{Page: phoneScenePage(a.route.page), ID: pid, Song: tr.ID, Index: index}}}}, menu.Items...)
	}
	return menu
}

func (a *app) collectionItems(tr *netease.Track, pid int64) func(*ui.Menu) {
	menu := a.collectionMenu(tr, pid)
	return func(m *ui.Menu) { a.styleOf().Menu(&skin.Env{Do: a.do}, m, menu) }
}

// songSceneMenu describes what can be done with tr, behind its dots or a
// right click on its row: copying its title, its title with its artists, or
// the link to its page, opening its artists' or album's, and, signed in,
// adding it to a playlist or taking it out of pid, the playlist it is listed
// in, if set.
func (a *app) songSceneMenu(tr *netease.Track, pid int64) scene.Menu {
	var items []scene.MenuItem
	items = append(items, scene.MenuItem{
		Label:    "下一首播放",
		Disabled: !a.canPlay(tr),
		Action:   scene.Action{Kind: scene.PlayNext, Target: scene.Target{ID: tr.ID}},
	})
	items = append(items, scene.MenuItem{Separator: true})
	if tr.Ref.Source == source.SourceBilibili {
		items = append(items, scene.MenuItem{Label: "复制视频名", Action: copyAction(tr.Name)})
		return scene.Menu{Items: append(items, a.playlistItems(tr, pid)...)}
	}
	if isEpisode(tr) {
		items = append(items,
			scene.MenuItem{Label: "复制节目名", Action: copyAction(tr.Name)},
			scene.MenuItem{Label: "复制链接", Disabled: tr.URL() == "", Action: copyAction(tr.URL())},
			scene.MenuItem{Separator: true},
			scene.MenuItem{Label: "查看播客", Action: scene.Action{
				Kind: scene.Open, Target: scene.Target{Page: scene.PagePodcast, ID: podcastIDOf(tr)},
			}},
		)
		return scene.Menu{Items: items}
	}
	if act := a.privateDownloadAction(scene.Target{ID: tr.ID}, tr.Ref.Source.Private()); act.Valid() {
		items = append(items, scene.MenuItem{Label: privateDownloadLabel, Action: act})
	}
	if tr.ID > 0 {
		items = append(items, scene.MenuItem{Label: "下载", Action: scene.Action{Kind: scene.DownloadSong, Target: scene.Target{ID: tr.ID}}, Disabled: a.downloads != nil && a.downloads.Has(tr.ID)})
	}
	if a.route.page == pageLocal && tr.ID < 0 {
		items = append(items, scene.MenuItem{Label: "从本地列表移除…", Action: scene.Action{Kind: scene.ForgetAudio, Target: scene.Target{ID: tr.ID}}})
	} else if a.route.page == pageLocal {
		items = append(items, scene.MenuItem{Label: "删除音频文件…", Action: scene.Action{Kind: scene.DeleteAudio, Target: scene.Target{ID: tr.ID}}})
		if a.downloads != nil && !a.downloads.Has(tr.ID) {
			items = append(items, scene.MenuItem{Label: "重新授权目录", Action: scene.Action{Kind: scene.PickDirectory}}, scene.MenuItem{Label: "仅移除失效记录…", Action: scene.Action{Kind: scene.ForgetAudio, Target: scene.Target{ID: tr.ID}}})
		}
	}
	items = append(items,
		scene.MenuItem{Label: "复制歌名", Action: copyAction(tr.Name)},
		scene.MenuItem{Label: "复制歌名和歌手", Action: copyAction(tr.Name + " - " + tr.ArtistNames())},
		scene.MenuItem{Separator: true},
		scene.MenuItem{Label: "复制链接", Disabled: tr.URL() == "", Action: copyAction(tr.URL())},
	)
	// Its artists' and album's pages, those NetEase has.
	linked := tr.Album.ID != 0
	for _, ar := range tr.Artists {
		linked = linked || ar.ID != 0
	}
	if linked {
		items = append(items, scene.MenuItem{Separator: true})
	}
	for _, ar := range tr.Artists {
		if ar.ID != 0 {
			items = append(items, scene.MenuItem{Label: "查看歌手：" + ar.Name, Action: scene.Action{
				Kind: scene.Open, Target: scene.Target{Page: scene.PageArtist, ID: ar.ID},
			}})
		}
	}
	if tr.Album.ID != 0 {
		items = append(items, scene.MenuItem{Label: "查看专辑：" + tr.Album.Name, Action: scene.Action{
			Kind: scene.Open, Target: scene.Target{Page: scene.PageAlbum, ID: tr.Album.ID},
		}})
	}
	return scene.Menu{Items: append(items, a.playlistItems(tr, pid)...)}
}

// copyAction puts text on the clipboard.
func copyAction(text string) scene.Action {
	return scene.Action{Kind: scene.CopyText, Target: scene.Target{Query: text}}
}

// playlistItems are the items of a song's menu that put it in the listener's
// playlists, or take it out of pid, the one it is listed in, if set.
func (a *app) playlistItems(tr *netease.Track, pid int64) []scene.MenuItem {
	id := playlistDestination(tr)
	var sub []scene.MenuItem
	var owner string
	switch {
	case id == source.SourceQQMusic:
		switch {
		case a.qqAccountLoading && len(a.qqMine) == 0:
			sub = append(sub, scene.MenuItem{Label: "正在加载 QQ 音乐歌单…", Disabled: true})
		case a.qqAccountErr != "":
			sub = append(sub, scene.MenuItem{Label: "重新加载 QQ 音乐歌单", Action: scene.Action{Kind: scene.PressSetting, Target: scene.Target{Query: "qq-reload"}}})
		case a.qqUser == nil:
			sub = append(sub, scene.MenuItem{Label: "登录 QQ 音乐", Action: scene.Action{Kind: scene.PressSetting, Target: scene.Target{Query: "qq-login"}}})
		default:
			owner = a.qqUser.Ref.ID
		}
	case id.Private() && id == a.private.id, id == source.SourceNetEase && a.profile != nil && (tr.CatalogID() > 0 || needsNetRecording(tr)) && neteaseAccountShown():
		sub = append(sub, scene.MenuItem{Label: "新建歌单…", Action: scene.Action{Kind: scene.NewPlaylist, Target: scene.Target{Song: tr.ID}}})
	default:
		return nil
	}
	to := a.playlistTargets(tr, pid)
	if len(to) > 0 && len(sub) > 0 {
		sub = append(sub, scene.MenuItem{Separator: true})
	}
	for _, pl := range to {
		sub = append(sub, scene.MenuItem{Label: pl.Name, Action: scene.Action{Kind: scene.AddToPlaylist, Target: scene.Target{ID: pl.ID, Song: tr.ID, Query: owner}}})
	}
	if len(sub) == 0 {
		sub = append(sub, scene.MenuItem{Label: "暂无可添加的 QQ 音乐歌单", Disabled: true})
	}
	items := []scene.MenuItem{
		{Separator: true},
		{Label: "添加到歌单", Submenu: sub},
	}
	if id == source.SourceNetEase && playlistSource(tr) == id && a.editable(pid) != nil {
		items = append(items, scene.MenuItem{Label: "从歌单中移除", Action: scene.Action{
			Kind: scene.RemoveFromPlaylist, Target: scene.Target{ID: pid, Song: tr.ID},
		}})
	}
	return items
}
