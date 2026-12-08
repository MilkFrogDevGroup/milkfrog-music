package player

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sourcepkg "milkfrog-music/internal/source"

	"milkfrog-music/internal/netease"
)

// The two quality vocabularies round-trip, and the one fallback policy walks
// down only when allowed and never below QualityLow.
func TestQualityMappingAndFallbackChain(t *testing.T) {
	for _, level := range []string{"standard", "higher", "exhigh", "lossless", "hires"} {
		if got := levelForQuality(qualityForLevel(level)); got != level {
			t.Errorf("%s round-trips as %q", level, got)
		}
	}
	if got := levelForQuality(qualityForLevel("unknown")); got != "" {
		t.Errorf("unknown level mapped to %q", got)
	}
	chain := qualityFallbackChain(sourcepkg.QualityHigh, true)
	if want := []sourcepkg.Quality{sourcepkg.QualityHigh, sourcepkg.QualityMedium, sourcepkg.QualityLow}; !slices.Equal(chain, want) {
		t.Errorf("fallback chain = %v, want %v", chain, want)
	}
	if got := qualityFallbackChain(sourcepkg.QualityHigh, false); !slices.Equal(got, []sourcepkg.Quality{sourcepkg.QualityHigh}) {
		t.Errorf("no-fallback chain = %v", got)
	}
	better := qualitiesAtLeast(sourcepkg.QualityMedium)
	wantBetter := []sourcepkg.Quality{sourcepkg.QualityMedium, sourcepkg.QualityHigh, sourcepkg.QualityLossless, sourcepkg.QualityHiRes}
	if !slices.Equal(better, wantBetter) {
		t.Errorf("cache qualities = %v, want %v", better, wantBetter)
	}
	if got, ok := negotiatedQuality(sourcepkg.QualityHigh, sourcepkg.QualityLow, true); !ok || got != sourcepkg.QualityLow {
		t.Errorf("allowed fallback = %v, %v", got, ok)
	}
	if _, ok := negotiatedQuality(sourcepkg.QualityHigh, sourcepkg.QualityLow, false); ok {
		t.Error("fallback allowed with AllowQualityFallback=false")
	}
	if got, ok := negotiatedQuality(sourcepkg.QualityLow, sourcepkg.QualityHigh, false); !ok || got != sourcepkg.QualityHigh {
		t.Errorf("better quality rejected: %v, %v", got, ok)
	}
}

