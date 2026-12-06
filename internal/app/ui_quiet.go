package app

import (
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
)

// Through the quiet parts of a song, its intro, an interlude or its outro,
// the lyrics dim, and one of its hot comments (热评) rises in where they
// were, down the lyrics pane or in the middle of the stage, with who wrote
// it and how many liked it, giving way as the singing comes back. A long quiet shows a few, one after another; a song without
// lyrics shows them all along. A click on one opens the comments. The
// listener turns them on (settings.HotComments).

// quietFaded is how much of the words shows under a hot comment.
const quietFaded = 0.06

const (
	quietLeast = 8 * time.Second         // the shortest quiet a comment shows in
	quietLead  = 1200 * time.Millisecond // into the quiet before it shows
	quietTail  = 1000 * time.Millisecond // before the singing, it is gone
	quietSlot  = 10 * time.Second        // about how long each shows in a long quiet
	quietRunes = 140                     // the longest comment shown
)

// quietState is the quiet parts of the song Now Playing shows, and the
// comment shown in one, kept as it fades away.
type quietState struct {
	track  int64
	lines  int // how many lines they were found among
	quiets []lyrics.Quiet
}

// quietComment returns the hot comment to show at pos, nil for none, and
// how long until that changes, 0 for never.
func (a *app) quietComment(tr *netease.Track, lines []lyrics.Line, loaded bool, pos time.Duration) (*netease.Comment, time.Duration) {
	if !a.settings.HotComments {
		return nil, 0
	}
	qs := &a.quiet
	if qs.track != tr.ID || qs.lines != len(lines) || qs.quiets == nil {
		qs.track, qs.lines = tr.ID, len(lines)
		qs.quiets = lyrics.Quiets(lines, tr.Length(), quietLeast)
		if len(lines) == 0 && loaded && tr.Length() >= quietLeast {
			qs.quiets = []lyrics.Quiet{{From: 0, To: tr.Length()}}
		}
		if qs.quiets == nil {
			qs.quiets = []lyrics.Quiet{}
		}
	}
	var hot []*netease.Comment
	if cs := &a.comments; cs.track == tr.ID {
		for i := range cs.hot {
			if n := utf8.RuneCountInString(cs.hot[i].Content); n > 0 && n <= quietRunes {
				hot = append(hot, &cs.hot[i])
			}
		}
	}
	if len(hot) == 0 {
		return nil, 0
	}
	shown := 0 // the comments the quiets before showed
	for _, q := range qs.quiets {
		from, to := q.From+quietLead, q.To-quietTail
		if pos < from {
			return nil, from - pos
		}
		// As many as fit about a slot each, sharing the quiet evenly.
		slots := max(1, int((to-from+quietSlot/2)/quietSlot))
		each := (to - from) / time.Duration(slots)
		if pos < to {
			slot := min(int((pos-from)/each), slots-1)
			next := to
			if slot+1 < slots {
				next = from + time.Duration(slot+1)*each
			}
			return hot[(shown+slot)%len(hot)], next - pos
		}
		shown += slots
	}
	return nil, 0
}

// hotComment is the comment a quiet part of the song shows, as the scene
// carries it, and asks for the frame where the next one starts.
func (a *app) hotComment(c *ui.Context, tr *netease.Track, lines []lyrics.Line, loaded bool, pos time.Duration) *scene.HotComment {
	cm, next := a.quietComment(tr, lines, loaded, pos)
	if a.pl.Playing() && next > 0 {
		c.After(next + 20*time.Millisecond)
	}
	if cm == nil {
		return nil
	}
	likes := ""
	if cm.LikedCount > 0 {
		likes = count(cm.LikedCount)
	}
	return &scene.HotComment{
		ID: cm.ID, Text: cm.Content, Author: cm.User.Nickname, Avatar: cm.User.AvatarURL, Likes: likes,
		Open: scene.Action{Kind: scene.OpenComments},
	}
}
