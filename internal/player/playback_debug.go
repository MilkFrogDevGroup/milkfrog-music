package player

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

// NM_QUEUE writes directly to a bounded file; GUI builds need no console or
// stderr redirection. Never pass an error's text, URL, headers or body here.
var queueDebug = os.Getenv("NM_QUEUE") != ""
var playbackOperation atomic.Uint64
var playbackLogger struct {
	sync.Once
	logger *log.Logger
}

func playbackLog(format string, args ...any) {
	if !queueDebug {
		return
	}
	playbackLogger.Do(func() {
		path := filepath.Join(os.TempDir(), "mygo-playback-debug.log")
		playbackLogger.logger = log.New(&playbackLogFile{path: path, limit: 8 << 20}, "", log.Ldate|log.Ltime|log.Lmicroseconds)
		playbackLogger.logger.Printf("session pid=%d diagnostics=queue-source-v3", os.Getpid())
	})
	playbackLogger.logger.Printf(format, args...)
}

// Keep the small, source-related subset on Android without turning on queue or mix tracing.
// The file worker also resolves the platform directory off the UI thread.
var sourceEvents atomic.Pointer[chan string]

func StartPlaybackDiagnostics(directory func() (string, error)) {
	events := make(chan string, 256)
	if !sourceEvents.CompareAndSwap(nil, &events) {
		return
	}
	go func() {
		dir, err := directory()
		if err != nil || dir == "" {
			sourceEvents.Store(nil)
			log.Print("playback diagnostics directory unavailable")
			return
		}
		output := &playbackLogFile{path: filepath.Join(dir, "playback-sources.log"), limit: 1 << 20, adbReadable: true}
		write := func(line string) {
			if _, err := io.WriteString(output, line+"\n"); err != nil {
				log.Print("playback diagnostics write failed")
			}
		}
		write(fmt.Sprintf("%s session pid=%d", time.Now().Format(time.RFC3339Nano), os.Getpid()))
		for line := range events {
			write(line)
		}
	}()
}

func sourceLog(format string, args ...any) {
	playbackLog(format, args...)
	if events := sourceEvents.Load(); events != nil {
		line := time.Now().Format(time.RFC3339Nano) + " " + fmt.Sprintf(format, args...)
		select {
		case *events <- line:
		default:
		}
	}
}

// Only one logger writes this file in the single-instance application. Keep one
// previous segment so repeated failures cannot fill the user's disk.
type playbackLogFile struct {
	path        string
	limit       int64
	adbReadable bool
}

func (w *playbackLogFile) Write(b []byte) (int, error) {
	if st, err := os.Stat(w.path); err == nil && st.Size()+int64(len(b)) > w.limit {
		if err := os.Remove(w.path + ".1"); err != nil && !os.IsNotExist(err) {
			return 0, err
		}
		if err := os.Rename(w.path, w.path+".1"); err != nil {
			return 0, err
		}
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	// Android assigns the app-specific external file to ext_data_rw. Give the
	// authorized ADB shell read access, including after a segment rotates.
	if w.adbReadable {
		if stat, err := f.Stat(); err == nil && stat.Mode().Perm()&0040 == 0 {
			if err := f.Chmod(0640); err != nil {
				return 0, err
			}
		}
	}
	return f.Write(b)
}

func (p *Player) queueTrace(event string, targetEntry uint64, targetTrack int64) {
	if queueDebug {
		playbackLog("%s", p.queueSnapshot(event, targetEntry, targetTrack))
	}
}
func (p *Player) queueSnapshot(event string, targetEntry uint64, targetTrack int64) string {
	n := min(len(p.queue), 8)
	tracks := make([]int64, n)
	for i := range tracks {
		tracks[i] = p.queue[i].ID
	}
	currentTrack, currentEntry := int64(0), uint64(0)
	if p.track != nil {
		currentTrack = p.track.ID
	}
	if len(p.queueIDs) > 0 {
		currentEntry = p.queueIDs[0]
	}
	return fmt.Sprintf("queue event=%s gen=%d revision=%d loading=%t playing=%t current=%d/%d target=%d/%d count=%d history=%d entries=%v tracks=%v", event, p.gen, p.queueRevision, p.loading, p.playing, currentEntry, currentTrack, targetEntry, targetTrack, len(p.queue), len(p.history), p.queueIDs[:min(len(p.queueIDs), 8)], tracks)
}

type playbackStageError struct {
	stage string
	cause error
}

func (e *playbackStageError) Error() string { return e.cause.Error() }
func (e *playbackStageError) Unwrap() error { return e.cause }

type playbackHTTPError struct{ code int }

func (e *playbackHTTPError) Error() string { return fmt.Sprintf("audio HTTP status %d", e.code) }

func playbackErrorKind(err error) string {
	var n net.Error
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, netease.ErrUnavailable):
		return "unavailable"
	case errors.Is(err, unlock.ErrNotFound):
		return "not-found"
	case errors.As(err, &n):
		if n.Timeout() {
			return "timeout"
		}
		return "network"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "truncated"
	case errors.Is(err, io.EOF):
		return "eof"
	default:
		return "other"
	}
}

// Extract numeric NetEase status codes only, not the adjacent response excerpt.
var playbackStatusCode = regexp.MustCompile(`^netease: (?:song url: code |/api/song/enhance/player/url/v1: )(-?[0-9]{3,6})(?: |$)`)

func safePlaybackError(err error) string {
	if err == nil {
		return "result=ok"
	}
	stage := "unknown"
	var se *playbackStageError
	if errors.As(err, &se) {
		stage = se.stage
	}
	status := 0
	var he *playbackHTTPError
	if errors.As(err, &he) {
		status = he.code
	}
	// Types are useful for TLS/DNS/decoder failures; values may contain credentials.
	types := ""
	apiCode := "none"
	attempts := 0
	var response *netease.SongURLStatusError
	if errors.As(err, &response) {
		apiCode = fmt.Sprint(response.Code)
	}
	var httpResponse *netease.HTTPStatusError
	if errors.As(err, &httpResponse) {
		status = httpResponse.Status
	}
	var retry *netease.SongURLRetryError
	if errors.As(err, &retry) {
		attempts = retry.Attempts
	}
	for e, depth := err, 0; e != nil && depth < 8; e, depth = errors.Unwrap(e), depth+1 {
		if types != "" {
			types += ","
		}
		types += fmt.Sprintf("%T", e)
		if m := playbackStatusCode.FindStringSubmatch(e.Error()); m != nil {
			apiCode = m[1]
		}
	}
	var provider *sourcepkg.SourceError
	classification := ""
	if errors.As(err, &provider) {
		classification = fmt.Sprintf(" source_code=%s unavailable=%s", provider.Code, provider.UnavailableKind)
	}
	var detail interface{ PlaybackFailureReason() string }
	if errors.As(err, &detail) {
		classification += " reason=" + detail.PlaybackFailureReason()
	}
	var api interface{ APIStatusCode() int }
	if errors.As(err, &api) {
		apiCode = fmt.Sprint(api.APIStatusCode())
	}
	offset := int64(0)
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		offset = syntax.Offset
	}
	return fmt.Sprintf("result=error kind=%s stage=%s http_status=%d api_code=%s json_offset=%d attempts=%d types=%s%s", playbackErrorKind(err), stage, status, apiCode, offset, attempts, types, classification)
}

func isSongURLTemporary(err error) bool {
	var response *netease.SongURLStatusError
	if errors.As(err, &response) {
		return response.Code == -460 || response.Code == 429 || response.Code >= 500 && response.Code <= 599
	}
	return false
}
