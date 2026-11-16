package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/island"
)

// The lyric island is set in the listener's system font, unless they
// download 霞鹜文楷: a handwritten face, kept in the user data directory and
// registered on its first use. The app does not carry it: embedding it made
// every download 13 MB bigger (see docs/lyrics-island.md).

// An islandFont is a font the island can be set in without the app shipping
// it.
type islandFont struct {
	name   string // what the settings call it
	file   string // what it is kept as
	url    string // where it comes from
	sha256 string // what it must be
	size   int64  // how big it is
}

// extendedIslandFont is the font the listener can download: LXGW WenKai's
// whole face, the one the app used to carry, so that a song in Chinese,
// Japanese or Korean is set the same way.
var extendedIslandFont = islandFont{
	name:   "霞鹜文楷",
	file:   "lxgw-wenkai.ttf",
	url:    "https://github.com/lxgw/LxgwWenKai/releases/download/v1.530/LXGWWenKai-Regular.ttf",
	sha256: "2d73eea94ad808999d90c0000c239a84a33b09d4bc6ab6c5b8bbf1eda8a7fc8b",
	size:   25928940,
}

// errIslandFontDigest says a download came in other than the font asked for.
var errIslandFontDigest = errors.New("the download is not the font")

// islandFontDir is where the downloaded font is kept; the tests replace it.
var islandFontDir = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "fonts"), nil
}

// installIslandFont downloads the font, through a .part file, calling got
// with how far it is; the tests replace it.
var installIslandFont = func(ctx context.Context, got func(done, total int64)) error {
	f := extendedIslandFont
	dir, err := islandFontDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, f.file)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url, nil)
	if err != nil {
		return err
	}
	// The size comes as the file is, not as compressed as it travels.
	req.Header.Set("Accept-Encoding", "identity")
	res, err := islandFontClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", f.url, res.Status)
	}
	total := res.ContentLength
	if total <= 0 {
		total = f.size
	}
	part := path + ".part"
	out, err := os.Create(part)
	if err != nil {
		return err
	}
	// A download that stops, or is not the font, leaves nothing behind:
	// the next try starts over rather than going on from a broken file.
	fail := func(err error) error {
		out.Close()
		os.Remove(part)
		return err
	}
	h := sha256.New()
	buf := make([]byte, 128<<10)
	var done int64
	for {
		n, readErr := res.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return fail(err)
			}
			h.Write(buf[:n])
			done += int64(n)
			got(done, total)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fail(readErr)
		}
	}
	if err := out.Close(); err != nil {
		os.Remove(part)
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != f.sha256 {
		os.Remove(part)
		return errIslandFontDigest
	}
	return os.Rename(part, path)
}

// islandFontClient reads the font: a download that takes minutes on a slow
// line is not a request that timed out.
var islandFontClient = &http.Client{Timeout: 5 * time.Minute}

// islandFontState is the downloaded font's: whether it is installed, and how
// far a download of it is.
type islandFontState struct {
	checked     bool // the disk was looked at
	installed   bool
	downloading bool
	done, total int64
	err         string
	cancel      context.CancelFunc
	// run brings what the download finds to the main thread: a.post. The
	// tests without a window replace it.
	run func(func())
}

// islandFontPath is where the downloaded font is kept.
func islandFontPath() (string, error) {
	dir, err := islandFontDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, extendedIslandFont.file), nil
}

// islandFontReady reports whether the downloaded font is on disk, looking
// once: it was checked against its digest when it came in.
func (a *app) islandFontReady() bool {
	f := &a.islandFont
	if !f.checked {
		f.checked = true
		if path, err := islandFontPath(); err == nil {
			if info, err := os.Stat(path); err == nil {
				f.installed = info.Size() == extendedIslandFont.size
			}
		}
	}
	return f.installed
}

// useIslandFont registers the downloaded font with the text system, once, so
// that the island shapes its next lines with it.
func (a *app) useIslandFont() bool {
	f := &a.islandFont
	if island.InUse() {
		return true
	}
	if !a.islandFontReady() {
		return false
	}
	path, err := islandFontPath()
	if err != nil {
		f.err = "无法读取字体"
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		f.err = "无法读取字体"
		return false
	}
	if err := island.Register(data); err != nil {
		f.err = "字体文件已损坏，删除后重新下载"
		return false
	}
	f.err = ""
	return true
}

