package app

import (
	"context"
	"fmt"
	"os"
	"slices"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/library"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

const privateDownloadLabel = "下载到私人音乐库"

type transferPrompt struct {
	open, remember bool
	tracks         []catalogTrack
	targets        []source.SourceInfo
	selected       source.SourceInfo
}

func (a *app) privateDownloadAction(t scene.Target, skip bool) scene.Action {
	if !skip && len(a.settings.Private) > 0 && slices.ContainsFunc(source.DefaultRegistry().EnabledSources(), func(i source.SourceInfo) bool { return i.ID.Private() }) {
		return scene.Action{Kind: scene.DownloadPrivate, Target: t}
	}
	return scene.Action{}
}

func (a *app) startPrivateDownload(t scene.Target) {
	var tracks []catalogTrack
	switch t.Page {
	case scene.PagePlaylist:
		if pl := a.playlists[a.viewRef(t.ID)]; pl != nil {
			tracks = pl.Tracks
		}
	case scene.PageAlbum:
		if al := a.albums[a.viewRef(t.ID)]; al != nil && al.album != nil {
			tracks = al.album.Songs
		}
	default:
		if tr, ok := a.trackByID(t.ID); ok {
			tracks = []catalogTrack{tr}
		}
	}
	d := &transferPrompt{open: true}
	seen := map[int64]bool{}
	for _, tr := range tracks {
		if !tr.Ref.Source.Private() && !seen[tr.ID] && !isEpisode(&tr) && tr.ID != 0 {
			seen[tr.ID] = true
			d.tracks = append(d.tracks, tr)
		}
	}
	for _, i := range source.DefaultRegistry().EnabledSources() {
		if i.ID.Private() {
			d.targets = append(d.targets, i)
		}
	}
	if len(d.targets) == 0 || len(d.tracks) == 0 {
		a.toast = "没有可上传的歌曲或可用的私人音乐库"
		return
	}
	a.privateTransfer = d
	if len(d.targets) == 1 {
		a.selectTransfer(d, d.targets[0])
	}
}

func (a *app) selectTransfer(d *transferPrompt, i source.SourceInfo) {
	d.selected = i
	if a.settings.PrivateCopy == "keep" || a.settings.PrivateCopy == "temporary" {
		a.confirmTransfer(d, a.settings.PrivateCopy == "keep")
	}
}

func (a *app) transferDialog(c *ui.Context) {
	d := a.privateTransfer
	if d == nil {
		return
	}
	if !d.open {
		a.privateTransfer = nil
		return
	}
	w, h := c.Size()
	a.styleOf().Dialog(a.env(c), skin.Dialog{Key: "upload", Open: &d.open, Label: privateDownloadLabel, Width: min(400, w-36), Gap: 15, Padding: skin.Edges{Top: 20, Bottom: 18, Left: 18, Right: 18}, Content: func(c *ui.Context) {
		ui.Text(c, privateDownloadLabel).Bold().FontSize(18)
		if d.selected.ID == "" {
			ui.Scroll(c).FillWidth().MaxHeight(max(100, h-220)).Children(func() {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					for _, i := range d.targets {
						ui.Button(c.Key(i.ID), i.DisplayName).FillWidth().OnClick(func() { a.selectTransfer(d, i) })
					}
				})
			})
			ui.Button(c, "取消").OnClick(func() { d.open = false })
			return
		}
		ui.Textf(c, "%s · %d 首", d.selected.DisplayName, len(d.tracks)).TextColor(a.palette(c).Muted).SingleLine()
		ui.Text(c, "上传后，是否在本地保留新下载的歌曲？").FontSize(15)
		ui.Checkbox(c, &d.remember, "以后都这么做")
		ui.Row(c).FillWidth().Wrap().Gap(6).Justify(ui.End).Children(func() {
			ui.Button(c, "取消").OnClick(func() { d.open = false })
			ui.Button(c, "不保留").OnClick(func() { a.confirmTransfer(d, false) })
			ui.PrimaryButton(c, "保留").OnClick(func() { a.confirmTransfer(d, true) })
		})
	}})
}

func (a *app) confirmTransfer(d *transferPrompt, keep bool) {
	if d.remember {
		a.settings.PrivateCopy = "temporary"
		if keep {
			a.settings.PrivateCopy = "keep"
		}
		if err := a.settings.save(); err != nil {
			a.settings.PrivateCopy = ""
			a.toast = "无法保存下载偏好"
			return
		}
	}
	d.open = false
	id := d.selected.ID
	upload := &library.Upload{Keep: keep, Target: d.selected.DisplayName, Local: a.pl.LocalAudio,
		Check: func(ctx context.Context) error {
			cl, e := privateClient(ctx, id)
			if e != nil {
				return e
			}
			return cl.CheckUpload(ctx)
		},
		Send: func(ctx context.Context, f *os.File) error {
			cl, e := privateClient(ctx, id)
			if e != nil {
				return e
			}
			return cl.Upload(ctx, f)
		},
	}
	a.queuePrivate(d.tracks, upload)
}

func (a *app) queuePrivate(tracks []catalogTrack, u *library.Upload) {
	if a.downloads == nil {
		a.toast = "下载队列不可用"
		return
	}
	s := a.settings
	n := 0
	for _, tr := range tracks {
		err := a.downloads.EnqueueUpload(tr, player.ExportOptions{Quality: s.Quality, Order: s.SourceOrder, Unlock: s.Unlock, YouTube: s.YouTube}, s.DownloadDir, u)
		if err == nil {
			n++
		} else if len(tracks) == 1 {
			a.toast = err.Error()
			return
		}
	}
	a.toast = fmt.Sprintf("已加入私人库下载队列 %d/%d 首", n, len(tracks))
}
