package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

var openDownloadDirectory = library.OpenDownloadDirectory

func (a *app) initLibrary() {
	root, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		a.libraryIssue = err.Error()
		return
	}
	root = filepath.Join(root, "library")
	a.recent, err = library.OpenHistory(root)
	if err != nil {
		a.libraryIssue = "最近播放无法读取：" + err.Error()
	} else {
		h := a.recent
		a.pl.FirstPlayed = func(t netease.Track, at time.Time) {
			if h.Record(t, a.playingChannel(), at) {
				a.post(func() {})
			}
		}
		a.pl.QueueChanged = func(local bool) {
			if local {
				a.playingFrom(library.HistoryLocal)
				return
			}
			a.playingFrom(activeChannel())
		}
	}
	a.downloads, err = library.OpenDownloads(root, library.PlatformStorage{}, player.ExportMP3, func(id int64) {
		a.post(func() {
			if id != 0 {
				a.pl.LocalFilesChanged(id)
			}
		})
	})
	if err != nil {
		a.libraryIssue += " 下载记录无法读取：" + err.Error()
		return
	}
	a.music, err = library.OpenMusic(root)
	if err != nil {
		a.libraryIssue += " 音乐目录索引无法读取：" + err.Error()
	}
	d, m := a.downloads, a.music
	if m != nil {
		a.pl.LocalTrack = m.Track
	}
	a.pl.LocalAudio = func(ctx context.Context, id int64) (*os.File, int64, error) {
		f, frames, err := d.Open(ctx, id)
		if err != nil && m != nil {
			return m.Open(ctx, id)
		}
		return f, frames, err
	}
	go a.downloads.Refresh()
}

// activeChannel is the source the listener is browsing, and the channel a
// queue started from it belongs to.
func activeChannel() string {
	if id := source.DefaultRegistry().ActiveID(); id != "" {
		return string(id)
	}
	return library.HistoryCatalog
}

// channelName is a channel's name for the page's own line.
func channelName(id string) string {
	for _, info := range source.DefaultRegistry().OrderedSources() {
		if string(info.ID) == id {
			return info.DisplayName
		}
	}
	return ""
}

// playingFrom records where the queue that just started came from.
func (a *app) playingFrom(channel string) {
	if a.historyMu == nil {
		a.historyMu = new(sync.Mutex)
	}
	a.historyMu.Lock()
	a.historyOf = channel
	a.historyMu.Unlock()
}

// playingChannel is the channel the queue playing came from. A play that
// started before a kernel switch still belongs to the one it started in.
func (a *app) playingChannel() string {
	mu := a.historyMu
	if mu == nil {
		return activeChannel()
	}
	mu.Lock()
	defer mu.Unlock()
	if a.historyOf != "" {
		return a.historyOf
	}
	return activeChannel()
}

func (a *app) libraryTracks(local bool) []netease.Track {
	var ts []netease.Track
	if local && a.downloads != nil {
		for _, e := range a.downloads.Entries() {
			// A file deleted outside the app is no longer a song here.
			if e.Missing {
				continue
			}
			ts = append(ts, e.Track)
		}
	}
	if local && a.music != nil {
		ts = append(ts, a.music.Tracks()...)
	}
	if !local && a.recent != nil {
		for _, e := range a.recent.PlaysFrom(activeChannel()) {
			t := e.Track
			if t.ID < 0 && a.music != nil {
				if latest, ok := a.music.Track(t.ID); ok {
					t = latest
				}
			}
			ts = append(ts, t)
		}
	}
	return ts
}

func (a *app) playLibraryRow(ts []netease.Track, i int) {
	switch {
	case a.route.page == pageLocal:
		// What the page lists: a folder plays its own songs, not the library's.
		a.pl.PlayLocalQueue(a.localTracks(), i)
	case a.route.page == pageRecent && activeChannel() == library.HistoryLocal:
		// A local channel's plays stay files, as they were when recorded.
		a.pl.PlayLocalQueue(ts, i)
	default:
		a.pl.PlayQueueTrack(ts, i)
	}
}

func (a *app) enqueue(t netease.Track) {
	err := a.queueDownload(t)
	if err != nil {
		a.toast = err.Error()
	} else {
		a.toast = "已加入下载队列，可在「本地歌曲」查看"
	}
}

