package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo"

	"milkfrog-music/internal/source"
)

type Factory struct{}
type Source struct{ auth Auth }

func (Factory) Info() source.SourceInfo {
	return source.SourceInfo{ID: source.SourceQQMusic, DisplayName: "QQ 音乐", BuiltIn: true, Capabilities: capabilities()}
}
func (Factory) Open(ctx context.Context, _ source.SourceConfig) (source.MusicSource, error) {
	return &Source{}, ctx.Err()
}
func (*Source) ID() source.SourceID { return source.SourceQQMusic }
func (*Source) DisplayName() string { return "QQ 音乐" }
func capabilities() source.Capabilities {
	return source.Capabilities{Features: source.CapArtist | source.CapArtistTracks | source.CapAlbum | source.CapCharts | source.CapSearchTracks | source.CapSearchArtists | source.CapSearchAlbums | source.CapSearchPlaylists | source.CapComments | source.CapLyrics | source.CapWordLyrics | source.CapLyricsTranslation | source.CapSearchSuggest | source.CapTrackDetail | source.CapStreamURL | source.CapPlaylist | source.CapRecommend | source.CapDailyRecommend | source.CapLoginQRCode, Qualities: []source.Quality{source.QualityLow, source.QualityHigh, source.QualityLossless}, AuthMethods: []source.AuthMethod{source.AuthQRCode}, MaxPageSize: 100}
}
func (*Source) Capabilities() source.Capabilities { return capabilities() }
func (s *Source) Auth() source.AuthService        { return &s.auth }
func unsupported(op string) error {
	return &source.SourceError{Source: source.SourceQQMusic, Op: op, Code: source.CodeUnsupported}
}
func savedSession() (*session, error) {
	b, err := qqSecrets.Get(sessionKey)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s session
	if json.Unmarshal(b, &s) != nil || s.ID == "" || s.Key == "" {
		return nil, errors.New("QQ 音乐会话无效，请重新登录")
	}
	return &s, nil
}
func (s *session) rpc(ctx context.Context, module, method string, params map[string]any, out any) error {
	comm := map[string]any{"ct": 24, "cv": 0, "format": "json"}
	if s != nil {
		comm["uin"] = s.ID.String()
		comm["authst"] = s.Key
		comm["tmeLoginType"] = s.Type
	}
	return requestWithSession(ctx, module, method, comm, params, out, s)
}
func ref(id string) source.Ref { return source.Ref{Source: source.SourceQQMusic, ID: id} }

type song struct {
	Type             *int `json:"type"`
	ID               int64
	MID, Title, Name string
	Interval         int
	Singer           []struct {
		MID, Name string
		ID        int64
	}
	Album struct {
		MID, Name string
		ID        int64
	}
	File struct {
		MediaMID  string `json:"media_mid"`
		Size96AAC int64  `json:"size_96aac"`
		Size128   int64  `json:"size_128mp3"`
		Size320   int64  `json:"size_320mp3"`
		SizeFLAC  int64  `json:"size_flac"`
	}
}

