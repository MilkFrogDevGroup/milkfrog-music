package netease

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"testing"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// Every transport and NetEase error lands in one of the unified kinds the UI
// and player use to decide between retrying, changing source and asking the
// listener to sign in.
func TestMapError(t *testing.T) {
	for _, tc := range []struct {
		name      string
		err       error
		want      source.ErrorCode
		retryable bool
		kind      source.UnavailableKind
	}{
		{"canceled", context.Canceled, source.CodeCanceled, false, ""},
		{"deadline", context.DeadlineExceeded, source.CodeTemporary, true, ""},
		{"unavailable", ncm.ErrUnavailable, source.CodeUnavailable, false, source.UnavailableOther},
		{"no copyright", ncm.ErrNoCopyright, source.CodeUnavailable, false, source.UnavailableNoCopyright},
		{"region", ncm.ErrRegionRestricted, source.CodeUnavailable, false, source.UnavailableRegionRestricted},
		{"needs payment", ncm.ErrNeedsPayment, source.CodeUnavailable, false, source.UnavailableNeedsPayment},
		{"taken down", ncm.ErrTakenDown, source.CodeUnavailable, false, source.UnavailableTakenDown},
		{"retry no address", ncm.ErrSongURLRetry, source.CodeTemporary, true, ""},
		{"risk check", &ncm.SongURLStatusError{Code: -460}, source.CodeRateLimited, true, ""},
		{"login", &ncm.SongURLStatusError{Code: 301}, source.CodeUnauthorized, false, ""},
		{"forbidden", &ncm.SongURLStatusError{Code: 403}, source.CodeForbidden, false, ""},
		{"not found", &ncm.SongURLStatusError{Code: 404}, source.CodeNotFound, false, ""},
		{"upstream", &ncm.SongURLStatusError{Code: 503}, source.CodeTemporary, true, ""},
		{"http not found", &ncm.HTTPStatusError{Status: http.StatusNotFound}, source.CodeNotFound, false, ""},
		{"http limited", &httpStatusError{Status: http.StatusTooManyRequests}, source.CodeRateLimited, true, ""},
		{"api limited", &apiCodeError{Code: 429}, source.CodeRateLimited, true, ""},
		{"decode", &decodeError{Err: &json.SyntaxError{}}, source.CodeDecode, false, ""},
		{"network", &net.DNSError{}, source.CodeTemporary, true, ""},
		{"unknown", errors.New("boom"), source.CodeInternal, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := mapError("Test", tc.err)
			var se *source.SourceError
			if !errors.As(got, &se) {
				t.Fatalf("not a SourceError: %T", got)
			}
			if se.Source != source.SourceNetEase || se.Op != "Test" || se.Code != tc.want || se.Retryable != tc.retryable || se.UnavailableKind != tc.kind {
				t.Fatalf("got %+v", se)
			}
			if !errors.Is(got, tc.err) {
				t.Fatalf("original error lost: %v", got)
			}
		})
	}
}

// A song URL's 403 names a region block but must still be a CodeUnavailable
// with the original status in the chain.
func TestMapSongURLForbiddenAsRegion(t *testing.T) {
	status := &ncm.SongURLStatusError{Code: http.StatusForbidden}
	got := mapError("GetStreamURL", status)
	var se *source.SourceError
	if !errors.As(got, &se) || se.Code != source.CodeUnavailable || se.UnavailableKind != source.UnavailableRegionRestricted || se.Retryable {
		t.Fatalf("got %+v", se)
	}
	if !errors.Is(got, ncm.ErrRegionRestricted) || !errors.Is(got, status) {
		t.Fatalf("region status lost: %v", got)
	}
}
