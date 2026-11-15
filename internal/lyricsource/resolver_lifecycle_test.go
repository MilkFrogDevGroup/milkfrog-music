package lyricsource

import (
	"context"
	"errors"
	"netease-music-mygo/internal/lyrics"
	"testing"
	"testing/synctest"
	"time"
)

type lookupFunc func(context.Context, Metadata) (Result, error)

func (f lookupFunc) Name() string                                           { return "test" }
func (f lookupFunc) Lookup(ctx context.Context, m Metadata) (Result, error) { return f(ctx, m) }

// A cached lower-priority success never bypasses a newly available higher-priority provider.
func TestResolverCacheCannotBypassPriority(t *testing.T) {
	a := &fakeProvider{err: errors.New("offline")}
	b := &fakeProvider{result: Result{Lines: []lyrics.Line{{Text: "QQ"}}}}
	r := &Resolver{Providers: map[string]Provider{NetEase: a, QQMusic: b}}
	m := Metadata{ID: 1, Title: "Song"}
	if _, err := r.Resolve(context.Background(), m, []string{NetEase, QQMusic}); err != nil {
		t.Fatal(err)
	}
	a.err = nil
	a.result = Result{Lines: []lyrics.Line{{Text: "NetEase"}}}
	got, err := r.Resolve(context.Background(), m, []string{NetEase, QQMusic})
	if err != nil || got.Source != NetEase || a.calls != 2 || b.calls != 1 {
		t.Fatalf("cache skipped priority: %+v %v calls=%d,%d", got, err, a.calls, b.calls)
	}
	if _, err = r.Resolve(context.Background(), m, nil); err == nil || a.calls != 2 || b.calls != 1 {
		t.Fatal("disabled sources still requested")
	}
}

// Each provider's entire operation has one ten-second budget and parent cancellation stops the chain.
func TestResolverBudgetAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeProvider{result: Result{Lines: []lyrics.Line{{Text: "fallback"}}}}
		blocked := lookupFunc(func(ctx context.Context, _ Metadata) (Result, error) { <-ctx.Done(); return Result{}, ctx.Err() })
		r := &Resolver{Providers: map[string]Provider{NetEase: blocked, QQMusic: b}}
		start := time.Now()
		got, err := r.Resolve(context.Background(), Metadata{}, []string{NetEase, QQMusic})
		if err != nil || got.Source != QQMusic || time.Since(start) != 10*time.Second {
			t.Fatalf("budget: %+v %v elapsed=%v", got, err, time.Since(start))
		}
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		r.Providers[NetEase] = lookupFunc(func(ctx context.Context, _ Metadata) (Result, error) {
			close(started)
			<-ctx.Done()
			return Result{}, ctx.Err()
		})
		done := make(chan error, 1)
		go func() { _, e := r.Resolve(ctx, Metadata{ID: 2}, []string{NetEase, QQMusic}); done <- e }()
		<-started
		cancel()
		synctest.Wait()
		if e := <-done; !errors.Is(e, context.Canceled) || b.calls != 1 {
			t.Fatalf("canceled chain continued: %v calls=%d", e, b.calls)
		}
	})
}

// Successful caching is bounded and uses complete metadata rather than normalized-title aliases.
func TestResolverCacheBoundAndIdentity(t *testing.T) {
	f := &fakeProvider{result: Result{Lines: []lyrics.Line{{Text: "ok"}}}}
	r := &Resolver{Providers: map[string]Provider{NetEase: f}}
	for i := range 140 {
		if _, err := r.Resolve(context.Background(), Metadata{ID: int64(i)}, []string{NetEase}); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.cache) != 128 {
		t.Fatalf("cache has %d results", len(r.cache))
	}
	a := Metadata{ID: 900, Title: "x", Artists: []string{"ab", "c"}, Album: "live", Duration: time.Minute}
	b := a
	b.Artists = []string{"a", "bc"}
	for _, m := range []Metadata{a, b} {
		if _, err := r.Resolve(context.Background(), m, []string{NetEase}); err != nil {
			t.Fatal(err)
		}
	}
	if f.calls != 142 {
		t.Fatalf("distinct metadata aliased: calls=%d", f.calls)
	}
}

// A temporarily missing QQ translation must not be pinned in the session cache.
func TestResolverRetriesPartialQQResult(t *testing.T) {
	qq := &fakeProvider{result: Result{Lines: []lyrics.Line{{Text: "original"}}}}
	r := &Resolver{Providers: map[string]Provider{QQMusic: qq}}
	m := Metadata{ID: 123, Title: "track"}
	if _, err := r.Resolve(context.Background(), m, []string{QQMusic}); err != nil {
		t.Fatal(err)
	}
	qq.result = Result{Lines: []lyrics.Line{{Text: "original", Translation: "translated"}}}
	for range 2 {
		got, err := r.Resolve(context.Background(), m, []string{QQMusic})
		if err != nil || !hasTranslation(got.Lines) {
			t.Fatalf("translation did not recover: %+v %v", got, err)
		}
	}
	if qq.calls != 2 {
		t.Fatalf("complete result not cached: calls=%d", qq.calls)
	}
}
