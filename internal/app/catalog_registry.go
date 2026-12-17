package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// registryCatalog is the v1 facade. It reads the active source from the
// registry for every call. NetEase keeps the legacy implementation so its
// requests, results and errors stay exactly as they were; every other source
// goes through MusicSource and its capabilities.
type registryCatalog struct {
	// registry is nil in production, which reads DefaultRegistry each time.
	// Tests inject one registry to keep their sources private.
	registry func() source.Registry
	selected source.SourceID
}

func (c registryCatalog) current() source.Registry {
	if c.registry != nil {
		return c.registry()
	}
	return source.DefaultRegistry()
}

// ActiveSourceID is the source catalogRef and the pages name.
func (c registryCatalog) ActiveSourceID() source.SourceID { return c.current().ActiveID() }

// activeSource returns nil for NetEase: that id deliberately uses the legacy
// compatibility implementation rather than the adapter's unified models.
func (c registryCatalog) activeSource(ctx context.Context, op string) (source.MusicSource, source.SourceID, error) {
	reg := c.current()
	id := c.selected
	if id == "" {
		id = reg.ActiveID()
	}
	if id == source.SourceNetEase {
		return nil, id, nil
	}
	src, err := reg.Lookup(ctx, id)
	if err != nil {
		log.Printf("catalog: %s: active source %q is unavailable: %v", op, id, err)
		return nil, id, err
	}
	return src, id, nil
}

func (c registryCatalog) Search(ctx context.Context, query string, kind source.SearchKind, limit, offset int) (catalogSearchResult, error) {
	const op = "Search"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return catalogSearchResult{}, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.Search(ctx, query, kind, limit, offset)
	}
	capability, what := catalogSearchCapability(kind)
	if capability == 0 {
		log.Printf("catalog: %s: kind %q is not supported by source %q", op, kind, id)
		return catalogSearchResult{}, nil
	}
	if !catalogSupports(src, op, capability, what) {
		return catalogSearchResult{}, nil
	}
	res, err := src.Search(ctx, source.SearchRequest{
		Query: query,
		Kind:  kind,
		Page:  source.PageRequest{Offset: offset, Limit: limit},
	})
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return catalogSearchResult{}, nil
		}
		return catalogSearchResult{}, err
	}
	out, err := catalogSearchResultFromSource(res)
	return out, err
}

func (c registryCatalog) SearchSuggest(ctx context.Context, query string) (catalogSuggestions, error) {
	const op = "SearchSuggest"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return catalogSuggestions{}, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.SearchSuggest(ctx, query)
	}
	if !catalogSupports(src, op, source.CapSearchSuggest, "search suggestions") {
		return catalogSuggestions{}, nil
	}
	res, err := src.SearchSuggest(ctx, query)
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return catalogSuggestions{}, nil
		}
		return catalogSuggestions{}, err
	}
	out, err := catalogSuggestionsFromSource(res)
	return out, err
}

func (c registryCatalog) FeaturedPlaylists(ctx context.Context, limit int) ([]catalogPlaylist, error) {
	const op = "FeaturedPlaylists"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.FeaturedPlaylists(ctx, limit)
	}
	if !catalogSupports(src, op, source.CapRecommend, "recommendations") {
		return nil, nil
	}
	rec, err := src.GetRecommend(ctx, source.RecommendRequest{
		Kind:  source.RecommendHome,
		Count: limit,
		Page:  source.PageRequest{Limit: limit},
	})
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return nil, nil
		}
		return nil, err
	}
	if rec == nil {
		return nil, nil
	}
	ids := &catalogIDs{}
	out := catalogPlaylistsFromSource(ids, rec.Playlists)
	return out, ids.err
}

func (c registryCatalog) Charts(ctx context.Context) ([]catalogPlaylist, error) {
	const op = "Charts"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.Charts(ctx)
	}
	if !catalogSupports(src, op, source.CapCharts, "charts") {
		return nil, nil
	}
	charts, err := src.GetCharts(ctx)
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return nil, nil
		}
		return nil, err
	}
	out, err := catalogChartsFromSource(charts)
	return out, err
}