func (v song) track() source.Track {
	title := v.Title
	if title == "" {
		title = v.Name
	}
	album := source.Album{NumericID: v.Album.ID, Ref: ref(v.Album.MID), Title: v.Album.Name}
	if v.Album.MID != "" {
		album.CoverURL = "https://y.gtimg.cn/music/photo_new/T002R500x500M000" + v.Album.MID + ".jpg"
	}
	t := source.Track{Ref: ref(v.MID), NumericID: v.ID, Title: title, Kind: source.TrackMusic, Album: &album, Duration: time.Duration(v.Interval) * time.Second, CoverURL: album.CoverURL, Availability: source.Availability{Playable: true}}
	for _, a := range v.Singer {
		t.Artists = append(t.Artists, source.Artist{NumericID: a.ID, Ref: ref(a.MID), Name: a.Name})
	}
	return t
}
func tracks(rows []song) []source.Track {
	out := make([]source.Track, 0, len(rows))
	for _, v := range rows {
		if v.MID != "" && v.ID > 0 {
			out = append(out, v.track())
		}
	}
	return out
}
func pageLimit(n int) int {
	if n <= 0 {
		return 30
	}
	return min(n, 100)
}
func (*Source) Search(ctx context.Context, r source.SearchRequest) (source.SearchResult, error) {
	var out source.SearchResult
	kind := 0
	switch r.Kind {
	case "", source.SearchAll, source.SearchTracks:
	case source.SearchArtists:
		kind = 1
	case source.SearchAlbums:
		kind = 2
	case source.SearchPlaylists:
		kind = 3
	default:
		return out, unsupported("Search")
	}
	n := pageLimit(r.Page.Limit)
	off := max(0, r.Page.Offset)
	var data struct {
		Body struct {
			Song   struct{ List []song }
			Singer struct {
				List []struct {
					SingerID                         int64
					SingerMID, SingerName, SingerPic string
					SongNum, AlbumNum                int
				}
			}
			Album struct {
				List []struct {
					AlbumID, SingerID                                    int64
					AlbumMID, AlbumName, AlbumPic, SingerName, SingerMID string
					Count                                                int `json:"song_count"`
				}
			}
			Songlist struct {
				List []struct {
					DissID           json.Number
					DissName, ImgURL string
					Count            int `json:"song_count"`
					Creator          struct{ Name string }
				}
			}
		}
		Meta struct{ Sum int }
	}
	sess, err := savedSession()
	if err != nil {
		return out, err
	}
	err = sess.rpc(ctx, "music.search.SearchCgiService", "DoSearchForQQMusicDesktop", map[string]any{"query": r.Query, "search_type": kind, "page_num": off/n + 1, "num_per_page": n}, &data)
	if err != nil {
		return out, err
	}
	if kind == 0 && sess == nil && len(data.Body.Song.List) == 0 {
		return out, &source.SourceError{Source: source.SourceQQMusic, Op: "搜索", Code: source.CodeUnauthorized, Err: errors.New("游客搜索未返回歌曲，请登录 QQ 音乐后重试")}
	}
	out = source.SearchResult{Source: source.SourceQQMusic, Kind: r.Kind, Query: r.Query, Tracks: tracks(data.Body.Song.List), Total: data.Meta.Sum}
	for _, v := range data.Body.Singer.List {
		out.Artists = append(out.Artists, source.Artist{NumericID: v.SingerID, Ref: ref(v.SingerMID), Name: v.SingerName, AvatarURL: v.SingerPic, HeaderURL: "https://y.gtimg.cn/music/photo_new/T001R800x800M000" + v.SingerMID + ".jpg", TrackCount: v.SongNum, AlbumCount: v.AlbumNum})
	}
	for _, v := range data.Body.Album.List {
		out.Albums = append(out.Albums, source.Album{NumericID: v.AlbumID, Ref: ref(v.AlbumMID), Title: v.AlbumName, CoverURL: v.AlbumPic, TrackCount: v.Count, Artists: []source.Artist{{NumericID: v.SingerID, Ref: ref(v.SingerMID), Name: v.SingerName}}})
	}
	for _, v := range data.Body.Songlist.List {
		pl := source.Playlist{Ref: ref(v.DissID.String()), Title: v.DissName, CoverURL: v.ImgURL, TrackCount: v.Count}
		pl.Owner.Name = v.Creator.Name
		out.Playlists = append(out.Playlists, pl)
	}
	return out, nil
}
func (s *Source) SearchSuggest(ctx context.Context, q string) (source.SearchSuggestions, error) {
	r, e := s.Search(ctx, source.SearchRequest{Query: q, Kind: source.SearchTracks, Page: source.PageRequest{Limit: 5}})
	return source.SearchSuggestions{Tracks: r.Tracks}, e
}
func (s *session) detail(ctx context.Context, r source.Ref) (song, error) {
	var data struct {
		Track song `json:"track_info"`
	}
	if r.Source != source.SourceQQMusic || r.ID == "" {
		return song{}, errors.New("QQ 音乐曲目标识无效")
	}
	err := s.rpc(ctx, "music.pf_song_detail_svr", "get_song_detail_yqq", map[string]any{"song_mid": r.ID}, &data)
	if err == nil && (data.Track.MID != r.ID || data.Track.ID <= 0) {
		err = errors.New("QQ 音乐未返回该版本的曲目")
	}
	return data.Track, err
}
func (s *Source) GetTrack(ctx context.Context, r source.Ref) (*source.Track, error) {
	v, err := (*session)(nil).detail(ctx, r)
	if err != nil {
		return nil, err
	}
	t := v.track()
	return &t, nil
}
func (s *Source) GetTracks(ctx context.Context, refs []source.Ref) ([]source.Track, error) {
	var ts []source.Track
	for _, r := range refs {
		t, e := s.GetTrack(ctx, r)
		if e != nil {
			return nil, e
		}
		ts = append(ts, *t)
	}
	return ts, nil
}
func playlistID(r source.Ref) (int64, error) {
	id, e := strconv.ParseInt(r.ID, 10, 64)
	if e != nil || id <= 0 || r.Source != source.SourceQQMusic {
		return 0, fmt.Errorf("QQ 音乐歌单标识无效")
	}
	return id, nil
}

func (s *Source) GetArtistAlbums(ctx context.Context, req source.ArtistAlbumsRequest) (source.AlbumPage, error) {
	return source.AlbumPage{}, unsupported("GetArtistAlbums")
}

func (s *Source) GetArtistEvents(context.Context, source.ArtistEventsRequest) (source.EventPage, error) {
	return source.EventPage{}, unsupported("GetArtistEvents")
}

func (s *Source) Library() source.LibraryService    { return nil }
func (s *Source) Podcasts() source.PodcastService   { return nil }
func (s *Source) Comments() source.CommentService   { return s }
func (s *Source) Radio() source.RadioService        { return nil }
func (s *Source) Videos() source.MVService          { return nil }
func (s *Source) Reporter() source.PlaybackReporter { return nil }

// HasPlaybackSession checks the stored music credential without making a network request.
func HasPlaybackSession() bool { s, err := savedSession(); return err == nil && s != nil }
