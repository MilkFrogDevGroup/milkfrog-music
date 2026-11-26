package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type toolEnvironment struct {
	ABI    string `json:"abi"`
	Root   string `json:"root"`
	Native string `json:"native"`
	Cache  string `json:"cache"`
}

//go:embed assets/youtube_audio.py
var youtubeAudioScript []byte

const toolBundle = "python-audio-2026.11.24"

type toolArchive struct {
	name, hash string
	size       int64
	path       string
}

var toolArchives = []toolArchive{
	{"library", "579b5fb480892b1abc2b218c2089699d52759cc8d7ba256bf876453f0365faef", 59213110, "io/github/junkfood02/youtubedl-android/library/0.18.1/library-0.18.1.aar"},
	{"yt-dlp", "e9188e0c559905f7ee05acc1ba0b6fb3f310e7565bf6dea5f62b5300e0775e35", 3186416, "packages/30/1e/f4bf64ca733135e609696c6df77a6c22c6d4909b6e293e4563ae51ea335c/yt_dlp-2026.11.23-py3-none-any.whl"},
	{"yt-dlp-ejs", "79300e5fca7f937a1eeede11f0456862c1b41107ce1d726871e0207424f4bdb4", 53443, "packages/e3/bd/520769863744b669440a924271a6159ddd82ad5ae26b4ac4d4b69e9f8d44/yt_dlp_ejs-0.8.0-py3-none-any.whl"},
	{"certifi", "7422df25243767b9877031a2248cb14d09ddac9beee846f4cef3d5c9191d488f", 127913, "packages/6d/39/5eec3296860b94ac20bb8ed807725b88f6adfab3f343df592afd975f5f86/certifi-2026.11.20-py3-none-any.whl"},
}

func toolURL(a toolArchive, mirror bool) string {
	base := "https://files.pythonhosted.org/"
	if a.name == "library" {
		base = "https://repo.maven.apache.org/maven2/"
		if mirror {
			base = "https://maven.aliyun.com/repository/central/"
		}
	} else if mirror {
		base = "https://mirrors.aliyun.com/pypi/"
	}
	return base + a.path
}

type progressWriter struct {
	ctx    context.Context
	out    io.Writer
	done   int64
	notify func(int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.out.Write(b)
	p.done += int64(n)
	if p.notify != nil {
		p.notify(p.done)
	}
	return n, err
}
func downloadTool(ctx context.Context, client *http.Client, url, path, hash string, expected int64, notify func(int64)) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("下载返回 HTTP %d", res.StatusCode)
	}
	if res.ContentLength > 0 && res.ContentLength != expected {
		return fmt.Errorf("归档大小与固定版本不符")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(path)
		}
	}()
	h := sha256.New()
	p := &progressWriter{ctx: ctx, out: io.MultiWriter(f, h), notify: notify}
	_, err = io.Copy(p, io.LimitReader(res.Body, expected+1))
	if err != nil {
		return err
	}
	if p.done != expected {
		return fmt.Errorf("归档下载不完整：%d / %d", p.done, expected)
	}
	if hex.EncodeToString(h.Sum(nil)) != hash {
		return fmt.Errorf("SHA-256 校验失败，归档已拒绝")
	}
	return f.Close()
}

