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
	direct   bool
	android  bool
	checkM4A func(string) error
	dir      string
	trace    func(string, ...any)
	progress func(YouTubeStage)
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
	cmd := youtubeCommand(ctx, y.bin, args...)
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
	return y.fetchAudio(ctx, c.id, output, started)
}

// fetchAudio asks only for a direct AAC track. Android tries its short
// extractor attempt first; the desktop takes the normal extraction path.
func (y ytDlp) fetchAudio(ctx context.Context, id, output string, started time.Time) (*Stream, error) {
	if !y.direct {
		// Without the player's own AAC decoder there is nothing left to play:
		// YouTube's other audio tracks are Opus in WebM.
		return nil, ErrNotFound
	}
	if y.android {
		st, err := y.download(ctx, id, output, true)
		if err == nil || ctx.Err() != nil {
			return st, err
		}
		y.log("stage=resolve-fallback elapsed_ms=%d error_type=%T", time.Since(started).Milliseconds(), err)
		y.report(YouTubeResolving)
	}
	st, err := y.download(ctx, id, output, false)
	if err == nil && !y.android && y.checkM4A != nil {
		if checkErr := y.checkM4A(st.Path); checkErr != nil {
			os.Remove(st.Path)
			st, err = nil, checkErr
		}
	}
	if ctx.Err() != nil {
		if st != nil {
			os.Remove(st.Path)
		}
		return nil, ctx.Err()
	}
	return st, err
}

func (y ytDlp) download(ctx context.Context, id, output string, light bool) (*Stream, error) {
	started := time.Now()
	const level, bitrate = "higher", 0
	args := append(youtubeAudioArgs(light),
		"--no-playlist", "--no-warnings", "--quiet",
		"-o", output+".%(ext)s")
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
	notice := light || y.progress != nil || y.trace != nil
	if notice {
		// Print only a fixed marker after the format is resolved and just
		// before the downloader runs. --print alone can imply --simulate.
		args = append(args, "--no-simulate", "--print", "before_dl:"+youtubeDownloadMarker)
	}
	args = append(args, id)
	cmd := youtubeCommand(ctx, y.bin, args...)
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
		if strings.Contains(stderr.String(), "Requested format is not available") {
			// No AAC track: the only other audio YouTube offers is Opus.
			return nil, ErrNoAAC
		}
		return nil, fmt.Errorf("unlock: yt-dlp: %v: %s", runErr, tail(stderr.String(), 200))
	}
	path := output + ".m4a"
	info, err := os.Stat(path)
	if err != nil || info.Size() < 100<<10 {
		removePattern(output + ".*")
		return nil, ErrNotFound
	}
	return &Stream{
		Path: path, Type: "m4a", Level: level,
		Size: info.Size(), Bitrate: bitrate,
	}, nil
}

// youtubeAudioArgs asks for a single HTTPS AAC track, which downloads without
// merging, HLS handling, fixups or FFmpeg. There is no fallback to another
// codec: what the player cannot decode would only fail later.
func youtubeAudioArgs(light bool) []string {
	args := []string{"-f", "bestaudio[ext=m4a][acodec^=mp4a][protocol=https]", "--fixup", "never", "--downloader", "native"}
	if light {
		// Overrides the runtime options prepended by youtubeCommand.
		return append(args, "--no-js-runtimes", "--extractor-args", "youtube:skip=hls,dash;player_client=visionos")
	}
	return append(args, "--extractor-args", "youtube:skip=hls,dash")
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

// ErrNoAAC says the video has audio, but not in the one format the player can
// decode. It also matches ErrNotFound, so the player treats the song as
// unavailable while still being able to name the reason.
var ErrNoAAC = fmt.Errorf("unlock: the video has no AAC track: %w", ErrNotFound)

// ToolPaths records the tools actually selected, not merely ones installed by MyGo.
type ToolPaths struct {
	YtDlp                string
	Runtime, RuntimeName string
}

// DesktopDirectAudio reports whether the player has its Go AAC decoder.
const DesktopDirectAudio = runtime.GOOS == "windows" || runtime.GOOS == "darwin" || runtime.GOOS == "linux"

func (t ToolPaths) youtubeReady() bool {
	return t.youtubeReadyOn(runtime.GOOS == "android")
}

func (t ToolPaths) youtubeReadyOn(android bool) bool {
	// The player decodes AAC itself, so yt-dlp is all the desktop needs. A JS
	// runtime only widens the format list, which is optional. A platform
	// without that decoder has no way to play what yt-dlp would fetch.
	return t.YtDlp != "" && (DesktopDirectAudio || android)
}

func (t ToolPaths) Missing() []string {
	if !t.youtubeReady() {
		return []string{"yt-dlp"}
	}
	return nil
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
			// Older installs may still have a zipapp in this directory, not an executable.
			return ""
		}
		return managedToolPath(managed, name)
	}
	t := ToolPaths{YtDlp: find("yt-dlp", "YTDLP_PATH")}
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

func YtDlpPath() string { return DetectTools().YtDlp }

func toolInDir(dir, name string) string {
	if dir == "" {
		return ""
	}
	for _, path := range []string{filepath.Join(dir, name), filepath.Join(dir, name+".exe")} {
		if found := detectedToolPath(path); found != "" {
			return found
		}
	}
	return ""
}

func findSystemTool(name, env string) string {
	if path := detectedToolPath(os.Getenv(env)); path != "" {
		return path
	}
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	for _, path := range toolCandidates(name) {
		if found := detectedToolPath(path); found != "" {
			return found
		}
	}
	return ""
}

func detectedToolPath(path string) string {
	if path == "" {
		return ""
	}
	if runtime.GOOS == "android" {
		// Check execution permission on the exact file without launching it.
		abs, err := filepath.Abs(path)
		if err != nil {
			return ""
		}
		if exe, err := exec.LookPath(abs); err == nil {
			return exe
		}
	} else if fileExists(path) {
		return path
	}
	return ""
}

// youtubeCommand explicitly enables the detected JS runtime and ignores user
// yt-dlp configuration, so it cannot change MyGo's output paths or format.
func youtubeCommand(ctx context.Context, bin string, args ...string) *exec.Cmd {
	options := []string{"--ignore-config", "--no-plugin-dirs"}
	t := DetectTools()
	if t.Runtime != "" {
		options = append(options, "--js-runtimes", t.RuntimeName+":"+t.Runtime)
	}
	cmd := exec.CommandContext(ctx, bin, append(options, args...)...)
	cmd.Env = toolEnv(bin)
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
		)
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
// folders and the usual ones on the PATH, where yt-dlp finds a JavaScript
// runtime.
func toolEnv(bin string) []string {
	var dirs []string
	if bin != "" {
		dirs = append(dirs, filepath.Dir(bin))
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
