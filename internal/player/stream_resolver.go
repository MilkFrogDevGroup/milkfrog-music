package player

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

// streamDetails carries the few legacy NetEase fields that have no home in
// sourcepkg.StreamInfo yet. The real NetEase adapter should either expose them
// through its own side channel or gain a source-model field; until then the
// bridge keeps them beside the stable StreamInfo.
type streamDetails struct {
	Gain     float64
	Peak     float64
	Attempts int
	// Level and Type are the raw legacy values. They preserve an unknown
	// level or an empty type that the unified model cannot represent.
	Level string
	Type  string
}

// resolvedStream is what playback needs from one resolution: the stable
// StreamInfo plus the legacy metadata used by normalization and diagnostics.
type resolvedStream struct {
	Info    sourcepkg.StreamInfo
	Details streamDetails
}

// resolverBundle is the player's consumption point for the stream boundary.
// The embedded interface is sourcepkg.StreamResolver; details is optional legacy
// metadata, supplied only by the current bridge.
type resolverBundle struct {
	sourcepkg.StreamResolver
	details func(*sourcepkg.StreamInfo) streamDetails
}

func (r resolverBundle) streamDetails(info *sourcepkg.StreamInfo) streamDetails {
	if r.details == nil || info == nil {
		return streamDetails{}
	}
	return r.details(info)
}

// streamRequest builds the stable request identity. The player still stores
// netease.Track for compatibility, but the resolver only receives Ref.
func streamRequest(t netease.Track, level string) sourcepkg.StreamRequest {
	return sourcepkg.StreamRequest{
		Track: sourcepkg.Ref{
			Source: sourcepkg.SourceNetEase,
			ID:     strconv.FormatInt(t.ID, 10),
		},
		Quality:              qualityForLevel(level),
		AllowQualityFallback: true,
	}
}

// legacyStream projects a resolved stream back onto the old netease.Stream
// shape that the player, cache and app still consume. The projection keeps
// the actual served level and the gain metadata intact.
func legacyStream(r resolvedStream) *netease.Stream {
	typ := r.Details.Type
	if typ == "" {
		typ = legacyType(r.Info.Format)
	}
	level := r.Details.Level
	if level == "" {
		level = levelForQuality(r.Info.Quality)
	}
	return &netease.Stream{
		URL:         r.Info.URL,
		Path:        r.Info.LocalPath,
		Size:        r.Info.Size,
		Type:        typ,
		Level:       level,
		Gain:        r.Details.Gain,
		Peak:        r.Details.Peak,
		URLAttempts: r.Details.Attempts,
	}
}

// cacheMetaOf captures the v2 cache identity of a resolved stream: the track
// it belongs to, the source that actually served it, the quality/format that
// must be revalidated on read, and the URL lifetime when the source knows it.
func cacheMetaOf(ref sourcepkg.Ref, r resolvedStream, st *netease.Stream) cacheMeta {
	return cacheMeta{
		Ref:       ref,
		Source:    r.Info.Source,
		Quality:   qualityForStreamLevel(st.Level, r.Info.Quality),
		Format:    cacheFormat(st.Type),
		ExpiresAt: r.Info.ExpiresAt,
	}
}

// streamMemo caches successful resolutions briefly and shares one in-flight
// lookup between concurrent callers. Errors are never cached: a failed source
// is retried by the next listener action. Entries honour StreamInfo.ExpiresAt
// when a source supplies it, with a short fallback TTL for URLs that do not.
const resolvedStreamTTL = 30 * time.Second

// resolvedExpiryMargin renews a signed URL slightly before it lapses, rather
// than handing playback a URL that is about to stop working.
const resolvedExpiryMargin = 5 * time.Second

type streamMemoKey struct {
	ref     sourcepkg.Ref
	quality sourcepkg.Quality
	level   string
	unlock  bool
	youtube bool
	order   string
	program int64
}

type streamMemoEntry struct {
	resolved resolvedStream
	expires  time.Time
}

type streamMemoCall struct {
	done      chan struct{}
	entry     resolvedStream
	err       error
	waiters   int
	abandoned bool
	cancel    context.CancelFunc
}

type streamMemo struct {
	mu      sync.Mutex
	entries map[streamMemoKey]streamMemoEntry
	calls   map[streamMemoKey]*streamMemoCall
}

func newStreamMemo() *streamMemo {
	return &streamMemo{
		entries: make(map[streamMemoKey]streamMemoEntry),
		calls:   make(map[streamMemoKey]*streamMemoCall),
	}
}