func (c registryCatalog) DailySongs(ctx context.Context) ([]catalogTrack, error) {
	const op = "DailySongs"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.DailySongs(ctx)
	}
	if !catalogSupports(src, op, source.CapDailyRecommend, "daily recommendations") {
		return nil, nil
	}
	rec, err := src.GetRecommend(ctx, source.RecommendRequest{Kind: source.RecommendDaily})
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return nil, nil
		}
		return nil, err
	}
	if rec == nil {
		return nil, nil
	}
	ids := &catalogIDs{}
	out := catalogTracksFromSource(ids, rec.Tracks)
	return out, ids.err
}

func (c registryCatalog) RecommendedPlaylists(ctx context.Context) ([]catalogPlaylist, error) {
	const op = "RecommendedPlaylists"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.RecommendedPlaylists(ctx)
	}
	if !catalogSupports(src, op, source.CapRecommend, "recommendations") {
		return nil, nil
	}
	rec, err := src.GetRecommend(ctx, source.RecommendRequest{
		Kind:  source.RecommendHome,
		Count: 10,
		Page:  source.PageRequest{Limit: 10},
	})
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return nil, nil
		}
		return nil, err
	}
	if rec == nil {
		return nil, nil
	}
	ids := &catalogIDs{}
	out := catalogPlaylistsFromSource(ids, rec.Playlists)
	return out, ids.err
}

func (c registryCatalog) Playlist(ctx context.Context, ref source.Ref) (*catalogPlaylist, error) {
	const op = "Playlist"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.Playlist(ctx, ref)
	}
	if err := catalogCheckRef(op, id, ref); err != nil {
		return nil, err
	}
	if !catalogSupports(src, op, source.CapPlaylist, "playlists") {
		return &catalogPlaylist{}, nil
	}
	page := source.PageRequest{Limit: 1000}
	if ref.Source.Private() {
		page.Limit = 0
	}
	detail, err := src.GetPlaylist(ctx, ref, page)
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return &catalogPlaylist{}, nil
		}
		return nil, err
	}
	if detail == nil {
		return &catalogPlaylist{}, nil
	}
	out, err := catalogPlaylistFromDetail(detail)
	return out, err
}

func (c registryCatalog) Album(ctx context.Context, ref source.Ref) (*catalogAlbumProfile, error) {
	const op = "Album"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.Album(ctx, ref)
	}
	if err := catalogCheckRef(op, id, ref); err != nil {
		return nil, err
	}
	if !catalogSupports(src, op, source.CapAlbum, "albums") {
		return &catalogAlbumProfile{}, nil
	}
	page := source.PageRequest{Limit: 1000}
	if ref.Source.Private() {
		page.Limit = 0
	}
	detail, err := src.GetAlbum(ctx, ref, page)
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return &catalogAlbumProfile{}, nil
		}
		return nil, err
	}
	if detail == nil {
		return &catalogAlbumProfile{}, nil
	}
	out, err := catalogAlbumFromDetail(detail)
	return out, err
}

func (c registryCatalog) Artist(ctx context.Context, ref source.Ref) (*catalogArtistProfile, error) {
	const op = "Artist"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.Artist(ctx, ref)
	}
	if err := catalogCheckRef(op, id, ref); err != nil {
		return nil, err
	}
	if !catalogSupports(src, op, source.CapArtist, "artists") {
		return &catalogArtistProfile{}, nil
	}
	detail, err := src.GetArtist(ctx, ref)
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return &catalogArtistProfile{}, nil
		}
		return nil, err
	}
	if detail == nil {
		return &catalogArtistProfile{}, nil
	}
	out, err := catalogArtistFromDetail(detail)
	return out, err
}

func (c registryCatalog) ArtistLatestSongs(ctx context.Context, ref source.Ref, limit int) ([]catalogTrack, error) {
	const op = "ArtistLatestSongs"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.ArtistLatestSongs(ctx, ref, limit)
	}
	if err := catalogCheckRef(op, id, ref); err != nil {
		return nil, err
	}
	if !catalogSupports(src, op, source.CapArtistTracks, "artist tracks") {
		return nil, nil
	}
	page, err := src.GetArtistTracks(ctx, source.ArtistTracksRequest{
		Artist: ref,
		Order:  source.ArtistTracksLatest,
		Page:   source.PageRequest{Limit: limit},
	})
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return nil, nil
		}
		return nil, err
	}
	ids := &catalogIDs{}
	out := catalogTracksFromSource(ids, page.Items)
	return out, ids.err
}

