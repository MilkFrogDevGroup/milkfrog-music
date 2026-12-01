package unlock

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	maxToolDownload = 256 << 20
	maxToolExpanded = 768 << 20
)

// ToolProgress is emitted only as work progresses; idle settings need no frames.
type ToolProgress struct {
	Name        string
	Done, Total int64
}

type toolAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}
type toolRelease struct {
	Tag    string      `json:"tag_name"`
	Assets []toolAsset `json:"assets"`
}
type toolPackage struct {
	repo, asset string
	files       []string
}
type toolInstaller struct{ client *http.Client }

var toolInstallLock = make(chan struct{}, 1)

// OnlineToolsSupported requires an installer for this platform and ABI.
func OnlineToolsSupported() bool {
	return (runtime.GOOS == "windows" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64")) || (runtime.GOOS == "android" && androidToolsABI(runtime.GOARCH) != "")
}

// InstallMissingTools rechecks availability before requesting anything. Every
// Windows executable is checked against the upstream SHA-256 digest; Android
// uses a separately downloaded component signed by the same key as the app.
// A single manifest publication makes the completed set visible. The old tools
// remain untouched, including any executable a playing song is still using.
func InstallMissingTools(ctx context.Context, root string, progress func(ToolProgress)) error {
	if !OnlineToolsSupported() {
		return errors.New("当前平台请使用系统包管理器或配置工具目录")
	}
	select {
	case toolInstallLock <- struct{}{}:
		defer func() { <-toolInstallLock }()
	case <-ctx.Done():
		return ctx.Err()
	}
	tools := DetectTools()
	if len(tools.Missing()) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	if runtime.GOOS == "android" {
		return installAndroid(ctx, root, progress)
	}
	client := toolHTTPClient()
	defer client.CloseIdleConnections()
	in := toolInstaller{client: client}
	return in.install(ctx, root, tools, runtime.GOARCH, progress)
}

func trustedToolURL(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	switch u.Hostname() {
	case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	}
	return false
}

func neededToolPackages(t ToolPaths, arch string) []toolPackage {
	var result []toolPackage
	yt, deno, ff := "yt-dlp.exe", "deno-x86_64-pc-windows-msvc.zip", "ffmpeg-master-latest-win64-lgpl.zip"
	if arch == "arm64" {
		yt, deno, ff = "yt-dlp_arm64.exe", "deno-aarch64-pc-windows-msvc.zip", "ffmpeg-master-latest-winarm64-lgpl.zip"
	}
	if t.YtDlp == "" {
		result = append(result, toolPackage{"yt-dlp/yt-dlp", yt, []string{"yt-dlp.exe"}})
	}
	if !DesktopDirectAudio && (t.FFmpeg == "" || t.FFprobe == "") {
		result = append(result, toolPackage{"FFmpeg-Builds/FFmpeg-Builds", ff, []string{"ffmpeg.exe", "ffprobe.exe"}})
	}
	if t.Runtime == "" {
		result = append(result, toolPackage{"denoland/deno", deno, []string{"deno.exe"}})
	}
	return result
}

func (in toolInstaller) install(ctx context.Context, root string, tools ToolPaths, arch string, progress func(ToolProgress)) error {
	const sources = "Downloaded directly from upstream GitHub releases; SHA-256 verified. yt-dlp: github.com/yt-dlp/yt-dlp (GPLv3+ standalone); FFmpeg: github.com/FFmpeg-Builds/FFmpeg-Builds (LGPL build); Deno: github.com/denoland/deno (MIT). See each upstream repository for licenses and sources."
	return in.installPackages(ctx, root, neededToolPackages(tools, arch), sources, nil, progress)
}

func (in toolInstaller) installPackages(ctx context.Context, root string, packages []toolPackage, sources string, prepare func(context.Context, string) error, progress func(ToolProgress)) error {
	if len(packages) == 0 {
		return nil
	}
	return publishTools(ctx, root, sources, func(ctx context.Context, stage string, versions map[string]string) error {
		var err error
		for _, pkg := range packages {
			if err = ctx.Err(); err != nil {
				return err
			}
			if progress != nil {
				progress(ToolProgress{Name: "查询 " + pkg.files[0]})
			}
			asset, tag, e := in.release(ctx, pkg)
			if e != nil {
				return fmt.Errorf("%s：%w", pkg.files[0], e)
			}
			archive := filepath.Join(stage, "download.part")
			if err = in.download(ctx, asset, archive, pkg.files[0], progress); err != nil {
				return fmt.Errorf("%s：%w", pkg.files[0], err)
			}
			if strings.HasSuffix(pkg.asset, ".zip") {
				err = extractToolZip(ctx, archive, stage, pkg.files)
			} else {
				err = os.Rename(archive, filepath.Join(stage, pkg.files[0]))
			}
			if err != nil {
				return fmt.Errorf("%s：安装包无效或无法解压", pkg.files[0])
			}
			_ = os.Remove(archive)
			for _, file := range pkg.files {
				versions[file] = tag
			}
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if prepare != nil {
			return prepare(ctx, stage)
		}
		return nil
	})
}

func publishTools(ctx context.Context, root, sources string, prepare func(context.Context, string, map[string]string) error) error {
	if strings.TrimSpace(root) == "" {
		return errors.New("未配置 MilkFrog Music 工具目录")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return errors.New("无法创建 MilkFrog Music 工具目录")
	}
	stage, err := os.MkdirTemp(root, ".pending-")
	if err != nil {
		return err
	}
	// stage is newly created inside the resolved private tools root, never user input.
	defer func() {
		if rel, e := filepath.Rel(root, stage); stage != "" && e == nil && rel != "." && filepath.IsLocal(rel) {
			_ = os.RemoveAll(stage)
		}
	}()
	installed := readToolManifest(root)
	versions := make(map[string]string)
	if err = prepare(ctx, stage, versions); err != nil {
		return err
	}

	// Directory names never come from downloaded metadata.
	version := "installed-" + strings.TrimPrefix(filepath.Base(stage), ".pending-")
	final := filepath.Join(root, version)
	info, _ := json.MarshalIndent(struct {
		Versions map[string]string `json:"versions"`
		Note     string            `json:"note"`
	}{versions, sources}, "", "  ")
	if err = os.WriteFile(filepath.Join(stage, "SOURCES.json"), info, 0600); err != nil {
		return err
	}
	if err = os.Rename(stage, final); err != nil {
		return err
	}
	stage = final // remove the new set on failure, but never a previously published set
	for file := range versions {
		installed[strings.TrimSuffix(file, ".exe")] = filepath.Join(version, file)
	}
	data, err := json.Marshal(installed)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(root, ".manifest-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Rename(tmp.Name(), filepath.Join(root, "installed.json")); err != nil {
		return err
	}
	stage = "" // manifest owns the new set now; never remove it while it can be used
	SetManagedToolDir(root)
	return nil
}

func (in toolInstaller) get(ctx context.Context, target string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil || !trustedToolURL(req.URL) {
		return nil, errors.New("下载地址不受信任")
	}
	req.Header.Set("User-Agent", "MilkFrog-Music-Tool-Installer")
	if req.URL.Hostname() == "api.github.com" {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	resp, err := in.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("无法连接下载服务器，请检查网络后重试")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("下载服务器返回 HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func (in toolInstaller) release(ctx context.Context, pkg toolPackage) (toolAsset, string, error) {
	resp, err := in.get(ctx, "https://api.github.com/repos/"+pkg.repo+"/releases/latest")
	if err != nil {
		return toolAsset{}, "", err
	}
	defer resp.Body.Close()
	var release toolRelease
	data, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(data) > 2<<20 || json.Unmarshal(data, &release) != nil {
		return toolAsset{}, "", errors.New("无法解析工具版本信息")
	}
	for _, asset := range release.Assets {
		if asset.Name != pkg.asset {
			continue
		}
		hash, err := hex.DecodeString(strings.TrimPrefix(asset.Digest, "sha256:"))
		u, urlErr := url.Parse(asset.URL)
		prefix := "https://github.com/" + pkg.repo + "/releases/download/"
		if err != nil || len(hash) != sha256.Size || !strings.HasPrefix(asset.Digest, "sha256:") || asset.Size <= 0 || asset.Size > maxToolDownload || urlErr != nil || !trustedToolURL(u) || !strings.HasPrefix(asset.URL, prefix) {
			return toolAsset{}, "", errors.New("上游未提供可信校验信息或安装包超限")
		}
		return asset, release.Tag, nil
	}
	return toolAsset{}, "", errors.New("上游没有当前系统适用的安装包")
}

func (in toolInstaller) download(ctx context.Context, asset toolAsset, path, name string, progress func(ToolProgress)) error {
	resp, err := in.get(ctx, asset.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxToolDownload {
		return errors.New("安装包大小超限")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	var done int64
	var shown int64 = -1 << 20
	buf := make([]byte, 128<<10)
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > asset.Size || done > maxToolDownload {
				return errors.New("安装包大小不匹配")
			}
			if _, err = f.Write(buf[:n]); err != nil {
				return err
			}
			h.Write(buf[:n])
			if progress != nil && (done-shown >= 256<<10 || done == asset.Size) {
				shown = done
				progress(ToolProgress{Name: name, Done: done, Total: asset.Size})
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("下载中断，请重试")
		}
	}
	if done != asset.Size || "sha256:"+hex.EncodeToString(h.Sum(nil)) != asset.Digest {
		return errors.New("安装包 SHA-256 校验失败，请重试")
	}
	return f.Close()
}

func extractToolZip(ctx context.Context, path, dir string, names []string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	found := make(map[string]bool)
	var total uint64
	for _, f := range z.File {
		// Ignore archive paths entirely: copy only exact allowlisted basenames.
		name := filepath.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		wanted := false
		for _, n := range names {
			if name == n {
				wanted = true
			}
		}
		if !wanted {
			continue
		}
		total += f.UncompressedSize64
		if found[name] || f.UncompressedSize64 == 0 || f.UncompressedSize64 > maxToolExpanded || total > maxToolExpanded || f.Mode()&os.ModeSymlink != 0 {
			return errors.New("invalid archive entry")
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		r, e := f.Open()
		if e != nil {
			return e
		}
		out, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if e != nil {
			r.Close()
			return e
		}
		n, e := io.Copy(out, io.LimitReader(&contextToolReader{ctx: ctx, r: r}, int64(f.UncompressedSize64)+1))
		closeErr := out.Close()
		r.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		if n != int64(f.UncompressedSize64) {
			return errors.New("invalid entry size")
		}
		found[name] = true
	}
	for _, name := range names {
		if !found[name] {
			return errors.New("missing executable")
		}
	}
	return nil
}

type contextToolReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *contextToolReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func readToolManifest(root string) map[string]string {
	result := make(map[string]string)
	if root == "" {
		return result
	}
	f, err := os.Open(filepath.Join(root, "installed.json"))
	if err != nil {
		return result
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (64<<10)+1))
	if err != nil || len(data) > 64<<10 || json.Unmarshal(data, &result) != nil || result == nil {
		return make(map[string]string)
	}
	return result
}

func managedToolPath(root, name string) string {
	relative := readToolManifest(root)[name]
	if root == "" || relative == "" || !filepath.IsLocal(relative) {
		return ""
	}
	path := filepath.Join(root, relative)
	if fileExists(path) {
		return path
	}
	return ""
}
