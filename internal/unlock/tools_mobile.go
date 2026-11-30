package unlock

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// The component is versioned independently. Keep this tag when releasing only
// the app; changing the runtime requires a new component version and artifact.
const androidToolsRelease = "https://github.com/MilkFrogDevGroup/milkfrog-music/releases/download/v0.3.2/"
const androidToolsDownloadLimit = 80 << 20

func androidToolsABI(arch string) string {
	switch arch {
	case "arm64":
		return "arm64-v8a"
	case "arm":
		return "armeabi-v7a"
	case "amd64":
		return "x86_64"
	}
	return ""
}

var androidToolsMirrors = [...]string{"ghfast.top", "gh-proxy.com"}

func trustedAndroidToolURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Port() != "" && u.Port() != "443" {
		return false
	}
	for _, mirror := range androidToolsMirrors {
		if u.Hostname() == mirror {
			return true
		}
	}
	return u.Hostname() == "release-assets.githubusercontent.com" || u.Hostname() == "objects.githubusercontent.com"
}

func downloadAndroidTools(ctx context.Context, client *http.Client, dest, abi string, progress func(ToolProgress), validate func(context.Context, string) error) error {
	if abi == "" {
		return errors.New("当前架构没有可用的补源组件")
	}
	var last error
	for _, mirror := range androidToolsMirrors {
		target := "https://" + mirror + "/" + androidToolsRelease + "milkfrog-source-tools-" + abi + ".apk"
		err := func() error {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
			if err != nil {
				return err
			}
			resp, err := client.Do(req)
			if err != nil {
				return errors.New("无法连接补源下载镜像")
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("补源镜像返回 HTTP %d", resp.StatusCode)
			}
			if resp.ContentLength > androidToolsDownloadLimit {
				return errors.New("补源组件大小超限")
			}
			f, err := os.Create(dest)
			if err != nil {
				return err
			}
			defer f.Close()
			var done int64
			var shown int64 = -1 << 20
			buf := make([]byte, 128<<10)
			for {
				n, readErr := resp.Body.Read(buf)
				done += int64(n)
				if done > androidToolsDownloadLimit {
					return errors.New("补源组件大小超限")
				}
				if _, err = f.Write(buf[:n]); err != nil {
					return err
				}
				if progress != nil && (done-shown >= 256<<10 || readErr == io.EOF) {
					shown = done
					progress(ToolProgress{Name: "Android 补源组件", Done: done, Total: resp.ContentLength})
				}
				if readErr == io.EOF {
					break
				}
				if readErr != nil {
					return errors.New("补源组件下载中断")
				}
			}
			if done == 0 || resp.ContentLength >= 0 && done != resp.ContentLength {
				return errors.New("补源组件下载不完整")
			}
			if err := f.Close(); err != nil {
				return err
			}
			if validate != nil {
				return validate(ctx, dest)
			}
			return nil
		}()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			return nil
		}
		last = err
	}
	return last
}

func installAndroid(ctx context.Context, root string, progress func(ToolProgress)) error {
	const sources = "MilkFrog Music signed Android component. See https://github.com/MilkFrogDevGroup/milkfrog-music/blob/v0.3.2/docs/android-source-tools.md for component versions, upstream sources and licenses."
	plugin := mygo.Native("milkfrogTools")
	return publishTools(ctx, root, sources, func(ctx context.Context, stage string, versions map[string]string) error {
		var component struct{ Bin, APK string }
		if err := plugin.Call(ctx, "detect", nil, &component); err != nil {
			return err
		}
		if component.Bin == "" {
			if progress != nil {
				progress(ToolProgress{Name: "检查系统安装权限"})
			}
			if err := plugin.Call(ctx, "allowInstall", nil, nil); err != nil {
				return err
			}
			client := toolHTTPClient()
			defer client.CloseIdleConnections()
			client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 || !trustedAndroidToolURL(req.URL) {
					return errors.New("补源镜像重定向不受信任")
				}
				return nil
			}
			apk := filepath.Join(stage, "component.apk")
			if err := downloadAndroidTools(ctx, client, apk, androidToolsABI(runtime.GOARCH), progress, func(ctx context.Context, path string) error {
				return plugin.Call(ctx, "verify", map[string]string{"path": path}, nil)
			}); err != nil {
				return err
			}
			if progress != nil {
				progress(ToolProgress{Name: "请在系统弹窗中确认安装补源组件"})
			}
			if err := plugin.Call(ctx, "install", map[string]string{"path": apk}, &component); err != nil {
				if ctx.Err() != nil {
					cancelCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer cancel()
					_ = plugin.Call(cancelCtx, "cancel", nil, nil)
				}
				return err
			}
			_ = os.Remove(apk)
		}
		if !filepath.IsAbs(component.Bin) || !filepath.IsAbs(component.APK) {
			return errors.New("补源组件未就绪")
		}
		if progress != nil {
			progress(ToolProgress{Name: "准备 Android 运行环境"})
		}
		if err := prepareAndroidTools(ctx, stage, component.Bin, component.APK); err != nil {
			return err
		}
		_ = os.Setenv("MILKFROG_ANDROID_TOOLS_BIN", component.Bin)
		versions["yt-dlp"] = "android-component-1"
		return nil
	})
}