func (c registryCatalog) ArtistAlbums(ctx context.Context, ref source.Ref, limit, offset int) ([]catalogAlbumProfile, bool, error) {
	const op = "ArtistAlbums"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, false, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.ArtistAlbums(ctx, ref, limit, offset)
	}
	if err := catalogCheckRef(op, id, ref); err != nil {
		return nil, false, err
	}
	if !catalogSupports(src, op, source.CapArtistAlbums, "artist albums") {
		return nil, false, nil
	}
	page, err := src.GetArtistAlbums(ctx, source.ArtistAlbumsRequest{
		Artist: ref,
		Page:   source.PageRequest{Offset: offset, Limit: limit},
	})
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return nil, false, nil
		}
		return nil, false, err
	}
	ids := &catalogIDs{}
	out := catalogAlbumProfilesFromSource(ids, page.Items)
	return out, page.Page.HasMore, ids.err
}

func (c registryCatalog) ArtistEvents(ctx context.Context, account source.Ref, limit int, before int64) ([]catalogEvent, int64, bool, error) {
	const op = "ArtistEvents"
	src, id, err := c.activeSource(ctx, op)
	if err != nil {
		return nil, 0, false, err
	}
	if src == nil {
		return neteaseCatalog{source: id}.ArtistEvents(ctx, account, limit, before)
	}
	if err := catalogCheckRef(op, id, account); err != nil {
		return nil, 0, false, err
	}
	if !catalogSupports(src, op, source.CapArtistEvents, "artist events") {
		return nil, 0, false, nil
	}
	page, err := src.GetArtistEvents(ctx, source.ArtistEventsRequest{
		Account: account,
		Page:    source.PageRequest{Limit: limit, Cursor: strconv.FormatInt(before, 10)},
	})
	if err != nil {
		if catalogUnsupported(err) {
			log.Printf("catalog: %s: source %q: %v", op, id, err)
			return nil, 0, false, nil
		}
		return nil, 0, false, err
	}
	ids := &catalogIDs{}
	events := make([]catalogEvent, len(page.Items))
	for i := range page.Items {
		events[i] = catalogEventFromSource(ids, page.Items[i])
	}
	if ids.err != nil {
		return nil, 0, false, ids.err
	}
	last, _ := strconv.ParseInt(page.Page.NextCursor, 10, 64)
	return events, last, page.Page.HasMore, nil
}

func catalogSearchCapability(kind source.SearchKind) (source.CapabilitySet, string) {
	switch kind {
	case source.SearchAlbums:
		return source.CapSearchAlbums, "album search"
	case source.SearchArtists:
		return source.CapSearchArtists, "artist search"
	case source.SearchPlaylists:
		return source.CapSearchPlaylists, "playlist search"
	case source.SearchUsers:
		return source.CapSearchUsers, "user search"
	case source.SearchPodcasts:
		return source.CapSearchPodcasts, "podcast search"
	case "", source.SearchTracks, source.SearchAll:
		return source.CapSearchTracks, "track search"
	default:
		return 0, ""
	}
}

func catalogSupports(src source.MusicSource, op string, feature source.CapabilitySet, what string) bool {
	if src.Capabilities().Features&feature != 0 {
		return true
	}
	log.Printf("catalog: %s: source %q does not support %s", op, src.ID(), what)
	return false
}

func catalogUnsupported(err error) bool {
	var sourceErr *source.SourceError
	return errors.As(err, &sourceErr) && sourceErr.Code == source.CodeUnsupported
}

// catalogCheckRef only checks that ref belongs to the active source. The
// source owns its ids, so they need not be decimal: local file refs and a
// future Subsonic string id reach the source unchanged.
func catalogCheckRef(op string, active source.SourceID, ref source.Ref) error {
	if ref.Source != "" && ref.Source != active {
		return &source.SourceError{
			Source: active,
			Op:     "Catalog." + op,
			Code:   source.CodeUnsupported,
			Err:    fmt.Errorf("ref %q belongs to source %q, active is %q", ref.ID, ref.Source, active),
		}
	}
	return nil
}

