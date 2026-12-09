package netease

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"milkfrog-music/internal/source"
)

// A lossless request that NetEase cannot serve falls to the next quality when
// the caller allows it, and the result reports the actual level.
func TestStreamQualityFallback(t *testing.T) {
	unavailable := readFixture(t, "stream_unavailable.json")
	ok := readFixture(t, "stream_ok.json")
	var calls atomic.Int32
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			return jsonResponse(http.StatusOK, unavailable), nil
		}
		return jsonResponse(http.StatusOK, ok), nil
	})

	info, err := New().GetStreamURL(context.Background(), source.StreamRequest{
		Track:                refID(186016),
		Quality:              source.QualityLossless,
		AllowQualityFallback: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls: %d", calls.Load())
	}
	if info.Quality != source.QualityHigh || info.Format != source.FormatMP3 || info.Bitrate != 320000 || info.Size != 4300000 {
		t.Fatalf("stream: %+v", info)
	}
	if info.Source != source.SourceNetEase || info.Delivery != source.DeliveryURL || info.URL == "" {
		t.Fatalf("delivery: %+v", info)
	}
}

// Without fallback, a lower stream is refused rather than silently played.
func TestStreamRejectsLowerQualityWithoutFallback(t *testing.T) {
	ok := readFixture(t, "stream_ok.json")
	var calls atomic.Int32
	mockHTTP(t, func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return jsonResponse(http.StatusOK, ok), nil
	})

	info, err := New().GetStreamURL(context.Background(), source.StreamRequest{
		Track:   refID(186016),
		Quality: source.QualityLossless,
	})
	if info != nil || !isCode(err, source.CodeUnavailable) || calls.Load() != 1 {
		t.Fatalf("info=%+v calls=%d error=%v", info, calls.Load(), err)
	}
}

// A no-copyright answer is CodeUnavailable, so the player may try another
// source instead of retrying the same track as a network failure.
func TestStreamUnavailable(t *testing.T) {
	unavailable := readFixture(t, "stream_unavailable.json")
	var calls atomic.Int32
	mockHTTP(t, func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return jsonResponse(http.StatusOK, unavailable), nil
	})

	_, err := New().GetStreamURL(context.Background(), source.StreamRequest{
		Track:                refID(186016),
		Quality:              source.QualityLow,
		AllowQualityFallback: true,
	})
	if !isCode(err, source.CodeUnavailable) || calls.Load() != 1 {
		t.Fatalf("calls=%d error=%v", calls.Load(), err)
	}
}

// Canceling before the request returns CodeCanceled and sends nothing.
func TestStreamCanceledBeforeRequest(t *testing.T) {
	ok := readFixture(t, "stream_ok.json")
	var calls atomic.Int32
	mockHTTP(t, func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return jsonResponse(http.StatusOK, ok), nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := New().GetStreamURL(ctx, source.StreamRequest{Track: refID(1), Quality: source.QualityLow})
	if !isCode(err, source.CodeCanceled) || calls.Load() != 0 {
		t.Fatalf("calls=%d error=%v", calls.Load(), err)
	}
}

func isCode(err error, code source.ErrorCode) bool {
	var se *source.SourceError
	return errors.As(err, &se) && se.Code == code
}
