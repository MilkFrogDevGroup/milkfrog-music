package unlock

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// YouTube titles name the song, and often the artist, while the channel
// may be a lyric uploader's or the artist's English name.
func TestScoreYouTube(t *testing.T) {
	q := Query{Name: "富士山下", Artists: []string{"陈奕迅"}, Duration: 259 * time.Second}
	for _, e := range []ytEntry{
		{Title: "富士山下", Channel: "Eason Chan", Duration: 260},
		{Title: "富士山下 陈奕迅 (歌词版)", Channel: "GM Lyric", Duration: 263},
	} {
		if _, ok := scoreYouTube(q, e); !ok {
			t.Errorf("%q by %s did not match", e.Title, e.Channel)
		}
	}
	for _, e := range []ytEntry{
		{Title: "富士山下 (Live)", Channel: "Eason Chan", Duration: 299},
		{Title: "富士山下 (Cover)", Channel: "Someone", Duration: 259},
		{Title: "富士山下", Channel: "PowPing Sia", Duration: 252},
		{Title: "七里香", Channel: "Eason Chan", Duration: 259},
	} {
		if score, ok := scoreYouTube(q, e); ok {
			t.Errorf("%q by %s matched %.2f", e.Title, e.Channel, score)
		}
	}
}

// yt-dlp prints one JSON result a line, and some entries are not songs.
func TestParseYtDlp(t *testing.T) {
	body := `{"id":"a","title":"富士山下","duration":260,"channel":"Eason Chan","webpage_url":"https://youtu.be/a"}
{"id":"","title":"","duration":0}
{"id":"b","title":"晴天","duration":269,"uploader":"Jay Chou","webpage_url":"https://youtu.be/b"}`
	entries, err := parseYtDlp(strings.NewReader(body))
	if err != nil || len(entries) != 2 || entries[0].ID != "a" || entries[1].Uploader != "Jay Chou" {
		t.Fatalf("got %+v with %v", entries, err)
	}
	if partial, err := parseYtDlp(strings.NewReader(body + "\n{")); len(partial) != len(entries) || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("broken output returned %+v with %v", partial, err)
	}
}

// Configured tools fill gaps but never replace an existing system installation.
func TestToolDir(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"yt-dlp.exe", "deno.exe"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	system := func(name, _ string) string {
		if name == "node" {
			return "system-node"
		}
		return ""
	}
	got := detectTools(system, dir, "")
	if got.YtDlp != filepath.Join(dir, "yt-dlp.exe") || got.Runtime != "system-node" {
		t.Fatalf("wrong discovery order: %+v", got)
	}
	if len(got.Missing()) != 0 {
		t.Fatalf("configured tools not discovered: %+v", got)
	}
}

// Only a complete transfer marker starts the download phase, even across writes.
func TestYouTubeDownloadNotice(t *testing.T) {
	calls := 0
	w := &youtubeDownloadNotice{start: func() { calls++ }}
	for _, part := range []string{"error: " + youtubeDownloadMarker + "\n", youtubeDownloadMarker + "-extra\n", youtubeDownloadMarker[:5]} {
		if n, err := w.Write([]byte(part)); n != len(part) || err != nil {
			t.Fatalf("write returned %d, %v", n, err)
		}
	}
	if calls != 0 {
		t.Fatal("reported a download before a complete marker")
	}
	part := youtubeDownloadMarker[5:] + "\n" + youtubeDownloadMarker + "\n"
	if n, err := w.Write([]byte(part)); n != len(part) || err != nil || calls != 1 {
		t.Fatalf("write returned %d, %v, with %d download notifications", n, err, calls)
	}
}