// catalogRefID is the NetEase compatibility boundary: its legacy functions
// take int64 ids. The decimal parse stays here, at the calls that need it.
func catalogRefID(op string, active source.SourceID, ref source.Ref) (int64, error) {
	if err := catalogCheckRef(op, active, ref); err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(ref.ID, 10, 64)
	if err != nil {
		return 0, &source.SourceError{
			Source: active,
			Op:     "Catalog." + op,
			Code:   source.CodeConfig,
			Err:    fmt.Errorf("id %q is not a decimal integer: %w", ref.ID, err),
		}
	}
	return id, nil
}

// catalogIDs is the compatibility boundary from source.Ref to the numeric
// ids the app's older models and styles still store. The first ref without
// one stops the conversion and is returned as a CodeConfig error; no object
// quietly becomes id 0.
type catalogIDs struct{ err error }

func (b *catalogIDs) id(ref source.Ref) int64 {
	if b.err != nil {
		return 0
	}
	if ref.ID == "" {
		return 0
	}
	id, err := legacyID(ref)
	if err != nil {
		b.err = &source.SourceError{Source: ref.Source, Op: "Catalog.CompatID", Code: source.CodeConfig, Err: err}
		return 0
	}
	return id
}

func catalogSearchResultFromSource(res source.SearchResult) (catalogSearchResult, error) {
	ids := &catalogIDs{}
	out := catalogSearchResult{
		Songs:     catalogTracksFromSource(ids, res.Tracks),
		Albums:    catalogAlbumProfilesFromSource(ids, res.Albums),
		Artists:   catalogArtistProfilesFromSource(ids, res.Artists),
		Playlists: catalogPlaylistsFromSource(ids, res.Playlists),
		Users:     catalogUsersFromSource(ids, res.Users),
		Podcasts:  catalogPodcastsFromSource(ids, res.Podcasts),
		Total:     res.Total,
	}
	return out, ids.err
}

func catalogSuggestionsFromSource(res source.SearchSuggestions) (catalogSuggestions, error) {
	ids := &catalogIDs{}
	out := catalogSuggestions{
		Songs:     catalogTracksFromSource(ids, res.Tracks),
		Albums:    catalogAlbumProfilesFromSource(ids, res.Albums),
		Playlists: catalogPlaylistsFromSource(ids, res.Playlists),
	}
	for _, artist := range res.Artists {
		out.Artists = append(out.Artists, catalogArtistFromSource(ids, artist))
	}
	for _, kind := range res.Order {
		switch kind {
		case source.SearchTracks:
			out.Order = append(out.Order, "songs")
		case source.SearchArtists:
			out.Order = append(out.Order, "artists")
		case source.SearchAlbums:
			out.Order = append(out.Order, "albums")
		case source.SearchPlaylists:
			out.Order = append(out.Order, "playlists")
		}
	}
	if len(out.Order) > 0 {
		return out, ids.err
	}
	if len(out.Songs) > 0 {
		out.Order = append(out.Order, "songs")
	}
	if len(out.Artists) > 0 {
		out.Order = append(out.Order, "artists")
	}
	if len(out.Albums) > 0 {
		out.Order = append(out.Order, "albums")
	}
	if len(out.Playlists) > 0 {
		out.Order = append(out.Order, "playlists")
	}
	return out, ids.err
}

func catalogPlaylistFromDetail(detail *source.PlaylistDetail) (*catalogPlaylist, error) {
	ids := &catalogIDs{}
	playlist := catalogPlaylistFromSource(ids, detail.Playlist)
	playlist.Tracks = catalogTracksFromSource(ids, detail.Tracks.Items)
	if playlist.TrackCount == 0 {
		if detail.Tracks.Page.Total >= 0 {
			playlist.TrackCount = detail.Tracks.Page.Total
		} else {
			playlist.TrackCount = len(detail.TrackRefs)
		}
	}
	for _, ref := range detail.TrackRefs {
		if id, err := legacyID(ref); err == nil {
			playlist.TrackIDs = append(playlist.TrackIDs, struct {
				ID int64 `json:"id"`
			}{ID: id})
		}
	}
	if ids.err != nil {
		return nil, ids.err
	}
	return &playlist, nil
}

