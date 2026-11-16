package lyricsource

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"netease-music-mygo/internal/lyrics"
)

type truncatedQQBody struct{}

func (truncatedQQBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (truncatedQQBody) Close() error             { return nil }

// Only transient failures retry, at most once, without retrying throttling or cancellation.
func TestQQRequestTransientRetry(t *testing.T) {
	for _, tc := range []struct {
		name                                        string
		status                                      int
		transportErr, bodyErr, retryAfter, canceled bool
		want                                        int
		success                                     bool
	}{
		{name: "server", status: 503, want: 2, success: true},
		{name: "transport", transportErr: true, want: 2, success: true},
		{name: "truncated", status: 200, bodyErr: true, want: 2, success: true},
		{name: "not-found", status: 404, want: 1},
		{name: "throttled", status: 429, want: 1},
		{name: "retry-after", status: 503, retryAfter: true, want: 1},
		{name: "canceled", canceled: true, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Header.Get("Referer") != "https://y.qq.com/" {
					t.Fatal("missing referer")
				}
				if calls > 1 {
					return fixtureResponse(200, "ok"), nil
				}
				if tc.transportErr {
					return nil, io.EOF
				}
				resp := fixtureResponse(tc.status, "error")
				if tc.retryAfter {
					resp.Header.Set("Retry-After", "30")
				}
				if tc.bodyErr {
					resp.Body = truncatedQQBody{}
				}
				return resp, nil
			})}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.canceled {
				cancel()
			}
			got, err := qqPost(ctx, client, "https://example.invalid/", "data=1", "test", 1024)
			if calls != tc.want || (err == nil) != tc.success || tc.success && string(got) != "ok" {
				t.Fatalf("calls=%d body=%q error=%v", calls, got, err)
			}
		})
	}
	calls := 0
	client := &http.Client{Transport: fixtureTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return fixtureResponse(503, "busy"), nil
	})}
	if _, err := qqPost(context.Background(), client, "https://example.invalid/", "", "test", 1024); err == nil || calls != 2 {
		t.Fatalf("unbounded retry: calls=%d error=%v", calls, err)
	}
}

// A stalled QRC endpoint leaves time for ordinary lyrics in the same provider window.
func TestQQStalledQRCFallsBackWithinBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			switch {
			case strings.Contains(r.URL.Path, "musicu.fcg"):
				return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":42,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
			case strings.Contains(r.URL.Path, "lyric_download.fcg"):
				<-r.Context().Done()
				return nil, r.Context().Err()
			default:
				return fixtureResponse(200, `{"code":0,"lyric":"WzAwOjAxLjAwXWhlbGxv"}`), nil
			}
		})}
		start := time.Now()
		got, err := (QQProvider{Client: client}).Lookup(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second})
		if err != nil || len(got.Lines) != 1 || got.Lines[0].Text != "hello" || calls != 12 || time.Since(start) != 4*qqRequestBudget {
			t.Fatalf("fallback=%+v error=%v calls=%d elapsed=%v", got, err, calls, time.Since(start))
		}
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			close(started)
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		done := make(chan error, 1)
		go func() {
			_, err := (QQProvider{Client: client}).Lookup(ctx, Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second})
			done <- err
		}()
		<-started
		cancel()
		synctest.Wait()
		if err := <-done; !errors.Is(err, context.Canceled) || calls != 13 {
			t.Fatalf("cancellation retried: calls=%d error=%v", calls, err)
		}
	})
}

// A source timeout gets three fresh retries, then falls back without shortening the next source's budget.
func TestQQThreeSecondSourceRetries(t *testing.T) {
	for _, succeed := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			mobileCalls, calls := 0, 0
			client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if strings.Contains(r.URL.Path, "musicu.fcg") {
					mobile := strings.Contains(readRequestBody(t, r), "DoSearchForQQMusicMobile")
					if mobile {
						mobileCalls++
					}
					if !succeed || mobileCalls < 4 {
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":42,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
				}
				if strings.Contains(r.URL.Path, "lyric_download.fcg") {
					return fixtureResponse(501, "unsupported"), nil
				}
				return fixtureResponse(200, `{"code":0,"lyric":"WzAwOjAxLjAwXWhlbGxv","trans":"WzAwOjAxLjAwXWhlbGxv"}`), nil
			})}
			fallback := &fakeProvider{result: Result{Lines: []lyrics.Line{{Text: "fallback", Translation: "translation"}}}}
			r := &Resolver{Providers: map[string]Provider{QQMusic: QQProvider{Client: client}, NetEase: fallback}}
			start := time.Now()
			got, err := r.Resolve(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second}, []string{QQMusic, NetEase})
			wantSource, elapsed, wantCalls, fallbackCalls := NetEase, 12*time.Second, 8, 1
			if succeed {
				wantSource, elapsed, wantCalls, fallbackCalls = QQMusic, 9*time.Second, 9, 0
			}
			if err != nil || got.Source != wantSource || time.Since(start) != elapsed || calls != wantCalls || mobileCalls != 4 || fallback.calls != fallbackCalls {
				t.Fatalf("success=%v result=%+v err=%v elapsed=%v calls=%d mobile=%d fallback=%d", succeed, got, err, time.Since(start), calls, mobileCalls, fallback.calls)
			}
		})
	}
}

