package classic

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// queueRowPitch is how far apart the rows of the queue sit, for the rows
// sliding out of a dragged entry's way.
const queueRowPitch = float32(60)

type queueDrag struct {
	revision uint64
	entry    uint64
}

// queueDropAt measures the untransformed slots, not the cards sliding out
// of the way. Otherwise a card crossing the pointer makes its own drop
// target oscillate.
func queueDropAt(e *skin.Env, q scene.Queue, y float32) int {
	to, below := len(q.Rows), -1
	for r, row := range q.Rows {
		b := e.QueueView.Anchor(row.Entry).Bounds(e.Context)
		if b.H <= 0 {
			continue
		}
		if y < b.Y+b.H/2 {
			to = min(to, r)
		} else {
			below = max(below, r)
		}
	}
	if to == len(q.Rows) {
		return min(below+1, len(q.Rows))
	}
	return to
}

func queuePreviewOffset(row, from, to int) float32 {
	if to > from {
		to--
	}
	switch {
	case row > from && row <= to:
		return -queueRowPitch
	case row >= to && row < from:
		return queueRowPitch
	}
	return 0
}

// queuePane is the list of what plays next, in order: an entry drags to a
// new place, pressing it plays it, and its menu has the rest. On touch only
// the grip starts a reorder, so the list can still pan.
func queuePane(e *skin.Env, q scene.Queue) ui.Element {
	ctx := e.Context
	white := ui.RGB(255, 255, 255)
	st := e.QueueView
	if st == nil {
		st = &skin.QueueState{At: -1}
	}
	st.Sync(q.Revision, q.Current, q.CurrentID)
	if len(q.Rows) == 0 {
		return ui.Box(ctx).Grow(1).Center().Children(func() {
			ui.Text(ctx, "待播清单为空").TextColor(white.Alpha(0.55))
		})
	}
	st.List.Key = func(row int) any { return queueDrag{q.Revision, q.Rows[row].Entry} }
	list := ui.List(ctx.Key("queue"), &st.List, len(q.Rows)).Grow(1).Padding(8, 0, 40, 0).Gap(2).Label("待播清单")
	drag, over := ui.DragOver[queueDrag](list)
	dropped, didDrop := ui.Drop[queueDrag](list)
	from := -1
	if over && drag.revision == q.Revision {
		from = slices.IndexFunc(q.Rows, func(r scene.QueueRow) bool { return r.Entry == drag.entry })
	}
	to := 0
	if from >= 0 || didDrop && dropped.revision == q.Revision {
		_, y, _ := list.PointerPosition()
		to = queueDropAt(e, q, list.LayoutBounds().Y+y)
	}
	list.Rows(func(item ui.ListRow) {
		c, r := item.Context, item.Index
		row := q.Rows[r]
		playing := r == q.Current
		shift := float32(0)
		if from >= 0 {
			shift = queuePreviewOffset(r, from, to)
		}
		ui.Box(c).Height(58).Bind(st.Anchor(row.Entry)).Children(func() {
			btn := ui.ButtonBase(c.Key(row.Entry)).Fill().PaddingX(10).Gap(12).Radius(12).AlignItems(ui.Center).FocusRing(false).Label(row.Title).
				ContextMenu(queueMenu(e, row.Entry, q.Revision))
			if e.Platform != skin.Phone {
				btn.Drag(queueDrag{q.Revision, row.Entry})
			}
			btn.AnimatePose(ui.Pose{Y: shift}, ui.Animation{Duration: 150 * time.Millisecond})
			switch {
			case btn.Dragging() || (e.Platform == skin.Phone && from == r):
				btn.Background(white.Alpha(0.18)).Border(1, white.Alpha(0.25)).Shadow(0, 6, 20, 0, ui.Hex("#000000").Alpha(0.25)).Opacity(0.12)
			case playing:
				btn.Background(white.Alpha(0.12))
			case btn.Hovered():
				btn.Background(white.Alpha(0.08))
			}
			if !row.Playable {
				btn.Opacity(0.4)
			}
			btn.Children(func() {
				if e.Platform == skin.Phone {
					grip := ui.Box(c.Key("grip")).Size(30, 44).Shrink(0).Center().Margin(0, -8, 0, -8)
					if !playing {
						grip.Label("拖动排序：" + row.Title).Drag(queueDrag{q.Revision, row.Entry})
					}
					grip.Children(func() {
						ui.Icon(c, e.Icon(skin.IconGrip)).Size(14, 20).TextColor(white.Alpha(0.35))
					})
				} else {
					ui.Icon(c, e.Icon(skin.IconGrip)).Size(14, 20).TextColor(white.Alpha(0.35))
				}
				e.Thumb(c, skin.Cover{URL: row.Picture.URL, PX: row.Picture.PX}, 42, 7)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, row.Title).FontSize(14).FontWeight(600).SingleLine()
					queueArtists(e, row.Artists, white.Alpha(0.55), white).FontSize(12.5).SingleLine()
				})
				ui.Text(c, row.Length).FontSize(12).FontFeatures("tnum").TextColor(white.Alpha(0.4))
				queueRemove(e, c, row.Title, white.Alpha(0.55), scene.Action{
					Kind: scene.QueueRemove, Entry: row.Entry, Revision: q.Revision,
				})
			})
			btn.OnClick(func() {
				if !playing && row.Playable {
					e.Do(scene.Action{Kind: scene.QueueJump, Entry: row.Entry, Revision: q.Revision})
				}
			})
		})
	})
	if didDrop && dropped.revision == q.Revision {
		e.Do(scene.Action{
			Kind: scene.QueueMove, Entry: dropped.entry, Revision: q.Revision,
			Target: scene.Target{Index: to},
		})
	}
	return list
}

func queueMenu(e *skin.Env, entry, revision uint64) func(*ui.Menu) {
	if e.QueueMenu == nil {
		return nil
	}
	return e.QueueMenu(entry, revision)
}

func queueArtists(e *skin.Env, artists []scene.Link, color, hover ui.Color) ui.Element {
	return nowPlayingArtists(e, artists, scene.Link{}, color, hover)
}

func queueRemove(e *skin.Env, c *ui.Context, title string, color ui.Color, action scene.Action) ui.Element {
	b := ui.ButtonBase(c.Key("remove")).Size(30, 30).Center().Radius(999).Label("从待播清单移除：" + title).TextColor(color)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, e.Icon(skin.IconTrash)).Size(14, 14) })
	b.OnClick(func() { e.Do(action) })
	return b
}