// islandFamily is the list of families the lyric island shapes with,
// registering the downloaded font the first time it is wanted.
func (a *app) islandFamily() string {
	if a.settings.IslandFont == "wenkai" {
		a.useIslandFont()
	}
	if a.settings.IslandFont != "wenkai" {
		// Explicit system choice overrides global; the default follows global.
		system := island.SystemFamily()
		if a.settings.IslandFont != "system" && strings.TrimSpace(a.settings.FontFamily) != "" {
			return a.settings.FontFamily + ", " + system
		}
		return system
	}
	return island.Family()
}

// applyIslandFont does what the settings' choice needs: the download the
// first time, the font already on disk, or back to the system's.
func (a *app) applyIslandFont() {
	f := &a.islandFont
	if a.settings.IslandFont != "wenkai" {
		a.cancelIslandFontDownload()
		if island.InUse() {
			island.Release()
			a.redraw()
		}
		return
	}
	if a.useIslandFont() || f.downloading || f.err != "" {
		return // there, on its way, or waiting for a retry
	}
	a.startIslandFontDownload()
}

// startIslandFontDownload downloads the extended font, the settings showing
// how far it is as it goes.
func (a *app) startIslandFontDownload() {
	f := &a.islandFont
	if f.downloading || a.settings.IslandFont != "wenkai" {
		return
	}
	if _, err := islandFontPath(); err != nil {
		f.err = "无法保存字体"
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.downloading, f.err, f.cancel = true, "", cancel
	f.done, f.total = 0, extendedIslandFont.size
	run := f.run
	if run == nil {
		run = a.post
	}
	go func() {
		// Shown in steps of a megabyte: the download reads far smaller
		// pieces.
		var shown int64
		err := installIslandFont(ctx, func(done, total int64) {
			if done-shown < 1<<20 && done < total {
				return
			}
			shown = done
			run(func() {
				f.done, f.total = done, total
				a.invalidateSettings()
			})
		})
		run(func() {
			f.downloading, f.cancel = false, nil
			switch {
			case err == nil:
				f.installed, f.checked = true, true
				a.useIslandFont()
			case ctx.Err() != nil:
			default:
				f.err = "下载失败，请检查网络后重试"
			}
			a.invalidateSettings()
			a.redraw()
		})
	}()
}

// cancelIslandFontDownload stops the download: what came in is dropped.
func (a *app) cancelIslandFontDownload() {
	if f := &a.islandFont; f.cancel != nil {
		f.cancel()
	}
}

// deleteIslandFont removes the downloaded font and goes back to the
// system's.
func (a *app) deleteIslandFont() {
	f := &a.islandFont
	a.cancelIslandFontDownload()
	island.Release()
	if path, err := islandFontPath(); err == nil {
		os.Remove(path)
	}
	f.installed, f.checked, f.err = false, true, ""
	a.settings.IslandFont = "system"
	a.settings.save()
	a.redraw()
}

// invalidateSettings redraws the settings window, if it shows.
func (a *app) invalidateSettings() {
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
	}
}

// islandFontDesc says how the lyrics' font is, for the settings' row.
func (a *app) islandFontDesc() string {
	f := &a.islandFont
	size := megabytes(extendedIslandFont.size)
	switch {
	case f.downloading:
		return fmt.Sprintf("正在下载%s：%s / %s", extendedIslandFont.name, megabytes(f.done), megabytes(f.total))
	case f.err != "" && a.settings.IslandFont == "wenkai":
		return f.err
	case a.settings.IslandFont != "wenkai":
		chosen := "跟随全局字体"
		if a.settings.IslandFont == "system" {
			chosen = "使用系统字体"
		}
		if a.islandFontReady() {
			return chosen + "；" + extendedIslandFont.name + "已下载，占用 " + size
		}
		return chosen + "；" + extendedIslandFont.name + "为手写体，约 " + size + "，下载后词岛用它"
	case a.islandFontReady():
		return extendedIslandFont.name + "，已下载，占用 " + size
	default:
		return extendedIslandFont.name + "，约 " + size + "，下载后词岛用它"
	}
}

// islandFontAction is what the settings' button beside the font's choice
// does, or "" when there is nothing to do.
func (a *app) islandFontAction() string {
	f := &a.islandFont
	switch {
	case f.downloading:
		return "取消"
	case f.err != "" && a.settings.IslandFont == "wenkai":
		return "重试"
	case a.islandFontReady():
		return "删除"
	}
	return ""
}
