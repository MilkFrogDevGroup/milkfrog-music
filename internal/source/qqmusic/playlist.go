package qqmusic

import (
	"context"
	"errors"
	"strconv"

	"milkfrog-music/internal/source"
)

func (*Source) GetPlaylist(ctx context.Context, r source.Ref, page source.PageRequest) (*source.PlaylistDetail, error) {
	s, err := savedSession()
	if err != nil {
		return nil, err
	}
	return s.playlist(ctx, r, page)
}
func (s *session) playlist(ctx context.Context, r source.Ref, page source.PageRequest) (*source.PlaylistDetail, error) {
	id, err := playlistID(r)
	if err != nil {
		return nil, err
	}
	if id >= chartBase {
		return chartDetail(ctx, id-chartBase, page)
	}
	off := max(0, page.Offset)
	limit := page.Limit
	if limit <= 0 {
		limit = 30
	}
	var out source.PlaylistDetail
	for done := 0; done < limit; {
		var d struct {
			Dirinfo struct {
				Title, Desc, Picurl string
				Songnum             int
				Listennum           int64
				HostNick            string `json:"host_nick"`
			}
			Songs []song `json:"songlist"`
			Total int    `json:"total_song_num"`
		}
		err := s.rpc(ctx, "music.srfDissInfo.DissInfo", "CgiGetDiss", map[string]any{"disstid": id, "dirid": 0, "song_begin": off + done, "song_num": min(limit-done, 100), "tag": 1}, &d)
		if err != nil {
			return nil, err
		}
		total := max(d.Total, d.Dirinfo.Songnum)
		out.Playlist = source.Playlist{Ref: r, Title: d.Dirinfo.Title, Description: d.Dirinfo.Desc, CoverURL: d.Dirinfo.Picurl, TrackCount: total, PlayCount: d.Dirinfo.Listennum, Owner: source.User{Name: d.Dirinfo.HostNick}}
		out.Tracks.Items = append(out.Tracks.Items, tracks(d.Songs)...)
		done += len(d.Songs)
		out.Tracks.Page = source.PageInfo{Offset: off, Limit: limit, Total: total, HasMore: off+done < total}
		if len(d.Songs) == 0 || !out.Tracks.Page.HasMore {
			break
		}
	}
	return &out, nil
}
func (*Source) GetRecommend(ctx context.Context, r source.RecommendRequest) (*source.Recommendation, error) {
	out := &source.Recommendation{Kind: r.Kind}
	switch r.Kind {
	case source.RecommendDaily:
		s, err := savedSession()
		if err != nil {
			return nil, err
		}
		if s == nil {
			return nil, &source.SourceError{Source: source.SourceQQMusic, Op: "每日30首", Code: source.CodeUnauthorized, Err: errors.New("请先登录 QQ 音乐")}
		}
		var d struct {
			Shelves []struct {
				Niches []struct {
					Cards []struct {
						Subtype int
						ID      string
					} `json:"v_card"`
				} `json:"v_niche"`
			} `json:"v_shelf"`
		}
		if err := s.rpc(ctx, "music.recommend.RecommendFeed", "get_recommend_feed", map[string]any{}, &d); err != nil {
			return nil, err
		}
		for _, sh := range d.Shelves {
			for _, n := range sh.Niches {
				for _, c := range n.Cards {
					if c.Subtype == 510 {
						list, err := s.playlist(ctx, ref(c.ID), source.PageRequest{Limit: 30})
						if err != nil {
							return nil, err
						}
						out.Tracks = list.Tracks.Items
						return out, nil
					}
				}
			}
		}
		return nil, errors.New("QQ 音乐尚未返回今天的每日30首")
	case source.RecommendHome:
		var d struct {
			List []struct {
				Playlist struct {
					Basic struct {
						TID         int64
						Title, Desc string
						SongCount   int   `json:"song_cnt"`
						PlayCount   int64 `json:"play_cnt"`
						Cover       struct {
							URL string `json:"medium_url"`
						}
					}
				}
			}
		}
		n := r.Count
		if n == 0 {
			n = r.Page.Limit
		}
		if err := (*session)(nil).rpc(ctx, "music.playlist.PlaylistSquare", "GetRecommendFeed", map[string]any{"From": max(0, r.Page.Offset), "Size": pageLimit(n)}, &d); err != nil {
			return nil, err
		}
		for _, row := range d.List {
			p := row.Playlist.Basic
			if p.TID > 0 {
				out.Playlists = append(out.Playlists, source.Playlist{Ref: ref(strconv.FormatInt(p.TID, 10)), Title: p.Title, Description: p.Desc, CoverURL: p.Cover.URL, PlayCount: p.PlayCount, TrackCount: p.SongCount})
			}
		}
		return out, nil
	default:
		return nil, unsupported("GetRecommend")
	}
}
