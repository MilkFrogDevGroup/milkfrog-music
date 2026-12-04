package youtube

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A video with only an opus stream reports the missing AAC track as such, so the
// caller can say the song has no source instead of "something went wrong".
func TestPrepareReportsNoAAC(t *testing.T) {
	resetVisitor()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/page" {
			return
		}
		w.Write([]byte(`{"playabilityStatus":{"status":"OK"},
			"streamingData":{"adaptiveFormats":[{"itag":251,"url":"https://media.example/opus"}]}}`))
	}))
	defer srv.Close()
	oldPlayer, oldVisitor := playerEndpoint, visitorPage
	playerEndpoint, visitorPage = srv.URL+"/player", srv.URL+"/page"
	t.Cleanup(func() { playerEndpoint, visitorPage = oldPlayer, oldVisitor; resetVisitor() })

	_, err := Prepare(context.Background(), "abc")
	if !errors.Is(err, ErrNoAAC) {
		t.Fatalf("Prepare returned %v", err)
	}
}

// A body that takes longer to arrive than the API client's timeout still lands:
// media runs on its own client, and only ctx bounds it.
func TestDownloadOutlivesTheAPIClientTimeout(t *testing.T) {
	const size = 160 << 10
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "163840")
		w.WriteHeader(http.StatusPartialContent)
		chunk := make([]byte, size/4)
		for i := 0; i < 4; i++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(40 * time.Millisecond)
		}
	}))
	defer srv.Close()

	oldClient := httpClient
	httpClient = &http.Client{Timeout: 10 * time.Millisecond}
	defer func() { httpClient = oldClient }()

	path := filepath.Join(t.TempDir(), "track.m4a")
	status, n, err := download(context.Background(), srv.URL, path)
	if err != nil {
		t.Fatalf("a slow body was cut off: %v", err)
	}
	if status != http.StatusPartialContent || n != size {
		t.Fatalf("download returned status %d, %d bytes", status, n)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != size {
		t.Fatalf("wrote %v (%v)", info, err)
	}
}

// The transfer is what a stalled connection can hang on, so it reports the bytes
// it copied even when the server closes early.
func TestTransferCopiesTheWholeBody(t *testing.T) {
	body := make([]byte, 200<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "204800")
		w.WriteHeader(http.StatusPartialContent)
		io.Copy(w, &slowReader{data: body})
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "track.m4a")
	status, n, err := download(context.Background(), srv.URL, path)
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusPartialContent || n != int64(len(body)) {
		t.Fatalf("download returned status %d, %d bytes", status, n)
	}
}

// slowReader hands its data over in small pieces, the way a throttled stream
// arrives.
type slowReader struct{ data []byte }

func (r *slowReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data[:min(len(p), 8<<10)])
	r.data = r.data[n:]
	return n, nil
}
