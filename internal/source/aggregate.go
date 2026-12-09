package source

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	// DefaultAggregateSearchLimit is how many items each source returns when
	// the caller does not set a limit.
	DefaultAggregateSearchLimit = 20
	// DefaultAggregateSearchTimeout bounds one source when the caller does
	// not set a per-source timeout.
	DefaultAggregateSearchTimeout = 10 * time.Second
)

// AggregateSearchRequest is one search across every enabled source. Limit is
// per source, not the total; the caller still sets the overall deadline on
// ctx.
type AggregateSearchRequest struct {
	Query string
	Kind  SearchKind
	// Limit is how many items each source may return. Zero or negative uses
	// DefaultAggregateSearchLimit.
	Limit int
	// PerSourceTimeout bounds each source independently. Zero or negative
	// uses DefaultAggregateSearchTimeout.
	PerSourceTimeout time.Duration
}

// AggregateSearchGroup is one source's share of an aggregated search. Groups
// keep the order of Registry.EnabledSources and are never merged or
// deduplicated across sources. Err is that source's own failure; one group
// failing does not hide the others.
type AggregateSearchGroup struct {
	Source      SourceID
	DisplayName string
	Result      SearchResult
	Err         error
}

// SearchSources asks every enabled source that declares the requested search
// kind, concurrently. A slow or failing source only sets its own group's Err.
// Sources without the capability are skipped and do not appear in the result.
//
// This is deliberately a function rather than a MusicSource method: searching
// several sources is not a capability of any one source.
func SearchSources(ctx context.Context, reg Registry, req AggregateSearchRequest) []AggregateSearchGroup {
	return SearchSourcesEach(ctx, reg, req, nil)
}

// SearchSourcesEach searches exactly as SearchSources does, but calls onGroup
// as soon as each source finishes. Groups still come back in EnabledSources
// order; onGroup may be called concurrently and in completion order. It is
// for a UI that draws each source as it arrives instead of waiting for the
// slowest timeout. A nil onGroup behaves like SearchSources.
func SearchSourcesEach(ctx context.Context, reg Registry, req AggregateSearchRequest, onGroup func(AggregateSearchGroup)) []AggregateSearchGroup {
	if reg == nil {
		reg = DefaultRegistry()
	}
	capability, ok := aggregateSearchCapability(req.Kind)
	if !ok {
		return nil
	}
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultAggregateSearchLimit
	}
	timeout := req.PerSourceTimeout
	if timeout <= 0 {
		timeout = DefaultAggregateSearchTimeout
	}

	infos := reg.EnabledSources()
	groups := make([]AggregateSearchGroup, 0, len(infos))
	for _, info := range infos {
		if info.Capabilities.Features&capability == 0 {
			continue
		}
		groups = append(groups, AggregateSearchGroup{Source: info.ID, DisplayName: info.DisplayName})
	}
	if len(groups) == 0 {
		return nil
	}

	var wg sync.WaitGroup
	wg.Add(len(groups))
	for i := range groups {
		go func(i int) {
			defer wg.Done()
			groups[i] = searchAggregateGroup(ctx, reg, req, limit, timeout, groups[i])
			if onGroup != nil {
				onGroup(groups[i])
			}
		}(i)
	}
	wg.Wait()
	return groups
}

// searchAggregateGroup searches one group. It recovers a source that panics
// into that group's Err, as before, so one adapter cannot stop the search.
func searchAggregateGroup(ctx context.Context, reg Registry, req AggregateSearchRequest, limit int, timeout time.Duration, group AggregateSearchGroup) (out AggregateSearchGroup) {
	out = group
	defer func() {
		if recovered := recover(); recovered != nil {
			out.Result = SearchResult{}
			out.Err = &SourceError{
				Source: group.Source,
				Op:     "Search",
				Code:   CodeInternal,
				Err:    fmt.Errorf("source: search panicked: %v", recovered),
			}
		}
	}()
	if err := ctx.Err(); err != nil {
		out.Err = aggregateSearchError(group.Source, err)
		return out
	}
	sourceCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	src, err := reg.Lookup(sourceCtx, group.Source)
	if err != nil {
		out.Err = aggregateSearchError(group.Source, err)
		return out
	}
	res, err := src.Search(sourceCtx, SearchRequest{
		Query: req.Query,
		Kind:  req.Kind,
		Page:  PageRequest{Limit: limit},
	})
	if err != nil {
		out.Err = aggregateSearchError(group.Source, err)
		return out
	}
	if res.Source == "" {
		res.Source = group.Source
	}
	if res.Query == "" {
		res.Query = req.Query
	}
	if res.Kind == "" {
		res.Kind = req.Kind
	}
	out.Result = truncateAggregateResult(res, limit)
	return out
}

// aggregateSearchCapability maps a result kind to the capability a source
// must declare. SearchAll matches any result-search bit, not suggestions.
func aggregateSearchCapability(kind SearchKind) (CapabilitySet, bool) {
	switch kind {
	case SearchTracks:
		return CapSearchTracks, true
	case SearchAlbums:
		return CapSearchAlbums, true
	case SearchArtists:
		return CapSearchArtists, true
	case SearchPlaylists:
		return CapSearchPlaylists, true
	case SearchUsers:
		return CapSearchUsers, true
	case SearchPodcasts:
		return CapSearchPodcasts, true
	case SearchAll:
		return CapSearchTracks | CapSearchAlbums | CapSearchArtists |
			CapSearchPlaylists | CapSearchUsers | CapSearchPodcasts, true
	default:
		return 0, false
	}
}

func truncateAggregateResult(res SearchResult, limit int) SearchResult {
	res.Tracks = res.Tracks[:min(len(res.Tracks), limit)]
	res.Albums = res.Albums[:min(len(res.Albums), limit)]
	res.Artists = res.Artists[:min(len(res.Artists), limit)]
	res.Playlists = res.Playlists[:min(len(res.Playlists), limit)]
	res.Users = res.Users[:min(len(res.Users), limit)]
	res.Podcasts = res.Podcasts[:min(len(res.Podcasts), limit)]
	return res
}

func aggregateSearchError(id SourceID, err error) error {
	if err == nil {
		return nil
	}
	var sourceErr *SourceError
	if errors.As(err, &sourceErr) {
		return err
	}
	code := CodeInternal
	retryable := false
	switch {
	case errors.Is(err, context.Canceled):
		code = CodeCanceled
	case errors.Is(err, context.DeadlineExceeded):
		code, retryable = CodeTemporary, true
	}
	return &SourceError{Source: id, Op: "Search", Code: code, Retryable: retryable, Err: err}
}
