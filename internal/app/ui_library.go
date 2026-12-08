package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/skin"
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
			if h.Record(t, at) {
				a.post(func() {})
			}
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

func (a *app) libraryTracks(local bool) []netease.Track {
	var ts []netease.Track
	if local && a.downloads != nil {
		for _, e := range a.downloads.Entries() {
			ts = append(ts, e.Track)
		}
	}
	if local && a.music != nil {
		ts = append(ts, a.music.Tracks()...)
	}
	if !local && a.recent != nil {
		for _, e := range a.recent.Plays() {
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
	if a.route.page == pageLocal {
		a.pl.PlayLocalQueue(ts, i)
	} else {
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

func (a *app) pickDownloadDirectory() {
	win := a.settingsWin
	if win == nil {
		win = a.win
	}
	go func() {
		dir, err := library.PickDirectory(win)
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
	ts := a.libraryTracks(local)
	a.trackRows(c, ts, true, func(c *ui.Context) {
		inset := float32(0)
		if phone {
			inset = 12
		}
		ui.Column(c).FillWidth().Padding(0, inset, 18, inset).Gap(12).Children(func() {
			p := a.palette(c)
			title, hint := "最近播放", "按最近播放时间排序，最多 300 首"
			if local {
				title, hint = "本地歌曲", "奶蛙下载与系统音乐目录，可离线播放"
			}
			a.styleOf().Heading(a.env(c), skin.Heading{Title: title, Sub: fmt.Sprintf("%d 首 · %s", len(ts), hint), Size: a.m().heading, Compact: phone}).Margin(0)
			if local && a.downloads != nil {
				a.downloadQueue(c, a.downloads.Tasks())
			}
			if local && a.scanStatus != "" {
				ui.Text(c, a.scanStatus).FontSize(13).TextColor(p.Muted)
			}
			if a.libraryIssue != "" {
				ui.Text(c, a.libraryIssue)
			}
			if local || len(ts) > 0 {
				ui.Row(c).Gap(10).Children(func() {
					pillButton(c.Key("play-all"), iconPlay, "播放全部", p.Accent, p.OnAccent).Disabled(len(ts) == 0).OnClick(func() {
						if local {
							a.pl.PlayLocalQueue(ts, 0)
						} else {
							a.playQueue(ts)
						}
					})
					if local {
						pillButton(c.Key("open-folder"), nil, "打开本地目录", p.Hover.Over(p.BG), p.Text).OnClick(func() {
							open, dir := openDownloadDirectory, a.settings.DownloadDir
							go func() {
								if err := open(dir); err != nil {
									a.post(func() { a.toast = "无法打开下载目录：" + err.Error() })
								}
							}()
						})
					} else {
						pillButton(c.Key("clear"), nil, "清空记录", p.Hover.Over(p.BG), p.Text).OnClick(func() {
							a.askLibrary("清空最近播放", "清空本机的最近播放记录？不会改变播放队列。", func() { a.recent.Clear(time.Now()) })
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
	a.scanMusic()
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
func (a *app) scanMusic() {
	if a.music == nil || a.scanCancel != nil || a.quitting || time.Since(a.lastMusicScan) < 20*time.Second {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.lastMusicScan = time.Now()
	a.scanCancel = cancel
	a.scanStatus = "正在读取系统音乐目录…"
	m := a.music
	before := m.Revision()
	owned := a.downloads.Entries()
	go func() {
		n, matched, err := m.Scan(ctx, owned, func(n int) {
			a.post(func() { a.scanStatus = fmt.Sprintf("已收录 %d 首，正在匹配网易云歌曲信息…", n) })
		}, netease.MatchCandidates)
		a.post(func() {
			cancel()
			a.scanCancel = nil
			a.pl.RefreshLocalMetadata()
			a.scanStatus = fmt.Sprintf("系统音乐 %d 首 · 已匹配网易云 %d 首", n, matched)
			if errors.Is(err, context.Canceled) {
				a.scanStatus = "扫描已停止，已收录的音乐可继续播放"
			} else if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					a.scanStatus = "未找到系统音乐目录，创建后将自动扫描"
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
