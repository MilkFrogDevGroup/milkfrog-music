package player

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	neteasesource "milkfrog-music/internal/source/netease"
	"milkfrog-music/internal/unlock"
)

// sourceStreamSource is the player's StreamResolver. NetEase is served by the
// real adapter; when it cannot play the song, the same provider rotation as
// before asks Kuwo and YouTube. The fallback query uses the adapter's unified
// Track, never NetEase's private fields.
type sourceStreamSource struct {
	player  *Player
	lookup  sourceLookup
	track   sourcepkg.Track
	id      int64
	level   string
	unlock  bool
	youtube bool
	radio   bool
	report  func(string)
	op      uint64
}

func (r *sourceStreamSource) GetStreamURL(ctx context.Context, req sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
	if req.Track.Source != "" && req.Track.Source != sourcepkg.SourceNetEase {
		return nil, &sourcepkg.SourceError{
			Source: req.Track.Source,
			Op:     "GetStreamURL",
			Code:   sourcepkg.CodeUnsupported,
			Err:    fmt.Errorf("player: NetEase resolver cannot stream %q", req.Track.Source),
		}
	}
	level := r.level
	if req.Quality != sourcepkg.QualityUnknown {
		level = levelForQuality(req.Quality)
	}
	if level == "" {
		level = "exhigh"
	}
	info, provider, err := r.lookup.resolveWithSource(ctx, r.player, r.id, queryFromTrack(r.track),
		level, r.unlock && !r.radio, r.youtube, r.op, r.report)
	if err != nil {
		return nil, streamResolveError(provider, err)
	}
	if ctx.Err() != nil {
		if info != nil && info.LocalPath != "" {
			os.Remove(info.LocalPath)
		}
		return nil, streamResolveError(provider, ctx.Err())
	}
	if info == nil || info.URL == "" && info.LocalPath == "" {
		return nil, streamResolveError(provider, errors.New("empty source response"))
	}
	if info.Track.Source == "" {
		info.Track = req.Track
	}
	served, allowed := negotiatedQuality(req.Quality, info.Quality, req.AllowQualityFallback)
	if !allowed {
		if info.LocalPath != "" {
			os.Remove(info.LocalPath)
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
	return info, nil
}

// queryFromTrack is the supplemental-source identity: title, artists and
// duration from the adapter's unified Track.
func queryFromTrack(t sourcepkg.Track) unlock.Query {
	artists := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		artists[i] = a.Name
	}
	return unlock.Query{Name: t.Title, Artists: artists, Duration: t.Duration}
}

// streamResolveError classifies a lookup failure for the UI without hiding the
// original error: SourceError.Unwrap keeps errors.Is/As working.
func streamResolveError(provider sourcepkg.SourceID, err error) error {
	if provider == "" {
		provider = sourcepkg.SourceNetEase
	}
	var already *sourcepkg.SourceError
	if errors.As(err, &already) {
		if already.Source == "" || already.Source == provider {
			return already
		}
		copied := *already
		copied.Source = provider
		return &copied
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

// streamResolverFactory is the one replaceable seam. It snapshots all settings
// the worker needs, as the old sourceLookup did.
type streamResolverFactory func(p *Player, t netease.Track, level string, unlockEnabled, youtube bool, lookup sourceLookup, report func(string), op uint64) resolverBundle

var newStreamResolver streamResolverFactory = func(p *Player, t netease.Track, level string, unlockEnabled, youtube bool, lookup sourceLookup, report func(string), op uint64) resolverBundle {
	r := &sourceStreamSource{
		player: p, lookup: lookup, track: neteasesource.TrackFromLegacy(t), id: t.ID, level: level,
		unlock: unlockEnabled, youtube: youtube, radio: t.ProgramID > 0, report: report, op: op,
	}
	return resolverBundle{StreamResolver: r}
}
