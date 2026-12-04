package unlock

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"
)

type lookupTransport func(*http.Request) (*http.Response, error)

func (f lookupTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type cancelSource struct {
	searchFn func(context.Context) ([]candidate, error)
	streamFn func(context.Context) (*Stream, error)
}

func (cancelSource) name() string { return "cancel-test" }
func (s cancelSource) search(ctx context.Context, _ Query) ([]candidate, error) {
	return s.searchFn(ctx)
}
func (s cancelSource) stream(ctx context.Context, _ candidate, _ bool) (*Stream, error) {
	return s.streamFn(ctx)
}

// A source timeout cancels its own requests, not the parent or the next provider's budget.
func TestFindContextKuwoBudget(t *testing.T) {
	for _, parentLimit := range []time.Duration{3 * time.Second, 20 * time.Second} {
		t.Run(parentLimit.String(), func(t *testing.T) {
			original := unlockClient
			defer func() { unlockClient = original }()
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				unlockClient = &http.Client{Transport: lookupTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					<-r.Context().Done()
					return nil, r.Context().Err()
				})}
				parent, cancel := context.WithTimeout(context.Background(), parentLimit)
				defer cancel()
				start := time.Now()
				_, err := FindContext(parent, Query{Name: "Song", Artists: []string{"A", "B"}}, "exhigh", Options{YouTube: true, Source: SourceKuwo})
				if calls != 1 || time.Since(start) != min(parentLimit, 8*time.Second) || !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("calls=%d elapsed=%v err=%T", calls, time.Since(start), err)
				}
				if parentLimit > 8*time.Second && parent.Err() != nil {
					t.Fatal("provider canceled the playback context")
				}
			})
		})
	}
}

// System/config discovery excludes missing or disabled YouTube tools instead of spending a provider turn on them.
func TestSourceNamesAvailability(t *testing.T) {
	toolMu.Lock()
	oldTools, oldCached := cachedTools, toolsCached
	toolMu.Unlock()
	defer func() { toolMu.Lock(); cachedTools, toolsCached = oldTools, oldCached; toolMu.Unlock() }()
	for _, tc := range []struct {
		tools ToolPaths
		ready bool
	}{
		{tools: ToolPaths{}},
		{tools: ToolPaths{Runtime: "node"}},
		{ToolPaths{YtDlp: "yt"}, true},
		{ToolPaths{YtDlp: "yt", Runtime: "node"}, true},
	} {
		for _, enabled := range []bool{false, true} {
			toolMu.Lock()
			cachedTools, toolsCached = tc.tools, true
			toolMu.Unlock()
			want := []string{SourceKuwo}
			if enabled && tc.ready {
				want = []string{SourceKuwo, SourceYouTube}
			}
			if got := SourceNames(Options{YouTube: enabled}); !reflect.DeepEqual(got, want) {
				t.Fatalf("got=%v want=%v", got, want)
			}
		}
	}
}

// Android allows direct M4A with yt-dlp alone, but never adds YouTube without it.
func TestAndroidYouTubeRequiresDownloader(t *testing.T) {
	for _, tc := range []struct {
		tools ToolPaths
		ready bool
	}{
		{tools: ToolPaths{}},
		{tools: ToolPaths{Runtime: "node"}},
		{tools: ToolPaths{YtDlp: "yt"}, ready: true},
		{tools: ToolPaths{YtDlp: "yt", Runtime: "node"}, ready: true},
	} {
		if got := tc.tools.youtubeReadyOn(true); got != tc.ready {
			t.Fatalf("tools=%+v ready=%t, want %t", tc.tools, got, tc.ready)
		}
	}
}

// A song whose only YouTube audio is Opus names that reason, and still counts as unavailable.
func TestFindReportsMissingAAC(t *testing.T) {
	src := cancelSource{
		searchFn: func(context.Context) ([]candidate, error) { return []candidate{{id: "a"}}, nil },
		streamFn: func(context.Context) (*Stream, error) { return nil, ErrNoAAC },
	}
	_, err := find(context.Background(), Query{Name: "song", Duration: 200 * time.Second}, "exhigh", []source{src})
	if !errors.Is(err, ErrNoAAC) || !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing AAC returned %v", err)
	}
}

// Canceled searches stop before another provider, and late stream files are never published.
func TestFindCancellationAndLateResult(t *testing.T) {
	for _, stage := range []string{"before", "search", "stream"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			path := filepath.Join(t.TempDir(), "late.mp3")
			searches, streams := 0, 0
			src := cancelSource{
				searchFn: func(context.Context) ([]candidate, error) {
					searches++
					if stage == "search" {
						cancel()
					}
					return []candidate{{id: "a"}}, nil
				},
				streamFn: func(context.Context) (*Stream, error) {
					streams++
					cancel()
					if err := os.WriteFile(path, []byte("late"), 0600); err != nil {
						t.Fatal(err)
					}
					return &Stream{Path: path}, nil
				},
			}
			if stage == "before" {
				cancel()
			}
			info, err := find(ctx, Query{Name: "Song"}, "exhigh", []source{src, src})
			if info != nil || !errors.Is(err, context.Canceled) || searches > 1 || streams > 1 {
				t.Fatalf("searches=%d streams=%d err=%T", searches, streams, err)
			}
			if stage == "before" && searches != 0 || stage == "search" && streams != 0 {
				t.Fatal("started work after cancellation")
			}
			if stage == "stream" {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("late download leaked")
				}
			}
		})
	}
}

// A network failure is not a negative match and must not become permission to auto-skip a song.
func TestFindPreservesNetworkFailure(t *testing.T) {
	failure := &net.DNSError{Err: "test outage", IsTemporary: true}
	original := unlockClient
	defer func() { unlockClient = original }()
	unlockClient = &http.Client{Transport: lookupTransport(func(*http.Request) (*http.Response, error) { return nil, failure })}
	_, err := FindContext(context.Background(), Query{Name: "Song"}, "exhigh", Options{Source: SourceKuwo})
	if !errors.Is(err, failure) || errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%T", err)
	}
}
