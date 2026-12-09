package local

import (
	"slices"
	"strings"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

const defaultPageSize = 30

func (s *Source) search(req source.SearchRequest, op string) (source.SearchResult, error) {
	rows := s.tracks()
	out := source.SearchResult{Source: source.SourceLocal, Query: req.Query, Kind: req.Kind}
	switch req.Kind {
	case "", source.SearchTracks:
		items := filterTracks(rows, req.Query)
		var paged []netease.Track
		paged, out.Page = pageItems(items, req.Page)
		out.Tracks = mapTracks(paged)
		out.Total = len(items)
	case source.SearchAlbums:
		items := filterAlbums(albumsFrom(rows), req.Query)
		albums := make([]source.Album, len(items))
		for i := range items {
			albums[i] = items[i].Album
		}
		out.Albums, out.Page = pageItems(albums, req.Page)
		out.Total = len(items)
	case source.SearchArtists:
		items := filterArtists(artistsFrom(rows), req.Query)
		artists := make([]source.Artist, len(items))
		for i := range items {
			artists[i] = items[i].Artist
		}
		out.Artists, out.Page = pageItems(artists, req.Page)
		out.Total = len(items)
	case source.SearchAll:
		tracks := filterTracks(rows, req.Query)
		albumGroups := filterAlbums(albumsFrom(rows), req.Query)
		artistGroups := filterArtists(artistsFrom(rows), req.Query)
		albums := make([]source.Album, len(albumGroups))
		for i := range albumGroups {
			albums[i] = albumGroups[i].Album
		}
		artists := make([]source.Artist, len(artistGroups))
		for i := range artistGroups {
			artists[i] = artistGroups[i].Artist
		}
		var trackPage, albumPage, artistPage source.PageInfo
		var pagedTracks []netease.Track
		pagedTracks, trackPage = pageItems(tracks, req.Page)
		out.Tracks = mapTracks(pagedTracks)
		out.Albums, albumPage = pageItems(albums, req.Page)
		out.Artists, artistPage = pageItems(artists, req.Page)
		out.Total = len(tracks) + len(albums) + len(artists)
		out.Page = trackPage
		out.Page.Total = out.Total
		out.Page.HasMore = trackPage.HasMore || albumPage.HasMore || artistPage.HasMore
	default:
		return source.SearchResult{}, unsupportedErr(op, "local search kind "+string(req.Kind))
	}
	return out, nil
}

func filterTracks(rows []netease.Track, query string) []netease.Track {
	q := searchKey(query)
	if q == "" {
		return rows
	}
	out := make([]netease.Track, 0)
	for _, t := range rows {
		if matchesTrack(t, q) {
			out = append(out, t)
		}
	}
	return out
}

func matchesTrack(t netease.Track, q string) bool {
	if strings.Contains(searchKey(t.Name), q) || strings.Contains(searchKey(t.Album.Name), q) {
		return true
	}
	for _, alias := range t.Alias {
		if strings.Contains(searchKey(alias), q) {
			return true
		}
	}
	for _, a := range t.Artists {
		if strings.Contains(searchKey(a.Name), q) {
			return true
		}
	}
	return false
}

func filterAlbums(groups []albumGroup, query string) []albumGroup {
	q := searchKey(query)
	if q == "" {
		return groups
	}
	out := make([]albumGroup, 0)
	for _, g := range groups {
		hit := strings.Contains(searchKey(g.Album.Title), q)
		for _, a := range g.Album.Artists {
			hit = hit || strings.Contains(searchKey(a.Name), q)
		}
		if hit {
			out = append(out, g)
		}
	}
	return out
}

func filterArtists(groups []artistGroup, query string) []artistGroup {
	q := searchKey(query)
	if q == "" {
		return groups
	}
	out := make([]artistGroup, 0)
	for _, g := range groups {
		if strings.Contains(searchKey(g.Artist.Name), q) {
			out = append(out, g)
		}
	}
	return out
}

func pageItems[T any](items []T, page source.PageRequest) ([]T, source.PageInfo) {
	offset := max(page.Offset, 0)
	limit := page.Limit
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > 1000 {
		limit = 1000
	}
	start := min(offset, len(items))
	end := min(start+limit, len(items))
	var out []T
	if start < end {
		out = items[start:end]
	}
	return out, source.PageInfo{Offset: offset, Limit: limit, Total: len(items), HasMore: end < len(items)}
}

func sortTracks(rows []netease.Track, order source.BrowseSort) {
	switch order {
	case source.BrowseByName:
		slices.SortStableFunc(rows, func(a, b netease.Track) int {
			return compareText(a.Name, b.Name)
		})
	case source.BrowseByArtist:
		slices.SortStableFunc(rows, func(a, b netease.Track) int {
			if d := compareText(a.ArtistNames(), b.ArtistNames()); d != 0 {
				return d
			}
			return compareText(a.Name, b.Name)
		})
	case source.BrowseByAlbum:
		slices.SortStableFunc(rows, func(a, b netease.Track) int {
			if d := compareText(a.Album.Name, b.Album.Name); d != 0 {
				return d
			}
			return compareText(a.Name, b.Name)
		})
	}
}

func sortAlbums(groups []albumGroup) {
	slices.SortStableFunc(groups, func(a, b albumGroup) int {
		if d := compareText(a.Album.Title, b.Album.Title); d != 0 {
			return d
		}
		return strings.Compare(a.Album.Ref.ID, b.Album.Ref.ID)
	})
}

func sortArtists(groups []artistGroup) {
	slices.SortStableFunc(groups, func(a, b artistGroup) int {
		if d := compareText(a.Artist.Name, b.Artist.Name); d != 0 {
			return d
		}
		return strings.Compare(a.Artist.Ref.ID, b.Artist.Ref.ID)
	})
}

func compareText(a, b string) int {
	return strings.Compare(searchKey(a), searchKey(b))
}
