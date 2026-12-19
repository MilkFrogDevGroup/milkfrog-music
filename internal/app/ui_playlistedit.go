package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

// The listener's own playlists: making them, renaming them, deleting them,
// and adding songs to them or taking songs out.

// These edit playlists with NetEase; tests replace them.
var (
	createPlaylist     = netease.CreatePlaylist
	renamePlaylist     = netease.RenamePlaylist
	addToPlaylist      = netease.AddToPlaylist
	removeFromPlaylist = netease.RemoveFromPlaylist
	deletePlaylist     = netease.DeletePlaylist
	savePlaylist       = netease.SubscribePlaylist
)

// nameDialog asks for a playlist's name: a new one's, or one's new name.
type nameDialog struct {
	privateID   source.SourceID
	description string
	open        bool
	name        string
	rename      int64          // the playlist renamed, or 0 to make one
	add         *netease.Track // the song to add to the playlist made, if any
	busy        bool           // NetEase is making the playlist
}

// deleteDialog asks whether to delete one of the listener's playlists.
type deleteDialog struct {
	open bool
	id   int64
	name string
}

// editable returns the listener's playlist id if they may edit its songs
// and name, or nil: the liked songs' are their hearts'.
func (a *app) editable(id int64) *netease.Playlist {
	if id >= 1<<61 {
		ref := catalogRef(id)
		if !ref.Source.Private() {
			return nil
		}
		if pl := a.playlists[ref]; pl != nil && !pl.Subscribed {
			return pl
		}
		for i := range a.private.made {
			if a.private.made[i].ID == id {
				return &a.private.made[i]
			}
		}
		return nil
	}
	if !neteaseAccountShown() || a.viewRef(id).Source != source.SourceNetEase {
		return nil
	}
	for i := range a.mine {
		if a.mine[i].ID == id && a.mine[i].SpecialType != 5 {
			return &a.mine[i]
		}
	}
	return nil
}

// isSaved reports whether the listener saved playlist pl, as its page or
// the sidebar says.
func (a *app) isSaved(pl *netease.Playlist) bool {
	if a.viewRef(pl.ID).Source != source.SourceNetEase {
		return false
	}
	return pl.Subscribed || slices.ContainsFunc(a.saved, func(s netease.Playlist) bool { return s.ID == pl.ID })
}

// savable reports whether the listener may save playlist pl: anyone's but
// their own. Signed out, saving asks them to sign in.
func (a *app) savable(pl *netease.Playlist) bool {
	return a.viewRef(pl.ID).Source == source.SourceNetEase && neteaseAccountShown() && (a.profile == nil || pl.Creator.UserID != a.profile.UserID)
}

// toggleSaved saves playlist pl for the listener, or unsaves it, at once
// in the app and then with NetEase, going back if NetEase refuses. Signed
// out, it asks the listener to sign in.
func (a *app) toggleSaved(pl netease.Playlist) {
	if a.viewRef(pl.ID).Source != source.SourceNetEase || !neteaseAccountShown() {
		return
	}
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	id := pl.ID
	if a.savingPl[id] {
		return
	}
	if a.savingPl == nil {
		a.savingPl = map[int64]bool{}
	}
	a.savingPl[id] = true
	save := !a.isSaved(&pl)
	at := a.setSaved(pl, save, 0)
	uid := a.profile.UserID
	go func() {
		err := savePlaylist(id, save)
		a.post(func() {
			delete(a.savingPl, id)
			switch {
			case a.profile == nil || a.profile.UserID != uid:
				// Signed out or in as someone else meanwhile.
			case err != nil:
				a.setSaved(pl, !save, max(at, 0))
				a.toast = "操作失败，请稍后再试"
			case save:
				a.toast = "已收藏"
			default:
				a.toast = "已取消收藏"
			}
		})
	}()
}

