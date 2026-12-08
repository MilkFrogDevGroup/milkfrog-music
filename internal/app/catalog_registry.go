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
	id := reg.ActiveID()
	if id == source.SourceNetEase {
		return nil, id, nil
	}
	src, err := reg.Active(ctx)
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
	return catalogSearchResultFromSource(res), nil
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
	return catalogSuggestionsFromSource(res), nil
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
	return catalogPlaylistsFromSource(rec.Playlists), nil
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
	return catalogChartsFromSource(charts), nil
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
	return catalogTracksFromSource(rec.Tracks), nil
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
	return catalogPlaylistsFromSource(rec.Playlists), nil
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
	if _, err := catalogRefID(op, id, ref); err != nil {
		return nil, err
	}
	if !catalogSupports(src, op, source.CapPlaylist, "playlists") {
		return &catalogPlaylist{}, nil
	}
	detail, err := src.GetPlaylist(ctx, ref, source.PageRequest{Limit: 1000})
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
	return catalogPlaylistFromDetail(detail), nil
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
	if _, err := catalogRefID(op, id, ref); err != nil {
		return nil, err
	}
	if !catalogSupports(src, op, source.CapAlbum, "albums") {
		return &catalogAlbumProfile{}, nil
	}
	detail, err := src.GetAlbum(ctx, ref, source.PageRequest{Limit: 1000})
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
	return catalogAlbumFromDetail(detail), nil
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
	if _, err := catalogRefID(op, id, ref); err != nil {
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
	return catalogArtistFromDetail(detail), nil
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
	if _, err := catalogRefID(op, id, ref); err != nil {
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
	return catalogTracksFromSource(page.Items), nil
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
	if _, err := catalogRefID(op, id, ref); err != nil {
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
	return catalogAlbumProfilesFromSource(page.Items), page.Page.HasMore, nil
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
	if _, err := catalogRefID(op, id, account); err != nil {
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
	events := make([]catalogEvent, len(page.Items))
	for i := range page.Items {
		events[i] = catalogEventFromSource(page.Items[i])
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

// catalogRefID checks the ref against the active source and turns a decimal
// source id into the int64 the compatibility models still use.
func catalogRefID(op string, active source.SourceID, ref source.Ref) (int64, error) {
	if ref.Source != "" && ref.Source != active {
		return 0, &source.SourceError{
			Source: active,
			Op:     "Catalog." + op,
			Code:   source.CodeUnsupported,
			Err:    fmt.Errorf("ref %q belongs to source %q, active is %q", ref.ID, ref.Source, active),
		}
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

func catalogSearchResultFromSource(res source.SearchResult) catalogSearchResult {
	return catalogSearchResult{
		Songs:     catalogTracksFromSource(res.Tracks),
		Albums:    catalogAlbumProfilesFromSource(res.Albums),
		Artists:   catalogArtistProfilesFromSource(res.Artists),
		Playlists: catalogPlaylistsFromSource(res.Playlists),
		Users:     catalogUsersFromSource(res.Users),
		Podcasts:  catalogPodcastsFromSource(res.Podcasts),
		Total:     res.Total,
	}
}

func catalogSuggestionsFromSource(res source.SearchSuggestions) catalogSuggestions {
	out := catalogSuggestions{
		Songs:     catalogTracksFromSource(res.Tracks),
		Albums:    catalogAlbumProfilesFromSource(res.Albums),
		Playlists: catalogPlaylistsFromSource(res.Playlists),
	}
	for _, artist := range res.Artists {
		out.Artists = append(out.Artists, catalogArtistFromArtist(artist))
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
		return out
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
	return out
}

func catalogPlaylistFromDetail(detail *source.PlaylistDetail) *catalogPlaylist {
	playlist := catalogPlaylistFromSource(detail.Playlist)
	playlist.Tracks = catalogTracksFromSource(detail.Tracks.Items)
	if playlist.TrackCount == 0 {
		if detail.Tracks.Page.Total >= 0 {
			playlist.TrackCount = detail.Tracks.Page.Total
		} else {
			playlist.TrackCount = len(detail.TrackRefs)
		}
	}
	for _, ref := range detail.TrackRefs {
		if id, err := strconv.ParseInt(ref.ID, 10, 64); err == nil {
			playlist.TrackIDs = append(playlist.TrackIDs, struct {
				ID int64 `json:"id"`
			}{ID: id})
		}
	}
	return &playlist
}

func catalogAlbumFromDetail(detail *source.AlbumDetail) *catalogAlbumProfile {
	album := catalogAlbumFromSource(detail.Album)
	album.Songs = catalogTracksFromSource(detail.Tracks.Items)
	return &album
}

func catalogArtistFromDetail(detail *source.ArtistDetail) *catalogArtistProfile {
	artist := catalogArtistProfileFromSource(detail.Artist)
	artist.Songs = catalogTracksFromSource(detail.TopTracks)
	return &artist
}

func catalogChartsFromSource(charts []source.Chart) []catalogPlaylist {
	if len(charts) == 0 {
		return nil
	}
	out := make([]catalogPlaylist, len(charts))
	for i, chart := range charts {
		out[i] = catalogPlaylistFromSource(chart.Playlist)
		for _, track := range chart.TopTracks {
			out[i].Preview = append(out[i].Preview, netease.ChartLine{
				First:  track.Title,
				Second: catalogArtistNames(track.Artists),
			})
		}
	}
	return out
}

func catalogTracksFromSource(tracks []source.Track) []catalogTrack {
	if len(tracks) == 0 {
		return nil
	}
	out := make([]catalogTrack, len(tracks))
	for i, track := range tracks {
		out[i] = catalogTrackFromSource(track)
	}
	return out
}

func catalogTrackFromSource(track source.Track) catalogTrack {
	out := catalogTrack{
		ID:          catalogRefInt(track.Ref),
		Name:        track.Title,
		Artists:     catalogArtistsFromSource(track.Artists),
		Alias:       append([]string(nil), track.Aliases...),
		Duration:    int64(track.Duration / time.Millisecond),
		Reason:      track.RecommendationReason,
		Description: track.Description,
	}
	if track.Album != nil {
		out.Album = catalogAlbumFromAlbum(*track.Album)
	}
	if out.Album.PicURL == "" {
		out.Album.PicURL = track.CoverURL
	}
	if track.EpisodeRef != nil {
		out.ProgramID = catalogRefInt(*track.EpisodeRef)
	}
	if track.PodcastRef != nil {
		out.PodcastID = catalogRefInt(*track.PodcastRef)
	}
	out.Privilege, out.Fee = catalogPrivilegeFromSource(track)
	return out
}

// catalogPrivilegeFromSource is the app's only writer of NetEase's privilege
// shape. Availability is the unified answer; Privilege and Fee exist only for
// the player, queue and pages still on the compatibility model.
func catalogPrivilegeFromSource(track source.Track) (*netease.Privilege, int) {
	availability := track.Availability
	if availability.Playable {
		if availability.MaxQuality == source.QualityUnknown {
			return nil, 0
		}
		return &netease.Privilege{ID: catalogRefInt(track.Ref), St: 0, Pl: catalogQualityBitrate(availability.MaxQuality)}, 0
	}
	fee := 0
	if availability.RequiresSubscription {
		fee = 1
	}
	return &netease.Privilege{ID: catalogRefInt(track.Ref), St: 0, Pl: 0}, fee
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

func catalogArtistsFromSource(artists []source.Artist) []netease.Artist {
	if len(artists) == 0 {
		return nil
	}
	out := make([]netease.Artist, len(artists))
	for i, artist := range artists {
		out[i] = catalogArtistFromSource(artist)
	}
	return out
}

func catalogArtistFromSource(artist source.Artist) netease.Artist {
	return netease.Artist{ID: catalogRefInt(artist.Ref), Name: artist.Name}
}

func catalogArtistNames(artists []source.Artist) string {
	names := make([]string, len(artists))
	for i, artist := range artists {
		names[i] = artist.Name
	}
	return strings.Join(names, ", ")
}

func catalogArtistProfilesFromSource(artists []source.Artist) []catalogArtistProfile {
	if len(artists) == 0 {
		return nil
	}
	out := make([]catalogArtistProfile, len(artists))
	for i, artist := range artists {
		out[i] = catalogArtistProfileFromSource(artist)
	}
	return out
}

func catalogArtistProfileFromSource(artist source.Artist) catalogArtistProfile {
	return catalogArtistProfile{
		Artist:    catalogArtistFromArtist(artist),
		Avatar:    artist.AvatarURL,
		PicURL:    artist.HeaderURL,
		Alias:     append([]string(nil), artist.Aliases...),
		BriefDesc: artist.Description,
		Followed:  artist.Followed,
	}
}

func catalogArtistFromArtist(artist source.Artist) netease.Artist {
	return netease.Artist{ID: catalogRefInt(artist.Ref), Name: artist.Name}
}

func catalogAlbumProfilesFromSource(albums []source.Album) []catalogAlbumProfile {
	if len(albums) == 0 {
		return nil
	}
	out := make([]catalogAlbumProfile, len(albums))
	for i, album := range albums {
		out[i] = catalogAlbumFromSource(album)
	}
	return out
}

func catalogAlbumFromSource(album source.Album) catalogAlbumProfile {
	out := catalogAlbumProfile{
		Album:       catalogAlbumFromAlbum(album),
		Artists:     catalogArtistsFromSource(album.Artists),
		Size:        album.TrackCount,
		Description: album.Description,
	}
	if !album.ReleasedAt.IsZero() {
		out.PublishTime = album.ReleasedAt.UnixMilli()
	}
	return out
}

func catalogAlbumFromAlbum(album source.Album) netease.Album {
	return netease.Album{ID: catalogRefInt(album.Ref), Name: album.Title, PicURL: album.CoverURL}
}

func catalogPlaylistsFromSource(playlists []source.Playlist) []catalogPlaylist {
	if len(playlists) == 0 {
		return nil
	}
	out := make([]catalogPlaylist, len(playlists))
	for i, playlist := range playlists {
		out[i] = catalogPlaylistFromSource(playlist)
	}
	return out
}

func catalogPlaylistFromSource(playlist source.Playlist) catalogPlaylist {
	out := catalogPlaylist{
		ID:          catalogRefInt(playlist.Ref),
		Name:        playlist.Title,
		CoverURL:    playlist.CoverURL,
		Description: playlist.Description,
		PlayCount:   float64(playlist.PlayCount),
		TrackCount:  playlist.TrackCount,
		UpdateFreq:  playlist.UpdateFrequency,
		Subscribed:  playlist.IsSubscribed,
	}
	out.Creator.UserID = catalogRefInt(playlist.Owner.Ref)
	out.Creator.Nickname = playlist.Owner.Name
	if playlist.IsLiked {
		out.SpecialType = 5
	}
	if playlist.IsPrivate {
		out.Privacy = 10
	}
	return out
}

func catalogUsersFromSource(users []source.User) []catalogUser {
	if len(users) == 0 {
		return nil
	}
	out := make([]catalogUser, len(users))
	for i, user := range users {
		out[i] = catalogUserFromSource(user)
	}
	return out
}

func catalogUserFromSource(user source.User) catalogUser {
	return catalogUser{
		UserID:    catalogRefInt(user.Ref),
		Nickname:  user.Name,
		AvatarURL: user.AvatarURL,
		Signature: user.Signature,
		Followeds: int(user.Followers),
		Follows:   int(user.Following),
	}
}

func catalogPodcastsFromSource(podcasts []source.Podcast) []catalogPodcast {
	if len(podcasts) == 0 {
		return nil
	}
	out := make([]catalogPodcast, len(podcasts))
	for i, podcast := range podcasts {
		out[i] = catalogPodcastFromSource(podcast)
	}
	return out
}

func catalogPodcastFromSource(podcast source.Podcast) catalogPodcast {
	return catalogPodcast{
		ID:           catalogRefInt(podcast.Ref),
		Name:         podcast.Title,
		PicURL:       podcast.CoverURL,
		Description:  podcast.Description,
		Category:     podcast.Category,
		DJ:           catalogUserFromSource(podcast.Host),
		ProgramCount: podcast.EpisodeCount,
		SubCount:     podcast.SubscriberCount,
		Subed:        podcast.IsSubscribed,
		LastProgram:  podcast.LastEpisodeTitle,
	}
}

func catalogEventFromSource(event source.Event) catalogEvent {
	out := catalogEvent{
		ID:   catalogRefInt(event.Ref),
		Time: event.CreatedAt.UnixMilli(),
		User: catalogUserFromSource(event.Author),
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
		track := catalogTrackFromSource(*event.Track)
		out.Content.Song = &track
	}
	if event.Album != nil {
		album := catalogAlbumFromSource(*event.Album)
		out.Content.Album = &album
	}
	if event.Artist != nil {
		artist := catalogArtistProfileFromSource(*event.Artist)
		out.Content.Artist = &artist
	}
	if event.Playlist != nil {
		playlist := catalogPlaylistFromSource(*event.Playlist)
		out.Content.Playlist = &playlist
	}
	return out
}

func catalogRefInt(ref source.Ref) int64 {
	id, _ := strconv.ParseInt(ref.ID, 10, 64)
	return id
}