// A v1 sidecar remains readable; v2 writes carry the source, track identity,
// quality, format, key and expiry, and reject a different track or an expired
// link.
func TestCacheV2ReadsLegacyAndChecksIdentity(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20)
	legacyRef := sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: "77"}
	if err := os.WriteFile(filepath.Join(dir, "77-exhigh.mp3"), []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	legacy := `{"version":1,"size":6,"type":"mp3","level":"exhigh","gain":-2,"peak":0.9}`
	if err := os.WriteFile(filepath.Join(dir, "77-exhigh.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	dl, st, ok := cache.lookupRef(legacyRef, sourcepkg.QualityHigh, false)
	if !ok || st.Gain != -2 || st.Peak != 0.9 {
		t.Fatalf("legacy cache lookup: ok=%v stream=%+v", ok, st)
	}
	dl.Close()

	ref := sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: "88"}
	part := filepath.Join(dir, "v2.part")
	if err := os.WriteFile(part, []byte("new-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(time.Hour)
	meta := cacheMeta{
		Ref: ref, Source: sourcepkg.SourceID("kuwo"),
		Quality: sourcepkg.QualityLow, Format: sourcepkg.FormatMP3, ExpiresAt: expiry,
	}
	if _, ok := cache.keepRef(88, &netease.Stream{Level: "standard", Type: "mp3"}, meta, part, 8); !ok {
		t.Fatal("v2 entry not kept")
	}
	dl, _, ok = cache.lookupRef(ref, sourcepkg.QualityLow, false)
	if !ok {
		t.Fatal("v2 entry not found")
	}
	dl.Close()
	if _, _, ok := cache.lookupRef(ref, sourcepkg.QualityMedium, false); ok {
		t.Fatal("lower quality served for a higher request")
	}
	if _, _, ok := cache.lookupRef(sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: "89"}, sourcepkg.QualityLow, false); ok {
		t.Fatal("v2 entry found for a different track")
	}

	raw, err := os.ReadFile(filepath.Join(dir, "88-standard.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored cacheMetadata
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Version != cacheVersion || stored.Source != "kuwo" || stored.TrackSource != sourcepkg.SourceNetEase ||
		stored.TrackID != "88" || stored.Quality != sourcepkg.QualityLow || stored.Format != sourcepkg.FormatMP3 ||
		stored.Key != streamCacheKey(ref, sourcepkg.QualityLow, sourcepkg.FormatMP3) || !stored.ExpiresAt.Equal(expiry) {
		t.Fatalf("v2 metadata = %+v", stored)
	}

	expiredPart := filepath.Join(dir, "expired.part")
	if err := os.WriteFile(expiredPart, []byte("old-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	expiredRef := sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: "90"}
	cache.keepRef(90, &netease.Stream{Level: "exhigh", Type: "mp3"}, cacheMeta{
		Ref: expiredRef, Source: sourcepkg.SourceNetEase,
		Quality: sourcepkg.QualityHigh, Format: sourcepkg.FormatMP3,
		ExpiresAt: time.Now().Add(-time.Hour),
	}, expiredPart, 8)
	if _, _, ok := cache.lookupRef(expiredRef, sourcepkg.QualityHigh, false); ok {
		t.Fatal("expired v2 entry served")
	}
}

type blockingResolver struct {
	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
	info    sourcepkg.StreamInfo
	err     error
}

func (r *blockingResolver) GetStreamURL(ctx context.Context, _ sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
	r.calls.Add(1)
	if r.entered != nil {
		select {
		case <-r.entered:
		default:
			close(r.entered)
		}
	}
	if r.release != nil {
		select {
		case <-r.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	info := r.info
	return &info, nil
}

// Concurrent loads of the same source/track/quality share one lookup and one
// result.
func TestStreamMemoDeduplicatesConcurrentLookups(t *testing.T) {
	p := &Player{}
	track := netease.Track{ID: 5}
	key := p.streamMemoKey(track, "exhigh", false, false, "")
	req := streamRequest(track, "exhigh")
	resolver := &blockingResolver{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		info: sourcepkg.StreamInfo{
			Track: req.Track, Source: sourcepkg.SourceNetEase,
			Delivery: sourcepkg.DeliveryURL, URL: "https://example.test/audio",
			Format: sourcepkg.FormatMP3, Quality: sourcepkg.QualityHigh,
		},
	}
	bundle := resolverBundle{StreamResolver: resolver}
	const callers = 8
	results := make(chan error, callers)
	var arrived sync.WaitGroup
	arrived.Add(callers)
	for range callers {
		go func() {
			arrived.Done()
			resolved, err := p.resolveStream(context.Background(), key, bundle, req)
			if err == nil && resolved.Info.URL != "https://example.test/audio" {
				err = errors.New("wrong stream result")
			}
			results <- err
		}()
	}
	arrived.Wait()
	<-resolver.entered
	close(resolver.release)
	for range callers {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if calls := resolver.calls.Load(); calls != 1 {
		t.Fatalf("%d lookups for one resolution", calls)
	}
}

// Cancelling the only waiter cancels the shared lookup as well as the wait.
func TestStreamMemoCancelsAbandonedLookup(t *testing.T) {
	p := &Player{}
	track := netease.Track{ID: 6}
	key := p.streamMemoKey(track, "exhigh", false, false, "")
	req := streamRequest(track, "exhigh")
	started, stopped := make(chan struct{}), make(chan struct{})
	resolver := &cancelResolver{started: started, stopped: stopped}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := p.resolveStream(ctx, key, resolverBundle{StreamResolver: resolver}, req)
		done <- err
	}()
	<-started
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("caller error = %v", err)
	}
	<-stopped
}

type cancelResolver struct {
	started, stopped chan struct{}
}

func (r *cancelResolver) GetStreamURL(ctx context.Context, _ sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
	close(r.started)
	<-ctx.Done()
	close(r.stopped)
	return nil, ctx.Err()
}

// The legacy bridge exposes the stable StreamInfo fields and keeps the
// original error identity behind SourceError.
func TestLegacyBridgeReturnsStreamInfoAndClassifiedError(t *testing.T) {
	old := songURL
	defer func() { songURL = old }()
	view := &netease.Stream{URL: "https://example.test/a", Type: "mp3", Level: "standard", Gain: -3, Peak: 0.5}
	songURL = func(context.Context, int64, string) (*netease.Stream, error) { return view, nil }
	p := &Player{}
	track := netease.Track{ID: 9, Name: "Song"}
	resolver := newStreamResolver(p, track, "exhigh", false, false, snapshotSourceLookup(p), nil, 1)
	info, err := resolver.GetStreamURL(context.Background(), streamRequest(track, "exhigh"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Source != sourcepkg.SourceNetEase || info.Quality != sourcepkg.QualityLow ||
		info.Format != sourcepkg.FormatMP3 || info.Delivery != sourcepkg.DeliveryURL ||
		info.URL != view.URL || resolver.streamDetails(info).Gain != -3 {
		t.Fatalf("stream info = %+v, details = %+v", info, resolver.streamDetails(info))
	}

	songURL = func(context.Context, int64, string) (*netease.Stream, error) { return nil, netease.ErrUnavailable }
	_, err = newStreamResolver(p, track, "exhigh", false, false, snapshotSourceLookup(p), nil, 1).GetStreamURL(
		context.Background(), streamRequest(track, "exhigh"))
	var sourceErr *sourcepkg.SourceError
	if !errors.As(err, &sourceErr) || sourceErr.Code != sourcepkg.CodeUnavailable || !errors.Is(err, netease.ErrUnavailable) {
		t.Fatalf("error = %T %v", err, err)
	}
}

// A signed URL that answers 403 is forgotten and resolved once more, so an
// expired link does not become a dead song.
func TestStaleResolutionIsRetriedOnce(t *testing.T) {
	audio, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	stale := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer stale.Close()
	fresh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(audio) }))
	defer fresh.Close()

	old := songURL
	defer func() { songURL = old }()
	var calls atomic.Int32
	songURL = func(context.Context, int64, string) (*netease.Stream, error) {
		url := stale.URL
		if calls.Add(1) > 1 {
			url = fresh.URL
		}
		return &netease.Stream{URL: url, Size: int64(len(audio)), Level: "exhigh", Type: "mp3"}, nil
	}
	p := &Player{}
	info, s, err := p.open(netease.Track{ID: 1, Duration: 5000}, "exhigh")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if info.URL != fresh.URL || calls.Load() != 2 {
		t.Fatalf("url=%q calls=%d", info.URL, calls.Load())
	}
}