// setSaved marks playlist pl saved or not, on its page and in the sidebar,
// where a saved one goes at index at, and returns where it was there, or
// -1.
func (a *app) setSaved(pl netease.Playlist, save bool, at int) int {
	if loaded := a.playlists[netPlaylistRef(pl.ID)]; loaded != nil {
		loaded.Subscribed = save
	}
	// A new slice, not shifting the one the sidebar may be listing.
	saved := slices.Clone(a.saved)
	was := slices.IndexFunc(saved, func(s netease.Playlist) bool { return s.ID == pl.ID })
	if was >= 0 {
		saved = slices.Delete(saved, was, was+1)
	}
	if save {
		pl.Subscribed = true
		pl.Tracks, pl.TrackIDs = nil, nil
		saved = slices.Insert(saved, min(at, len(saved)), pl)
	}
	a.saved = saved
	return was
}

// loadMine loads the playlists the listener uid made and saved.
func (a *app) loadMine(uid int64) {
	go func() {
		made, saved, err := netease.UserPlaylists(uid)
		a.post(func() {
			if err == nil && a.profile != nil && a.profile.UserID == uid {
				a.mine, a.saved = made, saved
			}
		})
	}()
}

// playlistChanged forgets what was loaded of playlist id, which NetEase
// changed: loaded anew if shown, and the sidebar's covers with it.
func (a *app) playlistChanged(id int64) {
	a.invalidatePlaylist(netPlaylistRef(id))
	if a.profile != nil {
		a.loadMine(a.profile.UserID)
	}
}

// newPlaylist asks for the name of a playlist to make, then adds tr to it
// if set. Signed out, it asks the listener to sign in.
func (a *app) newPlaylist(tr *netease.Track) {
	id := source.DefaultRegistry().ActiveID()
	if tr != nil {
		id = playlistDestination(tr)
		if id == "" {
			return
		}
	}
	if id.Private() {
		a.naming = nameDialog{open: true, add: tr, privateID: id}
		return
	}
	if id != source.SourceNetEase && id != "" {
		return
	}
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	a.naming = nameDialog{open: true, add: tr}
}

// startRename asks for a new name for the listener's playlist pl.
func (a *app) startRename(pl *netease.Playlist) {
	a.naming = nameDialog{open: true, name: pl.Name, rename: pl.ID, privateID: catalogRef(pl.ID).Source, description: pl.Description}
}

// submitName makes the playlist named, or renames one: at once in the app,
// as NetEase may refuse, when renaming.
func (a *app) submitName() {
	d := &a.naming
	name := strings.TrimSpace(d.name)
	if name == "" || d.busy {
		return
	}
	if d.privateID.Private() {
		d.open = false
		ref := catalogRef(d.rename)
		if d.rename == 0 {
			ref = source.Ref{}
		}
		desc, add := d.description, d.add
		a.privateWrite(d.privateID, ref, func(ctx context.Context, c *subsonic.Client) error {
			if ref.ID != "" {
				return c.Edit(ctx, ref, name, desc)
			}
			pl, e := c.CreatePlaylist(ctx, source.CreatePlaylistRequest{Title: name})
			if e != nil {
				return e
			}
			if desc != "" {
				if e = c.Edit(ctx, pl.Ref, name, desc); e != nil {
					return e
				}
			}
			if add != nil {
				return c.AddTracks(ctx, pl.Ref, []source.Ref{add.Ref})
			}
			return nil
		})
		return
	}
	if d.rename != 0 {
		id := d.rename
		d.open = false
		pl := a.editable(id)
		if pl == nil || pl.Name == name {
			return
		}
		old := pl.Name
		a.setPlaylistName(id, name)
		go func() {
			err := renamePlaylist(id, name)
			a.post(func() {
				if err != nil {
					a.setPlaylistName(id, old)
					a.toast = "重命名失败，请稍后再试"
				}
			})
		}()
		return
	}
	d.busy = true
	gen, profile := a.catalogGen, a.profile
	add := d.add
	go func() {
		pl, err := createPlaylist(name)
		a.post(func() {
			if gen != a.catalogGen || profile != a.profile {
				return
			}
			a.naming.busy = false
			if err != nil {
				a.toast = "创建歌单失败，请稍后再试"
				return
			}
			a.naming.open = false
			// Under the liked songs, as NetEase lists the newest.
			at := 0
			if len(a.mine) > 0 && a.mine[0].SpecialType == 5 {
				at = 1
			}
			a.mine = slices.Insert(a.mine, at, *pl)
			pl.Tracks = nil
			a.playlists[netPlaylistRef(pl.ID)] = pl
			a.open(route{page: pagePlaylist, ref: netPlaylistRef(pl.ID)})
			if add != nil {
				a.addTo(pl.ID, add, "")
			}
		})
	}()
}