func readRequestBody(t *testing.T, r *http.Request) string {
	t.Helper()
	data, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Canceling partway through a round must never start a retry or the lower-priority source.
func TestQQSourceRetryParentCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		fallback := &fakeProvider{result: Result{Lines: []lyrics.Line{{Text: "fallback"}}}}
		r := &Resolver{Providers: map[string]Provider{QQMusic: QQProvider{Client: client}, NetEase: fallback}}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			_, err := r.Resolve(ctx, Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second}, []string{QQMusic, NetEase})
			done <- err
		}()
		time.Sleep(700 * time.Millisecond)
		cancel()
		synctest.Wait()
		if err := <-done; !errors.Is(err, context.Canceled) || calls != 1 || fallback.calls != 0 {
			t.Fatalf("cancel=%v calls=%d fallback=%d", err, calls, fallback.calls)
		}
	})
}

// A temporary QRC or translation failure must retry even after ordinary lyrics become available.
func TestQQPartialDoesNotShortCircuitRetries(t *testing.T) {
	for _, translationFailure := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			rounds := 0
			client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				switch {
				case strings.Contains(r.URL.Path, "musicu.fcg"):
					rounds++
					return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":42,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
				case strings.Contains(r.URL.Path, "lyric_download.fcg"):
					if rounds == 1 && !translationFailure {
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					trans := ""
					if rounds > 1 {
						trans = "<contentts>[00:01.00]translation</contentts>"
					}
					return fixtureResponse(200, `<root><content>[1000,1000]hello(1000,1000)</content>`+trans+`</root>`), nil
				default:
					if translationFailure {
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					return fixtureResponse(200, `{"code":0,"lyric":"WzAwOjAxLjAwXWhlbGxv"}`), nil
				}
			})}
			start := time.Now()
			got, err := (QQProvider{Client: client}).Lookup(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second})
			if err != nil || rounds != 2 || !got.Verbatim || !hasTranslation(got.Lines) || time.Since(start) != qqRequestBudget {
				t.Fatalf("translationFailure=%v rounds=%d result=%+v err=%v elapsed=%v", translationFailure, rounds, got, err, time.Since(start))
			}
		})
	}
}

// A usable original survives the twelve-second source deadline, but never a user cancellation.
func TestQQPartialAtEnvelopeDeadlineAndCancellation(t *testing.T) {
	for _, cancelParent := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			rounds := 0
			client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				if strings.Contains(r.URL.Path, "musicu.fcg") {
					if rounds > 0 {
						<-r.Context().Done()
						return nil, r.Context().Err()
					}
					rounds++
					time.Sleep(500 * time.Millisecond)
					return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":42,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
				}
				if strings.Contains(r.URL.Path, "lyric_download.fcg") {
					return fixtureResponse(200, `<root><content>[1000,1000]hello(1000,1000)</content></root>`), nil
				}
				<-r.Context().Done()
				return nil, r.Context().Err()
			})}
			fallback := &fakeProvider{err: errors.New("unavailable")}
			resolver := &Resolver{Providers: map[string]Provider{QQMusic: QQProvider{Client: client}, NetEase: fallback}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if cancelParent {
				time.AfterFunc(3200*time.Millisecond, cancel)
			}
			start := time.Now()
			got, err := resolver.Resolve(ctx, Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second}, []string{QQMusic, NetEase})
			if cancelParent {
				if !errors.Is(err, context.Canceled) || len(got.Lines) != 0 || fallback.calls != 0 {
					t.Fatalf("canceled result=%+v err=%v fallback=%d", got, err, fallback.calls)
				}
			} else if err != nil || got.Source != QQMusic || !got.Verbatim || fallback.calls != 1 || time.Since(start) != qqTotalBudget {
				t.Fatalf("deadline result=%+v err=%v fallback=%d elapsed=%v", got, err, fallback.calls, time.Since(start))
			}
		})
	}
}
