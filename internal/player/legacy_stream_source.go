package player

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

// legacyStreamSource is the temporary StreamResolver bridge. It calls the
// existing NetEase/unlock functions, preserving today's provider rotation,
// budgets and error identities while exposing the stable source contract.
// When internal/source/netease lands, only the factory at the bottom of this
// file needs to change.
type legacyStreamSource struct {
	player          *Player
	lookup          sourceLookup
	track           netease.Track
	level           string
	unlock, youtube bool
	report          func(string)
	op              uint64

	mu      sync.Mutex
	details streamDetails
}

func (r *legacyStreamSource) GetStreamURL(ctx context.Context, req sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
	if req.Track.Source != "" && req.Track.Source != sourcepkg.SourceNetEase {
		return nil, &sourcepkg.SourceError{
			Source: req.Track.Source,
			Op:     "GetStreamURL",
			Code:   sourcepkg.CodeUnsupported,
			Err:    fmt.Errorf("player: legacy resolver cannot stream %q", req.Track.Source),
		}
	}
	level := r.level
	if req.Quality != sourcepkg.QualityUnknown {
		level = levelForQuality(req.Quality)
	}
	if level == "" {
		level = "exhigh"
	}
	st, provider, err := r.lookup.resolveWithSource(ctx, r.player, r.track, level, r.unlock, r.youtube, r.op, r.report)
	if err != nil {
		return nil, streamResolveError(provider, err)
	}
	if ctx.Err() != nil {
		if st != nil && st.Path != "" {
			os.Remove(st.Path)
		}
		return nil, streamResolveError(provider, ctx.Err())
	}
	if st == nil || st.URL == "" && st.Path == "" {
		return nil, streamResolveError(provider, errors.New("empty source response"))
	}
	info := streamInfoFromLegacy(req, st, level, provider)
	served, allowed := negotiatedQuality(req.Quality, info.Quality, req.AllowQualityFallback)
	if !allowed {
		if st.Path != "" {
			os.Remove(st.Path)
		}
		return nil, &sourcepkg.SourceError{
			Source: info.Source,
			Op:     "GetStreamURL",
			Code:   sourcepkg.CodeUnavailable,
			Err: fmt.Errorf("source served %s below the requested %s",
				levelForQuality(info.Quality), levelForQuality(req.Quality)),
		}
	}
	info.Quality = served
	r.mu.Lock()
	r.details = streamDetails{
		Gain:     st.Gain,
		Peak:     st.Peak,
		Attempts: st.URLAttempts,
		Level:    st.Level,
		Type:     st.Type,
	}
	r.mu.Unlock()
	return info, nil
}

func (r *legacyStreamSource) detailsOf(*sourcepkg.StreamInfo) streamDetails {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.details
}

func streamInfoFromLegacy(req sourcepkg.StreamRequest, st *netease.Stream, requestedLevel string, provider sourcepkg.SourceID) *sourcepkg.StreamInfo {
	if provider == "" {
		provider = sourcepkg.SourceNetEase
	}
	quality := qualityForLevel(st.Level)
	if quality == sourcepkg.QualityUnknown {
		quality = req.Quality
	}
	if quality == sourcepkg.QualityUnknown {
		quality = qualityForLevel(requestedLevel)
	}
	delivery := sourcepkg.DeliveryURL
	if st.Path != "" {
		delivery = sourcepkg.DeliveryLocalFile
	}
	return &sourcepkg.StreamInfo{
		Track:     req.Track,
		Source:    provider,
		Delivery:  delivery,
		URL:       st.URL,
		LocalPath: st.Path,
		Format:    formatForType(st.Type),
		Quality:   quality,
		Size:      st.Size,
		Seekable:  true,
	}
}

// streamResolveError classifies a legacy lookup failure for the UI without
// hiding the original error: SourceError.Unwrap keeps errors.Is/As working
// for the existing unavailable/not-found/temporary distinctions.
func streamResolveError(provider sourcepkg.SourceID, err error) error {
	if provider == "" {
		provider = sourcepkg.SourceNetEase
	}
	code := sourcepkg.CodeInternal
	retryable := false
	switch {
	case errors.Is(err, context.Canceled):
		code = sourcepkg.CodeCanceled
	case errors.Is(err, context.DeadlineExceeded):
		code, retryable = sourcepkg.CodeTemporary, true
	case errors.Is(err, unlock.ErrNoAAC):
		code = sourcepkg.CodeUnavailable
	case errors.Is(err, unlock.ErrNotFound):
		code = sourcepkg.CodeNotFound
	case errors.Is(err, netease.ErrUnavailable):
		code = sourcepkg.CodeUnavailable
	case isSongURLTemporary(err):
		code, retryable = sourcepkg.CodeTemporary, true
	default:
		var httpStatus *netease.HTTPStatusError
		var netErr net.Error
		switch {
		case errors.As(err, &httpStatus) && (httpStatus.Status == 429 || httpStatus.Status >= 500):
			code, retryable = sourcepkg.CodeTemporary, true
		case errors.As(err, &netErr):
			code, retryable = sourcepkg.CodeTemporary, true
		}
	}
	return &sourcepkg.SourceError{Source: provider, Op: "GetStreamURL", Code: code, Retryable: retryable, Err: err}
}

// streamResolverFactory is the one replaceable bridge point. It snapshots all
// settings the worker needs, as the old sourceLookup did.
type streamResolverFactory func(p *Player, t netease.Track, level string, unlockEnabled, youtube bool, lookup sourceLookup, report func(string), op uint64) resolverBundle

var newStreamResolver streamResolverFactory = func(p *Player, t netease.Track, level string, unlockEnabled, youtube bool, lookup sourceLookup, report func(string), op uint64) resolverBundle {
	legacy := &legacyStreamSource{
		player: p, lookup: lookup, track: t, level: level,
		unlock: unlockEnabled, youtube: youtube, report: report, op: op,
	}
	return resolverBundle{StreamResolver: legacy, details: legacy.detailsOf}
}
