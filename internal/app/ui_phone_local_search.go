package app

import (
	"context"
	"errors"
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

// Local collections have opaque refs and no cloud account or follow actions.
// Keep their identity intact instead of feeding them into numeric cloud profiles.
func phoneLocalSearchRoute(r route) bool {
	return phone && r.ref.Source == source.SourceLocal && (r.page == pageAlbum || r.page == pageArtist)
}

type localSearchDetail struct {
	loading    bool
	err        error
	title, art string
	tracks     []catalogTrack
}

func readLocalSearchDetail(ctx context.Context, src source.MusicSource, r route) (localSearchDetail, error) {
	d := localSearchDetail{}
	req := source.PageRequest{Limit: 1000}
	if r.page == pageArtist {
		artist, err := src.GetArtist(ctx, r.ref)
		if err != nil {
			return d, err
		}
		if artist == nil {
			return d, errors.New("missing local artist")
		}
		d.title, d.art = artist.Artist.Name, artist.Artist.AvatarURL
	}
	for {
		var songs source.TrackPage
		if r.page == pageAlbum {
			album, err := src.GetAlbum(ctx, r.ref, req)
			if err != nil {
				return d, err
			}
			if album == nil {
				return d, errors.New("missing local album")
			}
			d.title, d.art, songs = album.Album.Title, album.Album.CoverURL, album.Tracks
		} else {
			var err error
			songs, err = src.GetArtistTracks(ctx, source.ArtistTracksRequest{Artist: r.ref, Page: req})
			if err != nil {
				return d, err
			}
		}
		d.tracks = append(d.tracks, aggregateTracks(songs.Items)...)
		if !songs.Page.HasMore || len(songs.Items) == 0 {
			return d, nil
		}
		req.Offset += len(songs.Items)
	}
}

func (a *app) loadPhoneLocalDetail(r route) {
	slot := &localSearchDetail{loading: true}
	a.phoneLocalDetail = slot
	go func() {
		ctx := context.Background()
		src, err := source.DefaultRegistry().Lookup(ctx, r.ref.Source)
		var d localSearchDetail
		if err == nil {
			d, err = readLocalSearchDetail(ctx, src, r)
		}
		d.err = err
		a.post(func() { *slot = d })
	}()
}
func (a *app) phoneLocalDetailPage(c *ui.Context) {
	d := a.phoneLocalDetail
	if d == nil || d.loading {
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	if d.err != nil {
		a.centered(c, "本地音乐加载失败", func() { a.loadPhoneLocalDetail(a.route) })
		return
	}
	kind := "本地专辑"
	artist := a.route.page == pageArtist
	if artist {
		kind = "本地歌手"
	}
	a.trackRows(c, d.tracks, true, func(c *ui.Context) {
		a.styleOf().Collection(a.env(c), skin.Collection{Kind: kind, Title: d.title, Cover: skin.Cover{URL: d.art, PX: 240}, Round: artist, Compact: true})
		a.phoneTrackHeading(c, "歌曲", d.tracks, nil)
	})
}