// resolve returns a cached resolution, joins an in-flight one, or starts one.
// The shared lookup runs with the first caller's values but not its
// cancellation, so one listener leaving does not abort another's load. When
// the last waiter leaves, the shared lookup is cancelled.
func (m *streamMemo) resolve(ctx context.Context, key streamMemoKey, lookup func(context.Context) (resolvedStream, error)) (resolvedStream, error) {
	if err := ctx.Err(); err != nil {
		return resolvedStream{}, err
	}
	now := time.Now()
	m.mu.Lock()
	if entry, ok := m.entries[key]; ok {
		if now.Before(entry.expires) {
			m.mu.Unlock()
			return entry.resolved, nil
		}
		delete(m.entries, key)
	}
	if call, ok := m.calls[key]; ok {
		call.waiters++
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			m.leave(key, call)
			return resolvedStream{}, ctx.Err()
		case <-call.done:
			return call.entry, call.err
		}
	}
	callCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	call := &streamMemoCall{done: make(chan struct{}), waiters: 1, cancel: cancel}
	m.calls[key] = call
	m.mu.Unlock()

	go func() {
		entry, err := lookup(callCtx)
		m.mu.Lock()
		call.entry, call.err = entry, err
		if !call.abandoned && err == nil {
			expires := entry.Info.ExpiresAt
			switch {
			case expires.IsZero():
				expires = time.Now().Add(resolvedStreamTTL)
			case time.Until(expires) > resolvedExpiryMargin:
				expires = expires.Add(-resolvedExpiryMargin)
			}
			if expires.After(time.Now()) {
				m.entries[key] = streamMemoEntry{resolved: entry, expires: expires}
			}
		}
		if m.calls[key] == call {
			delete(m.calls, key)
		}
		m.mu.Unlock()
		close(call.done)
	}()

	select {
	case <-ctx.Done():
		m.leave(key, call)
		return resolvedStream{}, ctx.Err()
	case <-call.done:
		return call.entry, call.err
	}
}

func (m *streamMemo) leave(key streamMemoKey, call *streamMemoCall) {
	m.mu.Lock()
	call.waiters--
	abandon := call.waiters == 0
	if abandon && !call.abandoned {
		call.abandoned = true
		if m.calls[key] == call {
			delete(m.calls, key)
		}
	}
	m.mu.Unlock()
	if abandon {
		call.cancel()
	}
}

func (m *streamMemo) invalidate(key streamMemoKey) {
	if m == nil {
		return
	}
	m.mu.Lock()
	delete(m.entries, key)
	m.mu.Unlock()
}

// streamMemo returns this player's resolution cache, creating it on first use
// so that zero-value Players in tests and fixtures behave the same.
func (p *Player) streamMemo() *streamMemo {
	p.streamMu.Lock()
	defer p.streamMu.Unlock()
	if p.streams == nil {
		p.streams = newStreamMemo()
	}
	return p.streams
}

func (p *Player) forgetStream(key streamMemoKey) {
	if p == nil {
		return
	}
	p.streamMemo().invalidate(key)
}

func (p *Player) streamMemoKey(t netease.Track, level string, unlock, youtube bool, order string) streamMemoKey {
	return streamMemoKey{
		ref: sourcepkg.Ref{
			Source: sourcepkg.SourceNetEase,
			ID:     strconv.FormatInt(t.ID, 10),
		},
		quality: qualityForLevel(level),
		level:   level,
		unlock:  unlock,
		youtube: youtube,
		order:   order,
		program: t.ProgramID,
	}
}

// resolveStream is the single entry the player uses to turn a track into a
// StreamInfo. The legacy bridge and any future source adapter meet here.
func (p *Player) resolveStream(ctx context.Context, key streamMemoKey, resolver resolverBundle, req sourcepkg.StreamRequest) (resolvedStream, error) {
	if resolver.StreamResolver == nil {
		return resolvedStream{}, &sourcepkg.SourceError{
			Source: sourcepkg.SourceNetEase,
			Op:     "GetStreamURL",
			Code:   sourcepkg.CodeInternal,
			Err:    errors.New("player: no stream resolver"),
		}
	}
	return p.streamMemo().resolve(ctx, key, func(ctx context.Context) (resolvedStream, error) {
		info, err := resolver.GetStreamURL(ctx, req)
		if err != nil {
			return resolvedStream{}, err
		}
		if info == nil {
			return resolvedStream{}, &sourcepkg.SourceError{
				Source: req.Track.Source,
				Op:     "GetStreamURL",
				Code:   sourcepkg.CodeInternal,
				Err:    errors.New("empty stream response"),
			}
		}
		if info.Track.Source == "" {
			info.Track = req.Track
		}
		return resolvedStream{Info: *info, Details: resolver.streamDetails(info)}, nil
	})
}
