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

	"milkfrog-music/internal/lyrics"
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
			client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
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
	client := &http.Client{Transport: legacyQQTransport(func(*http.Request) (*http.Response, error) {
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
		client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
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
		if err != nil || len(got.Lines) != 1 || got.Lines[0].Text != "hello" || calls != 9 || time.Since(start) != 4*qqRequestBudget {
			t.Fatalf("fallback=%+v error=%v calls=%d elapsed=%v", got, err, calls, time.Since(start))
		}
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		client.Transport = legacyQQTransport(func(r *http.Request) (*http.Response, error) {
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
		if err := <-done; !errors.Is(err, context.Canceled) || calls != 10 {
			t.Fatalf("cancellation retried: calls=%d error=%v", calls, err)
		}
	})
}

// A source timeout gets three fresh retries, then falls back without shortening the next source's budget.
func TestQQThreeSecondSourceRetries(t *testing.T) {
	for _, succeed := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			mobileCalls, calls := 0, 0
			client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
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

// A slow catalogue match must leave the next round free to retry the lyric download for the exact recording.
func TestQQCatalogueVersionAndDownloadRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		searches, downloads := 0, 0
		client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/splcloud/fcgi-bin/smartbox_new.fcg":
				return fixtureResponse(200, `{"code":0,"data":{}}`), nil
			case "/soso/fcgi-bin/search_for_qq_cp":
				searches++
				if r.Method != http.MethodGet || r.URL.Query().Get("w") != "Track (Acoustic) Singer" {
					t.Fatalf("wrong catalogue query: %s %s", r.Method, r.URL.RawQuery)
				}
				time.Sleep(2400 * time.Millisecond)
				return fixtureResponse(200, `{"code":0,"data":{"song":{"list":[
					{"songid":41,"songname":"Track","interval":180,"albumname":"Release","singer":[{"name":"Singer"}]},
					{"songid":42,"songname":"Track (Acoustic)","songmid":"002TrackAcoustic","interval":180,"albumname":"Acoustic Release","singer":[{"name":"Singer"}]},
					{"songid":43,"songname":"Track (Acoustic)","interval":180,"albumname":"Release","singer":[{"name":"Cover Artist"}]}
				]}}}`), nil
			case "/qqmusic/fcgi-bin/lyric_download.fcg":
				downloads++
				if err := r.ParseForm(); err != nil || r.Form.Get("musicid") != "42" {
					t.Fatalf("requested the wrong recording: %v (%v)", r.Form, err)
				}
				select {
				case <-r.Context().Done():
					return nil, r.Context().Err()
				case <-time.After(time.Second):
					return fixtureResponse(200, `<root><content>[1000,1000]hello(1000,1000)</content><contentts>[00:01.00]translation</contentts></root>`), nil
				}
			default:
				t.Fatalf("catalogue match should not depend on the legacy endpoints: %s", r.URL.Path)
				return nil, nil
			}
		})}
		fallback := &fakeProvider{result: Result{Lines: []lyrics.Line{{Text: "fallback", Translation: "translation"}}}}
		r := &Resolver{Providers: map[string]Provider{QQMusic: QQProvider{Client: client}, NetEase: fallback}}
		got, err := r.Resolve(context.Background(), Metadata{Title: "Track (Acoustic)", Artists: []string{"Singer"}, Duration: 180 * time.Second}, []string{QQMusic, NetEase})
		if err != nil || got.Source != QQMusic || got.SourceID != "42" || !got.Verbatim || !hasTranslation(got.Lines) || searches != 1 || downloads != 2 || fallback.calls != 0 {
			t.Fatalf("result=%+v err=%v searches=%d downloads=%d fallback=%d", got, err, searches, downloads, fallback.calls)
		}
	})
}

