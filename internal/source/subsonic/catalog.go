package subsonic

import (
	"context"
	"strconv"
	"strings"
	"time"

	s "milkfrog-music/internal/source"
)

type item struct {
	ID, Name, Title, Artist, ArtistID, Album, AlbumID, CoverArt, Owner, Comment, Suffix, Starred string
	Track, DiscNumber, SongCount, AlbumCount, BitRate, Year                                      int
	Duration                                                                                     float64
	Size                                                                                         int64
	Readonly, Public                                                                             bool
	Artists, Song, Entry                                                                         []item
}
type group struct{ Album, Artist, Song, Playlist []item }
type artistInfo struct {
	ID, Name, CoverArt, Starred string
	AlbumCount                  int
	Album                       []item
}

func (c *Client) artist(x item) s.Artist {
	return s.Artist{Ref: c.ref(x.ID), Name: x.Name, AvatarURL: c.cover(x.CoverArt), AlbumCount: x.AlbumCount, Followed: x.Starred != ""}
}

func (c *Client) artists(x item) []s.Artist {
	var a []s.Artist
	for _, v := range x.Artists {
		a = append(a, c.artist(v))
	}
	if len(a) == 0 && x.Artist != "" {
		a = append(a, c.artist(item{ID: x.ArtistID, Name: x.Artist}))
	}
	return a
}

