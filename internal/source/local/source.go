// Package local adapts the scanned files of internal/library to the source
// engine. It is read-only: internal/library owns scanning and reading tags,
// and this package only maps the resulting index to the unified model.
//
// A local track's Ref is file:<library id>. The library id is a hash of the
// file location, so it survives rescans and restarts; the prefix keeps it
// out of NetEase's numeric namespace and out of the cache's legacy name.
package local

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

const displayName = "本地音乐"

const features = source.CapSearchTracks |
	source.CapSearchAlbums |
	source.CapSearchArtists |
	source.CapTrackDetail |
	source.CapStreamURL |
	source.CapLyrics |
	source.CapAlbum |
	source.CapArtist |
	source.CapArtistTracks |
	source.CapArtistAlbums |
	source.CapBrowse |
	source.CapLocalFiles

// Source implements source.MusicSource, source.BrowseService and
// source.StreamResolver over an existing library.Music. It reads the library
// on each call, so a scan by the app is visible without rebuilding the source.
type Source struct {
	music *library.Music
}

var (
	_ source.MusicSource    = (*Source)(nil)
	_ source.BrowseService  = (*Source)(nil)
	_ source.StreamResolver = (*Source)(nil)
)

// New wraps a library that has already been opened (and, in normal use,
// scanned). It does not scan by itself.
func New(music *library.Music) *Source { return &Source{music: music} }

func (s *Source) ID() source.SourceID { return source.SourceLocal }

func (s *Source) DisplayName() string { return displayName }

func capabilities() source.Capabilities {
	return source.Capabilities{Features: features, MaxPageSize: 1000}
}

func (s *Source) Capabilities() source.Capabilities { return capabilities() }

func (s *Source) tracks() []netease.Track {
	if s == nil || s.music == nil {
		return nil
	}
	return s.music.Tracks()
}

func (s *Source) track(id int64) (netease.Track, bool) {
	if s == nil || s.music == nil {
		return netease.Track{}, false
	}
	return s.music.Track(id)
}

func (s *Source) Search(ctx context.Context, req source.SearchRequest) (source.SearchResult, error) {
	const op = "Search"
	if err := ctx.Err(); err != nil {
		return source.SearchResult{}, canceledErr(op, err)
	}
	return s.search(req, op)
}

func (s *Source) SearchSuggest(context.Context, string) (source.SearchSuggestions, error) {
	return source.SearchSuggestions{}, unsupportedErr("SearchSuggest", "local search suggestions")
}

func (s *Source) GetTrack(ctx context.Context, ref source.Ref) (*source.Track, error) {
	const op = "GetTrack"
	if err := ctx.Err(); err != nil {
		return nil, canceledErr(op, err)
	}
	id, err := trackID(ref, op)
	if err != nil {
		return nil, err
	}
	t, ok := s.track(id)
	if !ok {
		return nil, notFoundErr(op, "local track "+ref.ID+" is not in the library")
	}
	out := mapTrack(t)
	return &out, nil
}

func (s *Source) GetTracks(ctx context.Context, refs []source.Ref) ([]source.Track, error) {
	const op = "GetTracks"
	if err := ctx.Err(); err != nil {
		return nil, canceledErr(op, err)
	}
	if len(refs) == 0 {
		return nil, nil
	}
	out := make([]source.Track, 0, len(refs))
	for _, ref := range refs {
		id, err := trackID(ref, op)
		if err != nil {
			return nil, err
		}
		if t, ok := s.track(id); ok {
			out = append(out, mapTrack(t))
		}
	}
	return out, nil
}

