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
	for _, name := range []string{"yt-dlp.exe", "ffmpeg.exe", "ffprobe.exe", "deno.exe"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	system := func(name, _ string) string {
		if name == "ffmpeg" || name == "node" {
			return "system-" + name
		}
		return ""
	}
	got := detectTools(system, dir, "")
	if got.YtDlp != filepath.Join(dir, "yt-dlp.exe") || got.FFmpeg != "system-ffmpeg" || got.Runtime != "system-node" {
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

// The desktop tries native AAC first, retries with installed FFmpeg only when
// the native download fails validation, and never falls back after cancellation.
func TestDesktopYouTubeFormatFallback(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		ffmpeg, reject, cancel bool
		want                   string
	}{
		{name: "direct-without-ffmpeg", want: "m4a"},
		{name: "direct-even-with-ffmpeg", ffmpeg: true, want: "m4a"},
		{name: "convert-when-rejected", ffmpeg: true, reject: true, want: "mp3"},
		{name: "no-converter", reject: true},
		{name: "cancel-before-conversion", ffmpeg: true, reject: true, cancel: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			root := filepath.Join(t.TempDir(), "audio")
			bad := errors.New("unsupported AAC")
			var calls []string
			y := ytDlp{direct: true, checkM4A: func(path string) error {
				if path != root+".m4a" {
					t.Fatalf("checked wrong file %q", path)
				}
				if tt.cancel {
					cancel()
				}
				if tt.reject {
					return bad
				}
				return nil
			}}
			if tt.ffmpeg {
				y.ffmpeg = "installed-ffmpeg"
			}
			got, err := y.fetchAudio(ctx, "video", root, time.Now(), func(_ context.Context, id, output, format string, light bool) (*Stream, error) {
				if light || id != "video" || output != root {
					t.Fatal("desktop used an unexpected extraction path")
				}
				calls = append(calls, format)
				path := output + "." + format
				if err := os.WriteFile(path, []byte(format), 0600); err != nil {
					t.Fatal(err)
				}
				return &Stream{Type: format, Path: path}, nil
			})
			switch {
			case tt.cancel:
				if got != nil || !errors.Is(err, context.Canceled) {
					t.Fatalf("got %+v, %v", got, err)
				}
			case tt.want == "":
				if got != nil || !errors.Is(err, bad) {
					t.Fatalf("got %+v, %v", got, err)
				}
			default:
				if got == nil || err != nil || got.Type != tt.want {
					t.Fatalf("got %+v, %v; want %s", got, err, tt.want)
				}
			}
			want := "m4a"
			if tt.want == "mp3" {
				want = "m4a,mp3"
			}
			if strings.Join(calls, ",") != want {
				t.Fatalf("format attempts %v, want %s", calls, want)
			}
			if _, err := os.Stat(root + ".m4a"); tt.reject && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("rejected file left behind: %v", err)
			}
		})
	}
}

// An existing extractor and runtime must not trigger a desktop FFmpeg download.
func TestDesktopYouTubeToolsWithoutFFmpeg(t *testing.T) {
	if !DesktopDirectAudio {
		t.Skip("desktop AAC decoder is not built for this platform")
	}
	tools := ToolPaths{YtDlp: "yt-dlp", Runtime: "deno"}
	if !tools.youtubeReady() || len(tools.Missing()) != 0 || len(neededToolPackages(tools, "amd64")) != 0 {
		t.Fatalf("desktop tool setup still requires a converter: %v", tools.Missing())
	}
}