func (c *Client) album(x item) s.Album {
	a := s.Album{Ref: c.ref(x.ID), Title: x.Name, Artists: c.artists(x), CoverURL: c.cover(x.CoverArt), TrackCount: x.SongCount}
	if x.Year > 0 {
		a.ReleasedAt = time.Date(x.Year, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return a
}

func (c *Client) track(x item) s.Track {
	a := c.album(item{ID: x.AlbumID, Name: x.Album, CoverArt: x.CoverArt, Artist: x.Artist, ArtistID: x.ArtistID})
	return s.Track{Ref: c.ref(x.ID), Title: x.Title, Artists: c.artists(x), Album: &a, Kind: s.TrackMusic, CoverURL: a.CoverURL, TrackNumber: x.Track, DiscNumber: x.DiscNumber, Duration: time.Duration(x.Duration * float64(time.Second)), Availability: s.Availability{Playable: true}}
}

func (c *Client) tracks(xs []item) []s.Track {
	out := make([]s.Track, 0, len(xs))
	for _, x := range xs {
		if x.ID != "" {
			out = append(out, c.track(x))
		}
	}
	return out
}

func (c *Client) playlist(x item) s.Playlist {
	return s.Playlist{Ref: c.ref(x.ID), Title: x.Name, Description: x.Comment, Owner: s.User{Name: x.Owner}, CoverURL: c.cover(x.CoverArt), TrackCount: x.SongCount, IsPrivate: !x.Public, IsSubscribed: x.Readonly || x.Owner != "" && x.Owner != c.cfg.Username}
}

func page(p s.PageRequest) (int, int) {
	n := p.Limit
	if n <= 0 {
		n = 50
	}
	return max(0, p.Offset), min(n, 500)
}

func portion[T any](items []T, p s.PageRequest) ([]T, s.PageInfo) {
	off, n := page(p)
	end := min(len(items), off+n)
	return items[min(off, end):end], s.PageInfo{Offset: off, Limit: n, Total: len(items), HasMore: end < len(items)}
}

func (c *Client) results(g group) s.SearchResult {
	out := s.SearchResult{Source: c.ID(), Tracks: c.tracks(g.Song)}
	for _, x := range g.Album {
		out.Albums = append(out.Albums, c.album(x))
	}
	for _, x := range g.Artist {
		out.Artists = append(out.Artists, c.artist(x))
	}
	for _, x := range g.Playlist {
		out.Playlists = append(out.Playlists, c.playlist(x))
	}
	return out
}

func (c *Client) Search(ctx context.Context, r s.SearchRequest) (s.SearchResult, error) {
	off, n := page(r.Page)
	var out s.SearchResult
	if r.Kind == s.SearchPlaylists {
		d, e := c.call(ctx, "getPlaylists", nil)
		if e != nil {
			return out, e
		}
		var rows []item
		for _, x := range d.Playlists.Playlist {
			if strings.Contains(strings.ToLower(x.Name), strings.ToLower(r.Query)) {
				rows = append(rows, x)
			}
		}
		items, pi := portion(rows, r.Page)
		out = c.results(group{Playlist: items})
		out.Page = pi
		out.Total = pi.Total
	} else {
		q := params{"query": {r.Query}}
		for kind, prefix := range map[s.SearchKind]string{s.SearchTracks: "song", s.SearchAlbums: "album", s.SearchArtists: "artist"} {
			count := 0
			if r.Kind == "" || r.Kind == s.SearchAll || kind == r.Kind {
				count = n + 1
			}
			q.Set(prefix+"Count", strconv.Itoa(count))
			q.Set(prefix+"Offset", strconv.Itoa(off))
		}
		d, e := c.call(ctx, "search3", q)
		if e != nil {
			return out, e
		}
		g := d.SearchResult3
		m := max(len(g.Song), len(g.Artist), len(g.Album))
		g.Song = g.Song[:min(n, len(g.Song))]
		g.Artist = g.Artist[:min(n, len(g.Artist))]
		g.Album = g.Album[:min(n, len(g.Album))]
		out = c.results(g)
		out.Total = off + m
		out.Page = s.PageInfo{Limit: n, Offset: off, HasMore: m > n, Total: out.Total}
	}
	out.Query = r.Query
	out.Kind = r.Kind
	return out, nil
}

func (c *Client) SearchSuggest(ctx context.Context, q string) (s.SearchSuggestions, error) {
	v, e := c.Search(ctx, s.SearchRequest{Query: q, Kind: s.SearchAll, Page: s.PageRequest{Limit: 5}})
	return s.SearchSuggestions{Tracks: v.Tracks, Albums: v.Albums, Artists: v.Artists, Order: []s.SearchKind{s.SearchTracks, s.SearchArtists, s.SearchAlbums}}, e
}

func (c *Client) byID(ctx context.Context, op string, r s.Ref) (response, error) {
	if !c.valid(r) {
		return response{}, c.invalid()
	}
	return c.call(ctx, op, params{"id": {r.ID}})
}

func (c *Client) GetTrack(ctx context.Context, r s.Ref) (*s.Track, error) {
	d, e := c.byID(ctx, "getSong", r)
	if e != nil {
		return nil, e
	}
	if d.Song.ID != r.ID {
		return nil, c.invalid()
	}
	v := c.track(d.Song)
	return &v, nil
}

func (c *Client) GetTracks(ctx context.Context, rs []s.Ref) ([]s.Track, error) {
	var tracks []s.Track
	for _, r := range rs {
		t, e := c.GetTrack(ctx, r)
		if e != nil {
			return nil, e
		}
		tracks = append(tracks, *t)
	}
	return tracks, nil
}

func (c *Client) GetAlbum(ctx context.Context, r s.Ref, p s.PageRequest) (*s.AlbumDetail, error) {
	d, e := c.byID(ctx, "getAlbum", r)
	if e != nil {
		return nil, e
	}
	xs, pi := portion(d.Album.Song, p)
	if p.Limit == 0 && p.Offset == 0 {
		xs = d.Album.Song
		pi.Limit = len(xs)
		pi.HasMore = false
	}
	return &s.AlbumDetail{Album: c.album(d.Album), Tracks: s.TrackPage{Items: c.tracks(xs), Page: pi}}, nil
}

func (c *Client) GetArtist(ctx context.Context, r s.Ref) (*s.ArtistDetail, error) {
	d, e := c.byID(ctx, "getArtist", r)
	if e != nil {
		return nil, e
	}
	a := d.Artist
	out := &s.ArtistDetail{Artist: c.artist(item{ID: a.ID, Name: a.Name, Starred: a.Starred, CoverArt: a.CoverArt, AlbumCount: len(a.Album)})}
	q := params{"artist": {a.Name}, "count": {"50"}}
	if c.cfg.Extensions["topSongsByArtistId"] > 0 {
		q.Set("id", r.ID)
	}
	if v, err := c.call(ctx, "getTopSongs", q); err == nil {
		out.TopTracks = c.tracks(v.TopSongs.Song)
	}
	if len(out.TopTracks) == 0 && len(a.Album) > 0 {
		if v, err := c.GetAlbum(ctx, c.ref(a.Album[0].ID), s.PageRequest{}); err == nil {
			out.TopTracks = v.Tracks.Items
		}
	}
	return out, nil
}

func (c *Client) GetArtistTracks(ctx context.Context, r s.ArtistTracksRequest) (s.TrackPage, error) {
	v, e := c.GetArtist(ctx, r.Artist)
	if e != nil {
		return s.TrackPage{}, e
	}
	items, pi := portion(v.TopTracks, r.Page)
	return s.TrackPage{Items: items, Page: pi}, nil
}

func (c *Client) GetArtistAlbums(ctx context.Context, r s.ArtistAlbumsRequest) (s.AlbumPage, error) {
	d, e := c.byID(ctx, "getArtist", r.Artist)
	xs, pi := portion(d.Artist.Album, r.Page)
	return s.AlbumPage{Items: c.results(group{Album: xs}).Albums, Page: pi}, e
}

func (c *Client) GetPlaylist(ctx context.Context, r s.Ref, p s.PageRequest) (*s.PlaylistDetail, error) {
	d, e := c.byID(ctx, "getPlaylist", r)
	if e != nil {
		return nil, e
	}
	x := d.Playlist
	xs, pi := portion(x.Entry, p)
	// The playlist endpoint returns one indivisible snapshot, including duplicates.
	if p.Limit == 0 && p.Offset == 0 {
		xs = x.Entry
		pi.HasMore = false
		pi.Limit = len(xs)
	}
	v := &s.PlaylistDetail{Playlist: c.playlist(x), Tracks: s.TrackPage{Items: c.tracks(xs), Page: pi}}
	for _, tr := range x.Entry {
		v.TrackRefs = append(v.TrackRefs, c.ref(tr.ID))
	}
	return v, nil
}

func (c *Client) List(ctx context.Context, kind string, p s.PageRequest) (s.SearchResult, error) {
	off, n := page(p)
	var g group
	var pi s.PageInfo
	var e error
	switch kind {
	case "artists":
		d, err := c.call(ctx, "getArtists", nil)
		if err != nil {
			return s.SearchResult{}, err
		}
		for _, idx := range d.Artists.Index {
			g.Artist = append(g.Artist, idx.Artist...)
		}
		g.Artist, pi = portion(g.Artist, p)
	case "starred":
		d, err := c.call(ctx, "getStarred2", nil)
		g = d.Starred2
		e = err
	case "random":
		d, err := c.call(ctx, "getRandomSongs", params{"size": {strconv.Itoa(n)}})
		g = d.RandomSongs
		e = err
	default:
		d, err := c.call(ctx, "getAlbumList2", params{"type": {kind}, "size": {strconv.Itoa(n)}, "offset": {strconv.Itoa(off)}})
		g = d.AlbumList2
		e = err
		pi = s.PageInfo{Offset: off, Limit: n, HasMore: len(g.Album) == n, Total: -1}
	}
	out := c.results(g)
	out.Page = pi
	return out, e
}

func (c *Client) GetRecommend(ctx context.Context, r s.RecommendRequest) (*s.Recommendation, error) {
	v := &s.Recommendation{}
	p := s.PageRequest{Limit: max(8, r.Count)}
	for _, kind := range []string{"newest", "frequent", "random"} {
		res, e := c.List(ctx, kind, p)
		if e != nil {
			if kind == "newest" {
				return nil, e
			}
			continue
		}
		v.Sections = append(v.Sections, s.FeedSection{ID: kind, Albums: res.Albums, Tracks: res.Tracks})
		v.Tracks = append(v.Tracks, res.Tracks...)
	}
	made, other, _ := c.Playlists(ctx)
	v.Playlists = append(made, other...)
	return v, nil
}

func (c *Client) BrowseRoots(ctx context.Context, parent *s.Ref) ([]s.Collection, error) {
	if parent != nil {
		return nil, nil
	}
	d, e := c.call(ctx, "getGenres", nil)
	var out []s.Collection
	for _, x := range d.Genres.Genre {
		out = append(out, s.Collection{Ref: c.ref(x.Value), Title: x.Value, Kind: s.CollectionLibrary})
	}
	return out, e
}

func (c *Client) Browse(ctx context.Context, r s.BrowseRequest) (s.TrackPage, error) {
	if !c.valid(r.Collection) {
		return s.TrackPage{}, c.invalid()
	}
	off, n := page(r.Page)
	d, e := c.call(ctx, "getSongsByGenre", params{"genre": {r.Collection.ID}, "count": {strconv.Itoa(n)}, "offset": {strconv.Itoa(off)}})
	rows := c.tracks(d.SongsByGenre.Song)
	return s.TrackPage{Items: rows, Page: s.PageInfo{Offset: off, Limit: n, HasMore: len(rows) == n, Total: -1}}, e
}

func (c *Client) GetArtistEvents(context.Context, s.ArtistEventsRequest) (s.EventPage, error) {
	return s.EventPage{}, c.unsupported()
}

func (c *Client) GetCharts(context.Context) ([]s.Chart, error) { return nil, c.unsupported() }
func (c *Client) Podcasts() s.PodcastService                   { return nil }
func (c *Client) Comments() s.CommentService                   { return nil }
func (c *Client) Radio() s.RadioService                        { return nil }
func (c *Client) Videos() s.MVService                          { return nil }
