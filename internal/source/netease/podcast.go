package netease

import (
	"context"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// GetPodcast returns a podcast's channel information.
func (s *Source) GetPodcast(ctx context.Context, ref source.Ref) (*source.Podcast, error) {
	const op = "GetPodcast"
	id, err := trackID(ref, op)
	if err != nil {
		return nil, err
	}
	if s.podDetail == nil {
		return nil, unsupportedErr(op, "podcasts")
	}
	pod, err := s.podDetail(ctx, id)
	if err != nil {
		return nil, mapError(op, err)
	}
	if pod == nil {
		return nil, notFoundErr(op, "netEase podcast not found")
	}
	out := mapPodcast(*pod)
	return &out, nil
}

// Episodes returns a page of a podcast's episodes, newest first.
func (s *Source) Episodes(ctx context.Context, podcast source.Ref, page source.PageRequest) (source.TrackPage, error) {
	const op = "Episodes"
	id, err := trackID(podcast, op)
	if err != nil {
		return source.TrackPage{}, err
	}
	if s.podPrograms == nil {
		return source.TrackPage{}, unsupportedErr(op, "podcast episodes")
	}
	offset, limit := pageBounds(page)
	programs, more, err := s.podPrograms(ctx, id, limit, offset)
	if err != nil {
		return source.TrackPage{}, mapError(op, err)
	}
	return source.TrackPage{
		Items: mapProgramTracks(id, programs),
		Page:  source.PageInfo{Offset: offset, Limit: limit, Total: -1, HasMore: more},
	}, nil
}

// Recommended returns NetEase's podcast picks. The endpoint returns one list;
// the requested page is applied to it locally.
func (s *Source) Recommended(ctx context.Context, page source.PageRequest) (source.PodcastPage, error) {
	const op = "Recommended"
	if s.podPicks == nil {
		return source.PodcastPage{}, unsupportedErr(op, "recommended podcasts")
	}
	pods, err := s.podPicks(ctx)
	if err != nil {
		return source.PodcastPage{}, mapError(op, err)
	}
	items := mapPodcasts(pods)
	offset, limit := pageBounds(page)
	start, end := sliceBounds(offset, limit, len(items))
	return source.PodcastPage{
		Items: items[start:end],
		Page:  pageInfo(offset, limit, len(items), end-start),
	}, nil
}

// Hot returns a page of the most popular podcasts.
func (s *Source) Hot(ctx context.Context, page source.PageRequest) (source.PodcastPage, error) {
	const op = "Hot"
	if s.podHot == nil {
		return source.PodcastPage{}, unsupportedErr(op, "hot podcasts")
	}
	offset, limit := pageBounds(page)
	pods, more, err := s.podHot(ctx, limit, offset)
	if err != nil {
		return source.PodcastPage{}, mapError(op, err)
	}
	return source.PodcastPage{
		Items: mapPodcasts(pods),
		Page:  source.PageInfo{Offset: offset, Limit: limit, Total: -1, HasMore: more},
	}, nil
}

// SetEpisodeLiked likes or unlikes an episode for the signed-in listener.
func (s *Source) SetEpisodeLiked(ctx context.Context, episode source.Ref, liked bool) error {
	const op = "SetEpisodeLiked"
	if err := ctx.Err(); err != nil {
		return mapError(op, err)
	}
	if !s.signedIn() {
		return noSessionErr(op)
	}
	id, err := trackID(episode, op)
	if err != nil {
		return err
	}
	if s.likeProgram == nil {
		return unsupportedErr(op, "episode likes")
	}
	return mapError(op, s.likeProgram(ctx, id, liked))
}

// LikedEpisodes asks which of the episodes the listener likes.
func (s *Source) LikedEpisodes(ctx context.Context, episodes []source.Ref) (map[source.Ref]bool, error) {
	const op = "LikedEpisodes"
	if err := ctx.Err(); err != nil {
		return nil, mapError(op, err)
	}
	if !s.signedIn() {
		return nil, noSessionErr(op)
	}
	byRef := make(map[source.Ref]int64, len(episodes))
	ids := make([]int64, 0, len(episodes))
	for _, episode := range episodes {
		id, err := trackID(episode, op)
		if err != nil {
			return nil, err
		}
		byRef[episode] = id
		ids = append(ids, id)
	}
	out := make(map[source.Ref]bool, len(byRef))
	if len(ids) == 0 {
		return out, nil
	}
	if s.podsLiked == nil {
		return nil, unsupportedErr(op, "episode likes")
	}
	liked, err := s.podsLiked(ctx, ids)
	if err != nil {
		return nil, mapError(op, err)
	}
	for ref, id := range byRef {
		out[ref] = liked[id]
	}
	return out, nil
}

var _ source.PodcastService = (*Source)(nil)

// mapProgramTracks turns episodes into the tracks that play them. The
// episode's audio id streams under its own name, cover and description.
func mapProgramTracks(podcastID int64, programs []ncm.Program) []source.Track {
	if len(programs) == 0 {
		return nil
	}
	pod := &ncm.Podcast{ID: podcastID}
	out := make([]source.Track, len(programs))
	for i := range programs {
		out[i] = mapTrack(programs[i].Track(pod))
	}
	return out
}