func (a *app) queueDownload(t netease.Track) error {
	if t.ID < 0 {
		return errors.New("此歌曲已在系统音乐目录中")
	}
	if a.downloads == nil {
		return errors.New("下载目录不可用")
	}
	s := a.settings
	return a.downloads.Enqueue(t, player.ExportOptions{Quality: s.Quality, Order: s.SourceOrder, Unlock: s.Unlock, YouTube: s.YouTube}, s.DownloadDir)
}

func (a *app) setDownloadDirectory(dir string) {
	a.settings.DownloadDir = dir
	a.settings.save()
	a.redraw()
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
	}
	if a.downloads != nil {
		go a.downloads.Refresh()
	}
}

// musicRoots are the folders the scan reads: those the listener chose, or the
// system's music folder when they chose none.
func (a *app) musicRoots() []string {
	roots := make([]string, 0, len(a.settings.MusicDirs)+1)
	// The system's music folder is read unless it was switched off: a folder
	// added beside it adds to the library, it does not replace it.
	if root := musicRoot(); root != "" && !a.settings.MusicDefaultOff {
		roots = append(roots, root)
	}
	for _, d := range a.settings.MusicDirs {
		dir := strings.TrimSpace(d.Path)
		if dir == "" || slices.Contains(roots, dir) || slices.Contains(a.settings.MusicOff, dir) {
			continue
		}
		roots = append(roots, dir)
	}
	return roots
}

// pickMusicDirectory adds a folder to the library, the same way a download
// folder is chosen.
func (a *app) pickMusicDirectory() {
	win := a.settingsWin
	if win == nil {
		win = a.win
	}
	go func() {
		dir, err := library.PickDirectory(win, "选择要扫描的音乐文件夹")
		a.post(func() {
			switch {
			case err != nil:
				a.toast = "目录选择失败：" + err.Error()
			case dir != "":
				a.addMusicDirectory(dir)
			}
		})
	}()
}

func (a *app) addMusicDirectory(dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	if root := musicRoot(); root != "" && dir == root {
		// The system folder is read already.
		return
	}
	for _, had := range a.settings.MusicDirs {
		if had.Path == dir {
			return
		}
	}
	a.settings.MusicDirs = append(a.settings.MusicDirs, MusicDir{Path: dir})
	a.musicDirsChanged()
}

func (a *app) removeMusicDirectory(i int) {
	if i < 0 || i >= len(a.settings.MusicDirs) {
		return
	}
	dir := a.settings.MusicDirs[i].Path
	a.settings.MusicDirs = append(a.settings.MusicDirs[:i], a.settings.MusicDirs[i+1:]...)
	a.settings.MusicOff = slices.DeleteFunc(a.settings.MusicOff, func(off string) bool { return off == dir })
	a.musicDirsChanged()
}

// setMusicDirectoryName names one folder, or leaves it going by its path when
// the name is empty. Nothing is rescanned: only the words changed.
func (a *app) setMusicDirectoryName(i int, name string) {
	name = strings.TrimSpace(name)
	if i < 0 {
		if musicRoot() == "" {
			return
		}
		a.settings.MusicDefaultName = name
	} else if i < len(a.settings.MusicDirs) {
		a.settings.MusicDirs[i].Name = name
	} else {
		return
	}
	a.settings.save()
	a.folderNamesChanged()
	a.invalidateSettings()
	a.redraw()
}

// setMusicDirectoryOn switches one folder in or out of the scan, keeping it
// in the list so it can be switched back on.
func (a *app) setMusicDirectoryOn(i int, on bool) {
	if i < 0 || i >= len(a.settings.MusicDirs) {
		return
	}
	dir := a.settings.MusicDirs[i].Path
	off := slices.Contains(a.settings.MusicOff, dir)
	switch {
	case on && off:
		a.settings.MusicOff = slices.DeleteFunc(a.settings.MusicOff, func(d string) bool { return d == dir })
	case !on && !off:
		a.settings.MusicOff = append(a.settings.MusicOff, dir)
	default:
		return
	}
	a.musicDirsChanged()
}

// musicDirsChanged reads the new folders now, so the pages show what changed
// without waiting for the next start.
func (a *app) musicDirsChanged() {
	a.settings.save()
	a.folders.stale = true
	a.scanStatus = ""
	a.lastMusicScan = time.Time{}
	a.invalidateSettings()
	a.redraw()
	a.scanMusic(true)
}

func (a *app) pickDownloadDirectory() {
	win := a.settingsWin
	if win == nil {
		win = a.win
	}
	go func() {
		dir, err := library.PickDirectory(win, "选择歌曲下载目录")
		a.post(func() {
			if err != nil {
				a.toast = "目录选择失败：" + err.Error()
			} else if dir != "" {
				a.setDownloadDirectory(dir)
			}
		})
	}()
}

