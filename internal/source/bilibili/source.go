package bilibili

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"milkfrog-music/internal/source"
)

type Factory struct{}
type Music struct{}

var _ source.SourceFactory = Factory{}
var _ source.MusicSource = (*Music)(nil)

func (Factory) Info() source.SourceInfo {
	return source.SourceInfo{ID: source.SourceBilibili, DisplayName: "哔哩哔哩", BuiltIn: true, Capabilities: capabilities()}
}
func (Factory) Open(ctx context.Context, _ source.SourceConfig) (source.MusicSource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Music{}, nil
}
func capabilities() source.Capabilities {
	return source.Capabilities{Features: source.CapSearchTracks | source.CapTrackDetail | source.CapStreamURL | source.CapRecommend | source.CapLikeTrack | source.CapLoginQRCode, AuthMethods: []source.AuthMethod{source.AuthQRCode}, MaxPageSize: 50}
}
func (*Music) ID() source.SourceID               { return source.SourceBilibili }
func (*Music) DisplayName() string               { return "哔哩哔哩" }
func (*Music) Capabilities() source.Capabilities { return capabilities() }
func (*Music) Auth() source.AuthService          { return Default }
func (*Music) Library() source.LibraryService    { return nil }
func (*Music) Podcasts() source.PodcastService   { return nil }
func (*Music) Comments() source.CommentService   { return nil }
func (*Music) Radio() source.RadioService        { return nil }
func (*Music) Videos() source.MVService          { return nil }
func (*Music) Reporter() source.PlaybackReporter { return nil }
func unsupported(op string) error {
	return &source.SourceError{Source: source.SourceBilibili, Op: op, Code: source.CodeUnsupported}
}
func (*Music) Search(ctx context.Context, req source.SearchRequest) (source.SearchResult, error) {
	if req.Kind != "" && req.Kind != source.SearchAll && req.Kind != source.SearchTracks {
		return source.SearchResult{}, unsupported("Search")
	}
	rows, err := Default.Search(ctx, strings.TrimSpace(req.Query))
	if err != nil {
		return source.SearchResult{}, err
	}
	limit, offset := req.Page.Limit, req.Page.Offset
	if limit <= 0 {
		limit = 20
	}
	offset = max(0, offset)
	out := source.SearchResult{Source: source.SourceBilibili, Query: req.Query, Kind: req.Kind, Total: len(rows)}
	if offset < len(rows) {
		rows = rows[offset:min(len(rows), offset+limit)]
	} else {
		rows = nil
	}
	for _, v := range rows {
		seconds := durationSeconds(v.Duration)
		d := time.Duration(seconds) * time.Second
		out.Tracks = append(out.Tracks, source.Track{Ref: source.Ref{Source: source.SourceBilibili, ID: v.BVID}, Kind: source.TrackMusic, Title: strings.TrimSpace(v.Title), Artists: []source.Artist{{Name: v.Author}}, Duration: d, CoverURL: v.Pic, WebURL: "https://www.bilibili.com/video/" + v.BVID, Availability: source.Availability{Playable: true}})
	}
	out.Page = source.PageInfo{Offset: offset, Limit: limit, Total: out.Total, HasMore: offset+len(out.Tracks) < out.Total}
	return out, nil
}
func (m *Music) SearchSuggest(ctx context.Context, q string) (source.SearchSuggestions, error) {
	r, err := m.Search(ctx, source.SearchRequest{Query: q, Kind: source.SearchTracks, Page: source.PageRequest{Limit: 5}})
	return source.SearchSuggestions{Tracks: r.Tracks}, err
}
func (*Music) GetTrack(ctx context.Context, ref source.Ref) (*source.Track, error) {
	if ref.Source != source.SourceBilibili || ref.ID == "" {
		return nil, errors.New("B站视频标识无效")
	}
	bv, _, _ := strings.Cut(ref.ID, ":")
	v, err := Default.Video(ctx, bv)
	if err != nil {
		return nil, err
	}
	d := time.Duration(durationSeconds(v.Duration)) * time.Second
	return &source.Track{Ref: ref, Kind: source.TrackMusic, Title: v.Title, Artists: []source.Artist{{Name: v.Author}}, Duration: d, CoverURL: v.Pic, WebURL: "https://www.bilibili.com/video/" + ref.ID, Availability: source.Availability{Playable: true}}, nil
}
func (m *Music) GetTracks(ctx context.Context, refs []source.Ref) ([]source.Track, error) {
	out := make([]source.Track, 0, len(refs))
	for _, r := range refs {
		t, e := m.GetTrack(ctx, r)
		if e != nil {
			return nil, e
		}
		out = append(out, *t)
	}
	return out, nil
}
func (*Music) GetStreamURL(ctx context.Context, req source.StreamRequest) (*source.StreamInfo, error) {
	if req.Track.Source != source.SourceBilibili {
		return nil, errors.New("B站曲目标识无效")
	}
	bv, cid, _ := strings.Cut(req.Track.ID, ":")
	parts, err := Default.Parts(ctx, bv)
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		if cid == "" || strconv.FormatInt(p.CID, 10) == cid {
			path, size, br, e := Default.Audio(ctx, bv, p, "", nil, nil)
			if e != nil {
				return nil, e
			}
			return &source.StreamInfo{Source: source.SourceBilibili, Track: req.Track, LocalPath: path, Size: size, Bitrate: br, Format: source.FormatM4A, Delivery: source.DeliveryLocalFile, Quality: source.QualityHigh}, nil
		}
	}
	return nil, ErrUnavailable
}
func (*Music) GetLyric(context.Context, source.Ref) (*source.Lyric, error) {
	return nil, unsupported("GetLyric")
}
func (*Music) GetAlbum(context.Context, source.Ref, source.PageRequest) (*source.AlbumDetail, error) {
	return nil, unsupported("GetAlbum")
}
func (*Music) GetArtist(context.Context, source.Ref) (*source.ArtistDetail, error) {
	return nil, unsupported("GetArtist")
}
func (*Music) GetArtistTracks(context.Context, source.ArtistTracksRequest) (source.TrackPage, error) {
	return source.TrackPage{}, unsupported("GetArtistTracks")
}
func (*Music) GetArtistAlbums(context.Context, source.ArtistAlbumsRequest) (source.AlbumPage, error) {
	return source.AlbumPage{}, unsupported("GetArtistAlbums")
}
func (*Music) GetArtistEvents(context.Context, source.ArtistEventsRequest) (source.EventPage, error) {
	return source.EventPage{}, unsupported("GetArtistEvents")
}
func (*Music) GetPlaylist(context.Context, source.Ref, source.PageRequest) (*source.PlaylistDetail, error) {
	return nil, unsupported("GetPlaylist")
}
func (*Music) GetCharts(context.Context) ([]source.Chart, error) {
	return nil, unsupported("GetCharts")
}
func (*Music) GetRecommend(ctx context.Context, req source.RecommendRequest) (*source.Recommendation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &source.Recommendation{Kind: req.Kind}, nil
}

func durationSeconds(s string) int {
	n := 0
	for _, part := range strings.Split(s, ":") {
		v, e := strconv.Atoi(part)
		if e != nil || v < 0 {
			return 0
		}
		n = n*60 + v
	}
	return n
}