// cleanArchivePath accepts only relative paths inside one private staging tree.
func cleanArchivePath(root, name string) (string, error) {
	if strings.Contains(name, "\\") || strings.ContainsRune(name, 0) || filepath.IsAbs(name) {
		return "", fmt.Errorf("非法归档路径 %q", name)
	}
	clean := filepath.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") || clean == "." {
		return "", fmt.Errorf("归档路径越界 %q", name)
	}
	return filepath.Join(root, clean), nil
}
func noSymlinkParents(root, path string) error {
	for parent := filepath.Dir(path); parent != root; parent = filepath.Dir(parent) {
		if parent == filepath.Dir(parent) {
			return errors.New("归档父目录越界")
		}
		st, err := os.Lstat(parent)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && st.Mode()&os.ModeSymlink != 0 {
			return errors.New("归档父目录含符号链接")
		}
	}
	return nil
}
func extractToolZip(ctx context.Context, reader *zip.Reader, root string) error {
	if len(reader.File) > 5000 {
		return errors.New("归档条目过多")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	var links []*zip.File
	seen := map[string]bool{}
	var expanded uint64
	for _, entry := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		target, err := cleanArchivePath(root, entry.Name)
		if err != nil {
			return err
		}
		if seen[target] {
			return fmt.Errorf("重复归档路径 %s", entry.Name)
		}
		seen[target] = true
		expanded += entry.UncompressedSize64
		if expanded > 256<<20 {
			return errors.New("归档展开大小超出限制")
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			links = append(links, entry)
			continue
		}
		if entry.FileInfo().IsDir() {
			if err = os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("不支持的归档条目 %s", entry.Name)
		}
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		input, err := entry.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			input.Close()
			return err
		}
		_, copyErr := io.Copy(&progressWriter{ctx: ctx, out: output}, input)
		closeErr := output.Close()
		input.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	// Write links last: no file writes may follow archive-created symlinks.
	for _, entry := range links {
		if err := ctx.Err(); err != nil {
			return err
		}
		target, _ := cleanArchivePath(root, entry.Name)
		if err := noSymlinkParents(root, target); err != nil {
			return err
		}
		input, err := entry.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(input, 4097))
		input.Close()
		if err != nil {
			return err
		}
		if len(b) > 4096 {
			return errors.New("符号链接过长")
		}
		link := string(b)
		if filepath.IsAbs(link) || strings.ContainsAny(link, "\\\x00") {
			return errors.New("非法符号链接")
		}
		rel, err := filepath.Rel(root, filepath.Join(filepath.Dir(target), link))
		if err != nil {
			return err
		}
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return errors.New("符号链接越界")
		}
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if err = os.Symlink(link, target); err != nil {
			return err
		}
	}
	return nil
}
func unpackPayload(ctx context.Context, archive, stage, name string) error {
	outer, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer outer.Close()
	payload := "jni/arm64-v8a/lib" + name + ".zip.so"
	for _, entry := range outer.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Name == payload {
			if entry.UncompressedSize64 > 64<<20 {
				return errors.New("资源超过大小限制")
			}
			input, err := entry.Open()
			if err != nil {
				return err
			}
			path := filepath.Join(stage, "yt-dlp")
			if entry.Name == payload {
				path = filepath.Join(stage, name+".zip")
			}
			output, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				input.Close()
				return err
			}
			_, err = io.Copy(&progressWriter{ctx: ctx, out: output}, input)
			closeErr := output.Close()
			input.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
		}
	}
	path := filepath.Join(stage, name+".zip")
	inner, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	err = extractToolZip(ctx, &inner.Reader, filepath.Join(stage, name))
	inner.Close()
	os.Remove(path)
	return err
}
func toolCommandEnv(e toolEnvironment, root string) []string {
	return append(os.Environ(), "LD_LIBRARY_PATH="+root+"/python/usr/lib", "PYTHONPATH="+filepath.Join(root, "packages"), "PYTHONNOUSERSITE=1", "PYTHONHOME="+root+"/python/usr", "HOME="+root+"/python/usr", "SSL_CERT_FILE="+root+"/packages/certifi/cacert.pem", "TMPDIR="+e.Cache)
}
func probeTools(ctx context.Context, e toolEnvironment, root string) (string, error) {
	env := toolCommandEnv(e, root)
	probes := []struct {
		name, bin string
		args      []string
	}{
		{"Python", "libpython.so", []string{"--version"}},
		{"yt-dlp", "libpython.so", []string{"-m", "yt_dlp", "--version"}},
		{"Python 音轨模块", "libpython.so", []string{filepath.Join(root, "youtube_audio.py"), "--probe"}},
		{"QuickJS", "libqjs.so", []string{"-e", "console.log('ready')"}},
	}
	var versions []string
	for _, probe := range probes {
		timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
		cmd := exec.CommandContext(timeout, filepath.Join(e.Native, probe.bin), probe.args...)
		cmd.Env = env
		out := &limitedOutput{}
		cmd.Stdout = out
		cmd.Stderr = out
		err := cmd.Run()
		cancel()
		text := strings.TrimSpace(string(out.b))
		if err != nil {
			return "", fmt.Errorf("%s 检测失败：%v · %s", probe.name, err, text)
		}
		versions = append(versions, probe.name+" · "+strings.Split(text, "\n")[0])
	}
	return strings.Join(versions, "\n"), nil
}

type limitedOutput struct{ b []byte }