func catalogAlbumFromDetail(detail *source.AlbumDetail) (*catalogAlbumProfile, error) {
	ids := &catalogIDs{}
	album := catalogAlbumFromSource(ids, detail.Album)
	album.Songs = catalogTracksFromSource(ids, detail.Tracks.Items)
	if ids.err != nil {
		return nil, ids.err
	}
	return &album, nil
}

func catalogArtistFromDetail(detail *source.ArtistDetail) (*catalogArtistProfile, error) {
	ids := &catalogIDs{}
	artist := catalogArtistProfileFromSource(ids, detail.Artist)
	artist.Songs = catalogTracksFromSource(ids, detail.TopTracks)
	if ids.err != nil {
		return nil, ids.err
	}
	return &artist, nil
}

func catalogChartsFromSource(charts []source.Chart) ([]catalogPlaylist, error) {
	if len(charts) == 0 {
		return nil, nil
	}
	ids := &catalogIDs{}
	out := make([]catalogPlaylist, len(charts))
	for i, chart := range charts {
		out[i] = catalogPlaylistFromSource(ids, chart.Playlist)
		for _, track := range chart.TopTracks {
			out[i].Preview = append(out[i].Preview, netease.ChartLine{
				First:  track.Title,
				Second: catalogArtistNames(track.Artists),
			})
		}
	}
	if ids.err != nil {
		return nil, ids.err
	}
	return out, nil
}

func catalogTracksFromSource(ids *catalogIDs, tracks []source.Track) []catalogTrack {
	if len(tracks) == 0 {
		return nil
	}
	out := make([]catalogTrack, len(tracks))
	for i, track := range tracks {
		out[i] = catalogTrackFromSource(ids, track)
	}
	return out
}

func catalogTrackFromSource(ids *catalogIDs, track source.Track) catalogTrack {
	var id int64
	if track.Ref.Source == source.SourceQQMusic {
		if track.NumericID <= 0 || track.NumericID >= netease.QQTrackOffset {
			ids.err = errors.New("QQ 音乐曲目缺少数字 ID")
		} else {
			id = netease.QQTrackOffset + track.NumericID
		}
	} else {
		id = ids.id(track.Ref)
	}
	out := catalogTrack{
		ID:          id,
		Name:        track.Title,
		Artists:     catalogArtistsFromSource(ids, track.Artists),
		Alias:       append([]string(nil), track.Aliases...),
		Duration:    int64(track.Duration / time.Millisecond),
		Reason:      track.RecommendationReason,
		Description: track.Description,
	}
	if track.Ref.Source.Private() || track.Ref.Source == source.SourceQQMusic || track.Ref.Source == source.SourceLocal || track.Ref.Source == source.SourceBilibili {
		out.Ref = track.Ref
	}
	if track.Ref.Source.Private() || track.Ref.Source == source.SourceBilibili {
		for _, ar := range track.Artists {
			if ar.Ref.ID != "" {
				out.PrivateLinks = append(out.PrivateLinks, ar.Ref)
			}
		}
		if track.Album != nil && track.Album.Ref.ID != "" {
			out.PrivateLinks = append(out.PrivateLinks, track.Album.Ref)
		}
	}
	if track.Album != nil {
		out.Album = catalogAlbumFromAlbum(ids, *track.Album)
	}
	if out.Album.PicURL == "" {
		out.Album.PicURL = track.CoverURL
	}
	if track.EpisodeRef != nil {
		out.ProgramID = ids.id(*track.EpisodeRef)
	}
	if track.PodcastRef != nil {
		out.PodcastID = ids.id(*track.PodcastRef)
	}
	out.Privilege, out.Fee = catalogPrivilegeFromSource(ids, track)
	return out
}

