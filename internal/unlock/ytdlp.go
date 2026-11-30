package unlock

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// YouTube has no mp3, and NetEase can't play its m4a or Opus: yt-dlp finds
// the song, ffmpeg makes an mp3 of it, and the player opens that file.
const (
	youtubeSource    = "youtube"
	ytDlpSearchLimit = 8
)

type ytDlp struct {
	bin    string
	ffmpeg string
	dir    string
	trace  func(string, ...any)
}

func (y ytDlp) name() string { return youtubeSource }

// ytEntry is what yt-dlp says of a search result.
type ytEntry struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Duration   float64 `json:"duration"`
	Uploader   string  `json:"uploader"`
	Channel    string  `json:"channel"`
	WebpageURL string  `json:"webpage_url"`
	URL        string  `json:"url"`
}

// searchEntries leaves matching to the bounded, progressive search strategy.
func (y ytDlp) searchEntries(ctx context.Context, keyword, language string) ([]ytEntry, error) {
	args := []string{"--flat-playlist", "--dump-json", "--no-warnings", "--ignore-errors"}
	if language != "" {
		args = append(args, "--extractor-args", "youtube:lang="+language)
	}
	args = append(args, fmt.Sprintf("ytsearch%d:%s", ytDlpSearchLimit, keyword))
	cmd := youtubeCommand(ctx, y.bin, y.ffmpeg, args...)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	entries := parseYtDlp(&out)
	if runErr != nil {
		return entries, fmt.Errorf("unlock: yt-dlp search: %w", runErr)
	}
	return entries, nil
}

// parseYtDlp reads the JSON yt-dlp prints, one result a line.
func parseYtDlp(r io.Reader) []ytEntry {
	var out []ytEntry
	dec := json.NewDecoder(r)
	for {
		var e ytEntry
		if dec.Decode(&e) != nil {
			return out
		}
		if e.ID == "" || e.Title == "" {
			continue
		}
		out = append(out, e)
	}
}

func (y ytDlp) stream(ctx context.Context, c candidate, lossless bool) (_ *Stream, err error) {
	started := time.Now()
	y.log("stage=download-start")
	defer func() {
		y.log("stage=download-result elapsed_ms=%d success=%t error_type=%T", time.Since(started).Milliseconds(), err == nil, err)
	}()
	if y.bin == "" {
		return nil, ErrNotFound
	}
	dir := y.dir
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	name := fmt.Sprintf("yt-%d-%d", time.Now().UnixNano(), ytSeq.Add(1))
	args := []string{
		"-f", "bestaudio/best",
		"-x", "--audio-format", "mp3", "--audio-quality", "320K",
		"--no-playlist", "--no-warnings", "--quiet",
		"-o", filepath.Join(dir, name+".%(ext)s"),
	}
	if t := DetectTools(); t.androidHome == "" && y.ffmpeg != "" && (t.FFprobe == "" || filepath.Dir(t.FFprobe) == filepath.Dir(y.ffmpeg)) {
		args = append([]string{"--ffmpeg-location", y.ffmpeg}, args...)
	}
	args = append(args, c.id)
	cmd := youtubeCommand(ctx, y.bin, y.ffmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		removePattern(filepath.Join(dir, name+".*"))
		return nil, fmt.Errorf("unlock: yt-dlp: %v: %s", err, tail(stderr.String(), 200))
	}
	path := filepath.Join(dir, name+".mp3")
	info, err := os.Stat(path)
	if err != nil || info.Size() < 100<<10 {
		removePattern(filepath.Join(dir, name+".*"))
		return nil, ErrNotFound
	}
	return &Stream{
		Path: path, Type: "mp3", Level: "exhigh",
		Size: info.Size(), Bitrate: 320000,
	}, nil
}

var ytSeq atomic.Uint64

// ToolPaths records the tools actually selected, not merely ones installed by MyGo.
type ToolPaths struct {
	YtDlp, FFmpeg, FFprobe  string
	Runtime, RuntimeName    string
	androidHome, androidBin string
}

func (t ToolPaths) Missing() []string {
	var missing []string
	for _, tool := range []struct{ name, path string }{{"yt-dlp", t.YtDlp}, {"ffmpeg", t.FFmpeg}, {"ffprobe", t.FFprobe}, {"JavaScript 运行时", t.Runtime}} {
		if tool.path == "" {
			missing = append(missing, tool.name)
		}
	}
	return missing
}

var (
	toolMu                  sync.Mutex
	toolDir, managedToolDir string
	toolsCached             bool
	cachedTools             ToolPaths
)

