package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

// A selection belongs to one visit to one collection. IDs, not indices, survive
// reordering while a download finishes or another song moves up the history.
type songSelection struct {
	route route
	ids   map[int64]bool
	list  ui.ListState
}

func (a *app) canSelectSongs() bool {
	switch a.route.page {
	case pagePlaylist:
		pid := routeLegacyID(a.route)
		if a.route.ref.Source.Private() {
			return a.editable(pid) != nil
		}
		return a.route.ref.Source == source.SourceNetEase && a.profile != nil && pid > 0 && (a.editable(pid) != nil || a.likedPlaylist() == pid)
	case pageLocal:
		return a.downloads != nil
	case pageRecent:
		return a.recent != nil
	}
	return false
}

func (a *app) selectionTracks() []catalogTrack {
	if a.route.page == pagePlaylist {
		if pl := a.playlists[a.route.ref]; pl != nil {
			return pl.Tracks
		}
		return nil
	}
	if a.route.page == pageLocal {
		return a.localTracks()
	}
	return a.libraryTracks(false)
}

func (a *app) beginSelection(t scene.Target) {
	if !a.canSelectSongs() || t.Page != phoneScenePage(a.route.page) || t.ID != routeLegacyID(a.route) {
		return
	}
	i := slices.IndexFunc(a.selectionTracks(), func(tr catalogTrack) bool { return tr.ID == t.Song && !isEpisode(&tr) })
	if i < 0 {
		return
	}
	key := t.Song
	if a.route.ref.Source.Private() {
		if t.Index >= 0 && t.Index < len(a.selectionTracks()) && a.selectionTracks()[t.Index].ID == t.Song {
			i = t.Index
		}
		key = int64(i + 1)
	}
	a.selection = &songSelection{route: a.route, ids: map[int64]bool{key: true}}
	a.selection.list.ScrollTo(i, ui.Center)
}

func selectedTracks(ts []catalogTrack, ids map[int64]bool) []catalogTrack {
	var selected []catalogTrack
	for _, t := range ts {
		if ids[t.ID] && !isEpisode(&t) {
			selected = append(selected, t)
		}
	}
	return selected
}

func (a *app) selectionPage(c *ui.Context) {
	s := a.selection
	ts := a.selectionTracks()
	selected := selectedTracks(ts, s.ids)
	private := s.route.ref.Source.Private()
	keyFor := func(i int) int64 {
		if private {
			return int64(i + 1)
		}
		return ts[i].ID
	}
	if private {
		selected = nil
		for i, tr := range ts {
			if s.ids[keyFor(i)] {
				selected = append(selected, tr)
			}
		}
	}
	p := a.palette(c)
	top, bottom := a.insets(c)
	inset := a.pageInset()
	if phone {
		inset = 12
	}
	// The actions stay visible when selecting songs far down a long list.
	ui.Column(c.Key("song-selection")).Grow(1).MinHeight(0).Padding(top+12, inset, bottom+8, inset).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "已选 %d 首", len(selected)).Bold().Grow(1)
			ui.Button(c, "退出多选").OnClick(func() { a.selection = nil })
		})
		ui.Row(c).Wrap().Gap(8).Children(func() {
			all := len(selected) > 0 && !slices.ContainsFunc(ts, func(t catalogTrack) bool { return !isEpisode(&t) && !s.ids[t.ID] })
			if private {
				all = len(selected) > 0 && len(selected) == len(ts)
			}
			label := "全选"
			if all {
				label = "取消全选"
			}
			ui.Button(c, label).OnClick(func() {
				clear(s.ids)
				if !all {
					for i, t := range ts {
						if !isEpisode(&t) {
							s.ids[keyFor(i)] = true
						}
					}
				}
			})
			if a.route.page != pageLocal {
				ui.Button(c, "下载").Disabled(len(selected) == 0).OnClick(func() { a.downloadSelected(selected) })
			}
			if private && a.private.id == s.route.ref.Source {
				ui.Button(c, "添加到歌单").Disabled(len(selected) == 0).Menu(func(m *ui.Menu) {
					for _, pl := range a.private.made {
						if pl.ID == routeLegacyID(s.route) || pl.Subscribed {
							continue
						}
						if m.Item(pl.Name).Chosen() && a.selection == s && a.route == s.route {
							dest := catalogRef(pl.ID)
							refs := make([]source.Ref, len(selected))
							for i, tr := range selected {
								refs[i] = tr.Ref
							}
							a.privateWrite(s.route.ref.Source, dest, func(ctx context.Context, c *subsonic.Client) error { return c.AddTracks(ctx, dest, refs) })
							a.selection = nil
						}
					}
				})
			}
			remove := "移出歌单"
			switch {
			case a.route.page == pageLocal:
				remove = "删除音频"
			case a.route.page == pageRecent:
				remove = "移除记录"
			case routeLegacyID(a.route) == a.likedPlaylist():
				remove = "取消喜欢"
			}
			ui.Button(c, remove).Disabled(len(selected) == 0).OnClick(func() { a.confirmSelected(s, selected, remove) })
		})
		ui.List(c.Key("selection-list"), &s.list, len(ts), func(i int) {
			tr := ts[i]
			key := keyFor(i)
			checked := s.ids[key]
			bg := ui.Transparent
			if checked {
				bg = p.Accent.Alpha(.1)
			}
			row := ui.ButtonBase(c.Key(key)).Label(tr.Name).Checked(checked).Height(54).PaddingX(10).Radius(10).Gap(12).AlignItems(ui.Center).Background(bg).Disabled(isEpisode(&tr))
			row.OnClick(func() {
				if s.ids[key] {
					delete(s.ids, key)
				} else {
					s.ids[key] = true
				}
			}).Children(func() {
				mark := ui.Box(c).Size(20, 20).Radius(5).Border(1, p.Muted).Center()
				if checked {
					mark.Background(p.Accent).Children(func() { ui.Icon(c, iconCheck).Size(14, 14).TextColor(p.OnAccent) })
				}
				a.cover(c, tr.Album.PicURL, 96, 38, 6)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, tr.Name).SingleLine()
					ui.Text(c, tr.ArtistNames()).SingleLine().FontSize(12).TextColor(p.Muted)
				})
			})
		}).Grow(1)
	})
}