func (a *app) askLibrary(title, body string, apply func()) {
	d := &a.libraryConfirm
	d.open, d.title, d.body, d.apply = true, title, body, apply
}

func (a *app) confirmRemoveAudio(id int64, file bool) {
	if a.downloads == nil {
		return
	}
	title, body := "移除记录", "仅从本地歌曲列表移除此记录，不删除文件。"
	if id < 0 {
		file = false
		body = "仅移除此记录，不删除原文件。自动扫描将跳过这个文件，直到文件发生变化。"
	}
	if file {
		title, body = "删除音频", "将删除已下载的 MP3 文件，不能撤销。"
	}
	a.askLibrary(title, body, func() {
		go func() {
			err := a.removeLibraryTrack(id, file)
			a.post(func() {
				if err != nil {
					a.toast = "移除失败：" + err.Error()
				}
			})
		}()
	})
}

func (a *app) libraryDialog(c *ui.Context) {
	d := &a.libraryConfirm
	if !d.open {
		return
	}
	p := a.palette(c)
	a.styleOf().Dialog(a.env(c), skin.Dialog{Key: "library-confirm", Open: &d.open, Label: d.title, Width: 360, Gap: 10, Radius: 18, Padding: skin.Edges{Top: 20, Bottom: 20, Right: 20, Left: 20}, Content: func(c *ui.Context) {
		ui.Text(c, d.title).Bold()
		ui.Text(c, d.body).TextColor(p.Muted)
		ui.Row(c).Gap(8).Children(func() {
			pillButton(c.Key("cancel"), nil, "取消", p.Hover.Over(p.BG), p.Text).OnClick(func() { d.open = false })
			pillButton(c.Key("confirm"), nil, "确认", p.Accent, p.OnAccent).OnClick(func() { d.open = false; d.apply() })
		})
	}})
}

func (a *app) libraryPage(c *ui.Context) {
	local := a.route.page == pageLocal
	dir := localFolderDir(a.route)
	var ts []netease.Track
	if local {
		// The missing state is what the disk says now, not when it last looked.
		a.refreshDownloads()
		ts = a.localTracks()
	} else {
		ts = a.libraryTracks(false)
	}
	a.trackRows(c, ts, true, func(c *ui.Context) {
		if phone && local {
			// A phone has no sidebar to hold the folders or the page's own
			// face, so the page carries both.
			a.phoneLibraryHeader(c, dir, ts)
			return
		}
		inset := float32(0)
		if phone {
			inset = 12
		}
		ui.Column(c).FillWidth().Padding(0, inset, 18, inset).Gap(12).Children(func() {
			p := a.palette(c)
			title, sub := "最近播放", ""
			if local {
				title = "本地歌曲"
				if dir != "" {
					title, sub = a.folderTitle(dir)
				}
			}
			if !phone {
				// The page's own heading sits tight against what follows it,
				// unlike one between sections.
				a.styleOf().Heading(a.env(c), skin.Heading{Title: title, Sub: sub, Size: a.m().heading}).Margin(0)
			}
			if local && dir == "" && a.downloads != nil {
				a.downloadQueue(c, a.downloads.Tasks())
			}
			if local && a.scanStatus != "" {
				ui.Text(c, a.scanStatus).FontSize(13).TextColor(p.Muted)
			}
			if a.libraryIssue != "" {
				ui.Text(c, a.libraryIssue)
			}
			if !local && len(ts) == 0 {
				note := "这个音源还没有播放记录"
				if name := channelName(activeChannel()); name != "" {
					note = name + "还没有播放记录"
				}
				ui.Text(c, note).FontSize(13).TextColor(p.Muted)
			}
			if local || len(ts) > 0 {
				ui.Row(c).Gap(10).Wrap().Children(func() {
					pillButton(c.Key("play-all"), iconPlay, "播放全部", p.Accent, p.OnAccent).Disabled(len(ts) == 0).OnClick(func() {
						if local {
							a.pl.PlayLocalQueue(a.localTracks(), 0)
						} else {
							a.playQueue(ts)
						}
					})
					if local {
						pillButton(c.Key("open-folder"), nil, "打开本地目录", p.Hover.Over(p.BG), p.Text).OnClick(func() { a.openLocalFolder(dir) })
						pillButton(c.Key("rematch"), iconReload, "重新匹配", p.Hover.Over(p.BG), p.Text).OnClick(func() {
							a.scanMusic(true)
						})
					} else {
						pillButton(c.Key("clear"), nil, "清空记录", p.Hover.Over(p.BG), p.Text).OnClick(func() {
							a.askLibrary("清空最近播放", "清空这个音源的最近播放记录？不会改变播放队列。", func() { a.recent.Clear(time.Now(), activeChannel()) })
						})
					}
				})
			}
		})
	})
}

