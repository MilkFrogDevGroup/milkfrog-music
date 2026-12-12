package app

import (
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/source"
)

func newTestApp() *app {
	a := &app{
		playlists: map[source.Ref]*netease.Playlist{}, loadingPl: map[source.Ref]bool{}, plErr: map[source.Ref]string{},
		artists: map[source.Ref]*artistData{}, albums: map[source.Ref]*albumData{}, users: map[source.Ref]*userData{},
		podcasts: map[source.Ref]*podcastData{}, podcastTab: &podcastTab{}, searches: map[route]*searchData{},
		lyricAt: -1,
	}
	a.art = newArtCache(func(func()) {})
	a.queueView.At = -1
	a.pl = player.New(func(func()) {})
	a.pl.SetVolume(0.5)
	return a
}

// proTestApp is newTestApp with the professional mode on.
func proTestApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ProMode = true
	return a
}
