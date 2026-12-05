package app

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// wallPane fills Now Playing with the wall: the queue's covers under the
// song playing, and the controls along its foot. The wall itself is drawn
// by the skin; the app gives it the scene, the state the pointer moves,
// and the parts that hold its own.
func (a *app) wallPane(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool) {
	// The song starts under the tabs, which are over its left.
	top := topBar(c) + npTabsHeight
	lines, _ := a.pl.Lyrics()
	pos := a.pl.Position()
	cur := lyrics.Index(lines, pos)
	wallLyrics := lyricsScene(lines, pos, cur, 0, false, 0).Lines

	e := a.env(c)
	e.Do = a.do
	e.NowPlayingAccent = accent
	e.WallView = &a.wallState
	e.WallBackdrop = func(p *ui.Painter, full, band ui.Rect, alpha func(float32) float32) {
		a.backdropOver(p, full, band, alpha)
	}
	e.WallRadio = func(c *ui.Context) {
		if r := a.pl.Radio(); r != "" {
			a.radioChip(c, r)
		}
	}
	e.WallCover = func(c *ui.Context, size float32) ui.Element {
		box := ui.Box(c).Size(size, size).Radius(16)
		bmp := bitmap(art)
		in := artIn(box, bmp)
		if in < 1 {
			box.Background(white.Alpha(0.08))
		}
		box.Children(func() { artImage(c, bmp, 16, in) })
		return box
	}
	e.PlayerLike = func(c *ui.Context, size float32, color ui.Color) ui.Element {
		return a.likeButton(c.Key("like"), tr, size, color)
	}
	e.NowPlayingMenu = func(c *ui.Context, size float32, color ui.Color) ui.Element {
		return a.songMenu(c.Key("more"), tr, size, color)
	}
	e.PlayerScrubber = func(c *ui.Context, s skin.Scrubber) ui.Element {
		return a.scrubber(c.Key(s.Key), &a.npScrub, s.Track, s.Fill, s.Height, s.Smoke)
	}
	e.QueueMenu = a.queueMenu

	queue := a.queueScene()
	for i := range queue.Rows {
		queue.Rows[i].Picture.PX = 240
	}
	player := a.playerScene(tr)
	player.Picture.PX = 600
	a.styleOf().Wall(e, scene.Wall{
		Queue: queue, Player: player,
		Top: top, Frost: 72, Foot: 112,
		Width: w, Height: h,
		Lines: wallLyrics, Active: cur, Position: pos,
	})
	// The tabs are the app's, over the wall's left.
	reveal(npTabsRow(c, w), pointerIn || a.fullscreen).Children(func() { a.paneTabs(c) })
}