// Keep active work ahead of the library even when there are failed jobs to retry.
func (a *app) downloadQueue(c *ui.Context, jobs []library.Task) {
	if len(jobs) == 0 {
		return
	}
	p := a.palette(c)
	ui.Column(c.Key("downloads")).FillWidth().Gap(8).Padding(12).Radius(12).Background(p.Hover.Over(p.BG)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "下载队列 · %d", len(jobs)).Bold().Grow(1)
			if len(jobs) > 3 {
				label := "展开全部"
				if a.queueExpanded {
					label = "收起"
				}
				ui.Button(c, label).OnClick(func() { a.queueExpanded = !a.queueExpanded })
			}
		})
		shown := 0
		for _, failed := range []bool{false, true} {
			for _, job := range jobs {
				if job.Failed != failed {
					continue
				}
				if shown >= 3 && !a.queueExpanded {
					return
				}
				shown++
				ui.Row(c.Key(job.Track.ID)).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() { ui.Text(c, job.Track.Name).SingleLine(); ui.Text(c, job.Stage).FontSize(12).TextColor(p.Muted) })
					if job.Failed {
						ui.Button(c, "重试").Label("重试：" + job.Track.Name).OnClick(func() { a.enqueue(job.Track) })
					}
					ui.Button(c, "取消").Label("取消：" + job.Track.Name).OnClick(func() { a.downloads.Cancel(job.Track.ID) })
				})
			}
		}
	})
}

func (a *app) removeLibraryTrack(id int64, file bool) error {
	if id < 0 {
		if a.music == nil {
			return os.ErrNotExist
		}
		err := a.music.Forget(id)
		if err == nil {
			a.post(func() { a.pl.LocalFilesChanged(0) })
		}
		return err
	}
	return a.downloads.Remove(id, file)
}

// Refresh an open library even if files are added by another app while it stays visible.
func (a *app) watchMusic() {
	if a.music == nil || a.route.page != pageLocal || a.quitting {
		return
	}
	a.scanMusic(false)
	a.musicTimer = time.AfterFunc(time.Minute, func() {
		a.post(func() {
			if a.route.page == pageLocal && !a.quitting {
				a.resetMusicWatch()
			}
		})
	})
}
func (a *app) resetMusicWatch() {
	if a.musicTimer != nil {
		a.musicTimer.Stop()
		a.musicTimer = nil
	}
	a.watchMusic()
}

// scanMusic looks for new files, and matches the unmatched ones. force is a
// listener asking for it, which waits for no pause between scans; a scan
// already running is not started twice either way.
func (a *app) scanMusic(force bool) {
	if a.music == nil || a.scanCancel != nil || a.quitting || (!force && time.Since(a.lastMusicScan) < 20*time.Second) {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.lastMusicScan = time.Now()
	a.scanCancel = cancel
	a.scanRunning = true
	if force {
		a.scanStatus = "正在重新匹配歌曲信息…"
	} else {
		a.scanStatus = "正在读取音乐目录…"
	}
	m := a.music
	before := m.Revision()
	owned := a.downloads.Entries()
	go func() {
		n, matched, err := m.Scan(ctx, a.musicRoots(), owned, func(n int) {
			a.post(func() { a.scanStatus = fmt.Sprintf("已收录 %d 首，正在匹配网易云歌曲信息…", n) })
		}, netease.MatchCandidates, force)
		a.post(func() {
			cancel()
			a.scanCancel = nil
			a.scanRunning = false
			a.pl.RefreshLocalMetadata()
			a.scanStatus = fmt.Sprintf("本地音乐 %d 首 · 已匹配网易云 %d 首", n, matched)
			if errors.Is(err, context.Canceled) {
				a.scanStatus = "扫描已停止，已收录的音乐可继续播放"
			} else if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					a.scanStatus = "未找到音乐目录，可在设置里的「本地音乐」添加扫描目录"
				} else {
					a.scanStatus = "扫描未全部完成，已保存的音乐仍可播放：" + err.Error()
				}
			}
			if before != m.Revision() {
				a.pl.LocalFilesChanged(0)
			}
		})
	}()
}