// SetToolDir configures a fallback after the system's existing installations.
func SetToolDir(dir string) {
	toolMu.Lock()
	defer toolMu.Unlock()
	toolDir, toolsCached = dir, false
}

// SetManagedToolDir registers MyGo's private online-install directory.
func SetManagedToolDir(dir string) {
	toolMu.Lock()
	defer toolMu.Unlock()
	managedToolDir, toolsCached = dir, false
}

// DetectTools always prefers system tools, then the configured directory, then
// MyGo's private installation. No probing process or network request is started.
func DetectTools() ToolPaths {
	toolMu.Lock()
	defer toolMu.Unlock()
	if !toolsCached {
		cachedTools = detectTools(findSystemTool, toolDir, managedToolDir)
		cachedTools = selectAndroidTools(cachedTools, managedToolDir)
		toolsCached = true
	}
	return cachedTools
}

func detectTools(system func(string, string) string, configured, managed string) ToolPaths {
	find := func(name, env string) string {
		if path := system(name, env); path != "" {
			return path
		}
		if path := toolInDir(configured, name); path != "" {
			return path
		}
		if runtime.GOOS == "android" {
			return ""
		}
		return managedToolPath(managed, name)
	}
	t := ToolPaths{YtDlp: find("yt-dlp", "YTDLP_PATH"), FFmpeg: find("ffmpeg", "FFMPEG_PATH"), FFprobe: find("ffprobe", "FFPROBE_PATH")}
	// Any existing supported system runtime wins over a private runtime.
	for _, name := range []string{"deno", "node"} {
		if path := system(name, strings.ToUpper(name)+"_PATH"); path != "" {
			t.Runtime, t.RuntimeName = path, name
			return t
		}
	}
	for _, name := range []string{"deno", "node"} {
		if path := toolInDir(configured, name); path != "" {
			t.Runtime, t.RuntimeName = path, name
			return t
		}
	}
	if path := managedToolPath(managed, "deno"); runtime.GOOS != "android" && path != "" {
		t.Runtime, t.RuntimeName = path, "deno"
	}
	return t
}

func YtDlpPath() string  { return DetectTools().YtDlp }
func FfmpegPath() string { return DetectTools().FFmpeg }

func toolInDir(dir, name string) string {
	if dir == "" {
		return ""
	}
	for _, path := range []string{filepath.Join(dir, name), filepath.Join(dir, name+".exe")} {
		if fileExists(path) {
			return path
		}
	}
	return ""
}

func findSystemTool(name, env string) string {
	if path := os.Getenv(env); path != "" && fileExists(path) {
		return path
	}
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	for _, path := range toolCandidates(name) {
		if fileExists(path) {
			return path
		}
	}
	return ""
}

// youtubeCommand explicitly enables the detected JS runtime and ignores user
// yt-dlp configuration, so it cannot change MyGo's output paths or format.
func youtubeCommand(ctx context.Context, bin, ffmpeg string, args ...string) *exec.Cmd {
	options := []string{"--ignore-config", "--no-plugin-dirs"}
	t := DetectTools()
	if t.Runtime != "" {
		options = append(options, "--js-runtimes", t.RuntimeName+":"+t.Runtime)
	}
	if t.androidHome != "" && t.YtDlp == bin {
		options = append(options, "--ffmpeg-location", filepath.Dir(t.FFmpeg))
		return androidPythonCommand(ctx, t.androidBin, t, append(options, args...)...)
	}
	cmd := exec.CommandContext(ctx, bin, append(options, args...)...)
	cmd.Env = toolEnv(bin, ffmpeg)
	hideToolWindow(cmd)
	// A killed downloader's child may briefly hold stderr open. Do not let it
	// prevent cancellation from returning to the playback task.
	cmd.WaitDelay = time.Second
	return cmd
}

