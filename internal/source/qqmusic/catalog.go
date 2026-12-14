package qqmusic

import (
	"context"
	"errors"
	"strconv"

	"milkfrog-music/internal/source"
)

func catalogParam(r source.Ref, midKey, idKey string) (map[string]any, error) {
	if r.Source != source.SourceQQMusic || r.ID == "" {
		return nil, errors.New("QQ 音乐目录标识无效")
	}
	if id, e := strconv.ParseInt(r.ID, 10, 64); e == nil {
		return map[string]any{idKey: id}, nil
	}
	return map[string]any{midKey: r.ID}, nil
}
func (*Source) GetAlbum(ctx context.Context, r source.Ref, p source.PageRequest) (*source.AlbumDetail, error) {
	params, err := catalogParam(r, "albumMid", "albumID")
	if err != nil {
		return nil, err
	}
	off := max(0, p.Offset)
	limit := p.Limit
	if limit <= 0 {
		limit = 30
	}
	var out source.AlbumDetail
	for loaded := 0; loaded < limit; {
		var d struct {
			TotalNum int
			SongList []struct{ SongInfo song }
		}
		params["begin"] = off + loaded
		params["num"] = pageLimit(limit - loaded)
		if err := (*session)(nil).rpc(ctx, "music.musichallAlbum.AlbumSongList", "GetAlbumSongList", params, &d); err != nil {
			return nil, err
		}
		for _, row := range d.SongList {
			t := row.SongInfo.track()
			if t.Ref.ID != "" && t.Album != nil {
				out.Album = *t.Album
				out.Album.Artists = t.Artists
				out.Tracks.Items = append(out.Tracks.Items, t)
			}
		}
		loaded += len(d.SongList)
		out.Album.TrackCount = d.TotalNum
		out.Tracks.Page = source.PageInfo{Offset: off, Limit: limit, Total: d.TotalNum, HasMore: off+loaded < d.TotalNum}
		if !out.Tracks.Page.HasMore || len(d.SongList) == 0 {
			break
		}
	}
	return &out, nil
}
func singerPage(ctx context.Context, r source.Ref, p source.PageRequest) (source.Artist, source.TrackPage, error) {
	var page source.TrackPage
	var ar source.Artist
	params, err := catalogParam(r, "singermid", "singerid")
	if err != nil {
		return ar, page, err
	}
	params["sin"] = p.Offset
	params["num"] = pageLimit(p.Limit)
	params["sort"] = 5
	var d struct {
		Songs  []song `json:"songlist"`
		Singer struct {
			MID, Name string
			ID        int64
		} `json:"singer_info"`
		Brief string `json:"singer_brief"`
		Total int    `json:"total_song"`
	}
	err = (*session)(nil).rpc(ctx, "music.web_singer_info_svr", "get_singer_detail_info", params, &d)
	if err != nil {
		return ar, page, err
	}
	ar = source.Artist{Ref: ref(d.Singer.MID), NumericID: d.Singer.ID, Name: d.Singer.Name, Description: d.Brief, AvatarURL: "https://y.gtimg.cn/music/photo_new/T001R500x500M000" + d.Singer.MID + ".jpg"}
	page = source.TrackPage{Items: tracks(d.Songs), Page: source.PageInfo{Offset: p.Offset, Limit: pageLimit(p.Limit), Total: d.Total, HasMore: p.Offset+len(d.Songs) < d.Total}}
	return ar, page, nil
}
func (*Source) GetArtist(ctx context.Context, r source.Ref) (*source.ArtistDetail, error) {
	ar, p, err := singerPage(ctx, r, source.PageRequest{Limit: 50})
	if err != nil {
		return nil, err
	}
	return &source.ArtistDetail{Artist: ar, TopTracks: p.Items}, nil
}
func (*Source) GetArtistTracks(ctx context.Context, r source.ArtistTracksRequest) (source.TrackPage, error) {
	_, p, e := singerPage(ctx, r.Artist, r.Page)
	return p, e
}

// Chart IDs and playlist IDs share a numeric UI route but use different QQ services.
const chartBase int64 = 1 << 48

type chart struct {
	TopID                                 int64
	Title, FrontPicURL, Intro, UpdateTips string
	ListenNum                             int64
	TotalNum                              int
	Song                                  []struct{ Title, SingerName string }
}

func (c chart) playlist() source.Playlist {
	return source.Playlist{Ref: ref(strconv.FormatInt(chartBase+c.TopID, 10)), Title: c.Title, CoverURL: c.FrontPicURL, Description: c.Intro, PlayCount: c.ListenNum, TrackCount: c.TotalNum, UpdateFrequency: c.UpdateTips}
}
func (*Source) GetCharts(ctx context.Context) ([]source.Chart, error) {
	var d struct{ Group []struct{ Toplist []chart } }
	if err := (*session)(nil).rpc(ctx, "musicToplist.ToplistInfoServer", "GetAll", map[string]any{}, &d); err != nil {
		return nil, err
	}
	var out []source.Chart
	for _, g := range d.Group {
		for _, c := range g.Toplist {
			if c.TopID <= 0 {
				continue
			}
			item := source.Chart{Playlist: c.playlist()}
			for _, v := range c.Song {
				item.TopTracks = append(item.TopTracks, source.Track{Title: v.Title, Artists: []source.Artist{{Name: v.SingerName}}})
			}
			out = append(out, item)
		}
	}
	return out, nil
}
func chartDetail(ctx context.Context, id int64, p source.PageRequest) (*source.PlaylistDetail, error) {
	out := &source.PlaylistDetail{}
	limit := p.Limit
	if limit <= 0 {
		limit = 30
	}
	off := max(0, p.Offset)
	for done := 0; done < limit; {
		var d struct {
			Data         chart
			SongInfoList []song
		}
		err := (*session)(nil).rpc(ctx, "musicToplist.ToplistInfoServer", "GetDetail", map[string]any{"topId": id, "offset": off + done, "num": pageLimit(limit - done)}, &d)
		if err != nil {
			return nil, err
		}
		out.Playlist = d.Data.playlist()
		out.Tracks.Items = append(out.Tracks.Items, tracks(d.SongInfoList)...)
		done += len(d.SongInfoList)
		out.Tracks.Page = source.PageInfo{Limit: limit, Offset: off, Total: d.Data.TotalNum, HasMore: off+done < d.Data.TotalNum}
		if len(d.SongInfoList) == 0 || !out.Tracks.Page.HasMore {
			break
		}
	}
	return out, nil
}
