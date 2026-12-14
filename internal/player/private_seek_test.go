package player

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

// Seeking past a stalled sequential download must use a sibling request and never publish sparse bytes.
func TestPrivateSeekBeforeBuffer(t *testing.T) {
	for _, format := range []string{"raw", "mp3"} {
		t.Run(format, func(t *testing.T) {
			b, err := os.ReadFile("testdata/seek.mp3")
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "audio/mpeg")
				if format == "raw" {
					w.Header().Set("Accept-Ranges", "bytes")
				}
				if r.Header.Get("Range") != "" {
					calls.Add(1)
					http.ServeContent(w, r, "sample.mp3", time.Time{}, bytes.NewReader(b))
					return
				}
				if v := r.URL.Query().Get("timeOffset"); v != "" {
					if v != "4" || format != "mp3" {
						t.Errorf("bad time offset %s", v)
					}
					calls.Add(1)
					w.Write(b)
					return
				}
				if format == "raw" {
					w.Header().Set("Content-Length", fmt.Sprint(len(b)))
				}
				w.Write(b[:8192])
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			}))
			defer server.Close()
			ctx := context.Background()
			reg := sourcepkg.NewRegistry()
			prev := sourcepkg.DefaultRegistry()
			sourcepkg.SetDefaultRegistry(reg)
			defer sourcepkg.SetDefaultRegistry(prev)
			defer reg.Close(ctx)
			cfg := subsonic.Config{ID: subsonic.NewID(), Name: "Test", Username: "test", Base: server.URL, AllowHTTP: true, Extensions: map[string]int{"transcodeOffset": 1}}
			if err := reg.Register(testPrivateFactory{cfg, subsonic.New(cfg, "test")}); err != nil {
				t.Fatal(err)
			}
			url := "milkfrog://" + string(cfg.ID)[len("subsonic:"):] + "/stream?id=opaque&format=" + format
			dl := startDownload(url, 0, nil, nil)
			defer dl.Close()
			// The watchdog only prevents a deadlocked reader from hanging the suite.
			stop := time.AfterFunc(10*time.Second, dl.Close)
			defer stop.Stop()
			st, err := openMP3Stream(dl, 5000)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if err := st.SetPosition(int64(4 * st.SampleRate())); err != nil {
				t.Fatal(err)
			}
			if n, err := st.Read(make([]float32, 2048)); n == 0 || err != nil {
				t.Fatal(n, err)
			}
			if calls.Load() != 1 || dl.downloaded() != 8192 {
				t.Fatalf("requests=%d contiguous=%d", calls.Load(), dl.downloaded())
			}
			if format == "raw" {
				var tail [7]byte
				n, e := io.ReadFull(&downloadReader{d: dl, pos: int64(len(b) - 7)}, tail[:])
				if n != 7 || e != nil || !bytes.Equal(tail[:], b[len(b)-7:]) {
					t.Fatal(n, e)
				}
			}
		})
	}
}

// A fallback from another server with the same song id must never count as a play of the original.
func TestPrivateReportProvider(t *testing.T) {
	ref := sourcepkg.Ref{Source: subsonic.NewID(), ID: "007"}
	p, now, _ := newReportPlayer(t, netease.Track{ID: 1 << 61, Ref: ref, Duration: 200000})
	p.info = &netease.Stream{Provider: subsonic.NewID()}
	p.observePlaybackReport(now())
	if p.report.reportable {
		t.Fatal("foreign recording counted")
	}
	p.report.reset(*p.track)
	p.info.Provider = ref.Source
	p.observePlaybackReport(now())
	if !p.report.reportable || p.report.ref != ref || p.report.active {
		t.Fatal("identity lost or counted before first mix")
	}
}

// If the original cannot be decoded, play a single server transcode and show its actual codec.
func TestPrivateRawDecodeFallback(t *testing.T) {
	b, e := os.ReadFile("testdata/seek.mp3")
	if e != nil {
		t.Fatal(e)
	}
	var raw, converted atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/getSong.view":
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","song":{"id":"one","suffix":"flac"}}}`)
		case "/rest/stream.view":
			if r.URL.Query().Get("format") == "raw" {
				raw.Add(1)
				w.Header().Set("Content-Type", "audio/flac")
				w.Write(make([]byte, 1000))
				return
			}
			converted.Add(1)
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Write(b)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	reg := sourcepkg.NewRegistry()
	prev := sourcepkg.DefaultRegistry()
	sourcepkg.SetDefaultRegistry(reg)
	defer sourcepkg.SetDefaultRegistry(prev)
	defer reg.Close(ctx)
	cfg := subsonic.Config{ID: subsonic.NewID(), Name: "Test", Username: "test", Base: server.URL, AllowHTTP: true, Isolated: true}
	if err := reg.Register(testPrivateFactory{cfg, subsonic.New(cfg, "test")}); err != nil {
		t.Fatal(err)
	}
	p := new(Player)
	p.PlaybackCredential = func(id sourcepkg.SourceID) bool {
		if id != cfg.ID {
			t.Error("isolated track left the server")
		}
		return true
	}
	tr := netease.Track{Ref: sourcepkg.Ref{Source: cfg.ID, ID: "one"}, ID: 1 << 61, Duration: 5000, Name: "one"}
	info, st, err := p.openSourceContext(ctx, tr, "lossless", true, true, snapshotSourceLookup(p), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if info.Type != "mp3" || info.Level == "lossless" || raw.Load() != 1 || converted.Load() != 1 {
		t.Fatal(info.Type, info.Level, raw.Load(), converted.Load())
	}
}
