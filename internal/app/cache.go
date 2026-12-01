package app

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"

	"milkfrog-music/internal/analysis"
	"milkfrog-music/internal/loudness"
	"milkfrog-music/internal/player"
)

// newSongCache returns the cache of songs played, in the app's cache
// directory, or nil without one.
func newSongCache(mb int, youtubeOnly bool) *player.Cache {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return nil
	}
	folder := "songs"
	if youtubeOnly {
		folder = "songs-youtube-prefetch-accept"
	}
	return player.NewCache(filepath.Join(dir, folder), int64(mb)<<20)
}

// newAnalysisStore returns where what was heard of each song is kept,
// beside the songs, or nil without a cache directory.
func newAnalysisStore() *analysis.Store {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return nil
	}
	return analysis.NewStore(filepath.Join(dir, "analysis"))
}

// newLoudnessStore keeps exact audio-content measurements apart from beats.
func newLoudnessStore() *loudness.Store {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return nil
	}
	return loudness.NewStore(filepath.Join(dir, "loudness"))
}

// applyCacheLimit gives the cache the limit the settings say.
func (a *app) applyCacheLimit() {
	if cache := a.pl.Cache; cache != nil {
		limit := int64(a.settings.CacheMB) << 20
		go func() {
			cache.SetLimit(limit)
			a.measureCache()
		}()
	}
}

// measureCache finds how much the cache takes, on a goroutine, for the
// settings to show.
func (a *app) measureCache() {
	cache := a.pl.Cache
	if cache == nil {
		return
	}
	go func() {
		n := cache.Size()
		a.post(func() {
			a.cacheUsed = n
			if a.settingsWin != nil {
				a.settingsWin.Invalidate()
			}
		})
	}()
}

func (a *app) clearCache() {
	if cache := a.pl.Cache; cache != nil {
		a.cacheUsed = 0
		go func() {
			cache.Clear()
			a.measureCache()
		}()
	}
}

// cacheUsage says how much the cache takes, once measured.
func (a *app) cacheUsage() string {
	switch n := a.cacheUsed; {
	case n < 0:
		return "正在计算已用空间…"
	case n >= 1<<30:
		return fmt.Sprintf("已用 %.1f GB", float64(n)/(1<<30))
	default:
		return fmt.Sprintf("已用 %d MB", n>>20)
	}
}
