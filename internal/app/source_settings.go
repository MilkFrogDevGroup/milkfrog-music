package app

import (
	"context"
	"errors"
	"log"

	"milkfrog-music/internal/source"
)

// setMusicSourceEnabled turns a music source on or off and saves the order with it.
func (a *app) setMusicSourceEnabled(id source.SourceID, enabled bool) {
	reg := source.DefaultRegistry()
	previous := reg.ActiveID()
	if err := reg.SetSourceEnabled(context.Background(), id, enabled); err != nil {
		log.Printf("source settings: %v", err)
		var se *source.SourceError
		if errors.As(err, &se) && se.Code == source.CodeConfig {
			a.toast = "至少保留一个音源"
		} else {
			a.toast = "音源设置保存失败"
		}
	} else {
		a.activeSourceChanged(previous)
	}
	a.invalidateSettings()
	a.redraw()
}

// moveMusicSource moves a source one place in the listener's order.
func (a *app) moveMusicSource(id source.SourceID, delta int) {
	reg := source.DefaultRegistry()
	all := reg.OrderedSources()
	from := -1
	for i, info := range all {
		if info.ID == id {
			from = i
			break
		}
	}
	if from < 0 {
		return
	}
	a.reorderMusicSource(from, from+delta)
}

// reorderMusicSource moves the source at one place to another, as dragging
// its row asks.
func (a *app) reorderMusicSource(from, to int) {
	reg := source.DefaultRegistry()
	all := reg.OrderedSources()
	if from < 0 || from >= len(all) || to < 0 || to >= len(all) || from == to {
		return
	}
	if err := reg.MoveSource(context.Background(), from, to); err != nil {
		log.Printf("source settings: %v", err)
		a.toast = "音源顺序保存失败"
	}
	a.invalidateSettings()
	a.redraw()
}

// enabledSourceCount says how many music sources the settings page has on.
func enabledSourceCount() int {
	return len(source.DefaultRegistry().EnabledSources())
}
