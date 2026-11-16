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

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/unlock"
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

// Only one logger writes this file in the single-instance application. Keep one
// previous segment so repeated failures cannot fill the user's disk.
type playbackLogFile struct {
	path  string
	limit int64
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
	offset := int64(0)
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		offset = syntax.Offset
	}
	return fmt.Sprintf("result=error kind=%s stage=%s http_status=%d api_code=%s json_offset=%d attempts=%d types=%s", playbackErrorKind(err), stage, status, apiCode, offset, attempts, types)
}

func isSongURLTemporary(err error) bool {
	var response *netease.SongURLStatusError
	if errors.As(err, &response) {
		return response.Code == -460 || response.Code == 429 || response.Code >= 500 && response.Code <= 599
	}
	return false
}
