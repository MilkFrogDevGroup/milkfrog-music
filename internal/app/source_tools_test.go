package app

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/unlock"
)

func fakeSourceTools(t *testing.T, paths func() unlock.ToolPaths) string {
	t.Helper()
	oldDetect, oldInstall, oldDir, oldSupported := detectSourceTools, installSourceTools, sourceToolsDir, managedSourceToolsSupported
	t.Cleanup(func() {
		detectSourceTools, installSourceTools, sourceToolsDir, managedSourceToolsSupported = oldDetect, oldInstall, oldDir, oldSupported
		unlock.SetToolDir("")
		unlock.SetManagedToolDir("")
	})
	dir := filepath.Join(t.TempDir(), "tools")
	detectSourceTools = paths
	sourceToolsDir = func() (string, error) { return dir, nil }
	managedSourceToolsSupported = func() bool { return true }
	return dir
}

func sourceToolFixture(ready bool) unlock.ToolPaths {
	paths := unlock.ToolPaths{FFmpeg: "system-ffmpeg", FFprobe: "system-ffprobe", Runtime: "system-node", RuntimeName: "node"}
	if ready {
		paths.YtDlp = "detected-yt"
	}
	return paths
}

func toolSettingsTester(a *app) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { a.sourceToolsView(c, a.pal) }) }, 560, 650)
}