func (a *app) downloadSelected(ts []catalogTrack) {
	if a.downloads == nil {
		a.toast = "下载目录不可用"
		return
	}
	n := 0
	for _, tr := range ts {
		if a.queueDownload(tr) == nil {
			n++
		}
	}
	a.toast = fmt.Sprintf("已加入下载队列 %d 首", n)
	if n < len(ts) {
		a.toast += fmt.Sprintf("，跳过 %d 首", len(ts)-n)
	}
	a.selection = nil
}

func (a *app) confirmSelected(s *songSelection, ts []catalogTrack, label string) {
	body := "仅改变当前歌单，不删除已下载的文件。"
	switch s.route.page {
	case pageLocal:
		body = "奶蛙下载的音频文件将被删除；扫描到的系统音乐仅移除记录，保留原文件。"
	case pageRecent:
		body = "仅移除本机播放记录，不影响播放队列。"
	}
	a.askLibrary(label, fmt.Sprintf("对选中的 %d 首歌曲执行「%s」？%s", len(ts), label, body), func() {
		if a.selection != s || a.route != s.route || !a.canSelectSongs() || len(ts) == 0 {
			return
		}
		a.selection = nil
		ids := make([]int64, len(ts))
		for i, t := range ts {
			ids[i] = t.ID
		}
		switch s.route.page {
		case pageRecent:
			a.recent.Remove(activeChannel(), ids)
			return
		case pageLocal:
			go func() {
				n := 0
				for _, id := range ids {
					if a.removeLibraryTrack(id, true) == nil {
						n++
					}
				}
				a.post(func() { a.reportRemoved(n, len(ids)) })
			}()
			return
		}
		if s.route.ref.Source.Private() {
			var idx []int
			for i := range a.selectionTracks() {
				if s.ids[int64(i+1)] {
					idx = append(idx, i)
				}
			}
			a.removePrivate(s.route.ref, a.playlists[s.route.ref], idx)
			return
		}
		pid := routeLegacyID(s.route)
		prof := a.profile
		if pid == a.likedPlaylist() {
			a.unlikeSelected(prof, pid, ids, 0, 0)
			return
		}
		go func() {
			err := removeFromPlaylist(pid, ids...)
			a.post(func() {
				if a.profile != prof {
					return
				}
				if err != nil {
					a.toast = "移出歌单失败：" + err.Error()
					return
				}
				a.playlistChanged(pid)
				a.reportRemoved(len(ids), len(ids))
			})
		}()
	})
}

// Like has no batch endpoint. Send one explicit unlike at a time rather than
// toggling cached hearts; don't issue more requests if the account changes.
func (a *app) unlikeSelected(prof *netease.Profile, pid int64, ids []int64, at, done int) {
	if a.profile != prof {
		return
	}
	for at < len(ids) && a.likePending(likeKey{id: ids[at]}) {
		at++
	}
	if at == len(ids) {
		if done > 0 {
			a.playlistChanged(pid)
		}
		a.reportRemoved(done, len(ids))
		return
	}
	id := ids[at]
	key := likeKey{id: id}
	a.likeBegin(key)
	go func() {
		err := likeSong(id, false)
		a.post(func() {
			a.likeEnd(key, err)
			if a.profile != prof {
				return
			}
			if err == nil {
				a.setLiked(id, false)
				done++
			}
			a.unlikeSelected(prof, pid, ids, at+1, done)
		})
	}()
}

func (a *app) reportRemoved(done, total int) {
	a.toast = fmt.Sprintf("已移除 %d 首", done)
	if total > done {
		a.toast += fmt.Sprintf("，%d 首未移除", total-done)
	}
}
