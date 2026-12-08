package netease

import (
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

// A failed response keeps its Retry-After in either delay-seconds or
// HTTP-date form; a missing or malformed header carries no hint.
func TestHTTPStatusErrorRetryAfter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		after := func(header string) time.Duration {
			res := lyricResponse(http.StatusTooManyRequests, "")
			if header != "" {
				res.Header.Set("Retry-After", header)
			}
			_, err := eapiBody("/song", res)
			var status *HTTPStatusError
			if !errors.As(err, &status) || status.Status != http.StatusTooManyRequests {
				t.Fatalf("Retry-After %q: error %T, want HTTPStatusError", header, err)
			}
			return status.RetryAfter()
		}

		if got := after("7"); got != 7*time.Second {
			t.Fatalf("delay-seconds: %v, want 7s", got)
		}
		date := time.Now().Add(7 * time.Second).UTC().Format(http.TimeFormat)
		if got := after(date); got < 6*time.Second || got > 7*time.Second {
			t.Fatalf("HTTP-date: %v, want about 7s", got)
		}
		for _, header := range []string{"", "soon", "-5", time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)} {
			if got := after(header); got != 0 {
				t.Fatalf("Retry-After %q: %v, want no hint", header, got)
			}
		}
	})
}
