package player

import (
	"context"
	"slices"
	"strings"
	"time"

	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

// PlaybackOrder expands older single-provider preferences and pins the song's own provider first.
func PlaybackOrder(saved string, first sourcepkg.SourceID) []string {
	defaults := []string{"netease", "qqmusic", "local", "kuwo", "bilibili", "youtube"}
	for _, info := range sourcepkg.DefaultRegistry().EnabledSources() {
		if info.ID.Private() && (!info.Isolated || info.ID == first) {
			defaults = append(defaults, string(info.ID))
		}
	}
	if first.Private() && !slices.Contains(defaults, string(first)) {
		defaults = append(defaults, string(first))
	}
	order := make([]string, 0, len(defaults))
	add := func(id string) {
		if slices.Contains(defaults, id) && !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	add(string(first))

	// Migrate complete orders without disturbing the relative order of existing providers.
	if strings.Contains(saved, ",") && !slices.Contains(strings.Split(saved, ","), unlock.SourceBilibili) {
		saved = strings.Replace(saved, "youtube", "bilibili,youtube", 1)
	}
	if saved == "youtube" {
		saved = "youtube,kuwo"
	}
	for _, id := range strings.Split(saved, ",") {
		add(id)
	}
	for _, id := range defaults {
		add(id)
	}
	return order
}

// Search in the destination catalogue before resolving a foreign song. IDs do not cross services.
func matchedPlayback(ctx context.Context, op uint64, provider string, q unlock.Query, req sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
	if sourcepkg.SourceID(provider).Private() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
	}
	src, err := sourcepkg.DefaultRegistry().Lookup(ctx, sourcepkg.SourceID(provider))
	if err != nil {
		return nil, err
	}
	ref, err := findRecording(ctx, src, q)
	if err != nil {
		return nil, err
	}
	if ref.Source == sourcepkg.SourceNetEase || ref.Source == sourcepkg.SourceQQMusic {
		sourceLog("source op=%d stage=recording-match provider=%s matched_id=%q", op, provider, ref.ID)
	}
	req.Track = ref
	return resolveFromSource(ctx, req)
}

func findRecording(ctx context.Context, src sourcepkg.MusicSource, q unlock.Query) (sourcepkg.Ref, error) {
	for _, term := range unlock.RecordingSearchTerms(q) {
		res, err := src.Search(ctx, sourcepkg.SearchRequest{Kind: sourcepkg.SearchTracks, Query: term, Page: sourcepkg.PageRequest{Limit: 20}})
		if err != nil {
			return sourcepkg.Ref{}, err
		}
		var best float64
		var ref sourcepkg.Ref
		for _, t := range res.Tracks {
			candidate := queryFromTrack(t)
			for _, artist := range t.Artists {
				candidate.Artists = append(candidate.Artists, artist.Aliases...)
			}
			score, ok := unlock.RecordingMatch(q, candidate)
			if ok && score > best && t.Ref.Source == src.ID() && t.Ref.ID != "" {
				best, ref = score, t.Ref
			}
		}
		if ref.ID != "" {
			return ref, nil
		}
	}
	return sourcepkg.Ref{}, unlock.ErrNotFound
}
