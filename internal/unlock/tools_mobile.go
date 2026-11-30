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

// Android executes only the launchers installed from the app's signed APK.
// The downloaded yt-dlp zipapp is input to the packaged Python interpreter.
func androidToolsBin() string {
	if runtime.GOOS != "android" {
		return ""
	}
	bin := os.Getenv("MILKFROG_ANDROID_TOOLS_BIN")
	if !filepath.IsAbs(bin) {
		return ""
	}
	for _, name := range []string{"libpython.so", "libpython.zip.so", "libffmpeg.so", "libffprobe.so", "libffmpeg.zip.so", "libqjs.so"} {
		if !fileExists(filepath.Join(bin, name)) {
			return ""
		}
	}
	return bin
}

func androidToolPaths(bin, script string) ToolPaths {
	return ToolPaths{
		YtDlp: script, FFmpeg: filepath.Join(bin, "libffmpeg.so"), FFprobe: filepath.Join(bin, "libffprobe.so"),
		Runtime: filepath.Join(bin, "libqjs.so"), RuntimeName: "quickjs", androidHome: filepath.Dir(script),
	}
}

func selectAndroidTools(found ToolPaths, managed string) ToolPaths {
	bin := androidToolsBin()
	if bin == "" || len(found.Missing()) == 0 {
		return found
	}
	script := managedToolPath(managed, "yt-dlp")
	if script == "" {
		// The packaged programs need their libraries unpacked before use.
		return found
	}
	t := androidToolPaths(bin, script)
	if !fileExists(filepath.Join(t.androidHome, "python", "usr", "etc", "tls", "cert.pem")) ||
		!fileExists(filepath.Join(t.androidHome, "ffmpeg", "usr", "lib", "libavcodec.so")) {
		return found
	}
	return t
}

func (in toolInstaller) installAndroid(ctx context.Context, root, bin string, progress func(ToolProgress)) error {
	const sources = "yt-dlp: github.com/yt-dlp/yt-dlp (GPLv3+ zipapp), downloaded from upstream and SHA-256 verified. Python, FFmpeg/ffprobe and QuickJS: github.com/junkfood02/youtubedl-android v0.18.1 APK dependencies. See upstream for source and component licenses."
	return in.installPackages(ctx, root, []toolPackage{{"yt-dlp/yt-dlp", "yt-dlp", []string{"yt-dlp"}}}, sources, func(ctx context.Context, stage string) error {
		if progress != nil {
			progress(ToolProgress{Name: "准备 Android 运行环境"})
		}
		for _, name := range []string{"python", "ffmpeg"} {
			if err := unpackAndroidRuntime(ctx, filepath.Join(bin, "lib"+name+".zip.so"), filepath.Join(stage, name)); err != nil {
				return fmt.Errorf("%s 运行环境：%w", name, err)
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
			if err := cmd.Run(); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("Android 工具无法运行（%s）：%w", filepath.Base(cmd.Path), err)
			}
		}
		return nil
	}, progress)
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
