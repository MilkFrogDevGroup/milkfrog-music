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

// catalogService is the facade the pages use. It reads the active source from
// the registry on every call; the NetEase path below stays byte-compatible
// with the old hard-coded implementation.
var catalogService Catalog = registryCatalog{}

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

// neteaseCatalog forwards the facade to the existing NetEase functions. The
// registry sends NetEase to this compatibility path because it preserves the
// exact requests, results and errors of the old facade until the models are
// migrated. It is the only caller of these NetEase functions through the
// facade.
type neteaseCatalog struct {
	source source.SourceID
}

func (c neteaseCatalog) active() source.SourceID {
	if c.source != "" {
		return c.source
	}
	return source.SourceNetEase
}

// id converts a source.Ref to the numeric id the NetEase API uses. A ref from
// another source, or an id that is not a decimal integer, is a contract error:
// callers already have load-failure states, and returning an error stops a bad
// ref from looking like an empty result.
func (c neteaseCatalog) id(op string, ref source.Ref) (int64, error) {
	id, err := catalogRefID(op, c.active(), ref)
	if err != nil {
		log.Printf("catalog: %s: %v", op, err)
		return 0, err
	}
	return id, nil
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
	id, err := c.id("Playlist", ref)
	if err != nil {
		return nil, err
	}
	return playlistDetail(id)
}

func (c neteaseCatalog) Album(_ context.Context, ref source.Ref) (*catalogAlbumProfile, error) {
	id, err := c.id("Album", ref)
	if err != nil {
		return nil, err
	}
	return albumDetail(id)
}

func (c neteaseCatalog) Artist(_ context.Context, ref source.Ref) (*catalogArtistProfile, error) {
	id, err := c.id("Artist", ref)
	if err != nil {
		return nil, err
	}
	return artistDetail(id)
}

func (c neteaseCatalog) ArtistLatestSongs(_ context.Context, ref source.Ref, limit int) ([]catalogTrack, error) {
	id, err := c.id("ArtistLatestSongs", ref)
	if err != nil {
		return nil, err
	}
	return artistLatestSongs(id, limit)
}

func (c neteaseCatalog) ArtistAlbums(_ context.Context, ref source.Ref, limit, offset int) ([]catalogAlbumProfile, bool, error) {
	id, err := c.id("ArtistAlbums", ref)
	if err != nil {
		return nil, false, err
	}
	return albumsBy(id, limit, offset)
}

func (c neteaseCatalog) ArtistEvents(_ context.Context, account source.Ref, limit int, before int64) ([]catalogEvent, int64, bool, error) {
	id, err := c.id("ArtistEvents", account)
	if err != nil {
		return nil, 0, false, err
	}
	return accountEvents(id, limit, before)
}

// catalogRef names a track, album, artist, playlist or account of the active
// source by its source-local id.
func catalogRef(id int64) source.Ref {
	if id >= 1<<61 {
		if r, ok := privateRefs.Load(id); ok {
			return r.(source.Ref)
		}
		return source.Ref{}
	}
	if id >= netease.QQTrackOffset {
		return source.Ref{Source: source.SourceQQMusic, ID: strconv.FormatInt(id-netease.QQTrackOffset, 10)}
	}
	return source.Ref{Source: catalogActiveSourceID(), ID: strconv.FormatInt(id, 10)}
}

// catalogActiveSourceID is the source new refs belong to. It follows the same
// registry the facade reads, so switching the active source also changes what
// the pages name.
func catalogActiveSourceID() source.SourceID {
	if c, ok := catalogService.(interface{ ActiveSourceID() source.SourceID }); ok {
		return c.ActiveSourceID()
	}
	return source.DefaultActiveSource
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

// catalogFor pins a request to its originating source through pagination and navigation.
func catalogFor(id source.SourceID) Catalog {
	if c, ok := catalogService.(registryCatalog); ok {
		c.selected = id
		return c
	}
	return catalogService
}
