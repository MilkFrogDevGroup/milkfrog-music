package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
)

// queuePane draws the queue from its scene; the list, its drag and its rows
// belong to the style, which asks the app for an entry's menu.
func (a *app) queuePane(c *ui.Context) {
	e := a.env(c)
	e.Do = a.do
	e.QueueView = &a.queueView
	a.styleOf().Queue(e, a.queueScene())
}

// queueScene is the queue in play order: what each entry is, and which one
// plays.
func (a *app) queueScene() scene.Queue {
	pl := a.pl
	order, at := pl.PlayOrder()
	tracks, ids := pl.Queue(), pl.QueueEntryIDs()
	q := scene.Queue{Revision: pl.QueueRevision(), Current: at}
	if at >= 0 && at < len(ids) {
		q.CurrentID = ids[at]
	}
	q.Rows = make([]scene.QueueRow, 0, len(order))
	for r, i := range order {
		if i < 0 || i >= len(tracks) || r >= len(ids) {
			continue
		}
		tr := tracks[i]
		menu := a.songSceneMenu(&tr, 0)
		menu.Items = append(menu.Items,
			scene.MenuItem{Separator: true},
			scene.MenuItem{Label: "从待播清单移除", Action: scene.Action{
				Kind: scene.QueueRemove, Entry: ids[r], Revision: q.Revision,
			}},
		)
		q.Rows = append(q.Rows, scene.QueueRow{
			Entry:    ids[r],
			Title:    tr.Name,
			Artists:  sceneLinks(&tr, tr.Artists),
			Picture:  scene.Picture{URL: tr.Album.PicURL, PX: 96},
			Length:   clock(tr.Length()),
			Playable: a.canPlay(&tr),
			Current:  r == at,
			Menu:     menu,
		})
	}
	return q
}

// queueTrack is the song of the queue entry, for the parts of the app that
// still speak of tracks.
func (a *app) queueTrack(entry uint64) (netease.Track, bool) {
	pl := a.pl
	order, _ := pl.PlayOrder()
	tracks, ids := pl.Queue(), pl.QueueEntryIDs()
	r := slices.Index(ids, entry)
	if r < 0 || r >= len(order) || order[r] < 0 || order[r] >= len(tracks) {
		return netease.Track{}, false
	}
	return tracks[order[r]], true
}
