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

const (
	youtubeSource    = "youtube"
	ytDlpSearchLimit = 8
)

const youtubeLightResolveLimit = 12 * time.Second

type ytDlp struct {
	bin      string
	ffmpeg   string
	direct   bool
	android  bool
	checkM4A func(string) error
	dir      string
	trace    func(string, ...any)
	progress func(YouTubeStage)
}

// bundledYouTube defers preparation until this provider is actually used.
// In a Kuwo-first lookup, a Kuwo hit never needs the Android runtime.
type bundledYouTube struct{ ytDlp }

func (y *bundledYouTube) search(ctx context.Context, q Query) ([]candidate, error) {
	y.report(YouTubeInitializing)
	tools, err := androidToolsForLookup(ctx)
	if err != nil {
		return nil, err
	}
	y.bin, y.direct, y.android = tools.YtDlp, true, true
	return y.ytDlp.search(ctx, q)
}

func (y ytDlp) name() string { return youtubeSource }

// ytEntry is what yt-dlp says of a search result.
type ytEntry struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Duration    float64 `json:"duration"`
	Uploader    string  `json:"uploader"`
	Channel     string  `json:"channel"`
	Description string  `json:"description"`
	Language    string  `json:"language"`
	WebpageURL  string  `json:"webpage_url"`
	URL         string  `json:"url"`
}

// searchEntries leaves matching to the bounded, progressive search strategy.
func (y ytDlp) searchEntries(ctx context.Context, keyword, language string) ([]ytEntry, error) {
	args := []string{"--flat-playlist", "--dump-json", "--no-warnings"}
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
	entries, parseErr := parseYtDlp(&out)
	if runErr != nil {
		return entries, fmt.Errorf("unlock: yt-dlp search: %w", runErr)
	}
	if parseErr != nil {
		return entries, fmt.Errorf("unlock: yt-dlp search output: %w", parseErr)
	}
	return entries, nil
}

// parseYtDlp reads the JSON yt-dlp prints, one result a line.
func parseYtDlp(r io.Reader) ([]ytEntry, error) {
	var out []ytEntry
	dec := json.NewDecoder(r)
	for {
		var e ytEntry
		if err := dec.Decode(&e); err != nil {
			if err == io.EOF {
				return out, nil
			}
			return out, err
		}
		if e.ID == "" || e.Title == "" {
			continue
		}
		out = append(out, e)
	}
}

func (y ytDlp) stream(ctx context.Context, c candidate, lossless bool) (_ *Stream, err error) {
	started := time.Now()
	y.report(YouTubeResolving)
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
	output := filepath.Join(dir, fmt.Sprintf("yt-%d-%d", time.Now().UnixNano(), ytSeq.Add(1)))
	return y.fetchAudio(ctx, c.id, output, started, y.download)
}

// fetchAudio keeps Android's short extractor attempt local to Android. The
// desktop takes the normal extraction path and converts only as a fallback.
func (y ytDlp) fetchAudio(ctx context.Context, id, output string, started time.Time, download func(context.Context, string, string, string, bool) (*Stream, error)) (*Stream, error) {
	if y.direct && y.android {
		st, err := download(ctx, id, output, "m4a", true)
		if err == nil || ctx.Err() != nil {
			return st, err
		}
		y.log("stage=resolve-fallback elapsed_ms=%d error_type=%T", time.Since(started).Milliseconds(), err)
		y.report(YouTubeResolving)
	}
	if y.direct {
		st, err := download(ctx, id, output, "m4a", false)
		if err == nil && !y.android && y.checkM4A != nil {
			err = y.checkM4A(st.Path)
			if err != nil {
				os.Remove(st.Path)
				st = nil
			}
		}
		if ctx.Err() != nil {
			if st != nil {
				os.Remove(st.Path)
			}
			return nil, ctx.Err()
		}
		if err == nil || y.android || y.ffmpeg == "" {
			return st, err
		}
		y.log("stage=mp3-fallback elapsed_ms=%d error_type=%T", time.Since(started).Milliseconds(), err)
		y.report(YouTubeResolving)
	}
	return download(ctx, id, output, "mp3", false)
}

