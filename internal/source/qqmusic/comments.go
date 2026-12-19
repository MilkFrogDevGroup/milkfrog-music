package qqmusic

import (
	"context"
	"strconv"
	"time"

	"milkfrog-music/internal/source"
)

type comment struct {
	CmID, Nick, Avatar, Content, SeqNo string
	PraiseNum                          int
	PubTime                            int64
}

func mapComments(rows []comment) []source.Comment {
	out := make([]source.Comment, 0, len(rows))
	for _, r := range rows {
		if r.CmID != "" {
			out = append(out, source.Comment{Ref: ref(r.CmID), Content: r.Content, CreatedAt: time.Unix(r.PubTime, 0), Author: source.User{Name: r.Nick, AvatarURL: r.Avatar}, LikeCount: r.PraiseNum})
		}
	}
	return out
}
func (s *Source) List(ctx context.Context, subject source.Ref, p source.PageRequest) (source.CommentPage, error) {
	var page source.CommentPage
	t, err := s.GetTrack(ctx, subject)
	if err != nil {
		return page, err
	}
	return s.ListSongComments(ctx, t.NumericID, p)
}

// ListSongComments uses the numeric song ID already present in the playback queue.
func (*Source) ListSongComments(ctx context.Context, id int64, p source.PageRequest) (source.CommentPage, error) {
	var page source.CommentPage
	hot := 0
	if p.Offset == 0 {
		hot = 1
	}
	// The comment service rejects the catalogue default of 30 (code 10000).
	n := min(pageLimit(p.Limit), 20)
	var d struct {
		CommentList struct {
			Comments       []comment
			HasMore, Total int
		}
		CommentList2 struct{ Comments []comment }
	}
	err := (*session)(nil).rpc(ctx, "music.globalComment.CommentReadServer", "GetNewCommentList", map[string]any{"BizType": 1, "BizId": strconv.FormatInt(id, 10), "PageSize": n, "PageNum": p.Offset / n, "LastCommentSeqNo": p.Cursor, "FromCommentId": "", "WithHot": hot}, &d)
	if err != nil {
		return page, err
	}
	page.Latest = mapComments(d.CommentList.Comments)
	if hot == 1 {
		page.Hot = mapComments(d.CommentList2.Comments)
	}
	page.Page = source.PageInfo{Total: d.CommentList.Total, Offset: p.Offset, Limit: n}
	if k := len(d.CommentList.Comments); k > 0 {
		cursor := d.CommentList.Comments[k-1].SeqNo
		page.Page.HasMore = d.CommentList.HasMore != 0 && cursor != "" && cursor != p.Cursor
		page.Page.NextCursor = cursor
	}
	return page, nil
}
func (*Source) SetLiked(context.Context, source.Ref, source.Ref, bool) error {
	return unsupported("SetLiked")
}
