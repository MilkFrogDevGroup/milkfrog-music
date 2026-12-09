package netease

import (
	"context"
	"net/url"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// SearchSuggest returns what a search for query may be after, using the same
// signed-in session as the rest of the catalogue.
func (s *Source) SearchSuggest(ctx context.Context, query string) (source.SearchSuggestions, error) {
	const op = "SearchSuggest"
	if err := ctx.Err(); err != nil {
		return source.SearchSuggestions{}, mapError(op, err)
	}
	var res struct {
		Result struct {
			Songs   []legacyTrack `json:"songs"`
			Artists []ncm.Artist  `json:"artists"`
			Albums  []struct {
				ncm.AlbumProfile
				Artist ncm.Artist `json:"artist"`
			} `json:"albums"`
			Playlists []ncm.Playlist `json:"playlists"`
			Order     []string       `json:"order"`
		} `json:"result"`
	}
	if err := s.client.get(ctx, "/api/search/suggest/web", url.Values{"s": {query}}, &res); err != nil {
		return source.SearchSuggestions{}, mapError(op, err)
	}
	out := source.SearchSuggestions{
		Artists:   mapArtists(res.Result.Artists),
		Playlists: mapPlaylists(res.Result.Playlists),
	}
	for _, track := range res.Result.Songs {
		out.Tracks = append(out.Tracks, mapTrack(track.track()))
	}
	for _, album := range res.Result.Albums {
		album.Artists = []ncm.Artist{album.Artist}
		out.Albums = append(out.Albums, mapAlbumProfile(album.AlbumProfile))
	}
	for _, name := range res.Result.Order {
		if kind, ok := suggestKind(name); ok {
			out.Order = append(out.Order, kind)
		}
	}
	return out, nil
}

// suggestKind translates the kind names NetEase ranks suggestions by.
func suggestKind(name string) (source.SearchKind, bool) {
	switch name {
	case "songs":
		return source.SearchTracks, true
	case "artists":
		return source.SearchArtists, true
	case "albums":
		return source.SearchAlbums, true
	case "playlists":
		return source.SearchPlaylists, true
	default:
		return "", false
	}
}