func (o *limitedOutput) Write(p []byte) (int, error) {
	n := len(p)
	if len(o.b) < 4096 {
		o.b = append(o.b, p[:min(len(p), 4096-len(o.b))]...)
	}
	return n, nil
}
func treeSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if st, e := d.Info(); e == nil {
				total += st.Size()
			}
		}
		return nil
	})
	return total
}
func installedTools(ctx context.Context, e toolEnvironment) (toolState, error) {
	if e.ABI != "arm64-v8a" {
		return toolState{}, fmt.Errorf("当前 demo 工具包仅支持 ARM64，设备为 %s", e.ABI)
	}
	root := filepath.Join(e.Root, "current")
	meta, err := os.ReadFile(filepath.Join(root, "installed.json"))
	if os.IsNotExist(err) {
		return toolState{Stage: "尚未安装"}, nil
	}
	if err != nil {
		return toolState{}, err
	}
	var installed struct {
		Bundle string `json:"bundle"`
	}
	if json.Unmarshal(meta, &installed) != nil || installed.Bundle != toolBundle {
		return toolState{Stage: "需要更新为 Python 独立音轨方案（不再安装 FFmpeg）"}, nil
	}
	versions, err := probeTools(ctx, e, root)
	if err != nil {
		return toolState{}, err
	}
	return toolState{Ready: true, Stage: "工具已就绪", Versions: versions, Size: treeSize(root)}, nil
}
func installTools(ctx context.Context, e toolEnvironment, mirror bool, report func(toolState)) (toolState, error) {
	if e.ABI != "arm64-v8a" {
		return toolState{}, fmt.Errorf("工具安装仅支持 ARM64，当前为 %s", e.ABI)
	}
	if err := os.MkdirAll(e.Root, 0700); err != nil {
		return toolState{}, err
	}
	stage, err := os.MkdirTemp(e.Root, ".install-")
	if err != nil {
		return toolState{}, err
	}
	defer os.RemoveAll(stage)
	var total int64
	for _, archive := range toolArchives {
		total += archive.size
	}
	var downloaded int64
	client := &http.Client{Timeout: 20 * time.Minute}
	for _, archive := range toolArchives {
		filename := filepath.Join(stage, archive.name+".aar")
		last := time.Time{}
		report(toolState{Busy: true, Stage: "下载并校验 " + archive.name, Done: downloaded, Total: total})
		err = downloadTool(ctx, client, toolURL(archive, mirror), filename, archive.hash, archive.size, func(n int64) {
			if time.Since(last) > 200*time.Millisecond {
				last = time.Now()
				report(toolState{Busy: true, Stage: "下载并校验 " + archive.name, Done: downloaded + n, Total: total})
			}
		})
		if err != nil {
			return toolState{}, err
		}
		downloaded += archive.size
		report(toolState{Busy: true, Stage: "正在展开 " + archive.name, Done: downloaded, Total: total})
		if archive.name == "library" {
			err = unpackPayload(ctx, filename, stage, "python")
		} else {
			var wheel *zip.ReadCloser
			wheel, err = zip.OpenReader(filename)
			if err == nil {
				err = extractToolZip(ctx, &wheel.Reader, filepath.Join(stage, "packages"))
				wheel.Close()
			}
		}
		if err != nil {
			return toolState{}, err
		}
		os.Remove(filename)
	}
	if err = os.WriteFile(filepath.Join(stage, "youtube_audio.py"), youtubeAudioScript, 0600); err != nil {
		return toolState{}, err
	}
	report(toolState{Busy: true, Stage: "实际运行工具，检测版本", Done: total, Total: total})
	versions, err := probeTools(ctx, e, stage)
	if err != nil {
		return toolState{}, err
	}
	metadata, _ := json.Marshal(map[string]string{"bundle": toolBundle, "versions": versions})
	if err = os.WriteFile(filepath.Join(stage, "installed.json"), metadata, 0600); err != nil {
		return toolState{}, err
	}
	if err = ctx.Err(); err != nil {
		return toolState{}, err
	}
	current := filepath.Join(e.Root, "current")
	old := filepath.Join(e.Root, "previous")
	if _, err = os.Stat(old); err == nil {
		return toolState{}, errors.New("发现待恢复安装，请重新打开应用后重试")
	}
	if err = os.Rename(current, old); err != nil && !os.IsNotExist(err) {
		return toolState{}, err
	}
	if err = os.Rename(stage, current); err != nil {
		_ = os.Rename(old, current)
		return toolState{}, err
	}
	_ = os.RemoveAll(old)
	return toolState{Ready: true, Stage: "安装完成 · 所有工具检测通过", Versions: versions, Size: treeSize(current)}, nil
}
func recoverTools(root string) error {
	current, old := filepath.Join(root, "current"), filepath.Join(root, "previous")
	if _, err := os.Stat(old); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := os.Stat(current); os.IsNotExist(err) {
		return os.Rename(old, current)
	} else if err != nil {
		return err
	}
	return os.RemoveAll(old)
}