func (y ytDlp) download(ctx context.Context, id, output, format string, light bool) (*Stream, error) {
	started := time.Now()
	level, bitrate := "exhigh", 320000
	if format == "m4a" {
		level, bitrate = "higher", 0
	}
	args := append(youtubeAudioArgs(format, light),
		"--no-playlist", "--no-warnings", "--quiet",
		"-o", output+".%(ext)s")
	if t := DetectTools(); format == "mp3" && t.androidHome == "" && y.ffmpeg != "" && (t.FFprobe == "" || filepath.Dir(t.FFprobe) == filepath.Dir(y.ffmpeg)) {
		args = append([]string{"--ffmpeg-location", y.ffmpeg}, args...)
	}
	var resolveTimer *time.Timer
	if light {
		// Reserve time for full extraction without imposing a short limit on
		// the actual download. The transfer marker disarms this timer.
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		resolveTimer = time.AfterFunc(youtubeLightResolveLimit, cancel)
		defer resolveTimer.Stop()
	}
	notice := light || format == "m4a" && (y.progress != nil || y.trace != nil)
	if notice {
		// Print only a fixed marker after the format is resolved and just
		// before the downloader runs. --print alone can imply --simulate.
		args = append(args, "--no-simulate", "--print", "before_dl:"+youtubeDownloadMarker)
	}
	args = append(args, id)
	cmd := youtubeCommand(ctx, y.bin, y.ffmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if notice {
		cmd.Stdout = &youtubeDownloadNotice{start: func() {
			if resolveTimer != nil {
				resolveTimer.Stop()
			}
			y.log("stage=transfer-start elapsed_ms=%d", time.Since(started).Milliseconds())
			y.report(YouTubeDownloading)
		}}
	}
	if runErr := cmd.Run(); runErr != nil || ctx.Err() != nil {
		removePattern(output + ".*")
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("unlock: yt-dlp: %v: %s", runErr, tail(stderr.String(), 200))
	}
	path := output + "." + format
	info, err := os.Stat(path)
	if err != nil || info.Size() < 100<<10 {
		removePattern(output + ".*")
		return nil, ErrNotFound
	}
	return &Stream{
		Path: path, Type: format, Level: level,
		Size: info.Size(), Bitrate: bitrate,
	}, nil
}

func youtubeAudioArgs(format string, light bool) []string {
	if format == "m4a" {
		// A single HTTPS AAC track can be downloaded without merging, HLS
		// handling or fixups. Never fall back to a video or an unsupported codec.
		args := []string{"-f", "bestaudio[ext=m4a][acodec^=mp4a][protocol=https]", "--fixup", "never", "--downloader", "native"}
		if light {
			// Overrides the runtime options prepended by youtubeCommand.
			return append(args, "--no-js-runtimes", "--extractor-args", "youtube:skip=hls,dash;player_client=visionos")
		}
		return append(args, "--extractor-args", "youtube:skip=hls,dash")
	}
	return []string{"-f", "bestaudio/best", "-x", "--audio-format", "mp3", "--audio-quality", "320K"}
}

const youtubeDownloadMarker = "milkfrog-download"

// exec can split a line across writes. Ignore every line except the marker,
// with bounded state even if an unexpected tool emits more stdout.
type youtubeDownloadNotice struct {
	start   func()
	matched int
}

func (w *youtubeDownloadNotice) Write(data []byte) (int, error) {
	for _, b := range data {
		if w.start == nil {
			break
		}
		if b == '\n' {
			if w.matched == len(youtubeDownloadMarker) {
				w.start()
				w.start = nil
			}
			w.matched = 0
		} else if w.matched >= 0 && w.matched < len(youtubeDownloadMarker) && b == youtubeDownloadMarker[w.matched] {
			w.matched++
		} else {
			w.matched = -1
		}
	}
	return len(data), nil
}

func (y ytDlp) report(stage YouTubeStage) {
	if y.progress != nil {
		y.progress(stage)
	}
}

var ytSeq atomic.Uint64

// ToolPaths records the tools actually selected, not merely ones installed by MyGo.
type ToolPaths struct {
	YtDlp, FFmpeg, FFprobe  string
	Runtime, RuntimeName    string
	androidHome, androidBin string
}

// DesktopDirectAudio reports whether the player has its Go AAC decoder.
const DesktopDirectAudio = runtime.GOOS == "windows" || runtime.GOOS == "darwin" || runtime.GOOS == "linux"

func (t ToolPaths) youtubeReady() bool {
	return t.YtDlp != "" && (t.FFmpeg != "" || (DesktopDirectAudio || t.androidHome != "") && t.Runtime != "")
}

func (t ToolPaths) Missing() []string {
	var missing []string
	for _, tool := range []struct{ name, path string }{{"yt-dlp", t.YtDlp}, {"ffmpeg", t.FFmpeg}, {"ffprobe", t.FFprobe}, {"JavaScript 运行时", t.Runtime}} {
		if (runtime.GOOS == "android" || DesktopDirectAudio) && (tool.name == "ffmpeg" || tool.name == "ffprobe") {
			continue
		}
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

// androidToolsForLookup prepares the bundled runtime lazily, on the lookup
// worker, rather than doing file work on the UI thread at app launch.
func androidToolsForLookup(ctx context.Context) (ToolPaths, error) {
	toolMu.Lock()
	root := managedToolDir
	toolMu.Unlock()
	if err := InstallMissingTools(ctx, root, nil); err != nil {
		return ToolPaths{}, err
	}
	return DetectTools(), nil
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