func toolCandidates(name string) []string {
	var paths []string
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths,
			filepath.Join(home, ".nix-profile/bin", name),
			filepath.Join(home, ".local/bin", name),
			filepath.Join(home, ".deno/bin", name),
			filepath.Join(home, "bin", name),
			filepath.Join(home, ".linuxbrew/bin", name),
			filepath.Join(home, ".pyenv/shims", name),
			filepath.Join(home, ".asdf/shims", name),
		)
	}
	paths = append(paths,
		"/run/current-system/sw/bin/"+name,                       // NixOS
		"/etc/profiles/per-user/"+os.Getenv("USER")+"/bin/"+name, // nix-darwin
		"/opt/homebrew/bin/"+name,                                // Homebrew, Apple silicon
		"/usr/local/bin/"+name,                                   // Homebrew Intel, pip
		"/opt/local/bin/"+name,                                   // MacPorts
		"/snap/bin/"+name,                                        // snap
		"/home/linuxbrew/.linuxbrew/bin/"+name,                   // Linuxbrew
	)
	if runtime.GOOS == "windows" {
		exe := name + ".exe"
		if appData := os.Getenv("LOCALAPPDATA"); appData != "" {
			paths = append(paths,
				filepath.Join(appData, "Microsoft", "WinGet", "Links", exe),
				filepath.Join(appData, "Programs", name, exe),
				filepath.Join(appData, name, exe),
			)
		}
		if appData := os.Getenv("APPDATA"); appData != "" {
			paths = append(paths, filepath.Join(appData, "Python", "Scripts", exe))
		}
		if profile := os.Getenv("USERPROFILE"); profile != "" {
			paths = append(paths,
				filepath.Join(profile, "scoop", "shims", exe),
				filepath.Join(profile, "scoop", "apps", name, "current", "bin", exe),
			)
		}
		paths = append(paths,
			`C:\ProgramData\chocolatey\bin\`+exe,
			`C:\ffmpeg\bin\`+exe,
		)
		if programFiles := os.Getenv("ProgramFiles"); programFiles != "" {
			paths = append(paths, filepath.Join(programFiles, "ffmpeg", "bin", exe))
		}
	}
	return append(paths, globCandidates(name)...)
}

// globCandidates are the places whose folder has the tool's version in
// its name, as pip's per-version Python folders do.
func globCandidates(name string) []string {
	var patterns []string
	if home, err := os.UserHomeDir(); err == nil {
		patterns = append(patterns, filepath.Join(home, "Library", "Python", "*", "bin", name))
	}
	if runtime.GOOS == "windows" {
		exe := name + ".exe"
		if appData := os.Getenv("LOCALAPPDATA"); appData != "" {
			patterns = append(patterns, filepath.Join(appData, "Programs", "Python", "*", "Scripts", exe))
		}
	}
	var out []string
	for _, pattern := range patterns {
		matches, _ := filepath.Glob(pattern)
		out = append(out, matches...)
	}
	return out
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// toolEnv is the environment for yt-dlp: the app's, with the tools'
// folders and the usual ones on the PATH, as yt-dlp looks for ffmpeg and
// a JavaScript runtime there.
func toolEnv(bin, ffmpeg string) []string {
	var dirs []string
	if bin != "" {
		dirs = append(dirs, filepath.Dir(bin))
	}
	if ffmpeg != "" {
		dirs = append(dirs, filepath.Dir(ffmpeg))
	}
	if t := DetectTools(); t.FFprobe != "" {
		dirs = append(dirs, filepath.Dir(t.FFprobe))
	}
	dirs = append(dirs,
		"/run/current-system/sw/bin",
		"/opt/homebrew/bin",
		"/usr/local/bin",
		"/opt/local/bin",
		"/snap/bin",
		"/home/linuxbrew/.linuxbrew/bin",
	)
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs,
			filepath.Join(home, ".nix-profile/bin"),
			filepath.Join(home, ".local/bin"),
			filepath.Join(home, ".linuxbrew/bin"),
			filepath.Join(home, ".pyenv/shims"),
			filepath.Join(home, ".asdf/shims"),
			filepath.Join(home, ".deno/bin"),
			filepath.Join(home, ".bun/bin"),
		)
	}
	if runtime.GOOS == "windows" {
		if appData := os.Getenv("LOCALAPPDATA"); appData != "" {
			dirs = append(dirs, filepath.Join(appData, "Microsoft", "WinGet", "Links"))
		}
		if profile := os.Getenv("USERPROFILE"); profile != "" {
			dirs = append(dirs, filepath.Join(profile, "scoop", "shims"))
		}
		dirs = append(dirs, `C:\ProgramData\chocolatey\bin`)
	}
	path := os.Getenv("PATH")
	for i := len(dirs) - 1; i >= 0; i-- {
		if dirs[i] != "" {
			path = dirs[i] + string(os.PathListSeparator) + path
		}
	}
	env := os.Environ()
	out := env[:0]
	for _, e := range env {
		if key, _, ok := strings.Cut(e, "="); ok && strings.EqualFold(key, "PATH") {
			continue
		}
		out = append(out, e)
	}
	return append(out, "PATH="+path)
}

func removePattern(pattern string) {
	paths, _ := filepath.Glob(pattern)
	for _, path := range paths {
		os.Remove(path)
	}
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
