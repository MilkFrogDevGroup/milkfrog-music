// Package netease adapts NetEase Cloud Music to the source engine.
//
// It covers search, catalogue, stream URLs, lyrics, recommendations, the
// personal FM and podcast browsing. Login, library writes, comments and MV
// playback are deliberately not declared as capabilities in this slice.
package netease

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

type streamFunc func(context.Context, int64, string) (*ncm.Stream, error)
type lyricFunc func(context.Context, int64) (lrc, translation, yrc string, err error)
type personalFMFunc func(context.Context, string) ([]ncm.Track, error)
type fmTrashFunc func(context.Context, int64) error
type podcastDetailFunc func(context.Context, int64) (*ncm.Podcast, error)
type podcastProgramsFunc func(context.Context, int64, int, int) ([]ncm.Program, bool, error)
type recommendedPodcastsFunc func(context.Context) ([]ncm.Podcast, error)
type hotPodcastsFunc func(context.Context, int, int) ([]ncm.Podcast, bool, error)
type likeProgramFunc func(context.Context, int64, bool) error
type programsLikedFunc func(context.Context, []int64) (map[int64]bool, error)

// Source implements source.MusicSource and source.StreamResolver for NetEase.
// Its fields are immutable after construction, so one instance is safe to use
// from the player and several pages at once.
type Source struct {
	client      *apiClient
	songURL     streamFunc
	lyrics      lyricFunc
	reportPlay  func(context.Context, int64, time.Duration, bool) error
	personalFM  personalFMFunc
	fmTrash     fmTrashFunc
	podDetail   podcastDetailFunc
	podPrograms podcastProgramsFunc
	podPicks    recommendedPodcastsFunc
	podHot      hotPodcastsFunc
	likeProgram likeProgramFunc
	podsLiked   programsLikedFunc
}

var (
	_ source.MusicSource      = (*Source)(nil)
	_ source.StreamResolver   = (*Source)(nil)
	_ source.PlaybackReporter = (*Source)(nil)
)

// New returns a read-only NetEase source. Catalogue requests, streams and
// lyrics all reuse the session already restored by internal/netease.
func New() *Source {
	s := newSource(apiBase, nil)
	s.client.session = ncm.SessionCookieHeader
	return s
}

func newSource(baseURL string, hc *http.Client) *Source {
	return &Source{
		client:     newAPIClient(baseURL, hc),
		songURL:    ncm.SongURLOnceContext,
		lyrics:     ncm.LyricsContext,
		reportPlay: ncm.ReportPlayContext,
		personalFM: func(ctx context.Context, mode string) ([]ncm.Track, error) {
			return inContext(ctx, func() ([]ncm.Track, error) { return ncm.PersonalFM(mode) })
		},
		fmTrash: func(ctx context.Context, id int64) error {
			_, err := inContext(ctx, func() (struct{}, error) { return struct{}{}, ncm.FMTrash(id) })
			return err
		},
		podDetail: func(ctx context.Context, id int64) (*ncm.Podcast, error) {
			return inContext(ctx, func() (*ncm.Podcast, error) { return ncm.PodcastDetail(id) })
		},
		podPrograms: func(ctx context.Context, id int64, limit, offset int) ([]ncm.Program, bool, error) {
			return inContextPair(ctx, func() ([]ncm.Program, bool, error) {
				return ncm.PodcastPrograms(id, limit, offset)
			})
		},
		podPicks: func(ctx context.Context) ([]ncm.Podcast, error) {
			return inContext(ctx, ncm.RecommendedPodcasts)
		},
		podHot: func(ctx context.Context, limit, offset int) ([]ncm.Podcast, bool, error) {
			return inContextPair(ctx, func() ([]ncm.Podcast, bool, error) {
				return ncm.HotPodcasts(limit, offset)
			})
		},
		likeProgram: func(ctx context.Context, id int64, liked bool) error {
			_, err := inContext(ctx, func() (struct{}, error) { return struct{}{}, ncm.LikeProgram(id, liked) })
			return err
		},
		podsLiked: func(ctx context.Context, ids []int64) (map[int64]bool, error) {
			return inContext(ctx, func() (map[int64]bool, error) { return ncm.ProgramsLiked(ids) })
		},
	}
}

