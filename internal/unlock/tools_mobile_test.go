package unlock

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// A bad mirror must not prevent the next mirror from supplying valid tools.
func TestAndroidToolsMirrorFallback(t *testing.T) {
	for _, failure := range []string{"unavailable", "oversize", "invalid signature"} {
		t.Run(failure, func(t *testing.T) {
			var hosts []string
			client := &http.Client{Transport: toolTestTransport(func(r *http.Request) (*http.Response, error) {
				hosts = append(hosts, r.URL.Hostname())
				if !strings.HasSuffix(r.URL.Path, "/milkfrog-source-tools-arm64-v8a.apk") {
					t.Fatalf("unexpected download path: %s", r.URL.Path)
				}
				response := &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("signed")), ContentLength: 6}
				if len(hosts) == 1 {
					switch failure {
					case "unavailable":
						response.StatusCode = http.StatusServiceUnavailable
					case "oversize":
						response.ContentLength = androidToolsDownloadLimit + 1
					case "invalid signature":
						response.Body = io.NopCloser(strings.NewReader("forged"))
					}
				}
				return response, nil
			})}
			dest := filepath.Join(t.TempDir(), "fixture.apk")
			var verified int
			err := downloadAndroidTools(context.Background(), client, dest, "arm64-v8a", nil, func(_ context.Context, path string) error {
				verified++
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if string(data) != "signed" {
					return errors.New("bad signature")
				}
				return nil
			})
			if err != nil || !reflect.DeepEqual(hosts, androidToolsMirrors[:]) {
				t.Fatalf("mirrors %v: %v", hosts, err)
			}
			want := 1
			if failure == "invalid signature" {
				want = 2
			}
			if verified != want {
				t.Fatalf("validated %d downloads, expected %d", verified, want)
			}
		})
	}
}

// Cancelling a download does not start a request to the next mirror.
func TestAndroidToolsDownloadCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls int
	client := &http.Client{Transport: toolTestTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		cancel()
		return nil, r.Context().Err()
	})}
	err := downloadAndroidTools(ctx, client, filepath.Join(t.TempDir(), "fixture.apk"), "arm64-v8a", nil, nil)
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("got %v after %d requests", err, calls)
	}
}