// confirmDelete asks whether to delete the listener's playlist pl.
func (a *app) confirmDelete(pl *netease.Playlist) {
	a.deleting = deleteDialog{open: true, id: pl.ID, name: pl.Name}
}

// deleteChosen deletes the playlist the dialog asked about: at once from
// the sidebar, leaving its page, and then with NetEase, which may refuse:
// it comes back then.
func (a *app) deleteChosen() {
	id := a.deleting.id
	a.deleting.open = false
	if ref := catalogRef(id); ref.Source.Private() {
		if a.editable(id) == nil {
			return
		}
		a.privateWrite(ref.Source, source.Ref{}, func(ctx context.Context, c *subsonic.Client) error {
			if e := c.DeletePlaylist(ctx, ref); e != nil {
				return e
			}
			a.post(func() {
				delete(a.playlists, ref)
				a.nav().forget(a, func(r route) bool { return r.page == pagePlaylist && r.ref == ref })
			})
			return nil
		})
		return
	}
	if !neteaseAccountShown() {
		return
	}
	i := slices.IndexFunc(a.mine, func(pl netease.Playlist) bool { return pl.ID == id })
	if i < 0 || a.mine[i].SpecialType == 5 {
		return
	}
	pl := a.mine[i]
	a.mine = slices.Delete(slices.Clone(a.mine), i, i+1)
	// Leave no way back to its page, and leave it for the page before.
	gone := func(r route) bool { return r.page == pagePlaylist && r.ref == netPlaylistRef(id) }
	a.nav().forget(a, gone)
	go func() {
		err := deletePlaylist(id)
		a.post(func() {
			if err != nil {
				a.mine = slices.Insert(a.mine, min(i, len(a.mine)), pl)
				a.toast = "删除失败，请稍后再试"
				return
			}
			delete(a.playlists, netPlaylistRef(id))
			a.toast = "已删除歌单"
		})
	}()
}

func (a *app) setPlaylistName(id int64, name string) {
	if pl := a.editable(id); pl != nil {
		pl.Name = name
	}
	if pl := a.playlists[netPlaylistRef(id)]; pl != nil {
		pl.Name = name
	}
}

// addTo adds tr to the listener's playlist pid; a toast says how it went.
func (a *app) addTo(pid int64, tr *netease.Track, qqOwner string) {
	// Never reinterpret a stale menu's playlist ID under another account.
	dest := playlistDestination(tr)
	if dest == source.SourceQQMusic {
		if qqOwner != "" && a.qqUser != nil && a.qqUser.Ref.ID == qqOwner {
			a.addToQQ(pid, tr, false)
		}
		return
	}
	if qqOwner != "" || !dest.Private() && dest != source.SourceNetEase {
		return
	}
	if dest.Private() {
		ref := catalogRef(pid)
		if !ref.Source.Private() || ref.Source != tr.Ref.Source {
			return
		}
		track := tr.Ref
		a.privateWrite(ref.Source, ref, func(ctx context.Context, c *subsonic.Client) error { return c.AddTracks(ctx, ref, []source.Ref{track}) })
		return
	}
	if pid >= 1<<61 {
		return
	}
	if needsNetRecording(tr) {
		a.withNetRecording(tr, false, func(id int64) {
			if slices.ContainsFunc(a.mine, func(p catalogPlaylist) bool { return p.ID == pid && p.SpecialType != 5 }) {
				a.addNetRecording(pid, id)
			}
		})
		return
	}
	a.addNetRecording(pid, tr.CatalogID())
}

