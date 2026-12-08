package local

import (
	"context"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

const (
	browseAllID     = "browse:all"
	browseAlbumsID  = "browse:albums"
	browseArtistsID = "browse:artists"
)

var _ source.BrowseService = browseService{}

type browseService struct {
	source *Source
}

func browseRef(id string) source.Ref { return source.Ref{Source: source.SourceLocal, ID: id} }

func (b browseService) Collections(ctx context.Context, parent *source.Ref) ([]source.Collection, error) {
	const op = "Collections"
	if err := ctx.Err(); err != nil {
		return nil, canceledErr(op, err)
	}
	rows := b.source.tracks()
	if parent == nil {
		albums := albumsFrom(rows)
		artists := artistsFrom(rows)
		return []source.Collection{
			{Ref: browseRef(browseAllID), Title: "全部歌曲", Kind: source.CollectionLibrary, TrackCount: len(rows)},
			{Ref: browseRef(browseAlbumsID), Title: "专辑", Kind: source.CollectionFolder, TrackCount: len(albums), HasChildren: true},
			{Ref: browseRef(browseArtistsID), Title: "歌手", Kind: source.CollectionFolder, TrackCount: len(artists), HasChildren: true},
		}, nil
	}
	ref, err := checkRefSource(*parent, op)
	if err != nil {
		return nil, err
	}
	switch ref.ID {
	case browseAllID:
		return nil, nil
	case browseAlbumsID:
		groups := albumsFrom(rows)
		out := make([]source.Collection, len(groups))
		for i, g := range groups {
			out[i] = source.Collection{
				Ref:        g.Album.Ref,
				Title:      g.Album.Title,
				Kind:       source.CollectionAlbum,
				CoverURL:   g.Album.CoverURL,
				TrackCount: len(g.Tracks),
			}
		}
		return out, nil
	case browseArtistsID:
		groups := artistsFrom(rows)
		out := make([]source.Collection, len(groups))
		for i, g := range groups {
			out[i] = source.Collection{
				Ref:        g.Artist.Ref,
				Title:      g.Artist.Name,
				Kind:       source.CollectionFolder,
				TrackCount: len(g.Tracks),
			}
		}
		return out, nil
	}
	if _, ok := findAlbum(albumsFrom(rows), ref); ok {
		return nil, nil
	}
	if _, ok := findArtist(artistsFrom(rows), ref); ok {
		return nil, nil
	}
	return nil, notFoundErr(op, "local collection "+ref.ID+" is not in the library")
}

func (b browseService) Browse(ctx context.Context, req source.BrowseRequest) (source.TrackPage, error) {
	const op = "Browse"
	if err := ctx.Err(); err != nil {
		return source.TrackPage{}, canceledErr(op, err)
	}
	collection, err := checkRefSource(req.Collection, op)
	if err != nil {
		return source.TrackPage{}, err
	}
	rows := b.source.tracks()
	var items []netease.Track
	switch collection.ID {
	case browseAllID:
		items = rows
	case browseAlbumsID, browseArtistsID:
		_, info := pageItems([]netease.Track(nil), req.Page)
		return source.TrackPage{Page: info}, nil
	default:
		if g, ok := findAlbum(albumsFrom(rows), collection); ok {
			items = g.Tracks
		} else if g, ok := findArtist(artistsFrom(rows), collection); ok {
			items = g.Tracks
		} else {
			return source.TrackPage{}, notFoundErr(op, "local collection "+collection.ID+" is not in the library")
		}
	}
	items = filterTracks(items, req.Filter)
	sortTracks(items, req.Sort)
	paged, info := pageItems(items, req.Page)
	return source.TrackPage{Items: mapTracks(paged), Page: info}, nil
}
