package app

import (
	"netease-music-mygo/internal/island"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"runtime"
	"time"
)

// notchLyrics belongs to the existing notch, not a separate player or window.
// The audio player remains the only owner of transport and lyric fetching.
type notchLyrics struct {
	model                    *island.Model
	renderer                 *island.Renderer
	source                   *lyrics.Line
	loaded                   bool
	track                    *netease.Track
	loadVersion, seekVersion int
}

func (n *notch) lyricsMode() bool {
	s := n.a.settings
	return s.Notch && s.NotchLyrics && !n.hello && (runtime.GOOS != "darwin" || n.real || s.NotchVirtual)
}
func (n *notch) lyricsShown() bool {
	return n.lyricsMode() && (n.a.pl.Current() != nil || n.lyrics.renderer != nil)
}
func (n *notch) lyricsTop() float32 {
	if runtime.GOOS == "darwin" && n.real {
		return n.h0
	}
	return 0
}
func (l *notchLyrics) size() (float32, float32) {
	if l.renderer == nil {
		return 330, 80
	}
	return l.renderer.HitSize(l.model, l.model.Now)
}
func (n *notch) syncLyrics(now time.Time) {
	if !n.a.settings.Notch || !n.a.settings.NotchLyrics {
		n.lyrics = notchLyrics{}
		return
	}
	pl := n.a.pl
	tr := pl.Current()
	lines, loaded := pl.Lyrics()
	var source *lyrics.Line
	if len(lines) > 0 {
		source = &lines[0]
	}
	load, seek := pl.TimelineVersion()
	l := &n.lyrics
	if tr == nil && l.model != nil {
		l.model.Update(l.model.Position(now), false, false, now)
		return
	}
	playing := pl.Playing() && !pl.Loading()
	// A font that came in, or went, is shaped into the lines by a new
	// renderer alone.
	family := n.a.islandFamily()
	changed := l.model == nil || l.renderer == nil || l.renderer.Family() != family ||
		tr != l.track || load != l.loadVersion || source != l.source || loaded != l.loaded
	if changed {
		previous := l.model
		l.model = island.NewModel(now)
		l.model.SetLines(lines, pl.Position(), playing, now)
		if previous != nil {
			l.model.InheritHover(previous)
		}
		l.renderer = island.NewRendererWithFamily(l.model.Lines, family)
		l.model.SetWordWidths(l.renderer.WordWidths())
		l.source, l.loaded, l.track = source, loaded, tr
	} else if playing && !l.model.Playing {
		l.model.Resume(pl.Position(), now)
	} else {
		l.model.Update(pl.Position(), playing, seek != l.seekVersion, now)
	}
	l.loadVersion, l.seekVersion = load, seek
	switch {
	case !loaded:
		l.renderer.Idle = "歌词加载中…"
	case len(lines) == 0:
		l.renderer.Idle = "暂无歌词"
	default:
		l.renderer.Idle = "间奏 · 等待下一句"
	}
	if tr != nil {
		// Reuse the same decoded cover/palette as the compact player; never fetch twice.
		art := n.a.art.get(netease.Sized(tr.Album.PicURL, 96), false)
		if art != nil && !art.failed {
			l.renderer.SetArtwork(art.bmp, art.tint)
		}
	}
}
