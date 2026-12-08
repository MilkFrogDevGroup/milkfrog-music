package netease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// apiCodeError is a NetEase answer whose body carries a non-200 code.
type apiCodeError struct {
	Path    string
	Code    int
	Message string
}

func (e *apiCodeError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("netease: %s: code %d %s", e.Path, e.Code, e.Message)
	}
	return fmt.Sprintf("netease: %s: code %d", e.Path, e.Code)
}

// httpStatusError is an HTTP answer that is not a 200.
type httpStatusError struct {
	Path   string
	Status int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("netease: %s: HTTP %d", e.Path, e.Status)
}

// decodeError is a malformed or unexpected response body.
type decodeError struct {
	Path string
	Err  error
}

func (e *decodeError) Error() string { return fmt.Sprintf("netease: %s: %v", e.Path, e.Err) }
func (e *decodeError) Unwrap() error { return e.Err }

func sourceErr(op string, code source.ErrorCode, retryable bool, err error) *source.SourceError {
	return sourceErrKind(op, code, retryable, "", err)
}

func sourceErrKind(op string, code source.ErrorCode, retryable bool, kind source.UnavailableKind, err error) *source.SourceError {
	return &source.SourceError{
		Source: source.SourceNetEase, Op: op, Code: code, Retryable: retryable,
		UnavailableKind: kind, Err: err,
	}
}

func unavailableErrKind(op string, kind source.UnavailableKind, err error) *source.SourceError {
	return sourceErrKind(op, source.CodeUnavailable, false, kind, err)
}

func unsupportedErr(op, what string) error {
	return sourceErr(op, source.CodeUnsupported, false, fmt.Errorf("%s is not supported", what))
}

func notFoundErr(op, what string) error {
	return sourceErr(op, source.CodeNotFound, false, errors.New(what))
}

func unavailableErr(op string, err error) error {
	if err == nil {
		err = errors.New("no stream available")
	}
	return unavailableErrKind(op, source.UnavailableOther, err)
}

// mapError turns a NetEase or transport error into the unified error kind.
// The original error stays in the chain, so callers can still inspect it
// when they need to, while the code decides whether to retry or change source.
func mapError(op string, err error) error {
	if err == nil {
		return nil
	}
	var already *source.SourceError
	if errors.As(err, &already) {
		return err
	}
	if errors.Is(err, context.Canceled) {
		return sourceErr(op, source.CodeCanceled, false, err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return sourceErr(op, source.CodeTemporary, true, err)
	}
	switch {
	case errors.Is(err, ncm.ErrNoCopyright):
		return unavailableErrKind(op, source.UnavailableNoCopyright, err)
	case errors.Is(err, ncm.ErrRegionRestricted):
		return unavailableErrKind(op, source.UnavailableRegionRestricted, err)
	case errors.Is(err, ncm.ErrNeedsPayment):
		return unavailableErrKind(op, source.UnavailableNeedsPayment, err)
	case errors.Is(err, ncm.ErrTakenDown):
		return unavailableErrKind(op, source.UnavailableTakenDown, err)
	case errors.Is(err, ncm.ErrUnavailable):
		return unavailableErrKind(op, source.UnavailableOther, err)
	case errors.Is(err, ncm.ErrSongURLRetry):
		return sourceErr(op, source.CodeTemporary, true, err)
	}
	var songStatus *ncm.SongURLStatusError
	if errors.As(err, &songStatus) {
		if op == "GetStreamURL" && songStatus.Code == http.StatusForbidden {
			// A song-URL permission refusal is how a region block reaches us;
			// keep the original status in the chain as well.
			return unavailableErrKind(op, source.UnavailableRegionRestricted,
				fmt.Errorf("%w: %w", ncm.ErrRegionRestricted, err))
		}
		code, retryable := codeForAPI(songStatus.Code)
		return sourceErr(op, code, retryable, err)
	}
	var reportStatus *ncm.ReportStatusError
	if errors.As(err, &reportStatus) {
		code, retryable := codeForAPI(reportStatus.Code)
		return sourceErr(op, code, retryable, err)
	}
	var ncmHTTP *ncm.HTTPStatusError
	if errors.As(err, &ncmHTTP) {
		code, retryable := codeForHTTP(ncmHTTP.Status)
		return sourceErr(op, code, retryable, err)
	}
	var api *apiCodeError
	if errors.As(err, &api) {
		code, retryable := codeForAPI(api.Code)
		return sourceErr(op, code, retryable, err)
	}
	var httpErr *httpStatusError
	if errors.As(err, &httpErr) {
		code, retryable := codeForHTTP(httpErr.Status)
		return sourceErr(op, code, retryable, err)
	}
	var dec *decodeError
	var syntax *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &dec) || errors.As(err, &syntax) || errors.As(err, &typeErr) || errors.Is(err, io.ErrUnexpectedEOF) {
		return sourceErr(op, source.CodeDecode, false, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return sourceErr(op, source.CodeTemporary, true, err)
	}
	return sourceErr(op, source.CodeInternal, false, err)
}

func codeForAPI(code int) (source.ErrorCode, bool) {
	switch code {
	case 301:
		return source.CodeUnauthorized, false
	case 403:
		return source.CodeForbidden, false
	case 404:
		return source.CodeNotFound, false
	case -460, 429:
		return source.CodeRateLimited, true
	case 500, 502, 503, 504:
		return source.CodeTemporary, true
	}
	return source.CodeInternal, false
}

func codeForHTTP(status int) (source.ErrorCode, bool) {
	switch {
	case status == http.StatusUnauthorized:
		return source.CodeUnauthorized, false
	case status == http.StatusForbidden:
		return source.CodeForbidden, false
	case status == http.StatusNotFound:
		return source.CodeNotFound, false
	case status == http.StatusRequestTimeout:
		return source.CodeTemporary, true
	case status == http.StatusTooManyRequests:
		return source.CodeRateLimited, true
	case status >= 500:
		return source.CodeTemporary, true
	}
	return source.CodeInternal, false
}
