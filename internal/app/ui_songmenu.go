package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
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
	if tr.ProgramID != 0 {
		items = append(items,
			scene.MenuItem{Label: "复制节目名", Action: copyAction(tr.Name)},
			scene.MenuItem{Label: "复制链接", Action: copyAction(tr.URL())},
			scene.MenuItem{Separator: true},
			scene.MenuItem{Label: "查看播客", Action: scene.Action{
				Kind: scene.Open, Target: scene.Target{Page: scene.PagePodcast, ID: tr.PodcastID},
			}},
		)
		return scene.Menu{Items: items}
	}
	items = append(items,
		scene.MenuItem{Label: "复制歌名", Action: copyAction(tr.Name)},
		scene.MenuItem{Label: "复制歌名和歌手", Action: copyAction(tr.Name + " - " + tr.ArtistNames())},
		scene.MenuItem{Separator: true},
		scene.MenuItem{Label: "复制链接", Action: copyAction(tr.URL())},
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
	if a.profile == nil {
		return nil
	}
	sub := []scene.MenuItem{{Label: "新建歌单…", Action: scene.Action{
		Kind: scene.NewPlaylist, Target: scene.Target{Song: tr.ID},
	}}}
	var to []*netease.Playlist
	for i := range a.mine {
		if pl := &a.mine[i]; pl.SpecialType != 5 && pl.ID != pid {
			to = append(to, pl)
		}
	}
	if len(to) > 0 {
		sub = append(sub, scene.MenuItem{Separator: true})
	}
	for _, pl := range to {
		sub = append(sub, scene.MenuItem{Label: pl.Name, Action: scene.Action{
			Kind: scene.AddToPlaylist, Target: scene.Target{ID: pl.ID, Song: tr.ID},
		}})
	}
	items := []scene.MenuItem{
		{Separator: true},
		{Label: "添加到歌单", Submenu: sub},
	}
	if a.editable(pid) != nil {
		items = append(items, scene.MenuItem{Label: "从歌单中移除", Action: scene.Action{
			Kind: scene.RemoveFromPlaylist, Target: scene.Target{ID: pid, Song: tr.ID},
		}})
	}
	return items
}
