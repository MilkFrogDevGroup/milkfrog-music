package qqmusic

import (
	"context"
	"errors"
	"strconv"

	"milkfrog-music/internal/source"
)

// A public playlist ID (tid) is not the owner's directory number (dirId).
type directory struct {
	TID                             int64
	DirID                           int
	DirName, PicURL, BigPicURL, Uin string
	SongNum                         int
	Invalid                         bool
}

func (s *session) directories(ctx context.Context) ([]directory, error) {
	var data struct {
		Lists []directory `json:"v_playlist"`
	}
	if err := s.rpc(ctx, "music.musicasset.PlaylistBaseRead", "GetPlaylistByUin", map[string]any{"uin": s.ID.String()}, &data); err != nil {
		return nil, err
	}
	if data.Lists == nil {
		return nil, errors.New("QQ 音乐未返回歌单目录")
	}
	out := data.Lists[:0]
	for _, d := range data.Lists {
		if d.Uin != s.ID.String() || d.Invalid || d.TID <= 0 || d.TID >= chartBase || d.DirID <= 0 || (d.DirID > 201 && d.DirID <= 206) {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

func (d directory) playlist() source.Playlist {
	cover := d.BigPicURL
	if cover == "" {
		cover = d.PicURL
	}
	return source.Playlist{Ref: ref(strconv.FormatInt(d.TID, 10)), Title: d.DirName, CoverURL: cover, TrackCount: d.SongNum, IsLiked: d.DirID == 201}
}

// AddToPlaylist resolves the destination again under the same account used for the write.
func (*Source) AddToPlaylist(ctx context.Context, owner, playlist, track source.Ref, numericID int64) (bool, error) {
	return writeOwnedTrack(ctx, owner, playlist, track, numericID, addToList)
}

// SetFavorite is the only operation allowed to touch the special heart directory.
func (*Source) SetFavorite(ctx context.Context, owner, playlist, track source.Ref, numericID int64, on bool) (bool, error) {
	op := addFavorite
	if !on {
		op = removeFavorite
	}
	return writeOwnedTrack(ctx, owner, playlist, track, numericID, op)
}

// Keep raw transport errors (possibly containing URLs) out of the UI.
type playlistFailure struct {
	stage string
	err   error
}

func (f *playlistFailure) Unwrap() error { return f.err }
func (f *playlistFailure) Error() string { return f.PlaylistMessage() }
func (f *playlistFailure) PlaylistMessage() string {
	msg := "QQ 音乐" + f.stage
	var api *apiError
	switch {
	case errors.As(f.err, &api):
		return msg + "失败（错误码 " + strconv.Itoa(api.code) + "）"
	case errors.Is(f.err, context.DeadlineExceeded):
		return msg + "超时，请刷新歌单确认"
	case f.err == nil:
		return msg
	default:
		return msg + "失败，请稍后重试"
	}
}

type playlistOp int

const (
	addToList playlistOp = iota
	addFavorite
	removeFavorite
)

func writeOwnedTrack(ctx context.Context, owner, playlist, track source.Ref, numericID int64, op playlistOp) (bool, error) {
	s, err := savedSession()
	if err != nil {
		return false, &playlistFailure{"读取账号", err}
	}
	if s == nil || owner != ref(s.ID.String()) {
		return false, &playlistFailure{"账号已变更，请重新选择歌单", nil}
	}
	return s.writeTrack(ctx, playlist, track, numericID, op)
}

func (s *session) writeTrack(ctx context.Context, playlist, track source.Ref, numericID int64, op playlistOp) (bool, error) {
	tid, err := playlistID(playlist)
	if err != nil || tid >= chartBase || track.Source != source.SourceQQMusic || track.ID == "" || numericID <= 0 {
		return false, errors.New("QQ 音乐歌单或歌曲无效")
	}
	dirs, err := s.directories(ctx)
	if err != nil {
		return false, &playlistFailure{"读取歌单目录", err}
	}
	dir := 0
	for _, d := range dirs {
		if d.TID == tid {
			if dir != 0 || (d.DirID == 201) != (op != addToList) {
				return false, &playlistFailure{"歌单目录不匹配，未写入", nil}
			}
			dir = d.DirID
		}
	}
	if dir == 0 {
		return false, &playlistFailure{"未找到自己的歌单，请刷新", nil}
	}
	t, err := s.detail(ctx, track)
	if err != nil {
		return false, &playlistFailure{"核对歌曲版本", err}
	}
	if t.ID != numericID || t.Type == nil || *t.Type < 0 {
		return false, &playlistFailure{"歌曲版本不匹配，未写入", nil}
	}
	var data struct {
		RetCode       *int
		Code, SubCode int
		Result        struct {
			SongList []struct {
				SongID                 *int64
				Existed                *int
				Code, SubCode, RetCode int
			}
		}
	}
	method := "AddSonglist"
	if op == removeFavorite {
		method = "DelSonglist"
	}
	// Resolve the public tid locally. The web write endpoint expects the
	// account's directory number and the same web context as the profile.
	key, token := s.webAuth()
	comm := map[string]any{"ct": 20, "cv": 4747474, "format": "json", "platform": "yqq.json", "uin": s.ID.String(), "authst": key, "g_tk": token, "tmeLoginType": s.Type}
	err = requestWithSession(ctx, "music.musicasset.PlaylistDetailWrite", method, comm, map[string]any{
		"dirId": dir, "v_songInfo": []map[string]any{{"songId": t.ID, "songType": *t.Type}},
	}, &data, s)
	if err != nil {
		return false, &playlistFailure{"写入歌单", err}
	}
	reject := func(code int) (bool, error) { return false, &playlistFailure{"写入歌单", &apiError{method, code}} }
	if data.RetCode != nil && *data.RetCode != 0 {
		return reject(*data.RetCode)
	}
	if data.Code != 0 {
		return reject(data.Code)
	}
	if data.SubCode != 0 {
		return reject(data.SubCode)
	}
	unknown := &playlistFailure{"未确认操作结果，请刷新歌单查看", nil}
	if len(data.Result.SongList) > 1 {
		return false, unknown
	}
	if len(data.Result.SongList) == 1 {
		item := data.Result.SongList[0]
		for _, code := range []int{item.Code, item.SubCode, item.RetCode} {
			if code != 0 {
				return reject(code)
			}
		}
		if item.SongID != nil && *item.SongID != t.ID {
			return false, unknown
		}
		// Some successful adds omit retCode, returning only the per-song status.
		if op != removeFavorite && item.Existed != nil {
			switch *item.Existed {
			case 0, 1:
				return *item.Existed == 1, nil
			default:
				return false, unknown
			}
		}
	}
	if op == removeFavorite && data.RetCode != nil {
		return false, nil
	}
	// Never replay a write with a missing acknowledgement. Only a positive
	// ID + MID match confirms an add; absence on one page proves nothing.
	if op != removeFavorite {
		pl, err := s.playlist(ctx, playlist, source.PageRequest{Limit: 100})
		if err == nil {
			for _, item := range pl.Tracks.Items {
				if item.Ref == track && item.NumericID == numericID {
					return false, nil
				}
			}
		}
	}
	return false, unknown
}
