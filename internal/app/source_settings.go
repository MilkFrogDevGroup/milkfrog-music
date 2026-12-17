package app

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"

	"milkfrog-music/internal/player"
	"milkfrog-music/internal/source"
)

type musicSource struct {
	source.SourceInfo
	on bool
}

func streamOnly(id source.SourceID) bool {
	return id == source.SourceKuwo || id == source.SourceYouTube
}

// Keep providers without a catalogue out of the home switcher, but give them
// real slots in the same order as public and private catalogues.
func musicSourceOrder(catalogs []source.SourceInfo, saved string) []source.SourceInfo {
	all := append(slices.Clone(catalogs), source.SourceInfo{ID: source.SourceKuwo, DisplayName: "酷我音乐"}, source.SourceInfo{ID: source.SourceYouTube, DisplayName: "YouTube"})
	if saved == "" {
		return all
	}
	if saved == "youtube" {
		saved = "youtube,kuwo"
	}
	remaining := make(map[source.SourceID]source.SourceInfo, len(all))
	for _, info := range all {
		remaining[info.ID] = info
	}
	order := make([]source.SourceInfo, 0, len(all))
	for _, id := range strings.Split(saved, ",") {
		if info, ok := remaining[source.SourceID(id)]; ok {
			order = append(order, info)
			delete(remaining, info.ID)
		}
	}
	for _, info := range all {
		if _, ok := remaining[info.ID]; ok {
			order = append(order, info)
		}
	}
	return order
}

func (a *app) musicSources() []musicSource {
	reg := source.DefaultRegistry()
	enabled := map[source.SourceID]bool{source.SourceKuwo: !a.settings.KuwoOff, source.SourceYouTube: a.settings.YouTube}
	for _, info := range reg.EnabledSources() {
		enabled[info.ID] = true
	}
	order := musicSourceOrder(reg.OrderedSources(), a.settings.SourceOrder)
	items := make([]musicSource, 0, len(order))
	for _, info := range order {
		items = append(items, musicSource{info, enabled[info.ID]})
	}
	return items
}

// Workers get an immutable policy. The enabled order also keys prepared audio
// and memoized streams, so switching a provider off invalidates old lookups.
func (a *app) musicPolicy() player.ExportOptions {
	var order []string
	enabled := make(map[source.SourceID]bool)
	for _, item := range a.musicSources() {
		if item.on {
			order = append(order, string(item.ID))
			enabled[item.ID] = true
		}
	}
	return player.ExportOptions{
		Quality: a.settings.Quality, Order: strings.Join(order, ","),
		Unlock: true, YouTube: enabled[source.SourceYouTube],
		Enabled: func(id source.SourceID) bool { return enabled[id] },
	}
}

func (a *app) enabledSourceCount() int {
	n := len(source.DefaultRegistry().EnabledSources())
	if a.settings.YouTube {
		n++
	}
	if !a.settings.KuwoOff {
		n++
	}
	return n
}

func (a *app) setMusicSourceEnabled(id source.SourceID, enabled bool) {
	reg := source.DefaultRegistry()
	previous := reg.ActiveID()
	var err error
	if streamOnly(id) {
		s := &a.settings
		kuwoOff, youtube := s.KuwoOff, s.YouTube
		if id == source.SourceKuwo {
			s.KuwoOff = !enabled
		} else {
			s.YouTube = enabled
		}
		if err = s.save(); err != nil {
			s.KuwoOff, s.YouTube = kuwoOff, youtube
		}
	} else {
		err = reg.SetSourceEnabled(context.Background(), id, enabled)
	}
	if err != nil {
		log.Printf("source settings: %v", err)
		var se *source.SourceError
		if errors.As(err, &se) && se.Code == source.CodeConfig {
			a.toast = "至少保留一个可浏览的音源"
		} else {
			a.toast = "音源设置保存失败"
		}
	} else {
		a.configurePlaybackCredentials()
		a.activeSourceChanged(previous)
		a.pl.PlaybackSettingsChanged()
	}
	a.invalidateSettings()
	a.redraw()
}

// A catalogue move saves both orders through the registry's persistence
// callback. Crossing only stream providers does not change catalogue indices.
func (a *app) reorderMusicSource(from, to int) {
	all := a.musicSources()
	if from < 0 || from >= len(all) || to < 0 || to >= len(all) || from == to {
		return
	}
	catalogIndex := func(pos int) int {
		n := 0
		for _, info := range all[:pos] {
			if !streamOnly(info.ID) {
				n++
			}
		}
		return n
	}
	item := all[from]
	oldIndex := catalogIndex(from)
	all = slices.Insert(slices.Delete(all, from, from+1), to, item)
	newIndex := catalogIndex(to)
	ids := make([]string, len(all))
	for i, info := range all {
		ids[i] = string(info.ID)
	}
	old := a.settings.SourceOrder
	a.settings.SourceOrder = strings.Join(ids, ",")
	var err error
	if !streamOnly(item.ID) && oldIndex != newIndex {
		err = source.DefaultRegistry().MoveSource(context.Background(), oldIndex, newIndex)
	} else {
		err = a.settings.save()
	}
	if err != nil {
		a.settings.SourceOrder = old
		log.Printf("source settings: %v", err)
		a.toast = "音源顺序保存失败"
	} else {
		a.configurePlaybackCredentials()
		a.pl.PlaybackSettingsChanged()
	}
	a.invalidateSettings()
	a.redraw()
}