// Ready dependencies cannot start a redundant install; rechecking discovers a newly supplied tool.
func TestSourceToolsSettingsDetectBeforeInstall(t *testing.T) {
	ready := false
	fakeSourceTools(t, func() unlock.ToolPaths { return sourceToolFixture(ready) })
	installSourceTools = func(context.Context, string, func(unlock.ToolProgress)) error {
		t.Error("redundant download")
		return nil
	}
	a := newTestApp()
	tt := toolSettingsTester(a)
	tt.Frame()
	// A tool may be installed externally while settings remains open.
	ready = true
	if err := tt.Click("在线安装缺失工具"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.sourceTools.installing || a.sourceTools.paths.YtDlp == "" {
		t.Fatal("click did not recheck system/configuration")
	}
	if err := tt.Click("在线安装缺失工具"); err == nil {
		t.Fatal("ready tools still expose installation")
	}
	ready = false
	if err := tt.Click("重新检测"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.sourceTools.paths.YtDlp != "" {
		t.Fatal("recheck did not detect removed tool")
	}
}

// Installation stays off the UI thread, reports progress, and refreshes the paths without touching audio or settings.
func TestSourceToolsSettingsInstallAndRefresh(t *testing.T) {
	var ready atomic.Bool
	dir := fakeSourceTools(t, func() unlock.ToolPaths { return sourceToolFixture(ready.Load()) })
	events := make(chan func(), 8)
	started, finish := make(chan string, 1), make(chan struct{})
	installSourceTools = func(ctx context.Context, path string, got func(unlock.ToolProgress)) error {
		started <- path
		got(unlock.ToolProgress{Name: "yt-dlp.exe", Done: 128, Total: 256})
		select {
		case <-finish:
			ready.Store(true)
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	a := newTestApp()
	a.sourceTools.run = func(fn func()) { events <- fn }
	a.settings.ToolDir = "keep-configured-directory"
	a.pl.Hold(7)
	before := a.pl.Position()
	tt := toolSettingsTester(a)
	tt.Frame()
	if err := tt.Click("在线安装缺失工具"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.cancelSourceToolsInstall() })
	if path := <-started; path != dir {
		t.Fatalf("installed in %s", path)
	}
	(<-events)()
	tt.Frame()
	if !a.sourceTools.installing || a.sourceTools.progress.Done != 128 {
		t.Fatal("missing async progress")
	}
	close(finish)
	(<-events)()
	tt.Frame()
	if a.sourceTools.installing || a.sourceTools.err != "" || a.sourceTools.paths.YtDlp == "" {
		t.Fatalf("not ready: %+v", a.sourceTools)
	}
	if a.settings.ToolDir != "keep-configured-directory" || a.pl.Position() != before {
		t.Fatal("installation changed audio or configured path")
	}
	if err := tt.Click("在线安装缺失工具"); err == nil {
		t.Fatal("installation offered after success")
	}
}

// Cancellation leaves installation retryable, and real failures remain visible rather than being mistaken for cancellation.
func TestSourceToolsSettingsCancelAndFailure(t *testing.T) {
	fakeSourceTools(t, func() unlock.ToolPaths { return sourceToolFixture(false) })
	started := make(chan struct{}, 1)
	events := make(chan func(), 8)
	installSourceTools = func(ctx context.Context, _ string, _ func(unlock.ToolProgress)) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
	a := newTestApp()
	a.sourceTools.run = func(fn func()) { events <- fn }
	tt := toolSettingsTester(a)
	tt.Frame()
	if err := tt.Click("在线安装缺失工具"); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := tt.Click("取消安装"); err != nil {
		t.Fatal(err)
	}
	(<-events)()
	tt.Frame()
	if a.sourceTools.installing || a.sourceTools.err != "" {
		t.Fatalf("cancel: %+v", a.sourceTools)
	}
	installSourceTools = func(context.Context, string, func(unlock.ToolProgress)) error { return errors.New("校验失败") }
	if err := tt.Click("在线安装缺失工具"); err != nil {
		t.Fatal(err)
	}
	(<-events)()
	tt.Frame()
	if a.sourceTools.err != "校验失败" || a.sourceTools.installing {
		t.Fatalf("failure hidden: %+v", a.sourceTools)
	}
}

// Optional settings frames inspect real path wrapping and controls at both supported window widths.
func TestSourceToolsSettingsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	fakeSourceTools(t, func() unlock.ToolPaths { return sourceToolFixture(false) })
	for _, width := range []int{480, 560} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.sourceTools.checked = true
		a.sourceTools.paths = unlock.ToolPaths{FFmpeg: `C:\Users\xiwul\Tools\ffmpeg\bin\ffmpeg.exe`, FFprobe: `C:\Users\xiwul\Tools\ffmpeg\bin\ffprobe.exe`, Runtime: `C:\nvm4w\nodejs\node.exe`, RuntimeName: "node"}
		tt := ui.NewTester(func(c *ui.Context) {
			p := paletteFor(c.Theme())
			c.Root().Background(p.bg)
			ui.Column(c).Fill().Padding(24, 28).Children(func() { a.sourceToolsView(c, p) })
		}, width, 650)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("source-tools-%d.png", width)))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Skipping setup persists across launches without disabling YouTube or downloading tools.
func TestPhoneSourceToolsSkip(t *testing.T) {
	asPhone(t)
	fakeSourceTools(t, func() unlock.ToolPaths { return sourceToolFixture(false) })
	installSourceTools = func(context.Context, string, func(unlock.ToolProgress)) error {
		t.Error("startup or skip started a download")
		return nil
	}
	a := phoneApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.offerSourceToolsSetup()
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("暂不安装"); err != nil {
		t.Fatal(err)
	}
	b := phoneApp()
	b.settings = loadSettingsFile(a.settings.path)
	b.offerSourceToolsSetup()
	if a.sourceTools.installing || b.sourceTools.setupOpen || b.sourceTools.networkOpen || !b.settings.YouTube || !b.settings.Unlock {
		t.Fatal("skipping setup did not leave the existing source preferences intact")
	}
}

// Finishing setup shows the separate network notice once, without reinstalling on later launches.
func TestPhoneSourceToolsInstallNotice(t *testing.T) {
	asPhone(t)
	var ready atomic.Bool
	fakeSourceTools(t, func() unlock.ToolPaths { return sourceToolFixture(ready.Load()) })
	installSourceTools = func(context.Context, string, func(unlock.ToolProgress)) error {
		ready.Store(true)
		return nil
	}
	a := phoneApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	updates := make(chan func(), 1)
	a.sourceTools.run = func(fn func()) { updates <- fn }
	a.offerSourceToolsSetup()
	tt := phoneFrame(a)
	tt.Frame()
	if err := tt.Click("在线安装"); err != nil {
		t.Fatal(err)
	}
	if !a.sourceTools.installing || a.sourceTools.networkOpen {
		t.Fatal("the network notice should wait for installation to finish")
	}
	(<-updates)()
	tt.Frame()
	if a.sourceTools.setupOpen || !a.sourceTools.networkOpen {
		t.Fatal("successful setup did not advance to the network notice")
	}
	if err := tt.Click("我知道了"); err != nil {
		t.Fatal(err)
	}
	b := phoneApp()
	b.settings = loadSettingsFile(a.settings.path)
	b.offerSourceToolsSetup()
	if a.sourceTools.networkOpen || b.sourceTools.setupOpen || b.sourceTools.networkOpen {
		t.Fatal("acknowledged setup or network notice came back")
	}
}
