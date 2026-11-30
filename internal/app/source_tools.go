package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/unlock"
)

var (
	detectSourceTools          = unlock.DetectTools
	onlineSourceToolsSupported = unlock.OnlineToolsSupported
	installSourceTools         = unlock.InstallMissingTools
	sourceToolsDir             = func() (string, error) {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "tools"), nil
	}
)

type sourceToolsState struct {
	checked, installing, cancelling bool
	paths                           unlock.ToolPaths
	progress                        unlock.ToolProgress
	err                             string
	cancel                          context.CancelFunc
	// Tests supply a main-thread dispatcher without opening a native window.
	run func(func())
}

func (a *app) configureSourceTools() {
	unlock.SetToolDir(a.settings.ToolDir)
	if dir, err := sourceToolsDir(); err == nil {
		unlock.SetManagedToolDir(dir)
	}
	a.sourceTools.checked = false
}

func (a *app) refreshSourceTools() {
	a.configureSourceTools()
	a.sourceTools.paths, a.sourceTools.checked = detectSourceTools(), true
}

func (a *app) startSourceToolsInstall() {
	s := &a.sourceTools
	if s.installing {
		return
	}
	// Recheck both system and configured tools at click time, not just page entry.
	a.refreshSourceTools()
	if len(s.paths.Missing()) == 0 || !onlineSourceToolsSupported() {
		return
	}
	dir, err := sourceToolsDir()
	if err != nil {
		s.err = "无法保存补源工具"
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.installing, s.cancelling, s.err, s.cancel = true, false, "", cancel
	s.progress = unlock.ToolProgress{Name: "准备安装"}
	run := s.run
	if run == nil {
		run = a.post
	}
	go func() {
		defer cancel()
		err := installSourceTools(ctx, dir, func(progress unlock.ToolProgress) {
			run(func() {
				if !s.cancelling {
					s.progress = progress
					a.invalidateSettings()
				}
			})
		})
		cancelled := ctx.Err() != nil
		run(func() {
			s.installing, s.cancelling, s.cancel = false, false, nil
			if err != nil && !cancelled {
				s.err = err.Error()
			}
			a.refreshSourceTools()
			a.invalidateSettings()
		})
	}()
}

func (a *app) cancelSourceToolsInstall() {
	if s := &a.sourceTools; s.cancel != nil {
		s.cancelling = true
		s.cancel()
	}
}

// sourceToolsView offers installation only after both discovery layers failed.
func (a *app) sourceToolsView(c *ui.Context, p palette) {
	s := &a.sourceTools
	if !s.checked {
		s.paths, s.checked = detectSourceTools(), true
	}
	ui.Column(c).Padding(12, 16).Gap(6).Children(func() {
		ui.Text(c, "补源工具").FontSize(13.5).FontWeight(500)
		ui.Text(c, "先检测系统，再检测配置目录与 MilkFrog Music 私有目录；仅安装缺失项，不修改系统 PATH。").FontSize(12).TextColor(p.muted).LineHeight(1.4)
		for _, tool := range []struct{ name, path string }{{"yt-dlp", s.paths.YtDlp}, {"FFmpeg", s.paths.FFmpeg}, {"ffprobe", s.paths.FFprobe}, {"JavaScript（Deno / Node）", s.paths.Runtime}} {
			path := tool.path
			if path == "" {
				path = "未检测到"
			}
			ui.Text(c, tool.name+"："+path).FontSize(11.5).TextColor(p.muted).LineHeight(1.35)
		}
		missing := s.paths.Missing()
		status := "已就绪：直接复用已有工具"
		if len(missing) > 0 {
			status = "缺少：" + strings.Join(missing, "、")
		}
		if s.installing {
			status = s.progress.Name
			if s.progress.Total > 0 {
				status = fmt.Sprintf("正在下载 %s · %.1f / %.1f MB", s.progress.Name, float64(s.progress.Done)/(1<<20), float64(s.progress.Total)/(1<<20))
			}
			if s.cancelling {
				status = "正在取消安装…"
			}
		}
		if s.err != "" {
			status = "安装失败：" + s.err
		}
		ui.Text(c, status).FontSize(12).TextColor(p.muted).LineHeight(1.4)
		if len(missing) > 0 && !onlineSourceToolsSupported() {
			ui.Text(c, "在线安装目前支持 Windows x64 / ARM64；此平台可通过包管理器安装，或指定工具目录。").FontSize(12).TextColor(p.muted)
		}
		if len(missing) > 0 && onlineSourceToolsSupported() {
			ui.Text(c, "从上游 GitHub 获取并校验 SHA-256；网络不可达时可手动配置。安装不保证 YouTube 服务可访问。").FontSize(11.5).TextColor(p.muted).LineHeight(1.4)
		}
		ui.Row(c).Gap(8).Children(func() {
			if s.installing {
				if ui.Button(c.Key("source-tools-cancel"), "取消安装").Disabled(s.cancelling).Clicked() {
					a.cancelSourceToolsInstall()
				}
			} else {
				if len(missing) > 0 && onlineSourceToolsSupported() {
					if ui.Button(c.Key("source-tools-install"), "在线安装缺失工具").Clicked() {
						a.startSourceToolsInstall()
					}
				}
				if ui.Button(c.Key("source-tools-check"), "重新检测").Clicked() {
					s.err = ""
					a.refreshSourceTools()
				}
			}
		})
	})
}
