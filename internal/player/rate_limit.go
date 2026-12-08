package player

import (
	"context"
	"errors"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

// rateLimitDelays are the waits before retrying a rate-limited lookup:
// one, two, then four seconds. Three backoffs mean at most four attempts
// against the same source, never a tight loop.
var rateLimitDelays = [...]time.Duration{
	time.Second,
	2 * time.Second,
	4 * time.Second,
}

// rateLimitSleep waits out one backoff. Tests replace it so a rate-limit
// sequence proves the delays without spending seven seconds.
var rateLimitSleep = sleepContext

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// rateLimitHint lets a source ask for a longer wait than the exponential
// default, as an HTTP Retry-After would. Adapters may implement it on their
// errors; the existing NetEase error types do not carry the header yet.
type rateLimitHint interface {
	RetryAfter() time.Duration
}

// isRateLimited recognises the source errors that mean "slow down", not
// "this song is gone". The resolver normally classifies them first, but the
// raw forms remain accepted for callers that have not crossed the boundary.
func isRateLimited(err error) bool {
	var se *sourcepkg.SourceError
	if errors.As(err, &se) {
		return se.Code == sourcepkg.CodeRateLimited
	}
	var status *netease.SongURLStatusError
	if errors.As(err, &status) {
		return status.Code == -460 || status.Code == 429
	}
	var httpErr *netease.HTTPStatusError
	if errors.As(err, &httpErr) {
		return httpErr.Status == 429
	}
	return false
}

// waitRateLimit waits before the next attempt when err is a rate limit. It
// reports whether err was a rate limit and whether a wait was actually
// spent, so the caller can stop retrying once the budget is gone.
func waitRateLimit(ctx context.Context, err error, used *int) (limited, waited bool, waitErr error) {
	if !isRateLimited(err) {
		return false, false, nil
	}
	if *used >= len(rateLimitDelays) {
		return true, false, nil
	}
	delay := rateLimitDelays[*used]
	var hint rateLimitHint
	if errors.As(err, &hint) {
		if d := hint.RetryAfter(); d > 0 {
			delay = d
		}
	}
	*used++
	if err := rateLimitSleep(ctx, delay); err != nil {
		return true, true, err
	}
	return true, true, nil
}
