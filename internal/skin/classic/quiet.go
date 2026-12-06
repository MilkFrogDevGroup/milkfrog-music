package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// Through the quiet parts of a song, its intro, an interlude or its outro,
// the words dim, and one of its hot comments rises in where they were, with
// who wrote it and how many liked it, giving way as the singing comes back.

// quietFaded is how much of the words shows under a hot comment.
const quietFaded = 0.06

// hotState is the comment kept while it fades away, and the one that came
// before it.
type hotState struct {
	track int64
	seen  int64
	has   bool
	fresh bool
	cm    scene.HotComment
}

// quietDim animates the hot comment into el, the words, and reports how far
// in it is. It keeps the comment on stage while it fades out, and asks for
// the frames that bring the next one in.
func quietDim(c *ui.Context, el ui.Element, track int64, q *scene.HotComment) (*hotState, float32) {
	st := ui.Local(el, "hot", func() hotState { return hotState{} })
	if st.track != track {
		st.track, st.has, st.fresh, st.seen = track, false, false, 0
	}
	if q != nil {
		if !st.has || st.cm.ID != q.ID {
			st.fresh = true
		}
		st.cm, st.has, st.seen = *q, true, q.ID
	}
	to := float32(1)
	if q == nil {
		to = 0
	}
	return st, el.AnimateTo("quiet", to, ui.Animation{Duration: 600 * time.Millisecond})
}

// hotCard draws the hot comment kept, its words at size, as far in as dim;
// place puts it where it goes.
func hotCard(e *skin.Env, st *hotState, dim, size float32, place func(ui.Element)) {
	if dim <= 0.01 || !st.has {
		return
	}
	c := e.Context
	card := ui.ButtonBase(c.Key("quiet")).Column().AlignItems(ui.Start).
		Padding(16, 12).Gap(14).Radius(14).FocusRing(false).Label("查看评论")
	place(card)
	// Each comment rises in on its own as it takes the last one's place.
	if st.fresh {
		card.Jump("in", 0)
		st.fresh = false
	}
	in := card.AnimateTo("in", 1, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}})
	card.Opacity(min(dim, max(0, in))).Translate(0, (1-in)*16)
	if card.Hovered() {
		card.Background(white.Alpha(0.06))
	}
	card.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).TextColor(white.Alpha(0.5)).Children(func() {
			ui.Icon(c, e.Icon(skin.IconComment)).Size(14, 14)
			ui.Text(c, "热评").FontSize(12.5).FontWeight(700).LetterSpacing(0.6)
		})
		ui.Text(c, st.cm.Text).FontSize(size).FontWeight(600).LineHeight(1.5).TextColor(white.Alpha(0.92)).MaxLines(6)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			av := e.Thumb(c, skin.Cover{URL: st.cm.Avatar, PX: 66}, 22, 11)
			av.Background(white.Alpha(0.1))
			ui.Text(c, st.cm.Author).FontSize(13).TextColor(white.Alpha(0.6)).SingleLine().Shrink(1).MinWidth(0)
			if st.cm.Likes != "" {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Margin(0, 0, 0, 6).TextColor(white.Alpha(0.45)).Children(func() {
					ui.Icon(c, e.Icon(skin.IconThumb)).Size(13, 13)
					ui.Text(c, st.cm.Likes).FontSize(12).FontFeatures("tnum")
				})
			}
		})
	})
	if card.Clicked() && st.cm.Open.Valid() {
		e.Do(st.cm.Open)
	}
}

// lyricsQuiet is the hot comment of the lyrics pane, down from its top.
func lyricsQuiet(e *skin.Env, st *hotState, dim, top float32) {
	hotCard(e, st, dim, 22, func(card ui.Element) { card.Absolute().Top(top).Left(0).Right(24) })
}

// stageQuiet is the hot comment in the middle of the stage, w wide, its
// words sung at f.
func stageQuiet(e *skin.Env, st *hotState, dim, f, w float32) {
	if dim <= 0.01 || !st.has {
		return
	}
	c := e.Context
	ui.Column(c.Key("quiet-stage")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
		hotCard(e, st, dim, min(34, max(24, f*0.55)), func(card ui.Element) { card.Width(min(760, w*0.6)) })
	})
}