func (s *Source) GetStreamURL(ctx context.Context, req source.StreamRequest) (*source.StreamInfo, error) {
	const op = "GetStreamURL"
	if err := ctx.Err(); err != nil {
		return nil, canceledErr(op, err)
	}
	id, err := trackID(req.Track, op)
	if err != nil {
		return nil, err
	}
	if _, ok := s.track(id); !ok {
		return nil, notFoundErr(op, "local track "+req.Track.ID+" is not in the library")
	}
	if s == nil || s.music == nil {
		return nil, sourceErr(op, source.CodeInternal, false, errors.New("local source has no library"))
	}
	f, _, err := s.music.Open(ctx, id)
	if err != nil {
		return nil, openErr(op, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, openErr(op, err)
	}
	if !st.Mode().IsRegular() {
		return nil, sourceErr(op, source.CodeUnavailable, false, errors.New("local track is not a regular file"))
	}
	path := f.Name()
	format := formatForPath(path)
	quality := source.QualityUnknown
	if format == source.FormatFLAC {
		quality = source.QualityLossless
	}
	return &source.StreamInfo{
		Track:     trackRef(id),
		Source:    source.SourceLocal,
		Delivery:  source.DeliveryLocalFile,
		LocalPath: path,
		Format:    format,
		Quality:   quality,
		Size:      st.Size(),
		Seekable:  true,
	}, nil
}

func (s *Source) GetLyric(ctx context.Context, ref source.Ref) (*source.Lyric, error) {
	const op = "GetLyric"
	if err := ctx.Err(); err != nil {
		return nil, canceledErr(op, err)
	}
	id, err := trackID(ref, op)
	if err != nil {
		return nil, err
	}
	if _, ok := s.track(id); !ok {
		return nil, notFoundErr(op, "local track "+ref.ID+" is not in the library")
	}
	if s == nil || s.music == nil {
		return nil, sourceErr(op, source.CodeInternal, false, errors.New("local source has no library"))
	}
	lines := s.music.Lyrics(ctx, id)
	if err := ctx.Err(); err != nil {
		return nil, canceledErr(op, err)
	}
	out := &source.Lyric{Source: source.SourceLocal, Track: trackRef(id), Lines: make([]source.LyricLine, 0, len(lines))}
	for _, line := range lines {
		out.Lines = append(out.Lines, source.LyricLine{Start: line.At, End: line.End, Text: line.Text, Translation: line.Translation})
		if line.Translation != "" {
			out.HasTranslation = true
		}
	}
	return out, nil
}

func (s *Source) GetAlbum(ctx context.Context, ref source.Ref, page source.PageRequest) (*source.AlbumDetail, error) {
	const op = "GetAlbum"
	if err := ctx.Err(); err != nil {
		return nil, canceledErr(op, err)
	}
	ref, err := checkRefSource(ref, op)
	if err != nil {
		return nil, err
	}
	g, ok := findAlbum(albumsFrom(s.tracks()), ref)
	if !ok {
		return nil, notFoundErr(op, "local album "+ref.ID+" is not in the library")
	}
	items, info := pageItems(g.Tracks, page)
	return &source.AlbumDetail{Album: g.Album, Tracks: source.TrackPage{Items: mapTracks(items), Page: info}}, nil
}

func (s *Source) GetArtist(ctx context.Context, ref source.Ref) (*source.ArtistDetail, error) {
	const op = "GetArtist"
	if err := ctx.Err(); err != nil {
		return nil, canceledErr(op, err)
	}
	ref, err := checkRefSource(ref, op)
	if err != nil {
		return nil, err
	}
	g, ok := findArtist(artistsFrom(s.tracks()), ref)
	if !ok {
		return nil, notFoundErr(op, "local artist "+ref.ID+" is not in the library")
	}
	top := g.Tracks
	if len(top) > 10 {
		top = top[:10]
	}
	return &source.ArtistDetail{Artist: g.Artist, TopTracks: mapTracks(top)}, nil
}

func (s *Source) GetArtistTracks(ctx context.Context, req source.ArtistTracksRequest) (source.TrackPage, error) {
	const op = "GetArtistTracks"
	if err := ctx.Err(); err != nil {
		return source.TrackPage{}, canceledErr(op, err)
	}
	artist, err := checkRefSource(req.Artist, op)
	if err != nil {
		return source.TrackPage{}, err
	}
	g, ok := findArtist(artistsFrom(s.tracks()), artist)
	if !ok {
		return source.TrackPage{}, notFoundErr(op, "local artist "+artist.ID+" is not in the library")
	}
	items, info := pageItems(g.Tracks, req.Page)
	return source.TrackPage{Items: mapTracks(items), Page: info}, nil
}

func (s *Source) GetArtistAlbums(ctx context.Context, req source.ArtistAlbumsRequest) (source.AlbumPage, error) {
	const op = "GetArtistAlbums"
	if err := ctx.Err(); err != nil {
		return source.AlbumPage{}, canceledErr(op, err)
	}
	artist, err := checkRefSource(req.Artist, op)
	if err != nil {
		return source.AlbumPage{}, err
	}
	g, ok := findArtist(artistsFrom(s.tracks()), artist)
	if !ok {
		return source.AlbumPage{}, notFoundErr(op, "local artist "+artist.ID+" is not in the library")
	}
	albums := make([]source.Album, 0)
	for _, group := range albumsFrom(g.Tracks) {
		albums = append(albums, group.Album)
	}
	items, info := pageItems(albums, req.Page)
	return source.AlbumPage{Items: items, Page: info}, nil
}

func (s *Source) GetArtistEvents(context.Context, source.ArtistEventsRequest) (source.EventPage, error) {
	return source.EventPage{}, unsupportedErr("GetArtistEvents", "local artist events")
}

func (s *Source) GetPlaylist(context.Context, source.Ref, source.PageRequest) (*source.PlaylistDetail, error) {
	return nil, unsupportedErr("GetPlaylist", "local playlists")
}

func (s *Source) GetCharts(context.Context) ([]source.Chart, error) {
	return nil, unsupportedErr("GetCharts", "local charts")
}

func (s *Source) GetRecommend(context.Context, source.RecommendRequest) (*source.Recommendation, error) {
	return nil, unsupportedErr("GetRecommend", "local recommendations")
}

func (s *Source) Auth() source.AuthService          { return nil }
func (s *Source) Library() source.LibraryService    { return nil }
func (s *Source) Podcasts() source.PodcastService   { return nil }
func (s *Source) Comments() source.CommentService   { return nil }
func (s *Source) Radio() source.RadioService        { return nil }
func (s *Source) Videos() source.MVService          { return nil }
func (s *Source) Reporter() source.PlaybackReporter { return nil }

func formatForPath(path string) source.AudioFormat {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		return source.FormatMP3
	case ".flac":
		return source.FormatFLAC
	case ".m4a":
		return source.FormatM4A
	}
	return ""
}