// Repeating a slow catalog first can starve the legacy search, even when that search recovers from a temporary 2001.
func TestQQSearchRetryStartsWithAnotherRoute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		catalogCalls, mobileCalls := 0, 0
		client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/splcloud/fcgi-bin/smartbox_new.fcg":
				return fixtureResponse(200, `{"code":0,"data":{}}`), nil
			case "/soso/fcgi-bin/search_for_qq_cp":
				catalogCalls++
				<-r.Context().Done()
				return nil, r.Context().Err()
			case "/cgi-bin/musicu.fcg":
				if strings.Contains(readRequestBody(t, r), "DoSearchForQQMusicDesktop") {
					return fixtureResponse(200, `{"req_1":{"code":2001}}`), nil
				}
				mobileCalls++
				if mobileCalls == 1 {
					return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"code":2001}}`), nil
				}
				time.Sleep(time.Second)
				if err := r.Context().Err(); err != nil {
					return nil, err
				}
				return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":42,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
			case "/qqmusic/fcgi-bin/lyric_download.fcg":
				return fixtureResponse(200, `<root><content>[1000,1000]hello(1000,1000)</content><contentts>[00:01.00]translation</contentts></root>`), nil
			default:
				t.Fatalf("unexpected endpoint: %s", r.URL.Path)
				return nil, nil
			}
		})}
		got, err := (QQProvider{Client: client}).Lookup(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second})
		if err != nil || !got.Verbatim || !hasTranslation(got.Lines) || catalogCalls != 1 || mobileCalls != 2 {
			t.Fatalf("result=%+v err=%v catalog=%d mobile=%d", got, err, catalogCalls, mobileCalls)
		}
	})
}

// Canceling partway through a round must never start a retry or the lower-priority source.
func TestQQSourceRetryParentCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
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
			rounds, searches := 0, 0
			client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
				switch {
				case strings.Contains(r.URL.Path, "musicu.fcg"):
					searches++
					return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":42,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
				case strings.Contains(r.URL.Path, "lyric_download.fcg"):
					rounds++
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
			if err != nil || rounds != 2 || searches != 1 || !got.Verbatim || !hasTranslation(got.Lines) || time.Since(start) != qqRequestBudget {
				t.Fatalf("translationFailure=%v rounds=%d searches=%d result=%+v err=%v elapsed=%v", translationFailure, rounds, searches, got, err, time.Since(start))
			}
		})
	}
}

// A usable original survives the twelve-second source deadline, but never a user cancellation.
func TestQQPartialAtEnvelopeDeadlineAndCancellation(t *testing.T) {
	for _, cancelParent := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			rounds := 0
			client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
				if strings.Contains(r.URL.Path, "musicu.fcg") {
					return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":42,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
				}
				if strings.Contains(r.URL.Path, "lyric_download.fcg") {
					rounds++
					if rounds == 1 {
						time.Sleep(1500 * time.Millisecond)
						return fixtureResponse(200, `<root><content>[1000,1000]hello(1000,1000)</content></root>`), nil
					}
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

// A temporary QQ error must survive an empty search or lyric fallback in the same round.
func TestQQRetrySurvivesFallback(t *testing.T) {
	for _, failure := range []string{"mobile-timeout", "mobile-malformed", "qrc-timeout", "qrc-then-lrc-not-found", "lrc-malformed"} {
		t.Run(failure, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				searches, downloads := 0, 0
				start := time.Now()
				client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
					switch {
					case strings.Contains(r.URL.Path, "musicu.fcg"):
						if strings.Contains(readRequestBody(t, r), "DoSearchForQQMusicDesktop") {
							return fixtureResponse(200, `{"req_1":{"data":{"body":{"song":{"list":[]}}}}}`), nil
						}
						searches++
						if searches == 1 && failure == "mobile-timeout" {
							<-r.Context().Done()
							return nil, r.Context().Err()
						}
						if searches == 1 && failure == "mobile-malformed" {
							return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{}}}}`), nil
						}
						return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":42,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
					case strings.Contains(r.URL.Path, "lyric_download.fcg"):
						downloads++
						// A 503 retries once within the same HTTP request window.
						wantDownloads := 2
						if failure == "qrc-then-lrc-not-found" {
							wantDownloads = 3
						}
						if searches > 1 || downloads >= wantDownloads {
							return fixtureResponse(200, `<root><content>[1000,1000]hello(1000,1000)</content><contentts>[00:01.00]translation</contentts></root>`), nil
						}
						switch failure {
						case "qrc-timeout":
							<-r.Context().Done()
							return nil, r.Context().Err()
						case "qrc-then-lrc-not-found":
							return fixtureResponse(503, "busy"), nil
						default:
							return fixtureResponse(404, "not found"), nil
						}
					default:
						switch failure {
						case "qrc-timeout":
							return fixtureResponse(200, `{"code":0,"lyric":""}`), nil
						case "lrc-malformed":
							return fixtureResponse(200, `<html>gateway error</html>`), nil
						default:
							return fixtureResponse(404, "not found"), nil
						}
					}
				})}
				fallback := &fakeProvider{result: Result{Lines: []lyrics.Line{{Text: "fallback", Translation: "translation"}}}}
				resolver := &Resolver{Providers: map[string]Provider{QQMusic: QQProvider{Client: client}, NetEase: fallback}}
				got, err := resolver.Resolve(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 3 * time.Minute}, []string{QQMusic, NetEase})
				if err != nil || got.Source != QQMusic || !got.Verbatim || !hasTranslation(got.Lines) || fallback.calls != 0 {
					t.Fatalf("result=%+v err=%v searches=%d downloads=%d fallback=%d", got, err, searches, downloads, fallback.calls)
				}
				wantDelay := 250 * time.Millisecond
				if strings.HasSuffix(failure, "timeout") {
					wantDelay = qqRequestBudget
				}
				if elapsed := time.Since(start); elapsed != wantDelay {
					t.Fatalf("retry elapsed=%v want=%v", elapsed, wantDelay)
				}
			})
		})
	}
}
