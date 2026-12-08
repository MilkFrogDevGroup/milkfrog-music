package source

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
)

// The one stream verdict: permanent track failures may change source, only an
// exhausted chain skips, and connection trouble only retries.
func TestClassifyStreamError(t *testing.T) {
	unavailable := func(kind UnavailableKind) error {
		return &SourceError{
			Source: SourceNetEase, Op: "GetStreamURL", Code: CodeUnavailable,
			UnavailableKind: kind, Err: errors.New("no stream"),
		}
	}
	for _, tc := range []struct {
		name string
		err  error
		want StreamVerdict
	}{
		{"no copyright", unavailable(UnavailableNoCopyright), StreamVerdict{Permanent: true, ChangeSource: true, Kind: UnavailableNoCopyright}},
		{"region restricted", unavailable(UnavailableRegionRestricted), StreamVerdict{Permanent: true, ChangeSource: true, Kind: UnavailableRegionRestricted}},
		{"needs payment", unavailable(UnavailableNeedsPayment), StreamVerdict{Permanent: true, ChangeSource: true, Kind: UnavailableNeedsPayment}},
		{"taken down", unavailable(UnavailableTakenDown), StreamVerdict{Permanent: true, ChangeSource: true, Kind: UnavailableTakenDown}},
		{"unavailable other", unavailable(UnavailableOther), StreamVerdict{Permanent: true, ChangeSource: true, Kind: UnavailableOther}},
		{"rate limited", &SourceError{Code: CodeRateLimited, Retryable: true}, StreamVerdict{Retry: true}},
		{"timeout", context.DeadlineExceeded, StreamVerdict{Retry: true}},
		{"network interrupted", &net.OpError{Op: "dial", Err: errors.New("no route to host")}, StreamVerdict{Retry: true}},
		{"not found", &SourceError{Code: CodeNotFound}, StreamVerdict{Permanent: true, ChangeSource: true}},
		{"unsupported", &SourceError{Code: CodeUnsupported}, StreamVerdict{ChangeSource: true}},
		{"canceled", context.Canceled, StreamVerdict{}},
		{"unknown", errors.New("boom"), StreamVerdict{Retry: true}},
		{
			"exhausted sources",
			fmt.Errorf("%w: %w", ErrNoPlayableSource, unavailable(UnavailableNoCopyright)),
			StreamVerdict{Permanent: true, Skip: true, Kind: UnavailableNoCopyright},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyStreamError(tc.err); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// A network, timeout or rate limit never lets the queue skip or change source.
func TestTransientFailureNeverSkipsOrChangesSource(t *testing.T) {
	for _, err := range []error{
		&SourceError{Code: CodeRateLimited, Retryable: true},
		context.DeadlineExceeded,
		&net.OpError{Op: "read", Err: errors.New("connection reset")},
		&SourceError{Code: CodeTemporary, Retryable: true},
	} {
		got := ClassifyStreamError(err)
		if got.Skip || got.ChangeSource || !got.Retry {
			t.Fatalf("%v: %+v", err, got)
		}
	}
}
