package app

import (
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
)

const queueRowPitch = float32(60)

var queueGrip = strokeIcon(`<path d="M9 5h.01M15 5h.01M9 12h.01M15 12h.01M9 19h.01M15 19h.01" stroke-linecap="round" stroke-width="3"/>`)

type queueDrag struct {
	revision uint64
	id       uint64
}
type queueEditState struct {
	revision uint64
	current  *netease.Track // stable across edits, changes when another entry starts
	order    []int
	tracks   []netease.Track
	ids      []uint64
	anchors  map[uint64]*ui.Handle // stationary layout boxes, never the translated cards
}

// dropAt measures the untransformed slots, not the cards sliding out of the
// way. Otherwise a card crossing the pointer makes its own drop target oscillate.
func (s *queueEditState) dropAt(c *ui.Context, ids []uint64, y float32) int {
	to, below := len(ids), -1
	for r, id := range ids {
		h := s.anchors[id]
		if h == nil {
			continue
		}
		b := h.Bounds(c)
		if b.H <= 0 {
			continue
		}
		if y < b.Y+b.H/2 {
			to = min(to, r)
		} else {
			below = max(below, r)
		}
	}
	if to == len(ids) {
		return min(below+1, len(ids))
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

// queuePane keeps the audible entry in view while editing play order. Native value dragging supplies the floating card, Escape cancellation
// and edge autoscroll; transforms animate the neighboring cards into their slots.
func (a *app) queuePane(c *ui.Context) {
	pl := a.pl
	order, at := pl.PlayOrder()
	revision := pl.QueueRevision()
	if a.queueEdit.anchors == nil || a.queueEdit.revision != revision {
		sameSong := a.queueEdit.current == pl.Current()
		// Capture immutable row data once per revision, not on each sheet or scroll frame.
		a.queueEdit = queueEditState{
			revision: revision, order: slices.Clone(order), tracks: slices.Clone(pl.Queue()),
			ids: pl.QueueEntryIDs(), anchors: make(map[uint64]*ui.Handle),
		}
		// A changed row number after editing isn't a song change. Don't scroll a
		// just-dropped card away merely because the current entry moved in the order.
		if sameSong && a.queueAt >= 0 {
			a.queueAt = at
		}
	}
	a.queueEdit.current = pl.Current()
	order, tracks, ids := a.queueEdit.order, a.queueEdit.tracks, a.queueEdit.ids
	if at >= 0 && at != a.queueAt {
		if a.queueAt < 0 {
			a.queueList.ScrollTo(at, ui.Start)
		} else {
			a.queueList.ScrollIntoView(at)
		}
		a.queueAt = at
	}
	if len(order) == 0 {
		ui.Box(c).Grow(1).Center().Children(func() { ui.Text(c, "待播清单为空").TextColor(white.Alpha(0.55)) })
		return
	}
	a.queueList.Key = func(row int) any { return queueDrag{revision, ids[row]} }
	list := ui.List(c.Key("queue"), &a.queueList, len(order)).Grow(1).Padding(8, 0, 40, 0).Gap(2).Label("待播清单")
	drag, over := ui.DragOver[queueDrag](list)
	dropped, didDrop := ui.Drop[queueDrag](list)
	from := -1
	if over && drag.revision == revision {
		from = slices.Index(ids, drag.id)
	}
	to := 0
	if from >= 0 || didDrop && dropped.revision == revision {
		_, y, _ := list.PointerPosition()
		to = a.queueEdit.dropAt(c, ids, list.LayoutBounds().Y+y)
	}
	// Snapshot the operation, then apply it after all rows have been built. No
	// retained Element/Context escapes this pass and no row iterates a mutated slice.
	moveFrom := -1
	if didDrop && dropped.revision == revision {
		moveFrom = slices.Index(ids, dropped.id)
	}
	list.Rows(func(item ui.ListRow) {
		c, r := item.Context, item.Index
		i := order[r]
		id := ids[r]
		tr := tracks[i] // menu/actions own a value, never a pointer into a resized queue
		playing := r == at
		anchor := a.queueEdit.anchors[id]
		if anchor == nil {
			anchor = &ui.Handle{}
			a.queueEdit.anchors[id] = anchor
		}
		ui.Box(c).Height(58).Bind(anchor).Children(func() {
			row := ui.ButtonBase(c.Key(i)).Fill().PaddingX(10).Gap(12).Radius(12).AlignItems(ui.Center).FocusRing(false).Label(tr.Name).
				ContextMenu(a.queueItems(tr, id, revision))
			if !phone {
				row.Drag(queueDrag{revision, id})
			}
			shift := float32(0)
			if from >= 0 {
				shift = queuePreviewOffset(r, from, to)
			}
			row.AnimatePose(ui.Pose{Y: shift}, ui.Animation{Duration: 150 * time.Millisecond})
			switch {
			case row.Dragging() || (phone && from == r):
				row.Background(white.Alpha(0.18)).Border(1, white.Alpha(0.25)).Shadow(0, 6, 20, 0, ui.Hex("#000000").Alpha(0.25)).Opacity(0.12)
			case playing:
				row.Background(white.Alpha(0.12))
			case row.Hovered():
				row.Background(white.Alpha(0.08))
			}
			if !a.canPlay(&tr) {
				row.Opacity(0.4)
			}
			row.Children(func() {
				if phone {
					// A draggable song card claims a finger before the list can
					// pan. On touch only the grip should start a reorder.
					grip := ui.Box(c.Key("grip")).Size(30, 44).Shrink(0).Center().Margin(0, -8, 0, -8)
					if !playing {
						grip.Label("拖动排序：" + tr.Name).Drag(queueDrag{revision, id})
					}
					grip.Children(func() { ui.Icon(c, queueGrip).Size(14, 20).TextColor(white.Alpha(0.35)) })
				} else {
					ui.Icon(c, queueGrip).Size(14, 20).TextColor(white.Alpha(0.35))
				}
				a.cover(c, tr.Album.PicURL, 96, 42, 7)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, tr.Name).FontSize(14).FontWeight(600).SingleLine()
					a.artistLinks(c, &tr, white.Alpha(0.55), white).FontSize(12.5).SingleLine()
				})
				ui.Text(c, clock(tr.Length())).FontSize(12).FontFeatures("tnum").TextColor(white.Alpha(0.4))
				iconButton(c.Key("remove"), iconTrash, 14, white.Alpha(0.55), "从待播清单移除："+tr.Name).OnClick(func() {
					if pl.QueueRevision() == revision {
						pl.RemoveQueueEntry(id, revision)
					}
				})
			})
			row.OnClick(func() {
				if pl.QueueRevision() == revision && a.canPlay(&tr) && !playing {
					pl.JumpEntry(id)
				}
			})
		})
	})
	if moveFrom >= 0 && pl.QueueRevision() == revision {
		pl.MoveQueueEntry(dropped.id, to, revision)
	}
}

func (a *app) queueItems(tr netease.Track, id uint64, revision uint64) func(*ui.Menu) {
	return func(m *ui.Menu) {
		// Reject an open menu after a queue replacement, including same-ID queues.
		if a.pl.QueueRevision() != revision {
			return
		}
		a.songItems(&tr, 0)(m)
		m.Separator()
		if m.Item("从待播清单移除").Chosen() && a.pl.QueueRevision() == revision {
			a.pl.RemoveQueueEntry(id, revision)
		}
	}
}
