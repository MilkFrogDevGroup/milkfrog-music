package netease

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type lyricTransport func(*http.Request) (*http.Response, error)

func (f lyricTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func lyricResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}
func mockLyricsHTTP(t *testing.T, f lyricTransport) {
	t.Helper()
	oldDefault, oldClient := http.DefaultTransport, httpClient.Transport
	http.DefaultTransport = f
	httpClient.Transport = f
	t.Cleanup(func() { http.DefaultTransport = oldDefault; httpClient.Transport = oldClient })
}

// Failure of either NetEase endpoint must preserve synchronized lyrics from the other endpoint.
func TestLyricsContextIndependentEndpoints(t *testing.T) {
	for _, failLRC := range []bool{false, true} {
		t.Run(map[bool]string{true: "lrc-failed", false: "yrc-failed"}[failLRC], func(t *testing.T) {
			mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
				lrc := r.Method == "GET"
				if lrc == failLRC {
					return lyricResponse(503, `unavailable`), nil
				}
				if lrc {
					return lyricResponse(200, `{"code":200,"lrc":{"lyric":"[00:01.00]line"},"tlyric":{"lyric":"[00:01.00]translation"}}`), nil
				}
				return lyricResponse(200, `{"code":200,"yrc":{"lyric":"[1000,1000](1000,1000,0)word"}}`), nil
			})
			l, tr, y, err := LyricsContext(context.Background(), 1)
			if err != nil || failLRC && (y == "" || l != "") || !failLRC && (l == "" || tr == "" || y != "") {
				t.Fatalf("lrc=%q tr=%q yrc=%q err=%v", l, tr, y, err)
			}
		})
	}
}

// A hung companion endpoint cannot discard lyrics already received when the shared source deadline expires.
func TestLyricsContextPartialDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
			if r.Method == "GET" {
				return lyricResponse(200, `{"code":200,"lrc":{"lyric":"[00:01.00]line"}}`), nil
			}
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		l, _, _, err := LyricsContext(ctx, 1)
		if err != nil || l == "" {
			t.Fatalf("partial result discarded: %q %v", l, err)
		}
	})
}

// Prefer the word-aligned reading when available, otherwise keep the standard romanization.
func TestLyricTracksRomanization(t *testing.T) {
	for _, timed := range []bool{false, true} {
		t.Run(map[bool]string{false: "standard", true: "timed"}[timed], func(t *testing.T) {
			mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
				if r.Method == "GET" {
					if r.URL.Query().Get("rv") != "-1" {
						t.Error("romanization was not requested")
					}
					return lyricResponse(200, `{"code":200,"lrc":{"lyric":"original"},"tlyric":{"lyric":"translation"},"romalrc":{"lyric":"standard"}}`), nil
				}
				if timed {
					return lyricResponse(200, `{"code":200,"yrc":{"lyric":"words"},"yromalrc":{"lyric":"timed"}}`), nil
				}
				return lyricResponse(200, `{"code":200,"romalrc":{"lyric":"alternate"}}`), nil
			})
			got, err := LyricTracksContext(context.Background(), 1)
			if err != nil || got.Romanization != map[bool]string{false: "standard", true: "timed"}[timed] || got.Translation != "translation" || got.LRC != "original" {
				t.Fatalf("wrong lyric tracks: %+v %v", got, err)
			}
		})
	}
}
