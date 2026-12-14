package subsonic

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"milkfrog-music/internal/transfer"
)

// A dropped acknowledgement retries the entire PUT, but a rejected upload never retries.
func TestUploadProgressAndRetry(t *testing.T) {
	var requests atomic.Int32
	const size = 256 << 10
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil || n != size {
			t.Errorf("received %d: %v", n, err)
		}
		switch requests.Add(1) {
		case 1:
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
		case 2:
			w.Header().Set("X-Milkfrog-Upload", "1")
			w.Header().Set("X-Milkfrog-SHA256", r.Header.Get("X-Milkfrog-SHA256"))
			w.WriteHeader(204)
		default:
			w.WriteHeader(403)
		}
	}))
	defer srv.Close()
	c := New(Config{Base: srv.URL, Username: "test"}, "fixture")
	defer c.Close()
	f, err := os.CreateTemp(t.TempDir(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var partial, confirmed, retried bool
	ctx := transfer.WithReporter(context.Background(), func(p transfer.Progress) {
		mu.Lock()
		defer mu.Unlock()
		if p.Retrying {
			retried = true
			partial = false
			confirmed = false
		}
		if p.Done > 0 && p.Done < p.Total {
			partial = true
		}
		if p.Confirming && p.Done == size {
			confirmed = true
		}
	})
	if err = c.Upload(ctx, f); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	ok := partial && confirmed && retried
	mu.Unlock()
	if !ok {
		t.Fatal("missing upload progress, retry or confirmation phase")
	}
	if err = c.Upload(context.Background(), f); err == nil || requests.Load() != 3 {
		t.Fatal("rejection was ignored or retried")
	}
}
