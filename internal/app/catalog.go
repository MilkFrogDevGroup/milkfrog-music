package app

import (
	"context"
	"log"
	"strconv"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// Catalog is the app's read-only view of the active music source. Pages ask it
// for catalogue data; it owns the conversion between a source.Ref and whatever
// the source's API takes.
//
// The models it returns are the app's compatibility models for now. They are
// still the NetEase shapes because the player and the un-migrated pages share
// them; a later step can replace the aliases with source models without the
// pages naming the NetEase package.
type Catalog interface {
	Search(ctx context.Context, query string, kind source.SearchKind, limit, offset int) (catalogSearchResult, error)
	SearchSuggest(ctx context.Context, query string) (catalogSuggestions, error)

	FeaturedPlaylists(ctx context.Context, limit int) ([]catalogPlaylist, error)
	Charts(ctx context.Context) ([]catalogPlaylist, error)
	DailySongs(ctx context.Context) ([]catalogTrack, error)
	RecommendedPlaylists(ctx context.Context) ([]catalogPlaylist, error)

	Playlist(ctx context.Context, ref source.Ref) (*catalogPlaylist, error)
	Album(ctx context.Context, ref source.Ref) (*catalogAlbumProfile, error)
	Artist(ctx context.Context, ref source.Ref) (*catalogArtistProfile, error)
	ArtistLatestSongs(ctx context.Context, ref source.Ref, limit int) ([]catalogTrack, error)
	ArtistAlbums(ctx context.Context, ref source.Ref, limit, offset int) ([]catalogAlbumProfile, bool, error)
	ArtistEvents(ctx context.Context, account source.Ref, limit int, before int64) ([]catalogEvent, int64, bool, error)
}

// These names keep the pages off the NetEase package. They alias its models
// only while the rest of the app still stores them.
type (
	catalogTrack         = netease.Track
	catalogArtist        = netease.Artist
	catalogAlbum         = netease.Album
	catalogAlbumProfile  = netease.AlbumProfile
	catalogArtistProfile = netease.ArtistProfile
	catalogPlaylist      = netease.Playlist
	catalogUser          = netease.User
	catalogPodcast       = netease.Podcast
	catalogEvent         = netease.Event
	catalogSearchResult  = netease.SearchResult
	catalogSuggestions   = netease.Suggestions
	catalogSearchType    = netease.SearchType
)

const (
	catalogSearchSongs     = netease.SearchSongs
	catalogSearchAlbums    = netease.SearchAlbums
	catalogSearchArtists   = netease.SearchArtists
	catalogSearchPlaylists = netease.SearchPlaylists
	catalogSearchUsers     = netease.SearchUsers
	catalogSearchPodcasts  = netease.SearchPodcasts
)

// catalogSource is the source this v0 facade talks to. Replacing the facade
// implementation, or pointing it at a registry, is the only change a new
// source needs here.
var catalogSource = source.SourceNetEase

// catalogService is the facade the pages use. Tests and a future runtime
// wiring can replace it.
var catalogService Catalog = neteaseCatalog{}

// The NetEase functions behind the facade. Tests replace these, as they did
// when the pages called them directly.
var (
	searchResults        = netease.SearchPage
	searchSuggest        = netease.SearchSuggest
	featuredPlaylists    = netease.FeaturedPlaylists
	charts               = netease.Charts
	dailySongs           = netease.DailySongs
	recommendedPlaylists = netease.RecommendedPlaylists
	playlistDetail       = netease.PlaylistDetail
	albumDetail          = netease.AlbumDetail
	artistDetail         = netease.ArtistDetail
	artistLatestSongs    = netease.ArtistLatestSongs
	albumsBy             = netease.ArtistAlbums
	accountEvents        = netease.Events
)

// neteaseCatalog forwards the facade to the existing NetEase functions. It is
// the current active source, hard-coded until the registry is wired.
type neteaseCatalog struct {
	source source.SourceID
}

func (c neteaseCatalog) active() source.SourceID {
	if c.source != "" {
		return c.source
	}
	return catalogSource
}

func (c neteaseCatalog) supports(ref source.Ref) bool {
	return ref.Source == "" || ref.Source == c.active()
}

// id converts a source.Ref to the numeric id the NetEase API uses. A source
// this facade cannot serve yields no data and a log line, as the app keeps
// its current empty state instead of inventing a new one.
func (c neteaseCatalog) id(op string, ref source.Ref) (int64, bool) {
	if !c.supports(ref) {
		log.Printf("catalog: %s: source %q is not supported by %q", op, ref.Source, c.active())
		return 0, false
	}
	id, err := strconv.ParseInt(ref.ID, 10, 64)
	if err != nil {
		log.Printf("catalog: %s: bad id %q: %v", op, ref.ID, err)
		return 0, false
	}
	return id, true
}

func (c neteaseCatalog) Search(_ context.Context, query string, kind source.SearchKind, limit, offset int) (catalogSearchResult, error) {
	typ, ok := neteaseSearchType(kind)
	if !ok {
		log.Printf("catalog: Search: kind %q is not supported by %q", kind, c.active())
		return catalogSearchResult{}, nil
	}
	return searchResults(query, typ, limit, offset)
}

func (c neteaseCatalog) SearchSuggest(_ context.Context, query string) (catalogSuggestions, error) {
	return searchSuggest(query)
}

func (c neteaseCatalog) FeaturedPlaylists(_ context.Context, limit int) ([]catalogPlaylist, error) {
	return featuredPlaylists(limit)
}

func (c neteaseCatalog) Charts(_ context.Context) ([]catalogPlaylist, error) {
	return charts()
}

func (c neteaseCatalog) DailySongs(_ context.Context) ([]catalogTrack, error) {
	return dailySongs()
}

func (c neteaseCatalog) RecommendedPlaylists(_ context.Context) ([]catalogPlaylist, error) {
	return recommendedPlaylists()
}

func (c neteaseCatalog) Playlist(_ context.Context, ref source.Ref) (*catalogPlaylist, error) {
	id, ok := c.id("Playlist", ref)
	if !ok {
		return &catalogPlaylist{}, nil
	}
	return playlistDetail(id)
}

func (c neteaseCatalog) Album(_ context.Context, ref source.Ref) (*catalogAlbumProfile, error) {
	id, ok := c.id("Album", ref)
	if !ok {
		return &catalogAlbumProfile{}, nil
	}
	return albumDetail(id)
}

func (c neteaseCatalog) Artist(_ context.Context, ref source.Ref) (*catalogArtistProfile, error) {
	id, ok := c.id("Artist", ref)
	if !ok {
		return &catalogArtistProfile{}, nil
	}
	return artistDetail(id)
}

func (c neteaseCatalog) ArtistLatestSongs(_ context.Context, ref source.Ref, limit int) ([]catalogTrack, error) {
	id, ok := c.id("ArtistLatestSongs", ref)
	if !ok {
		return nil, nil
	}
	return artistLatestSongs(id, limit)
}

func (c neteaseCatalog) ArtistAlbums(_ context.Context, ref source.Ref, limit, offset int) ([]catalogAlbumProfile, bool, error) {
	id, ok := c.id("ArtistAlbums", ref)
	if !ok {
		return nil, false, nil
	}
	return albumsBy(id, limit, offset)
}

func (c neteaseCatalog) ArtistEvents(_ context.Context, account source.Ref, limit int, before int64) ([]catalogEvent, int64, bool, error) {
	id, ok := c.id("ArtistEvents", account)
	if !ok {
		return nil, 0, false, nil
	}
	return accountEvents(id, limit, before)
}

// catalogRef names a track, album, artist, playlist or account of the active
// source by its source-local id.
func catalogRef(id int64) source.Ref {
	return source.Ref{Source: catalogSource, ID: strconv.FormatInt(id, 10)}
}

// sourceSearchKind names a NetEase search tab in the source engine's terms.
func sourceSearchKind(kind catalogSearchType) source.SearchKind {
	switch kind {
	case catalogSearchSongs:
		return source.SearchTracks
	case catalogSearchAlbums:
		return source.SearchAlbums
	case catalogSearchArtists:
		return source.SearchArtists
	case catalogSearchPlaylists:
		return source.SearchPlaylists
	case catalogSearchUsers:
		return source.SearchUsers
	case catalogSearchPodcasts:
		return source.SearchPodcasts
	default:
		return source.SearchAll
	}
}

// neteaseSearchType is the inverse of sourceSearchKind.
func neteaseSearchType(kind source.SearchKind) (catalogSearchType, bool) {
	switch kind {
	case source.SearchTracks:
		return catalogSearchSongs, true
	case source.SearchAlbums:
		return catalogSearchAlbums, true
	case source.SearchArtists:
		return catalogSearchArtists, true
	case source.SearchPlaylists:
		return catalogSearchPlaylists, true
	case source.SearchUsers:
		return catalogSearchUsers, true
	case source.SearchPodcasts:
		return catalogSearchPodcasts, true
	default:
		return 0, false
	}
}
