package netease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Temporary refusals retry the same track up to the fifth attempt without changing the chosen format.
func TestSongURLTemporaryRetry(t *testing.T) {
	for _, code := range []int{-460, 429, 503} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
					calls++
					if calls < 5 {
						return lyricResponse(200, fmt.Sprintf(`{"code":%d}`, code)), nil
					}
					return lyricResponse(200, `{"code":200,"data":[{"url":"https://example.invalid/song.mp3","type":"mp3","level":"exhigh"}]}`), nil
				})
				start := time.Now()
				info, err := SongURLContext(context.Background(), 511332759, "exhigh")
				if err != nil || info == nil || calls != 5 || info.URLAttempts != 5 {
					t.Fatalf("calls=%d info=%v error_type=%T", calls, info != nil, err)
				}
				if time.Since(start) != 0 {
					t.Fatalf("unexpected retry delay=%v", time.Since(start))
				}
			})
		})
	}
}

// Repeated failures terminate after five attempts and retain the signed API code.
func TestSongURLRetryExhaustion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		mockLyricsHTTP(t, func(*http.Request) (*http.Response, error) { calls++; return lyricResponse(200, `{"code":-460}`), nil })
		_, err := SongURLContext(context.Background(), 1, "exhigh")
		var retry *SongURLRetryError
		var status *SongURLStatusError
		if calls != 5 || !errors.As(err, &retry) || retry.Attempts != 5 || !errors.As(err, &status) || status.Code != -460 || errors.Is(err, ErrUnavailable) {
			t.Fatalf("calls=%d error_type=%T", calls, err)
		}
	})
}

// Login failures, forbidden audio, previews and unsupported audio must not be retried as transient refusals.
func TestSongURLPermanentFailureNoRetry(t *testing.T) {
	for _, body := range []string{`{"code":301}`, `{"code":403}`, `{"code":200,"data":[]}`, `{"code":200,"data":[{"url":"https://example.invalid/a","freeTrialInfo":{"x":1}}]}`, `{"code":200,"data":[{"url":"https://example.invalid/a","type":"aac"}]}`} {
		t.Run(body, func(t *testing.T) {
			calls := 0
			mockLyricsHTTP(t, func(*http.Request) (*http.Response, error) { calls++; return lyricResponse(200, body), nil })
			_, err := SongURLContext(context.Background(), 1, "exhigh")
			if calls != 1 || err == nil {
				t.Fatalf("calls=%d error_type=%T", calls, err)
			}
		})
	}
}

// Canceling a pending request stops the obsolete song without starting another attempt.
func TestSongURLCancelRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
			calls++
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { _, err := SongURLContext(ctx, 1, "exhigh"); done <- err }()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatalf("calls=%d error_type=%T", calls, err)
		}
	})
}

// Hung requests are canceled every two seconds and cannot exceed five attempts or the caller's budget.
func TestSongURLTotalBudget(t *testing.T) {
	for _, limit := range []time.Duration{time.Second, 5 * time.Second, 20 * time.Second} {
		t.Run(limit.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls, active := 0, 0
				mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
					calls++
					active++
					if active != 1 {
						t.Fatal("overlapping retry requests")
					}
					defer func() { active-- }()
					start := time.Now()
					<-r.Context().Done()
					if time.Since(start) > 2*time.Second {
						t.Fatalf("request exceeded two seconds: %v", time.Since(start))
					}
					return nil, r.Context().Err()
				})
				ctx, cancel := context.WithTimeout(context.Background(), limit)
				defer cancel()
				start := time.Now()
				_, err := SongURLContext(ctx, 1, "exhigh")
				expected := min(limit, 10*time.Second)
				expectedCalls := int((expected + 2*time.Second - 1) / (2 * time.Second))
				var retry *SongURLRetryError
				if !errors.Is(err, context.DeadlineExceeded) || calls != expectedCalls || time.Since(start) != expected || !errors.As(err, &retry) || retry.Attempts != calls || active != 0 {
					t.Fatalf("calls=%d elapsed=%v active=%d error_type=%T", calls, time.Since(start), active, err)
				}
			})
		})
	}
}

// Four timed-out requests can be followed by a successful fifth request within the same operation.
func TestSongURLTimeoutThenSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
			calls++
			if calls < 5 {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			return lyricResponse(200, `{"code":200,"data":[{"url":"https://example.invalid/song.mp3","type":"mp3","level":"exhigh"}]}`), nil
		})
		start := time.Now()
		info, err := SongURLContext(context.Background(), 1, "exhigh")
		if err != nil || info == nil || info.URLAttempts != 5 || calls != 5 || time.Since(start) != 8*time.Second {
			t.Fatalf("calls=%d elapsed=%v info=%t error_type=%T", calls, time.Since(start), info != nil, err)
		}
	})
}