func (a *app) addNetRecording(pid, id int64) {
	if id <= 0 {
		a.toast = "未匹配到网易云歌曲"
		return
	}
	go func() {
		err := addToPlaylist(pid, id)
		a.post(func() {
			switch {
			case errors.Is(err, netease.ErrInPlaylist):
				a.toast = "歌曲已在歌单中"
			case err != nil:
				a.toast = "添加失败，请稍后再试"
			default:
				a.toast = "已添加到歌单"
				a.playlistChanged(pid)
			}
		})
	}()
}

// removeFrom takes tr out of the listener's playlist pid, at once in the
// app and then with NetEase, which may refuse: the song comes back then.
func (a *app) removeFrom(pid int64, tr *netease.Track) {
	if playlistSource(tr) != source.SourceNetEase || a.editable(pid) == nil {
		return
	}
	id := tr.ID
	pl := a.playlists[netPlaylistRef(pid)]
	var before []netease.Track
	if pl != nil {
		// A new list: the player may be playing the old one.
		before = pl.Tracks
		pl.Tracks = slices.DeleteFunc(slices.Clone(before), func(t netease.Track) bool { return t.ID == id })
	}
	go func() {
		err := removeFromPlaylist(pid, id)
		a.post(func() {
			if err != nil {
				if pl != nil && a.playlists[netPlaylistRef(pid)] == pl {
					pl.Tracks = before
				}
				a.toast = "移除失败，请稍后再试"
				return
			}
			// The songs listed are right: only the sidebar's covers may
			// have changed.
			if a.profile != nil {
				a.loadMine(a.profile.UserID)
			}
		})
	}()
}

// playlistNameDialog asks for the name of a playlist to make, or a new
// name for one.
func (a *app) playlistNameDialog(c *ui.Context) {
	p := a.palette(c)
	d := &a.naming
	a.styleOf().Dialog(a.env(c), skin.Dialog{
		Key: "playlist-name", Open: &d.open, Label: "歌单", Width: 360, Radius: 18, Gap: 16,
		Padding: skin.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24},
		Content: func(c *ui.Context) {
			title, action := "新建歌单", "创建"
			if d.rename != 0 {
				title, action = "重命名歌单", "保存"
			}
			if d.busy {
				action = "正在创建…"
			}
			ui.Text(c, title).FontSize(17).FontWeight(700)
			in := ui.TextInput(c.Key("name"), &d.name).Placeholder("歌单名称").Label("歌单名称").FontSize(14).AutoFocus()
			if d.privateID.Private() {
				ui.TextInput(c.Key("description"), &d.description).Label("描述").Placeholder("歌单描述（可选）")
			}
			if in.Submitted() {
				a.submitName()
			}
			ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
				if pillButton(c.Key("cancel"), nil, "取消", p.Hover.Over(p.BG), p.Text).Clicked() {
					d.open = false
				}
				ok := pillButton(c.Key("ok"), nil, action, p.Accent, p.OnAccent)
				if strings.TrimSpace(d.name) == "" {
					ok.Disabled(true).Opacity(0.5)
				}
				if ok.Clicked() {
					a.submitName()
				}
			})
		},
	})
}

// deletePlaylistDialog asks whether to delete a playlist, which can't be
// undone.
func (a *app) deletePlaylistDialog(c *ui.Context) {
	p := a.palette(c)
	d := &a.deleting
	a.styleOf().Dialog(a.env(c), skin.Dialog{
		Key: "playlist-delete", Open: &d.open, Label: "删除歌单", Width: 360, Radius: 18, Gap: 8,
		Padding: skin.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24},
		Content: func(c *ui.Context) {
			ui.Text(c, "删除歌单").FontSize(17).FontWeight(700)
			ui.Text(c, "确定删除歌单“"+d.name+"”吗？删除后无法恢复。").FontSize(13).TextColor(p.Muted).LineHeight(1.45)
			ui.Row(c).Gap(10).Justify(ui.End).Margin(8, 0, 0, 0).Children(func() {
				if pillButton(c.Key("cancel"), nil, "取消", p.Hover.Over(p.BG), p.Text).Clicked() {
					d.open = false
				}
				if pillButton(c.Key("ok"), nil, "删除", p.Accent, p.OnAccent).Clicked() {
					a.deleteChosen()
				}
			})
		},
	})
}
