package player

import (
	"context"
	"errors"
	"net"
	"net/http"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

// stubRateLimitSleep records the waits a rate-limit sequence asks for,
// without spending them.
func stubRateLimitSleep(t *testing.T) *[]time.Duration {
	t.Helper()
	old := rateLimitSleep
	delays := &[]time.Duration{}
	rateLimitSleep = func(_ context.Context, d time.Duration) error {
		*delays = append(*delays, d)
		return nil
	}
	t.Cleanup(func() { rateLimitSleep = old })
	return delays
}

// A rate limit waits one, two, then four seconds and then gives up, but a
// network failure keeps its old three immediate tries.
func TestRateLimitBackoffSeparatesNetworkRetries(t *testing.T) {
	stubSourceOrder(t)
	delays := stubRateLimitSleep(t)
	var calls int
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		calls++
		return nil, &net.OpError{Op: "dial", Err: errors.New("no route to host")}
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		t.Fatal("a network failure must not change source")
		return nil, nil
	}
	p := &Player{}
	if _, err := p.resolveSource(context.Background(), netease.Track{ID: 42}, "exhigh", true, true, 1); err == nil {
		t.Fatal("network failure reported success")
	}
	if calls != 3 {
		t.Fatalf("network retries=%d, want 3", calls)
	}
	if len(*delays) != 0 {
		t.Fatalf("network failure slept %v", *delays)
	}
}

// A rate limit that keeps saying no stops after the third backoff, so the
// upstream is not hit a fourth time after the last wait.
func TestRateLimitBackoffStopsAfterBudget(t *testing.T) {
	stubSourceOrder(t)
	delays := stubRateLimitSleep(t)
	var calls int
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		calls++
		return nil, &netease.SongURLStatusError{Code: -460}
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		t.Fatal("a rate limit must not change source")
		return nil, nil
	}
	p := &Player{}
	if _, err := p.resolveSource(context.Background(), netease.Track{ID: 42}, "exhigh", true, true, 1); err == nil {
		t.Fatal("rate limit reported success")
	}
	if calls != 4 {
		t.Fatalf("attempts=%d, want 4", calls)
	}
	if want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}; !reflect.DeepEqual(*delays, want) {
		t.Fatalf("backoffs=%v, want %v", *delays, want)
	}
}

// A Retry-After style hint replaces the exponential wait it introduces.
func TestRateLimitBackoffPrefersHint(t *testing.T) {
	stubSourceOrder(t)
	delays := stubRateLimitSleep(t)
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, &hintedRateLimit{
			SongURLStatusError: &netease.SongURLStatusError{Code: -460},
			after:              30 * time.Second,
		}
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		t.Fatal("a rate limit must not change source")
		return nil, nil
	}
	p := &Player{}
	_, _ = p.resolveSource(context.Background(), netease.Track{ID: 42}, "exhigh", true, true, 1)
	if want := []time.Duration{30 * time.Second, 30 * time.Second, 30 * time.Second}; !reflect.DeepEqual(*delays, want) {
		t.Fatalf("backoffs=%v, want %v", *delays, want)
	}
}

type hintedRateLimit struct {
	*netease.SongURLStatusError
	after time.Duration
}

func (e *hintedRateLimit) Unwrap() error             { return e.SongURLStatusError }
func (e *hintedRateLimit) RetryAfter() time.Duration { return e.after }

// A Retry-After on an HTTP error survives the SourceError wrapper and replaces
// the exponential waits playback would otherwise spend.
func TestRateLimitBackoffUsesHTTPRetryAfter(t *testing.T) {
	stubSourceOrder(t)
	delays := stubRateLimitSleep(t)
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, &sourcepkg.SourceError{
			Source: sourcepkg.SourceNetEase, Op: "GetStreamURL",
			Code: sourcepkg.CodeRateLimited, Retryable: true,
			Err: &netease.HTTPStatusError{Status: http.StatusTooManyRequests, RetryAfterHeader: "7"},
		}
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		t.Fatal("a rate limit must not change source")
		return nil, nil
	}
	p := &Player{}
	_, _ = p.resolveSource(context.Background(), netease.Track{ID: 42}, "exhigh", true, true, 1)
	if want := []time.Duration{7 * time.Second, 7 * time.Second, 7 * time.Second}; !reflect.DeepEqual(*delays, want) {
		t.Fatalf("backoffs=%v, want %v", *delays, want)
	}
}

// A 429 without Retry-After keeps the exponential one, two, four seconds.
func TestRateLimitBackoffDefaultsWithoutRetryAfter(t *testing.T) {
	stubSourceOrder(t)
	delays := stubRateLimitSleep(t)
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, &netease.HTTPStatusError{Status: http.StatusTooManyRequests}
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		t.Fatal("a rate limit must not change source")
		return nil, nil
	}
	p := &Player{}
	_, _ = p.resolveSource(context.Background(), netease.Track{ID: 42}, "exhigh", true, true, 1)
	if want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}; !reflect.DeepEqual(*delays, want) {
		t.Fatalf("backoffs=%v, want %v", *delays, want)
	}
}

// Canceling during a backoff must return at once, without another lookup.
func TestRateLimitBackoffHonorsContext(t *testing.T) {
	stubSourceOrder(t)
	old := rateLimitSleep
	rateLimitSleep = sleepContext
	t.Cleanup(func() { rateLimitSleep = old })
	synctest.Test(t, func(t *testing.T) {
		var calls int
		songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
			calls++
			return nil, &netease.SongURLStatusError{Code: -460}
		}
		findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
			t.Fatal("a rate limit must not change source")
			return nil, nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(10 * time.Millisecond)
			cancel()
		}()
		start := time.Now()
		_, err := (&Player{}).resolveSource(ctx, netease.Track{ID: 42}, "exhigh", true, true, 1)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v, want canceled", err)
		}
		if calls != 1 {
			t.Fatalf("lookups=%d after cancellation, want 1", calls)
		}
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("cancellation waited %v", elapsed)
		}
	})
}