// A temporary HTTP failure is retried, without putting its response body into errors.
func TestSongURLHTTPRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		mockLyricsHTTP(t, func(*http.Request) (*http.Response, error) {
			calls++
			return lyricResponse(503, `SECRET_SIGNED_URL`), nil
		})
		_, err := SongURLContext(context.Background(), 1, "exhigh")
		var status *HTTPStatusError
		if calls != 5 || !errors.As(err, &status) || status.Status != 503 || strings.Contains(err.Error(), "SECRET_SIGNED_URL") {
			t.Fatalf("calls=%d error_type=%T", calls, err)
		}
	})
}

// A canceled request must not publish a success even if its transport finishes late.
func TestSongURLCanceledSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	mockLyricsHTTP(t, func(*http.Request) (*http.Response, error) {
		calls++
		cancel()
		return lyricResponse(200, `{"code":200,"data":[{"url":"https://example.invalid/song.mp3","type":"mp3","level":"exhigh"}]}`), nil
	})
	info, err := SongURLContext(ctx, 1, "exhigh")
	if info != nil || !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("calls=%d info=%t error_type=%T", calls, info != nil, err)
	}
}

// A transient transport failure retries without changing the track or exceeding the retry limit.
func TestSongURLNetworkRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		mockLyricsHTTP(t, func(*http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return nil, &net.DNSError{Err: "temporary test failure", IsTemporary: true}
			}
			return lyricResponse(200, `{"code":200,"data":[{"url":"https://example.invalid/song.mp3","type":"mp3","level":"exhigh"}]}`), nil
		})
		info, err := SongURLContext(context.Background(), 1, "exhigh")
		if err != nil || info == nil || calls != 2 || info.URLAttempts != 2 {
			t.Fatalf("calls=%d info=%t error_type=%T", calls, info != nil, err)
		}
	})
}

// Only an uncanceled EAPI -460 response may lead to a second request in the same playback turn.
func TestSongURLOnceDoesNotRetry(t *testing.T) {
	for _, mode := range []string{"timeout", "temporary", "forbidden", "unavailable", "success", "canceled", "late-success", "canceled-refusal"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
					calls++
					switch mode {
					case "timeout":
						<-r.Context().Done()
						return nil, r.Context().Err()
					case "temporary":
						return lyricResponse(200, `{"code":429}`), nil
					case "forbidden":
						return lyricResponse(403, `{"code":-460}`), nil
					case "canceled-refusal":
						cancel()
						return lyricResponse(200, `{"code":-460}`), nil
					case "unavailable":
						return lyricResponse(200, `{"code":200,"data":[]}`), nil
					case "late-success":
						cancel()
					}
					return lyricResponse(200, `{"code":200,"data":[{"url":"https://example.invalid/audio.mp3","type":"mp3","level":"exhigh"}]}`), nil
				})
				if mode == "canceled" {
					cancel()
				}
				start := time.Now()
				info, err := SongURLOnceContext(ctx, 1, "exhigh")
				if mode == "canceled" {
					if calls != 0 || !errors.Is(err, context.Canceled) {
						t.Fatalf("calls=%d err=%T", calls, err)
					}
					return
				}
				if calls != 1 {
					t.Fatalf("nested retries: %d", calls)
				}
				if mode == "success" {
					if err != nil || info == nil || info.URLAttempts != 1 {
						t.Fatalf("info=%v err=%T", info, err)
					}
				} else if info != nil || err == nil {
					t.Fatal("published failed request")
				}
				if mode == "timeout" && (!errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 2*time.Second) {
					t.Fatalf("elapsed=%v err=%T", time.Since(start), err)
				}
				if (mode == "late-success" || mode == "canceled-refusal") && !errors.Is(err, context.Canceled) {
					t.Fatal("response won cancellation")
				}
			})
		})
	}
}

