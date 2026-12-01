package unlock

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Android executes only the runtime shipped with the main app. The package
// manager extracts executable libraries into its read-only native directory.
func bundledAndroidTools() (bin, apk string, ok bool) {
	if runtime.GOOS != "android" {
		return "", "", false
	}
	bin = os.Getenv("MILKFROG_ANDROID_TOOLS_BIN")
	apk = os.Getenv("MILKFROG_ANDROID_TOOLS_APK")
	return bin, apk, filepath.IsAbs(bin) && filepath.IsAbs(apk)
}

func installAndroid(ctx context.Context, root string, progress func(ToolProgress)) error {
	bin, apk, ok := bundledAndroidTools()
	if !ok {
		return errors.New("当前安装包未内置 YouTube 补源运行环境")
	}
	const sources = "Bundled with MilkFrog Music. See docs/android-source-tools.md for sources and licenses."
	return publishTools(ctx, root, sources, func(ctx context.Context, stage string, versions map[string]string) error {
		if progress != nil {
			progress(ToolProgress{Name: "正在初始化内置补源工具…"})
		}
		if err := prepareAndroidTools(ctx, stage, bin, apk); err != nil {
			return err
		}
		// A package update gets a new APK path. Do not pair its runtime with
		// the script or Python libraries from a previous package.
		if err := os.WriteFile(filepath.Join(stage, "app-path"), []byte(apk), 0600); err != nil {
			return err
		}
		versions["yt-dlp"] = "bundled"
		return nil
	})
}

func prepareAndroidTools(ctx context.Context, stage, bin, apk string) error {
	z, err := zip.OpenReader(apk)
	if err != nil {
		return err
	}
	defer z.Close()
	script, err := z.Open("assets/milkfrog-tools/yt-dlp")
	if err != nil {
		return err
	}
	defer script.Close()
	f, err := os.OpenFile(filepath.Join(stage, "yt-dlp"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(&contextToolReader{ctx, script}, (8<<20)+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 || n > 8<<20 {
		return errors.New("补源脚本大小无效")
	}
	if err := unpackAndroidRuntime(ctx, filepath.Join(bin, "libpython.zip.so"), filepath.Join(stage, "python")); err != nil {
		return fmt.Errorf("Python 运行环境：%w", err)
	}
	paths := androidToolPaths(bin, filepath.Join(stage, "yt-dlp"))
	checks := []*exec.Cmd{
		androidPythonCommand(ctx, bin, paths, "--version"),
		androidToolCommand(ctx, paths, paths.Runtime, "-e", "1+1"),
	}
	for _, cmd := range checks {
		if output, err := cmd.CombinedOutput(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("Android 工具无法运行（%s）：%w %s", filepath.Base(cmd.Path), err, tail(string(output), 160))
		}
	}
	return nil
}

func androidToolPaths(bin, script string) ToolPaths {
	home := filepath.Dir(script)
	return ToolPaths{
		YtDlp:   script,
		Runtime: filepath.Join(bin, "libqjs.so"), RuntimeName: "quickjs", androidHome: home, androidBin: bin,
	}
}

func selectAndroidTools(found ToolPaths, managed string) ToolPaths {
	if runtime.GOOS != "android" {
		return found
	}
	bin, apk, ok := bundledAndroidTools()
	if !ok {
		return ToolPaths{}
	}
	return preparedAndroidToolPaths(managed, bin, apk)
}

func preparedAndroidToolPaths(managed, bin, apk string) ToolPaths {
	script := managedToolPath(managed, "yt-dlp")
	if script == "" {
		return ToolPaths{}
	}
	marker, err := os.ReadFile(filepath.Join(filepath.Dir(script), "app-path"))
	if err != nil || string(marker) != apk {
		return ToolPaths{}
	}
	t := androidToolPaths(bin, script)
	for _, path := range []string{t.Runtime, filepath.Join(bin, "libpython.so"),
		filepath.Join(t.androidHome, "python", "usr", "etc", "tls", "cert.pem")} {
		if !fileExists(path) {
			return ToolPaths{}
		}
	}
	return t
}

func androidPythonCommand(ctx context.Context, bin string, paths ToolPaths, args ...string) *exec.Cmd {
	return androidToolCommand(ctx, paths, filepath.Join(bin, "libpython.so"), append([]string{paths.YtDlp}, args...)...)
}

func androidToolCommand(ctx context.Context, paths ToolPaths, bin string, args ...string) *exec.Cmd {
	python := filepath.Join(paths.androidHome, "python", "usr")
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+filepath.Join(python, "lib"),
		"PYTHONHOME="+python, "SSL_CERT_FILE="+filepath.Join(python, "etc", "tls", "cert.pem"), "PYTHONDONTWRITEBYTECODE=1")
	cmd.WaitDelay = time.Second
	androidProcessGroup(cmd)
	return cmd
}

// Unpack only the runtime archive shipped in the main APK.
// Create symlinks last so none can redirect an extraction write.
func unpackAndroidRuntime(ctx context.Context, archive, dir string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	var total uint64
	links := make(map[string]string)
	for _, f := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !filepath.IsLocal(f.Name) || f.UncompressedSize64 > maxToolExpanded-total {
			return errors.New("运行环境包含无效文件")
		}
		total += f.UncompressedSize64
		path := filepath.Join(dir, f.Name)
		if f.Mode().IsDir() {
			if err := os.MkdirAll(path, 0700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			target, err := io.ReadAll(io.LimitReader(r, 4097))
			r.Close()
			// The packaged links are all relative and stay in the runtime tree.
			rel, relErr := filepath.Rel(dir, filepath.Join(filepath.Dir(path), string(target)))
			if err != nil || len(target) == 0 || len(target) > 4096 || filepath.IsAbs(string(target)) || relErr != nil || !filepath.IsLocal(rel) || strings.ContainsRune(string(target), '\x00') {
				return errors.New("运行环境包含无效链接")
			}
			links[path] = string(target)
			continue
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			r.Close()
			return err
		}
		_, err = io.Copy(out, &contextToolReader{ctx, r})
		r.Close()
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	for path, target := range links {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.Symlink(target, path); err != nil {
			return err
		}
	}
	return nil
}