// Android tries the light resolver first and retries the same video with QuickJS only if needed.
func TestYouTubeDirectAudioFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stub downloader uses /bin/sh")
	}
	toolMu.Lock()
	oldTools, oldCached := cachedTools, toolsCached
	cachedTools, toolsCached = ToolPaths{Runtime: "qjs", RuntimeName: "quickjs"}, true
	toolMu.Unlock()
	t.Cleanup(func() {
		toolMu.Lock()
		cachedTools, toolsCached = oldTools, oldCached
		toolMu.Unlock()
	})
	bin := filepath.Join(t.TempDir(), "yt-dlp")
	const script = `#!/bin/sh
set -eu
mode=default
marker=''
while [ "$#" -gt 1 ]; do
    case "$1" in
        --js-runtimes) shift; mode=${1%%:*} ;;
        --no-js-runtimes) mode=light ;;
        --extractor-args) shift; extractor=$1 ;;
        --print) shift; marker=${1#before_dl:} ;;
        -o) shift; path=${1%.*}.m4a ;;
    esac
    shift
done
printf '%s %s %s\n' "$mode" "$extractor" "$1" >> "$TEST_YTDLP_CALLS"
[ ! -e "$path.part" ] || exit 2
case "$mode:$TEST_YTDLP_RESULT" in
    light:error) : > "$path.part"; exit 1 ;;
    light:short) : > "$path"; exit 0 ;;
esac
[ -z "$marker" ] || printf '%s\n' "$marker"
dd if=/dev/zero of="$path" bs=1024 count=128 2>/dev/null
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"light-only", "error", "short", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			calls := filepath.Join(t.TempDir(), "calls")
			t.Setenv("TEST_YTDLP_CALLS", calls)
			t.Setenv("TEST_YTDLP_RESULT", scenario)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			y := ytDlp{bin: bin, direct: true, android: true, dir: t.TempDir()}
			if scenario == "cancel" {
				y.progress = func(stage YouTubeStage) {
					if stage == YouTubeDownloading {
						cancel()
					}
				}
			}
			st, err := y.stream(ctx, candidate{id: "same-video"}, false)
			if scenario == "cancel" {
				if st != nil || !errors.Is(err, context.Canceled) {
					t.Fatalf("canceled download returned %+v, %v", st, err)
				}
			} else if err != nil || st == nil || st.Type != "m4a" || st.Size != 128<<10 {
				t.Fatalf("download returned %+v, %v", st, err)
			}
			want := "light youtube:skip=hls,dash;player_client=visionos same-video\n"
			if scenario == "error" || scenario == "short" {
				want += "quickjs youtube:skip=hls,dash same-video\n"
			}
			if got, err := os.ReadFile(calls); err != nil || string(got) != want {
				t.Fatalf("resolvers ran %q, want %q (read error: %v)", got, want, err)
			}
		})
	}
}

// YouTube asks only for a direct AAC track: no converter, and a video without
// one reports an unavailable source instead of being re-encoded.
func TestDesktopYouTubeM4AOnly(t *testing.T) {
	args := strings.Join(youtubeAudioArgs(false), " ")
	for _, converter := range []string{"-x", "--audio-format", "mp3", "bestaudio/best"} {
		if strings.Contains(args, converter) {
			t.Fatalf("format arguments still fall back to a converter: %s", args)
		}
	}
	bin := filepath.Join(t.TempDir(), "yt-dlp")
	const script = `#!/bin/sh
set -eu
while [ "$#" -gt 1 ]; do
    case "$1" in
        -o) shift; path=${1%.*}.m4a ;;
    esac
    shift
done
case "$TEST_YTDLP_RESULT" in
    no-aac) printf 'ERROR: [youtube] video: Requested format is not available\n' >&2; exit 1 ;;
esac
dd if=/dev/zero of="$path" bs=1024 count=128 2>/dev/null
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	rejected := errors.New("unsupported AAC")
	for _, tt := range []struct {
		name   string
		result string
		check  func(string) error
	}{
		{name: "no-aac-track", result: "no-aac"},
		{name: "decoder-rejects", check: func(string) error { return rejected }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TEST_YTDLP_RESULT", tt.result)
			root := filepath.Join(t.TempDir(), "audio")
			y := ytDlp{bin: bin, direct: true, checkM4A: tt.check, dir: t.TempDir()}
			st, err := y.fetchAudio(context.Background(), "video", root, time.Now())
			if st != nil {
				t.Fatalf("no playable track expected, got %+v", st)
			}
			if tt.result == "no-aac" {
				if !errors.Is(err, ErrNoAAC) || !errors.Is(err, ErrNotFound) {
					t.Fatalf("a video without AAC returned %v, want ErrNoAAC", err)
				}
			} else if !errors.Is(err, rejected) {
				t.Fatalf("a rejected download returned %v, want the decoder error", err)
			}
			if _, statErr := os.Stat(root + ".m4a"); !os.IsNotExist(statErr) {
				t.Fatalf("rejected download left behind: %v", statErr)
			}
		})
	}
}

// A desktop needs only yt-dlp; the JS runtime stays optional.
func TestDesktopYouTubeToolsNeedOnlyYtDlp(t *testing.T) {
	if !DesktopDirectAudio {
		t.Skip("desktop AAC decoder is not built for this platform")
	}
	tools := ToolPaths{YtDlp: "yt-dlp", Runtime: "deno"}
	if !tools.youtubeReady() || len(tools.Missing()) != 0 || len(neededToolPackages(tools, "amd64")) != 0 {
		t.Fatalf("desktop tool setup asks for more than yt-dlp: %v", tools.Missing())
	}
}