// When EAPI refuses with -460, use the same account on WEAPI once and still reject previews.
func TestSongURLOnceWEAPIFallback(t *testing.T) {
	for _, outcome := range []struct {
		name, body string
	}{
		{"full", `{"code":200,"data":[{"url":"http://example.invalid/song.mp3","type":"MP3","level":"exhigh","freeTrialInfo":null}]}`},
		{"preview", `{"code":200,"data":[{"url":"http://example.invalid/song.mp3","type":"mp3","freeTrialInfo":{"start":0,"end":30}}]}`},
		{"refusal", `{"code":-460}`},
	} {
		t.Run(outcome.name, func(t *testing.T) {
			oldJar := httpClient.Jar
			httpClient.Jar, _ = cookiejar.New(nil)
			t.Cleanup(func() { httpClient.Jar = oldJar })
			httpClient.Jar.SetCookies(siteURL, []*http.Cookie{{Name: "MUSIC_U", Value: "test-session", Path: "/"}, {Name: "__csrf", Value: "demo", Path: "/"}})
			calls := 0
			mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 && r.URL.Path == "/eapi/song/enhance/player/url/v1" {
					return lyricResponse(200, `{"code":-460}`), nil
				}
				if calls != 2 || r.Method != http.MethodPost || r.URL.String() != apiBase+"/weapi/song/enhance/player/url/v1" {
					t.Fatalf("unexpected request %d: %s %s", calls, r.Method, r.URL.Path)
				}
				for name, want := range map[string]string{"MUSIC_U": "test-session", "__csrf": "demo"} {
					if cookie, err := r.Cookie(name); err != nil || cookie.Value != want {
						t.Fatalf("did not reuse %s", name)
					}
				}
				if err := r.ParseForm(); err != nil || r.PostForm.Get("params") == "" || len(r.PostForm.Get("encSecKey")) != 256 {
					t.Fatal("request lacks the Web API encrypted form")
				}
				return lyricResponse(200, outcome.body), nil
			})
			info, err := SongURLOnceContext(context.Background(), 123, "lossless")
			if calls != 2 {
				t.Fatalf("got %d requests, want EAPI then WEAPI", calls)
			}
			switch outcome.name {
			case "full":
				if err != nil || info == nil || info.URL != "https://example.invalid/song.mp3" || info.Type != "mp3" || info.Level != "exhigh" || info.URLAttempts != 1 {
					t.Fatalf("full WEAPI stream lost or misclassified: error_type=%T", err)
				}
			case "preview":
				if info != nil || !errors.Is(err, ErrUnavailable) {
					t.Fatalf("WEAPI preview must not be played: error_type=%T", err)
				}
			case "refusal":
				var status *SongURLStatusError
				if info != nil || !errors.As(err, &status) || status.Code != -460 {
					t.Fatalf("WEAPI refusal lost: error_type=%T", err)
				}
			}
		})
	}
}

// WEAPI only gets the time remaining from the EAPI request, not another two seconds.
func TestSongURLOnceWEAPIKeepsDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				time.Sleep(1500 * time.Millisecond)
				return lyricResponse(200, `{"code":-460}`), nil
			}
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		start := time.Now()
		info, err := SongURLOnceContext(context.Background(), 123, "exhigh")
		if info != nil || !errors.Is(err, context.DeadlineExceeded) || calls != 2 || time.Since(start) != 2*time.Second {
			t.Fatalf("requests=%d elapsed=%v error_type=%T", calls, time.Since(start), err)
		}
	})
}

// WEAPI must send both AES layers and the fixed-width RSA key, including leading zeros.
func TestWEAPIForm(t *testing.T) {
	data := songURLData(123, "exhigh")
	data["csrf_token"] = "demo"
	payload, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	// Independently produced with OpenSSL AES-CBC and Python's modular exponentiation.
	form := weapiForm(payload, [16]byte([]byte("TestWeapiKey0173")))
	const wantParams = "Hq1DnYJ1yoPLE3oNd8BUtDDydqjjgg8HiWqpqGfae+GLD5OI2LUdGINdcVRRFzFvbwftocSIPXVlmjthRu+bdyqlP107f1y3bwMHFvH5iyJbJKao/Xn0rOe1SY6yjLAWKZOKUM+Pk7rg1q71ZJZd+A=="
	const wantKey = "003722fee06f2f2f4d4ac5c0ee2deb6bc219745572b424d1685f50226bc3a75579f111ea7ffde265ea8adfd2ea7746f198680524c81422b43a82ee7aa66eb86be1e40ab7c8458ebf03e9d30eb2f18033e66d3cb2e993e6fd2ef4b3bcc3dff26cce4da60a11ef21befe2cd2221523866c2eefcdebc05c8e1e2544b1526e0f3c39"
	if form.Get("params") != wantParams || form.Get("encSecKey") != wantKey {
		t.Fatal("WEAPI wire format does not match the reference vector")
	}
}
