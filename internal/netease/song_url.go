package netease

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// SongURLStatusError distinguishes a temporary request refusal from a track
// which is unavailable. It contains no response body or signed audio URL.
type SongURLStatusError struct{ Code int }

func (e *SongURLStatusError) Error() string { return fmt.Sprintf("netease: song url: code %d", e.Code) }

// HTTPStatusError retains only the HTTP status and the fixed API endpoint.
type HTTPStatusError struct {
	Status int
	path   string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("netease: %s: HTTP %d", e.path, e.Status)
}

// SongURLRetryError exposes attempt count while preserving error identities.
type SongURLRetryError struct {
	Attempts int
	Err      error
}

func (e *SongURLRetryError) Error() string { return e.Err.Error() }
func (e *SongURLRetryError) Unwrap() error { return e.Err }

// SongURLOnceContext looks up the track within one two-second budget. Only an
// EAPI -460 response gets one WEAPI attempt before playback tries other sources.
func SongURLOnceContext(ctx context.Context, id int64, level string) (*Stream, error) {
	requestCtx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	if err := requestCtx.Err(); err != nil {
		return nil, err
	}
	info, err := songURLAttempt(requestCtx, id, level)
	var status *SongURLStatusError
	if requestCtx.Err() == nil && errors.As(err, &status) && status.Code == -460 {
		info, err = weapiSongURL(requestCtx, id, level)
	}
	if requestCtx.Err() != nil {
		return nil, requestCtx.Err()
	}
	if err == nil {
		info.URLAttempts = 1
	}
	return info, err
}

// SongURLContext makes at most five attempts for the same song. Each request
// has two seconds to respond; a timed-out request is canceled before retrying.
// Caller cancellation stops all retries. Permissions, previews and unsupported
// formats are never retried, and the whole operation is bounded to ten seconds.
func SongURLContext(ctx context.Context, id int64, level string) (*Stream, error) {
	const attempts = 5
	const requestTimeout = 2 * time.Second
	ctx, cancel := context.WithTimeout(ctx, attempts*requestTimeout)
	defer cancel()
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, &SongURLRetryError{Attempts: attempt - 1, Err: err}
		}
		requestCtx, stop := context.WithTimeout(ctx, requestTimeout)
		info, err := songURLAttempt(requestCtx, id, level)
		requestErr := requestCtx.Err()
		stop()
		if ctx.Err() != nil {
			return nil, &SongURLRetryError{Attempts: attempt, Err: ctx.Err()}
		}
		if requestErr != nil {
			err = requestErr
		}
		if err == nil {
			info.URLAttempts = attempt
			return info, nil
		}
		if attempt >= attempts || !errors.Is(err, context.DeadlineExceeded) && !temporarySongURL(err) && !errors.Is(err, ErrSongURLRetry) {
			return nil, &SongURLRetryError{Attempts: attempt, Err: err}
		}
	}
}

func songURLAttempt(ctx context.Context, id int64, level string) (*Stream, error) {
	var res songURL
	if err := eapiPostContext(ctx, "/api/song/enhance/player/url/v1", songURLData(id, level), &res); err != nil {
		return nil, err
	}
	return res.stream(level)
}

// Each request gets its own data: EAPI adds a header with the session cookies.
func songURLData(id int64, level string) map[string]any {
	encode := "mp3"
	if Lossless(level) {
		encode = "flac"
	}
	return map[string]any{"ids": fmt.Sprintf("[%d]", id), "level": level, "encodeType": encode}
}

func temporarySongURL(err error) bool {
	var api *SongURLStatusError
	if errors.As(err, &api) {
		return transientSongURLCode(api.Code)
	}
	var httpErr *HTTPStatusError
	if errors.As(err, &httpErr) {
		return transientSongURLCode(httpErr.Status)
	}
	var netErr net.Error
	return errors.As(err, &netErr) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}
func transientSongURLCode(code int) bool {
	switch code {
	case -460, http.StatusTooManyRequests, 500, 502, 503, 504:
		return true
	}
	return false
}