// inContext runs a call that internal/netease does not accept a context for,
// stopping around it when the caller cancels.
func inContext[T any](ctx context.Context, call func() (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	out, err := call()
	if err != nil {
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return out, nil
}

func inContextPair[A, B any](ctx context.Context, call func() (A, B, error)) (A, B, error) {
	var zeroA A
	var zeroB B
	if err := ctx.Err(); err != nil {
		return zeroA, zeroB, err
	}
	a, b, err := call()
	if err != nil {
		if ctx.Err() != nil {
			return zeroA, zeroB, ctx.Err()
		}
		return zeroA, zeroB, err
	}
	if err := ctx.Err(); err != nil {
		return zeroA, zeroB, err
	}
	return a, b, nil
}

func (s *Source) ID() source.SourceID { return source.SourceNetEase }

func (s *Source) DisplayName() string { return "网易云音乐" }

func (s *Source) signedIn() bool {
	return s.client != nil && s.client.session != nil && s.client.session() != ""
}

func noSessionErr(op string) error {
	return sourceErr(op, source.CodeUnauthorized, false, errors.New("netease: no signed-in session"))
}

const features = source.CapSearchTracks |
	source.CapSearchAlbums |
	source.CapSearchArtists |
	source.CapSearchPlaylists |
	source.CapSearchUsers |
	source.CapSearchPodcasts |
	source.CapSearchSuggest |
	source.CapTrackDetail |
	source.CapStreamURL |
	source.CapLyrics |
	source.CapWordLyrics |
	source.CapLyricsTranslation |
	source.CapAlbum |
	source.CapArtist |
	source.CapArtistTracks |
	source.CapArtistAlbums |
	source.CapArtistEvents |
	source.CapPlaylist |
	source.CapCharts |
	source.CapRecommend |
	source.CapDailyRecommend |
	source.CapRadio |
	source.CapPodcast |
	source.CapPlaybackReport

func (s *Source) Capabilities() source.Capabilities {
	return source.Capabilities{
		Features:    features,
		Qualities:   append([]source.Quality(nil), supportedQualities...),
		MaxPageSize: 1000,
	}
}

func (s *Source) Search(ctx context.Context, req source.SearchRequest) (source.SearchResult, error) {
	const op = "Search"
	if err := ctx.Err(); err != nil {
		return source.SearchResult{}, mapError(op, err)
	}
	kind, ok := searchType(req.Kind)
	if !ok {
		return source.SearchResult{}, unsupportedErr(op, "search kind "+string(req.Kind))
	}
	offset, limit := pageBounds(req.Page)
	q := url.Values{
		"s":      {req.Query},
		"type":   {strconv.Itoa(kind)},
		"limit":  {strconv.Itoa(limit)},
		"offset": {strconv.Itoa(offset)},
		"total":  {"true"},
	}
	var res searchResponse
	if err := s.client.get(ctx, "/api/cloudsearch/pc", q, &res); err != nil {
		return source.SearchResult{}, mapError(op, err)
	}
	if err := s.fillPrivileges(ctx, res.Result.Songs); err != nil {
		return source.SearchResult{}, mapError(op, err)
	}
	total := searchTotal(req.Kind, res.Result)
	returned := searchReturned(req.Kind, res.Result)
	return source.SearchResult{
		Source:    source.SourceNetEase,
		Query:     req.Query,
		Kind:      req.Kind,
		Tracks:    mapTracks(res.Result.Songs),
		Albums:    mapAlbumProfiles(res.Result.Albums),
		Artists:   mapArtistProfiles(res.Result.Artists),
		Playlists: mapPlaylists(res.Result.Playlists),
		Users:     mapUsers(res.Result.Users),
		Podcasts:  mapPodcasts(res.Result.Podcasts),
		Total:     total,
		Page:      pageInfo(offset, limit, total, returned),
	}, nil
}

func (s *Source) GetTrack(ctx context.Context, ref source.Ref) (*source.Track, error) {
	const op = "GetTrack"
	id, err := trackID(ref, op)
	if err != nil {
		return nil, err
	}
	tracks, err := s.fetchTracks(ctx, []int64{id})
	if err != nil {
		return nil, mapError(op, err)
	}
	for _, t := range tracks {
		if t.ID == id {
			out := mapTrack(t)
			return &out, nil
		}
	}
	return nil, notFoundErr(op, fmt.Sprintf("netEase track %d not found", id))
}

func (s *Source) GetTracks(ctx context.Context, refs []source.Ref) ([]source.Track, error) {
	const op = "GetTracks"
	if len(refs) == 0 {
		return nil, nil
	}
	ids := make([]int64, len(refs))
	for i, ref := range refs {
		id, err := trackID(ref, op)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	raw, err := s.fetchTracks(ctx, ids)
	if err != nil {
		return nil, mapError(op, err)
	}
	return mapTracks(orderTracks(ids, raw)), nil
}

func (s *Source) GetStreamURL(ctx context.Context, req source.StreamRequest) (*source.StreamInfo, error) {
	const op = "GetStreamURL"
	id, err := trackID(req.Track, op)
	if err != nil {
		return nil, err
	}
	requested := req.Quality
	var last error
	for _, candidate := range qualityCandidates(requested, req.AllowQualityFallback) {
		if err := ctx.Err(); err != nil {
			return nil, mapError(op, err)
		}
		stream, err := s.songURL(ctx, id, levelForQuality(candidate))
		if err != nil {
			if ctx.Err() != nil {
				return nil, mapError(op, ctx.Err())
			}
			if errors.Is(err, ncm.ErrUnavailable) {
				last = err
				if req.AllowQualityFallback {
					continue
				}
			}
			return nil, mapError(op, err)
		}
		info, ok := streamInfoFrom(req.Track, stream, requested, req.AllowQualityFallback)
		if !ok {
			last = ncm.ErrUnavailable
			if req.AllowQualityFallback {
				continue
			}
			return nil, unavailableErr(op, nil)
		}
		return info, nil
	}
	if last == nil {
		last = ncm.ErrUnavailable
	}
	return nil, mapError(op, last)
}

func (s *Source) GetLyric(ctx context.Context, ref source.Ref) (*source.Lyric, error) {
	const op = "GetLyric"
	id, err := trackID(ref, op)
	if err != nil {
		return nil, err
	}
	lrc, translation, yrc, err := s.lyrics(ctx, id)
	if err != nil {
		return nil, mapError(op, err)
	}
	lines := parseLyrics(lrc, translation, yrc)
	hasTranslation, hasWordTiming := lyricFlags(lines)
	return &source.Lyric{
		Source:         source.SourceNetEase,
		Track:          ref,
		Lines:          lines,
		HasTranslation: hasTranslation,
		HasWordTiming:  hasWordTiming,
	}, nil
}

func (s *Source) GetAlbum(ctx context.Context, ref source.Ref, page source.PageRequest) (*source.AlbumDetail, error) {
	const op = "GetAlbum"
	id, err := trackID(ref, op)
	if err != nil {
		return nil, err
	}
	var res albumResponse
	if err := s.client.get(ctx, "/api/v1/album/"+strconv.FormatInt(id, 10), nil, &res); err != nil {
		return nil, mapError(op, err)
	}
	if err := s.fillPrivileges(ctx, res.Songs); err != nil {
		return nil, mapError(op, err)
	}
	offset, limit := pageBounds(page)
	items, info := pageTracks(res.Songs, offset, limit)
	return &source.AlbumDetail{Album: mapAlbumProfile(res.Album), Tracks: source.TrackPage{Items: items, Page: info}}, nil
}

func (s *Source) GetArtist(ctx context.Context, ref source.Ref) (*source.ArtistDetail, error) {
	const op = "GetArtist"
	id, err := trackID(ref, op)
	if err != nil {
		return nil, err
	}
	res, err := s.fetchArtist(ctx, id)
	if err != nil {
		return nil, mapError(op, err)
	}
	return &source.ArtistDetail{
		Artist:    mapArtistProfile(res.Artist),
		TopTracks: mapTracks(res.HotSongs),
	}, nil
}

func (s *Source) GetArtistTracks(ctx context.Context, req source.ArtistTracksRequest) (source.TrackPage, error) {
	const op = "GetArtistTracks"
	id, err := trackID(req.Artist, op)
	if err != nil {
		return source.TrackPage{}, err
	}
	offset, limit := pageBounds(req.Page)
	if req.Order == source.ArtistTracksLatest {
		form := url.Values{
			"id":     {strconv.FormatInt(id, 10)},
			"order":  {"time"},
			"limit":  {strconv.Itoa(limit)},
			"offset": {strconv.Itoa(offset)},
		}
		var res artistSongsResponse
		if err := s.client.post(ctx, "/api/v1/artist/songs", form, &res); err != nil {
			return source.TrackPage{}, mapError(op, err)
		}
		ids := make([]int64, 0, len(res.Songs))
		for _, song := range res.Songs {
			if song.ID > 0 {
				ids = append(ids, song.ID)
			}
		}
		raw, err := s.fetchTracks(ctx, ids)
		if err != nil {
			return source.TrackPage{}, mapError(op, err)
		}
		return source.TrackPage{
			Items: mapTracks(orderTracks(ids, raw)),
			Page:  source.PageInfo{Offset: offset, Limit: limit, Total: -1, HasMore: len(ids) >= limit},
		}, nil
	}
	res, err := s.fetchArtist(ctx, id)
	if err != nil {
		return source.TrackPage{}, mapError(op, err)
	}
	items, info := pageTracks(res.HotSongs, offset, limit)
	return source.TrackPage{Items: items, Page: info}, nil
}

func (s *Source) GetArtistAlbums(ctx context.Context, req source.ArtistAlbumsRequest) (source.AlbumPage, error) {
	const op = "GetArtistAlbums"
	id, err := trackID(req.Artist, op)
	if err != nil {
		return source.AlbumPage{}, err
	}
	offset, limit := pageBounds(req.Page)
	q := url.Values{"limit": {strconv.Itoa(limit)}, "offset": {strconv.Itoa(offset)}}
	var res artistAlbumsResponse
	if err := s.client.get(ctx, "/api/artist/albums/"+strconv.FormatInt(id, 10), q, &res); err != nil {
		return source.AlbumPage{}, mapError(op, err)
	}
	return source.AlbumPage{
		Items: mapAlbumProfiles(res.HotAlbums),
		Page:  source.PageInfo{Offset: offset, Limit: limit, Total: -1, HasMore: res.More},
	}, nil
}

func (s *Source) GetPlaylist(ctx context.Context, ref source.Ref, page source.PageRequest) (*source.PlaylistDetail, error) {
	const op = "GetPlaylist"
	id, err := trackID(ref, op)
	if err != nil {
		return nil, err
	}
	q := url.Values{"id": {strconv.FormatInt(id, 10)}, "n": {"1000"}}
	var res playlistResponse
	if err := s.client.get(ctx, "/api/v6/playlist/detail", q, &res); err != nil {
		return nil, mapError(op, err)
	}
	attachPrivileges(res.Playlist.Tracks, res.Privileges)
	offset, limit := pageBounds(page)
	ids := playlistTrackIDs(res.Playlist)
	refs := make([]source.Ref, len(ids))
	for i, trackID := range ids {
		refs[i] = refID(trackID)
	}
	var items []source.Track
	if len(ids) > 0 {
		start, end := sliceBounds(offset, limit, len(ids))
		raw, err := s.fetchTracks(ctx, ids[start:end])
		if err != nil {
			return nil, mapError(op, err)
		}
		items = mapTracks(orderTracks(ids[start:end], raw))
	} else {
		if err := s.fillPrivileges(ctx, res.Playlist.Tracks); err != nil {
			return nil, mapError(op, err)
		}
		ids = make([]int64, len(res.Playlist.Tracks))
		refs = make([]source.Ref, len(res.Playlist.Tracks))
		for i := range res.Playlist.Tracks {
			ids[i] = res.Playlist.Tracks[i].ID
			refs[i] = refID(ids[i])
		}
		items, _ = pageTracks(res.Playlist.Tracks, offset, limit)
	}
	return &source.PlaylistDetail{
		Playlist:  mapPlaylist(res.Playlist),
		Tracks:    source.TrackPage{Items: items, Page: pageInfo(offset, limit, len(refs), len(items))},
		TrackRefs: refs,
	}, nil
}

func (s *Source) GetCharts(ctx context.Context) ([]source.Chart, error) {
	const op = "GetCharts"
	charts, err := s.fetchCharts(ctx)
	if err != nil {
		return nil, mapError(op, err)
	}
	return charts, nil
}

func (s *Source) GetRecommend(ctx context.Context, req source.RecommendRequest) (*source.Recommendation, error) {
	const op = "GetRecommend"
	switch req.Kind {
	case source.RecommendHome:
		return s.recommendHome(ctx, req)
	case source.RecommendDaily:
		return s.recommendDaily(ctx, req)
	default:
		return nil, unsupportedErr(op, "recommendation kind "+string(req.Kind))
	}
}

func (s *Source) Auth() source.AuthService          { return nil }
func (s *Source) Library() source.LibraryService    { return nil }
func (s *Source) Podcasts() source.PodcastService   { return s }
func (s *Source) Comments() source.CommentService   { return nil }
func (s *Source) Radio() source.RadioService        { return s }
func (s *Source) Videos() source.MVService          { return nil }
func (s *Source) Reporter() source.PlaybackReporter { return s }

// ReportPlayback sends one play through NetEase's scrobble endpoint. It is
// deliberately not called from playback yet: the app has no play-report
// trigger, and inventing one here would report plays the listener did not
// finish.
func (s *Source) ReportPlayback(ctx context.Context, report source.PlaybackReport) error {
	const op = "ReportPlayback"
	if report.Track.Source != "" && report.Track.Source != source.SourceNetEase {
		return unsupportedErr(op, "reporting "+string(report.Track.Source)+" playback")
	}
	id, err := trackID(report.Track, op)
	if err != nil {
		return err
	}
	if !s.signedIn() {
		return noSessionErr(op)
	}
	if s.reportPlay == nil {
		return unsupportedErr(op, "play reports")
	}
	if err := s.reportPlay(ctx, id, report.Played, report.Completed); err != nil {
		return mapError(op, err)
	}
	return nil
}

func (s *Source) recommendHome(ctx context.Context, req source.RecommendRequest) (*source.Recommendation, error) {
	const op = "GetRecommend"
	count := req.Count
	if count <= 0 {
		count = req.Page.Limit
	}
	if count <= 0 {
		count = 12
	}
	if count > 50 {
		count = 50
	}
	var featured featuredResponse
	q := url.Values{"limit": {strconv.Itoa(count)}}
	if err := s.client.get(ctx, "/api/personalized/playlist", q, &featured); err != nil {
		return nil, mapError(op, err)
	}
	playlists := mapPlaylists(featured.Result)
	charts, err := s.fetchCharts(ctx)
	if err != nil && ctx.Err() != nil {
		return nil, mapError(op, err)
	}
	return &source.Recommendation{
		Kind:      source.RecommendHome,
		Playlists: playlists,
		Charts:    charts,
		Sections: []source.FeedSection{
			{ID: "featured", Title: "推荐歌单", Playlists: playlists},
			{ID: "charts", Title: "排行榜", Charts: charts},
		},
		Page: source.PageInfo{Offset: 0, Limit: count, Total: len(playlists)},
	}, nil
}

func (s *Source) recommendDaily(ctx context.Context, req source.RecommendRequest) (*source.Recommendation, error) {
	const op = "GetRecommend"
	var res dailyResponse
	if err := s.client.get(ctx, "/api/v3/discovery/recommend/songs", nil, &res); err != nil {
		return nil, mapError(op, err)
	}
	if err := s.fillPrivileges(ctx, res.Data.DailySongs); err != nil {
		return nil, mapError(op, err)
	}
	count := req.Count
	if count <= 0 {
		count = req.Page.Limit
	}
	songs := res.Data.DailySongs
	if count > 0 && count < len(songs) {
		songs = songs[:count]
	}
	return &source.Recommendation{
		Kind:   source.RecommendDaily,
		Tracks: mapTracks(songs),
		Page:   source.PageInfo{Offset: 0, Limit: count, Total: len(res.Data.DailySongs)},
	}, nil
}

func (s *Source) fetchTracks(ctx context.Context, ids []int64) ([]ncm.Track, error) {
	var out []ncm.Track
	for len(ids) > 0 {
		batch := ids[:min(len(ids), 400)]
		ids = ids[len(batch):]
		requested := make([]map[string]int64, len(batch))
		for i, id := range batch {
			requested[i] = map[string]int64{"id": id}
		}
		body, _ := json.Marshal(requested)
		q := url.Values{"ids": {string(body)}, "id": {strconv.FormatInt(batch[0], 10)}}
		var res songDetailResponse
		if err := s.client.get(ctx, "/api/song/detail", q, &res); err != nil {
			return out, err
		}
		attachPrivileges(res.Songs, res.Privileges)
		out = append(out, res.Songs...)
	}
	return out, nil
}

func (s *Source) fillPrivileges(ctx context.Context, tracks []ncm.Track) error {
	if len(tracks) == 0 || !lacksPrivileges(tracks) {
		return nil
	}
	ids := make([]int64, 0, len(tracks))
	for i := range tracks {
		if tracks[i].ProgramID == 0 && tracks[i].ID > 0 {
			ids = append(ids, tracks[i].ID)
		}
	}
	details, err := s.fetchTracks(ctx, ids)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return nil
	}
	byID := make(map[int64]*ncm.Privilege, len(details))
	for i := range details {
		if details[i].Privilege != nil {
			byID[details[i].ID] = details[i].Privilege
		}
	}
	for i := range tracks {
		if tracks[i].Privilege == nil {
			if p := byID[tracks[i].ID]; p != nil {
				tracks[i].Privilege = p
			}
		}
	}
	return nil
}

func (s *Source) fetchArtist(ctx context.Context, id int64) (artistResponse, error) {
	var res artistResponse
	if err := s.client.get(ctx, "/api/v1/artist/"+strconv.FormatInt(id, 10), nil, &res); err != nil {
		return res, err
	}
	if err := s.fillPrivileges(ctx, res.HotSongs); err != nil {
		return res, err
	}
	return res, nil
}

func (s *Source) fetchCharts(ctx context.Context) ([]source.Chart, error) {
	var res chartsResponse
	if err := s.client.get(ctx, "/api/toplist/detail", nil, &res); err != nil {
		return nil, err
	}
	out := make([]source.Chart, len(res.List))
	for i, item := range res.List {
		out[i] = mapChart(item.Playlist)
	}
	return out, nil
}

func trackID(ref source.Ref, op string) (int64, error) {
	if ref.Source != "" && ref.Source != source.SourceNetEase {
		return 0, sourceErr(op, source.CodeConfig, false, fmt.Errorf("ref belongs to source %s", ref.Source))
	}
	id, err := strconv.ParseInt(ref.ID, 10, 64)
	if err != nil || id <= 0 {
		return 0, sourceErr(op, source.CodeConfig, false, fmt.Errorf("netEase id %q is not a positive integer", ref.ID))
	}
	return id, nil
}

func pageBounds(page source.PageRequest) (offset, limit int) {
	offset = page.Offset
	if offset < 0 {
		offset = 0
	}
	limit = page.Limit
	if limit <= 0 {
		limit = 30
	}
	if limit > 1000 {
		limit = 1000
	}
	return offset, limit
}

func sliceBounds(offset, limit, total int) (start, end int) {
	start = min(offset, total)
	end = min(start+limit, total)
	return start, end
}

func pageInfo(offset, limit, total, returned int) source.PageInfo {
	return source.PageInfo{Offset: offset, Limit: limit, Total: total, HasMore: offset+returned < total}
}

func pageTracks(tracks []ncm.Track, offset, limit int) ([]source.Track, source.PageInfo) {
	start, end := sliceBounds(offset, limit, len(tracks))
	items := mapTracks(tracks[start:end])
	return items, pageInfo(offset, limit, len(tracks), len(items))
}

func orderTracks(ids []int64, tracks []ncm.Track) []ncm.Track {
	byID := make(map[int64]ncm.Track, len(tracks))
	for _, track := range tracks {
		byID[track.ID] = track
	}
	out := make([]ncm.Track, 0, len(ids))
	for _, id := range ids {
		if track, ok := byID[id]; ok {
			out = append(out, track)
		}
	}
	return out
}

func playlistTrackIDs(p ncm.Playlist) []int64 {
	ids := make([]int64, 0, len(p.TrackIDs))
	for _, track := range p.TrackIDs {
		if track.ID > 0 {
			ids = append(ids, track.ID)
		}
	}
	if len(ids) == 0 {
		for _, track := range p.Tracks {
			if track.ID > 0 {
				ids = append(ids, track.ID)
			}
		}
	}
	return ids
}

func searchType(kind source.SearchKind) (int, bool) {
	switch kind {
	case "", source.SearchTracks:
		return int(ncm.SearchSongs), true
	case source.SearchAlbums:
		return int(ncm.SearchAlbums), true
	case source.SearchArtists:
		return int(ncm.SearchArtists), true
	case source.SearchPlaylists:
		return int(ncm.SearchPlaylists), true
	case source.SearchUsers:
		return int(ncm.SearchUsers), true
	case source.SearchPodcasts:
		return int(ncm.SearchPodcasts), true
	case source.SearchAll:
		return 1018, true
	default:
		return 0, false
	}
}

func searchTotal(kind source.SearchKind, r searchResult) int {
	switch kind {
	case source.SearchAlbums:
		return r.AlbumCount
	case source.SearchArtists:
		return r.ArtistCount
	case source.SearchPlaylists:
		return r.PlaylistCount
	case source.SearchUsers:
		return r.UserCount
	case source.SearchPodcasts:
		return r.PodcastCount
	case source.SearchAll:
		return r.SongCount + r.AlbumCount + r.ArtistCount + r.PlaylistCount + r.UserCount + r.PodcastCount
	default:
		return r.SongCount
	}
}

func searchReturned(kind source.SearchKind, r searchResult) int {
	switch kind {
	case source.SearchAlbums:
		return len(r.Albums)
	case source.SearchArtists:
		return len(r.Artists)
	case source.SearchPlaylists:
		return len(r.Playlists)
	case source.SearchUsers:
		return len(r.Users)
	case source.SearchPodcasts:
		return len(r.Podcasts)
	case source.SearchAll:
		return len(r.Songs) + len(r.Albums) + len(r.Artists) + len(r.Playlists) + len(r.Users) + len(r.Podcasts)
	default:
		return len(r.Songs)
	}
}

type searchResponse struct {
	Result searchResult `json:"result"`
}

type searchResult struct {
	Songs         []ncm.Track         `json:"songs"`
	SongCount     int                 `json:"songCount"`
	Albums        []ncm.AlbumProfile  `json:"albums"`
	AlbumCount    int                 `json:"albumCount"`
	Artists       []ncm.ArtistProfile `json:"artists"`
	ArtistCount   int                 `json:"artistCount"`
	Playlists     []ncm.Playlist      `json:"playlists"`
	PlaylistCount int                 `json:"playlistCount"`
	Users         []ncm.User          `json:"userprofiles"`
	UserCount     int                 `json:"userprofileCount"`
	Podcasts      []ncm.Podcast       `json:"djRadios"`
	PodcastCount  int                 `json:"djRadiosCount"`
}

type songDetailResponse struct {
	Songs      []ncm.Track     `json:"songs"`
	Privileges []ncm.Privilege `json:"privileges"`
}

type albumResponse struct {
	Album ncm.AlbumProfile `json:"album"`
	Songs []ncm.Track      `json:"songs"`
}

type artistResponse struct {
	Artist   ncm.ArtistProfile `json:"artist"`
	HotSongs []ncm.Track       `json:"hotSongs"`
}

type artistSongsResponse struct {
	Songs []struct {
		ID int64 `json:"id"`
	} `json:"songs"`
}

type artistAlbumsResponse struct {
	HotAlbums []ncm.AlbumProfile `json:"hotAlbums"`
	More      bool               `json:"more"`
}

type playlistResponse struct {
	Playlist   ncm.Playlist    `json:"playlist"`
	Privileges []ncm.Privilege `json:"privileges"`
}

type chartsResponse struct {
	List []struct {
		ncm.Playlist
		Tracks []ncm.ChartLine `json:"tracks"`
	} `json:"list"`
}

type featuredResponse struct {
	Result []ncm.Playlist `json:"result"`
}

type dailyResponse struct {
	Data struct {
		DailySongs []ncm.Track `json:"dailySongs"`
	} `json:"data"`
}