// catalogPrivilegeFromSource is the app's only writer of NetEase's privilege
// shape. Availability is the unified answer; Privilege and Fee exist only for
// the player, queue and pages still on the compatibility model.
func catalogPrivilegeFromSource(ids *catalogIDs, track source.Track) (*netease.Privilege, int) {
	availability := track.Availability
	if availability.Playable {
		if availability.MaxQuality == source.QualityUnknown {
			return nil, 0
		}
		return &netease.Privilege{ID: ids.id(track.Ref), St: 0, Pl: catalogQualityBitrate(availability.MaxQuality)}, 0
	}
	fee := 0
	if availability.RequiresSubscription {
		fee = 1
	}
	return &netease.Privilege{ID: ids.id(track.Ref), St: 0, Pl: 0}, fee
}

func catalogQualityBitrate(quality source.Quality) int {
	switch quality {
	case source.QualityLow:
		return 128_000
	case source.QualityMedium:
		return 192_000
	case source.QualityHigh:
		return 320_000
	default:
		return 0
	}
}

func catalogArtistsFromSource(ids *catalogIDs, artists []source.Artist) []netease.Artist {
	if len(artists) == 0 {
		return nil
	}
	out := make([]netease.Artist, len(artists))
	for i, artist := range artists {
		out[i] = catalogArtistFromSource(ids, artist)
	}
	return out
}

func catalogArtistFromSource(ids *catalogIDs, artist source.Artist) netease.Artist {
	if artist.Ref.Source == source.SourceLocal && artist.NumericID > 0 {
		return netease.Artist{ID: artist.NumericID, Name: artist.Name}
	}
	if artist.Ref.Source == source.SourceQQMusic {
		return netease.Artist{ID: qqPageKey(artist.NumericID), Name: artist.Name}
	}
	return netease.Artist{ID: ids.id(artist.Ref), Name: artist.Name}
}

func catalogArtistNames(artists []source.Artist) string {
	names := make([]string, len(artists))
	for i, artist := range artists {
		names[i] = artist.Name
	}
	return strings.Join(names, ", ")
}

func catalogArtistProfilesFromSource(ids *catalogIDs, artists []source.Artist) []catalogArtistProfile {
	if len(artists) == 0 {
		return nil
	}
	out := make([]catalogArtistProfile, len(artists))
	for i, artist := range artists {
		out[i] = catalogArtistProfileFromSource(ids, artist)
	}
	return out
}

func catalogArtistProfileFromSource(ids *catalogIDs, artist source.Artist) catalogArtistProfile {
	return catalogArtistProfile{
		Artist:    catalogArtistFromSource(ids, artist),
		MusicSize: artist.TrackCount, AlbumSize: artist.AlbumCount,
		Avatar:    artist.AvatarURL,
		PicURL:    artist.HeaderURL,
		Alias:     append([]string(nil), artist.Aliases...),
		BriefDesc: artist.Description,
		Followed:  artist.Followed,
	}
}

// Keep artist and album links tied to QQ even in a restored queue viewed from another source.
func qqPageKey(id int64) int64 {
	if id <= 0 {
		return 0
	}
	return netease.QQTrackOffset + id
}
func catalogAlbumProfilesFromSource(ids *catalogIDs, albums []source.Album) []catalogAlbumProfile {
	if len(albums) == 0 {
		return nil
	}
	out := make([]catalogAlbumProfile, len(albums))
	for i, album := range albums {
		out[i] = catalogAlbumFromSource(ids, album)
	}
	return out
}

func catalogAlbumFromSource(ids *catalogIDs, album source.Album) catalogAlbumProfile {
	out := catalogAlbumProfile{
		Album:       catalogAlbumFromAlbum(ids, album),
		Artists:     catalogArtistsFromSource(ids, album.Artists),
		Size:        album.TrackCount,
		Description: album.Description,
	}
	if !album.ReleasedAt.IsZero() {
		out.PublishTime = album.ReleasedAt.UnixMilli()
	}
	return out
}

func catalogAlbumFromAlbum(ids *catalogIDs, album source.Album) netease.Album {
	if album.Ref.Source == source.SourceLocal && album.NumericID > 0 {
		return netease.Album{ID: album.NumericID, Name: album.Title, PicURL: album.CoverURL}
	}
	if album.Ref.Source == source.SourceQQMusic {
		return netease.Album{ID: qqPageKey(album.NumericID), Name: album.Title, PicURL: album.CoverURL}
	}
	return netease.Album{ID: ids.id(album.Ref), Name: album.Title, PicURL: album.CoverURL}
}

