package player

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/source/bilibili"
	neteasesource "milkfrog-music/internal/source/netease"
	"milkfrog-music/internal/unlock"
)

// sourceStreamSource resolves the original recording and negotiates the served quality.
type sourceStreamSource struct {
	player  *Player
	lookup  sourceLookup
	track   sourcepkg.Track
	id      int64
	level   string
	unlock  bool
	youtube bool
	episode bool
	report  func(string)
	op      uint64
}

func (r *sourceStreamSource) GetStreamURL(ctx context.Context, req sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
	if (req.Track.Source == sourcepkg.SourceBilibili || r.lookup.credential == nil) && !r.lookup.allowed(req.Track.Source) {
		return nil, &sourcepkg.SourceError{Source: req.Track.Source, Code: sourcepkg.CodeConfig, Err: errors.New("音源未启用")}
	}
	// Explicit favorites play their exact video, never a similarly named recording.
	if req.Track.Source == sourcepkg.SourceBilibili {
		var check func(string) error
		if unlock.DesktopDirectAudio {
			check = checkDesktopM4A
		}
		ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		path, size, br, err := bilibili.Default.FavoriteAudio(ctx, req.Track.ID, r.player.Cache.Dir(), check, r.report)
		if err != nil {
			return nil, streamResolveError(req.Track.Source, err)
		}
		info := streamInfoFromUnlock(&unlock.Stream{Path: path, Size: size, Bitrate: br, Level: "higher", Type: "m4a"}, r.level, unlock.SourceBilibili)
		info.Track = req.Track
		return info, nil
	}
	if r.lookup.credential == nil && req.Track.Source != "" && req.Track.Source != sourcepkg.SourceNetEase {
		return resolveFromSource(ctx, req)
	}
	level := r.level
	if req.Quality != sourcepkg.QualityUnknown {
		level = levelForQuality(req.Quality)
	}
	if level == "" {
		level = "exhigh"
	}
	unlock := r.unlock && !r.episode &&
		(r.track.Available() || r.track.Unlockable() || r.track.Title == "")
	lookup := r.lookup
	lookup.request = req
	info, provider, err := lookup.resolveWithSource(ctx, r.player, r.id, queryFromTrack(r.track),
		level, unlock, r.youtube, r.op, r.report)
	if err != nil {
		return nil, streamResolveError(provider, err)
	}
	if ctx.Err() != nil {
		if info != nil && info.LocalPath != "" && info.Source != sourcepkg.SourceLocal && req.Track.Source != sourcepkg.SourceLocal {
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
		if info.LocalPath != "" && info.Source != sourcepkg.SourceLocal && req.Track.Source != sourcepkg.SourceLocal {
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

// resolveFromSource asks the source named by the track ref. It is the
// non-NetEase half of the resolver: the active catalogue source is irrelevant,
// so an aggregated result from another source still plays after a switch.
func resolveFromSource(ctx context.Context, req sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
	src, err := sourcepkg.DefaultRegistry().Lookup(ctx, req.Track.Source)
	if err != nil {
		return nil, streamResolveError(req.Track.Source, err)
	}
	info, err := src.GetStreamURL(ctx, req)
	if err != nil {
		return nil, streamResolveError(req.Track.Source, err)
	}
	if ctx.Err() != nil {
		if info != nil && info.LocalPath != "" && info.Source != sourcepkg.SourceLocal && req.Track.Source != sourcepkg.SourceLocal {
			os.Remove(info.LocalPath)
		}
		return nil, streamResolveError(req.Track.Source, ctx.Err())
	}
	if info == nil || info.URL == "" && info.LocalPath == "" {
		return nil, streamResolveError(req.Track.Source, errors.New("empty source response"))
	}
	if info.Track.Source == "" {
		info.Track = req.Track
	}
	if info.Source == "" {
		info.Source = req.Track.Source
	}
	served, allowed := negotiatedQuality(req.Quality, info.Quality, req.AllowQualityFallback)
	if !allowed {
		if info.LocalPath != "" && info.Source != sourcepkg.SourceLocal && req.Track.Source != sourcepkg.SourceLocal {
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
	q := unlock.Query{Name: t.Title, Artists: artists, Duration: t.Duration}
	if t.Album != nil {
		q.Album = t.Album.Title
	}
	return q
}

// streamResolveError classifies a lookup failure for the UI without hiding the
// original error: SourceError.Unwrap keeps errors.Is/As working.
func streamResolveError(provider sourcepkg.SourceID, err error) error {
	if provider == "" {
		provider = sourcepkg.SourceNetEase
	}
	// A bare SourceError is already the answer. A wrapped one, such as the
	// terminal ErrNoPlayableSource, keeps its wrapper so the verdict survives
	// the boundary; copying the fields keeps the coarse classification.
	if already, ok := err.(*sourcepkg.SourceError); ok {
		if already.Source == "" || already.Source == provider {
			return already
		}
		copied := *already
		copied.Source = provider
		return &copied
	}
	var inner *sourcepkg.SourceError
	if errors.As(err, &inner) {
		return &sourcepkg.SourceError{
			Source: provider, Op: "GetStreamURL",
			Code: inner.Code, Retryable: inner.Retryable,
			UnavailableKind: inner.UnavailableKind, Err: err,
		}
	}
	code := sourcepkg.CodeInternal
	retryable := false
	kind := sourcepkg.UnavailableKind("")
	switch {
	case errors.Is(err, bilibili.ErrLogin):
		return &sourcepkg.SourceError{Source: provider, Op: "GetStreamURL", Code: sourcepkg.CodeUnauthorized, Err: err}
	case errors.Is(err, context.Canceled):
		code = sourcepkg.CodeCanceled
	case errors.Is(err, context.DeadlineExceeded):
		code, retryable = sourcepkg.CodeTemporary, true
	case errors.Is(err, unlock.ErrNoAAC):
		code = sourcepkg.CodeUnavailable
	case errors.Is(err, unlock.ErrNotFound):
		code = sourcepkg.CodeNotFound
	case errors.Is(err, netease.ErrNoCopyright):
		code, kind = sourcepkg.CodeUnavailable, sourcepkg.UnavailableNoCopyright
	case errors.Is(err, netease.ErrRegionRestricted):
		code, kind = sourcepkg.CodeUnavailable, sourcepkg.UnavailableRegionRestricted
	case errors.Is(err, netease.ErrNeedsPayment):
		code, kind = sourcepkg.CodeUnavailable, sourcepkg.UnavailableNeedsPayment
	case errors.Is(err, netease.ErrTakenDown):
		code, kind = sourcepkg.CodeUnavailable, sourcepkg.UnavailableTakenDown
	case errors.Is(err, netease.ErrUnavailable):
		code, kind = sourcepkg.CodeUnavailable, sourcepkg.UnavailableOther
	case errors.Is(err, netease.ErrSongURLRetry):
		code, retryable = sourcepkg.CodeTemporary, true
	case isSongURLTemporary(err):
		code, retryable = sourcepkg.CodeTemporary, true
		var status *netease.SongURLStatusError
		if errors.As(err, &status) && (status.Code == -460 || status.Code == 429) {
			code = sourcepkg.CodeRateLimited
		}
	default:
		var httpStatus *netease.HTTPStatusError
		var netErr net.Error
		switch {
		case errors.As(err, &httpStatus) && httpStatus.Status == 429:
			code, retryable = sourcepkg.CodeRateLimited, true
		case errors.As(err, &httpStatus) && httpStatus.Status >= 500:
			code, retryable = sourcepkg.CodeTemporary, true
		case errors.As(err, &netErr):
			code, retryable = sourcepkg.CodeTemporary, true
		}
	}
	return &sourcepkg.SourceError{
		Source: provider, Op: "GetStreamURL", Code: code, Retryable: retryable,
		UnavailableKind: kind, Err: err,
	}
}

// streamResolverFactory is the one replaceable seam. It snapshots all settings
// the worker needs, as the old sourceLookup did.
type streamResolverFactory func(p *Player, t netease.Track, level string, unlockEnabled, youtube bool, lookup sourceLookup, report func(string), op uint64) resolverBundle

var newStreamResolver streamResolverFactory = func(p *Player, t netease.Track, level string, unlockEnabled, youtube bool, lookup sourceLookup, report func(string), op uint64) resolverBundle {
	track := neteasesource.TrackFromLegacy(t)
	track.Ref = trackRef(t)
	r := &sourceStreamSource{
		player: p, lookup: lookup, track: track, id: t.ID, level: level,
		unlock: unlockEnabled, youtube: youtube, episode: track.Kind == sourcepkg.TrackPodcastEpisode,
		report: report, op: op,
	}
	return resolverBundle{StreamResolver: r}
}
