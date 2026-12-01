package app

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/unlock"
)

var (
	detectSourceTools           = unlock.DetectTools
	managedSourceToolsSupported = unlock.ManagedToolsSupported
	installSourceTools          = unlock.InstallMissingTools
	sourceToolsDir              = func() (string, error) {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "tools"), nil
	}
)

type sourceToolsState struct {
	checked, installing, cancelling bool
	setupOpen, networkOpen          bool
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
	if len(s.paths.Missing()) == 0 {
		if s.setupOpen {
			s.setupOpen = false
			a.offerYouTubeNotice()
		}
		return
	}
	if !managedSourceToolsSupported() {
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
			if err == nil && !cancelled && len(s.paths.Missing()) == 0 {
				s.setupOpen = false
				a.offerYouTubeNotice()
			}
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
	if !s.checked || runtime.GOOS == "android" {
		s.paths, s.checked = detectSourceTools(), true
	}
	ui.Column(c).Padding(12, 16).Gap(6).Children(func() {
		ui.Text(c, "补源工具").FontSize(13.5).FontWeight(500)
		if runtime.GOOS == "android" {
			ui.Text(c, "工具内置于应用，首次使用时自动初始化，无需下载组件。YouTube 补源需要能访问 YouTube。").FontSize(12).TextColor(p.muted).LineHeight(1.4)
		} else {
			ui.Text(c, "先检测系统，再检测配置目录与 MilkFrog Music 私有目录；仅安装缺失项，不修改系统 PATH。").FontSize(12).TextColor(p.muted).LineHeight(1.4)
		}
		for _, tool := range []struct{ name, path string }{{"yt-dlp", s.paths.YtDlp}, {"FFmpeg", s.paths.FFmpeg}, {"ffprobe", s.paths.FFprobe}, {"JavaScript", s.paths.Runtime}} {
			if tool.name == "FFmpeg" || tool.name == "ffprobe" {
				if runtime.GOOS == "android" || unlock.DesktopDirectAudio && tool.path == "" {
					continue
				}
				if unlock.DesktopDirectAudio {
					tool.name += "（可选回退）"
				}
			}
			path := tool.path
			if path == "" {
				path = "未检测到"
			}
			ui.Text(c, tool.name+"："+path).FontSize(11.5).TextColor(p.muted).LineHeight(1.35)
		}
		missing := s.paths.Missing()
		ui.Text(c, s.status(missing)).FontSize(12).TextColor(p.muted).LineHeight(1.4)
		if runtime.GOOS != "android" && len(missing) > 0 && !managedSourceToolsSupported() {
			ui.Text(c, "此构建不支持在线安装；可使用系统已有工具或指定可执行工具目录。").FontSize(12).TextColor(p.muted)
		}
		if runtime.GOOS != "android" && len(missing) > 0 && managedSourceToolsSupported() {
			ui.Text(c, "从上游 GitHub 获取并校验 SHA-256；网络不可达时可手动配置。").FontSize(11.5).TextColor(p.muted).LineHeight(1.4)
		}
		prepare, cancel := "在线安装缺失工具", "取消安装"
		if runtime.GOOS == "android" {
			prepare, cancel = "初始化内置工具", "取消初始化"
		}
		ui.Row(c).Gap(8).Children(func() {
			if s.installing {
				if ui.Button(c.Key("source-tools-cancel"), cancel).Disabled(s.cancelling).Clicked() {
					a.cancelSourceToolsInstall()
				}
			} else {
				if len(missing) > 0 && managedSourceToolsSupported() {
					if ui.Button(c.Key("source-tools-install"), prepare).Clicked() {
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

func (s *sourceToolsState) status(missing []string) string {
	if runtime.GOOS == "android" {
		switch {
		case s.cancelling:
			return "正在取消初始化…"
		case s.installing:
			return "正在初始化内置工具…"
		case s.err != "":
			return "初始化失败：" + s.err
		case len(missing) == 0:
			return "内置工具已就绪"
		case managedSourceToolsSupported():
			return "首次使用时自动初始化"
		default:
			return "当前安装包未内置补源工具"
		}
	}
	switch {
	case s.cancelling:
		return "正在取消安装…"
	case s.installing && s.progress.Done > 0 && s.progress.Total > 0:
		return fmt.Sprintf("正在下载 %s · %.1f / %.1f MB", s.progress.Name, float64(s.progress.Done)/(1<<20), float64(s.progress.Total)/(1<<20))
	case s.installing && s.progress.Done > 0:
		return fmt.Sprintf("正在下载 %s · %.1f MB", s.progress.Name, float64(s.progress.Done)/(1<<20))
	case s.installing:
		return s.progress.Name
	case s.err != "":
		return "安装失败：" + s.err
	case len(missing) > 0:
		return "缺少：" + strings.Join(missing, "、")
	default:
		return "已就绪：直接复用已有工具"
	}
}

// A phone with built-in tools only needs the network notice.
func (a *app) offerSourceToolsSetup() {
	if a.pl.YouTubeOnly {
		a.offerYouTubeNotice()
		return
	}
	if !a.settings.Unlock || !a.settings.YouTube || !managedSourceToolsSupported() ||
		a.settings.SourceToolsIntroSeen && a.settings.YouTubeNoticeSeen {
		return
	}
	if runtime.GOOS == "android" {
		a.offerYouTubeNotice()
		return
	}
	s := &a.sourceTools
	s.paths, s.checked = detectSourceTools(), true
	if len(s.paths.Missing()) == 0 {
		a.offerYouTubeNotice()
	} else if !a.settings.SourceToolsIntroSeen {
		s.setupOpen = true
	}
}

func (a *app) offerYouTubeNotice() {
	if phone && (a.pl.YouTubeOnly || a.settings.Unlock && a.settings.YouTube) && !a.settings.YouTubeNoticeSeen {
		a.sourceTools.networkOpen = true
	}
}

func (a *app) dismissSourceToolsPrompt(network bool) {
	if network {
		a.sourceTools.networkOpen = false
		a.settings.YouTubeNoticeSeen = true
	} else {
		a.sourceTools.setupOpen = false
	}
	a.settings.SourceToolsIntroSeen = true
	a.settings.save()
}

// sourceToolsPrompt keeps the setup and network notice separate from release prompts.
func (a *app) sourceToolsPrompt(c *ui.Context) bool {
	s, p := &a.sourceTools, a.pal
	if !s.setupOpen && !s.networkOpen {
		return false
	}
	open, key := &s.setupOpen, "source-tools-setup"
	network := !s.setupOpen
	if network {
		open, key = &s.networkOpen, "youtube-network-notice"
	}
	panel := ui.DialogBase(c.Key(key), open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.WidthPercent(92).MaxWidth(360).Padding(22).Radius(18).Gap(10).
			Background(p.bg).Border(1, p.hairline)
		if network {
			ui.Text(c, "YouTube 补源网络提示").FontSize(17).FontWeight(700)
			hint := "YouTube 补源已内置，无需另装组件。部分歌曲需要通过 YouTube 补源，请确保当前网络能访问 YouTube。"
			if a.pl.YouTubeOnly {
				hint = "本版仅使用 YouTube 音源，工具已内置，无需另装组件。播放歌曲需要当前网络能访问 YouTube。"
			}
			ui.Text(c, hint).FontSize(13).TextColor(p.muted).LineHeight(1.45)
			ui.PrimaryButton(c.Key("acknowledge"), "我知道了").OnClick(func() { a.dismissSourceToolsPrompt(true) })
			return
		}
		ui.Text(c, "安装 YouTube 补源工具？").FontSize(17).FontWeight(700)
		ui.Text(c, "可先跳过，之后在设置 → 音源与工具中安装缺失的工具。").FontSize(13).TextColor(p.muted).LineHeight(1.45)
		if s.installing || s.err != "" {
			ui.Text(c, s.status(nil)).FontSize(12).TextColor(p.muted).LineHeight(1.4)
		}
		ui.Row(c).Gap(8).Children(func() {
			if s.installing {
				ui.Button(c.Key("cancel"), "取消安装").Disabled(s.cancelling).OnClick(a.cancelSourceToolsInstall)
			} else {
				ui.PrimaryButton(c.Key("install"), "在线安装").OnClick(a.startSourceToolsInstall)
				ui.Button(c.Key("skip"), "暂不安装").OnClick(func() { a.dismissSourceToolsPrompt(false) })
			}
		})
	})
	if panel.Dismissed() {
		a.dismissSourceToolsPrompt(network)
	}
	return true
}