func catalogPlaylistsFromSource(ids *catalogIDs, playlists []source.Playlist) []catalogPlaylist {
	if len(playlists) == 0 {
		return nil
	}
	out := make([]catalogPlaylist, len(playlists))
	for i, playlist := range playlists {
		out[i] = catalogPlaylistFromSource(ids, playlist)
	}
	return out
}

func catalogPlaylistFromSource(ids *catalogIDs, playlist source.Playlist) catalogPlaylist {
	out := catalogPlaylist{
		ID:          ids.id(playlist.Ref),
		Name:        playlist.Title,
		CoverURL:    playlist.CoverURL,
		Description: playlist.Description,
		PlayCount:   float64(playlist.PlayCount),
		TrackCount:  playlist.TrackCount,
		UpdateFreq:  playlist.UpdateFrequency,
		Subscribed:  playlist.IsSubscribed,
	}
	out.Creator.UserID = ids.id(playlist.Owner.Ref)
	out.Creator.Nickname = playlist.Owner.Name
	if playlist.IsLiked {
		out.SpecialType = 5
	}
	if playlist.IsPrivate {
		out.Privacy = 10
	}
	return out
}

func catalogUsersFromSource(ids *catalogIDs, users []source.User) []catalogUser {
	if len(users) == 0 {
		return nil
	}
	out := make([]catalogUser, len(users))
	for i, user := range users {
		out[i] = catalogUserFromSource(ids, user)
	}
	return out
}

func catalogUserFromSource(ids *catalogIDs, user source.User) catalogUser {
	return catalogUser{
		UserID:    ids.id(user.Ref),
		Nickname:  user.Name,
		AvatarURL: user.AvatarURL,
		Signature: user.Signature,
		Followeds: int(user.Followers),
		Follows:   int(user.Following),
	}
}

func catalogPodcastsFromSource(ids *catalogIDs, podcasts []source.Podcast) []catalogPodcast {
	if len(podcasts) == 0 {
		return nil
	}
	out := make([]catalogPodcast, len(podcasts))
	for i, podcast := range podcasts {
		out[i] = catalogPodcastFromSource(ids, podcast)
	}
	return out
}

func catalogPodcastFromSource(ids *catalogIDs, podcast source.Podcast) catalogPodcast {
	return catalogPodcast{
		ID:           ids.id(podcast.Ref),
		Name:         podcast.Title,
		PicURL:       podcast.CoverURL,
		Description:  podcast.Description,
		Category:     podcast.Category,
		DJ:           catalogUserFromSource(ids, podcast.Host),
		ProgramCount: podcast.EpisodeCount,
		SubCount:     podcast.SubscriberCount,
		Subed:        podcast.IsSubscribed,
		LastProgram:  podcast.LastEpisodeTitle,
	}
}

func catalogEventFromSource(ids *catalogIDs, event source.Event) catalogEvent {
	out := catalogEvent{
		ID:   ids.id(event.Ref),
		Time: event.CreatedAt.UnixMilli(),
		User: catalogUserFromSource(ids, event.Author),
	}
	out.Info.LikedCount = event.LikeCount
	out.Info.CommentCount = event.CommentCount
	out.Info.ShareCount = event.ShareCount
	if len(event.Pictures) > 0 {
		out.Pictures = make([]struct {
			SquareURL string `json:"squareUrl"`
		}, len(event.Pictures))
		for i, picture := range event.Pictures {
			out.Pictures[i].SquareURL = picture
		}
	}
	out.Content.Msg = event.Message
	out.Content.Video = event.HasVideo
	out.Content.Forwarded = event.ForwardedText
	if event.Track != nil {
		track := catalogTrackFromSource(ids, *event.Track)
		out.Content.Song = &track
	}
	if event.Album != nil {
		album := catalogAlbumFromSource(ids, *event.Album)
		out.Content.Album = &album
	}
	if event.Artist != nil {
		artist := catalogArtistProfileFromSource(ids, *event.Artist)
		out.Content.Artist = &artist
	}
	if event.Playlist != nil {
		playlist := catalogPlaylistFromSource(ids, *event.Playlist)
		out.Content.Playlist = &playlist
	}
	return out
}