func prepareAndroidTools(ctx context.Context, stage, bin, apk string) error {
	z, err := zip.OpenReader(apk)
	if err != nil {
		return err
	}
	defer z.Close()
	script, err := z.Open("assets/yt-dlp")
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
	for _, name := range []string{"python", "ffmpeg"} {
		if err := unpackAndroidRuntime(ctx, filepath.Join(bin, "lib"+name+".zip.so"), filepath.Join(stage, name)); err != nil {
			return fmt.Errorf("%s 运行环境：%w", name, err)
		}
	}
	// yt-dlp identifies the executables by these exact names. The symlinks
	// point at system-installed files, not executables in the writable tree.
	if err := os.Mkdir(filepath.Join(stage, "programs"), 0700); err != nil {
		return err
	}
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if err := os.Symlink(filepath.Join(bin, "lib"+name+".so"), filepath.Join(stage, "programs", name)); err != nil {
			return err
		}
	}
	paths := androidToolPaths(bin, filepath.Join(stage, "yt-dlp"))
	checks := []*exec.Cmd{
		androidPythonCommand(ctx, bin, paths, "--version"),
		androidToolCommand(ctx, paths, paths.FFmpeg, "-version"),
		androidToolCommand(ctx, paths, paths.FFprobe, "-version"),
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
		YtDlp: script, FFmpeg: filepath.Join(home, "programs", "ffmpeg"), FFprobe: filepath.Join(home, "programs", "ffprobe"),
		Runtime: filepath.Join(bin, "libqjs.so"), RuntimeName: "quickjs", androidHome: home, androidBin: bin,
	}
}

func selectAndroidTools(found ToolPaths, managed string) ToolPaths {
	if runtime.GOOS != "android" || len(found.Missing()) == 0 {
		return found
	}
	bin := os.Getenv("MILKFROG_ANDROID_TOOLS_BIN")
	script := managedToolPath(managed, "yt-dlp")
	if !filepath.IsAbs(bin) || script == "" {
		return found
	}
	t := androidToolPaths(bin, script)
	for _, path := range []string{t.FFmpeg, t.FFprobe, t.Runtime, filepath.Join(bin, "libpython.so"),
		filepath.Join(t.androidHome, "python", "usr", "etc", "tls", "cert.pem"),
		filepath.Join(t.androidHome, "ffmpeg", "usr", "lib", "libavcodec.so")} {
		if !fileExists(path) {
			return found
		}
	}
	return t
}

func androidPythonCommand(ctx context.Context, bin string, paths ToolPaths, args ...string) *exec.Cmd {
	return androidToolCommand(ctx, paths, filepath.Join(bin, "libpython.so"), append([]string{paths.YtDlp}, args...)...)
}

func androidToolCommand(ctx context.Context, paths ToolPaths, bin string, args ...string) *exec.Cmd {
	python := filepath.Join(paths.androidHome, "python", "usr")
	ffmpeg := filepath.Join(paths.androidHome, "ffmpeg", "usr")
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+filepath.Join(python, "lib")+":"+filepath.Join(ffmpeg, "lib"),
		"PYTHONHOME="+python, "SSL_CERT_FILE="+filepath.Join(python, "etc", "tls", "cert.pem"), "PYTHONDONTWRITEBYTECODE=1")
	cmd.WaitDelay = time.Second
	androidProcessGroup(cmd)
	return cmd
}

// Unpack only the signed APK's runtime archives, never an online archive here.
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
