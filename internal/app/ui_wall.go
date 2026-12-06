package app

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
)

// wallPane fills Now Playing with the wall: the queue's covers under the
// song playing, and the controls along its foot. The wall itself is drawn
// by the skin; the app gives it the scene, the state the pointer moves,
// and the parts that hold its own.
func (a *app) wallPane(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool) {
	// The song starts under the tabs, which are over its left.
	top := a.topBar(c) + npTabsHeight
	lines, _ := a.pl.Lyrics()
	pos := a.pl.Position()
	cur := lyrics.Index(lines, pos)
	wallLyrics := lyricsScene(lines, true, tr.ID, pos, cur, 0, false, 0).Lines

	e := a.env(c)
	e.Do = a.do
	e.NowPlayingAccent = accent
	e.WallView = &a.wallState
	e.WallBackdrop = func(p *ui.Painter, full, band ui.Rect, alpha func(float32) float32) {
		a.backdropOver(p, full, band, alpha)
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
	queue := a.queueScene()
	for i := range queue.Rows {
		queue.Rows[i].Picture.PX = 240
	}
	player := a.playerScene(tr)
	player.Picture.PX = 600
	var radio *scene.Radio
	if r := a.pl.Radio(); r != "" {
		radio = &scene.Radio{Name: radioLabel(r), Heart: r == heartRadio, Exit: scene.Action{Kind: scene.ExitRadio}}
	}
	a.styleOf().Wall(e, scene.Wall{
		Queue: queue, Player: player,
		Top: top, Frost: 72, Foot: 112,
		Width: w, Height: h,
		Lines: wallLyrics, Active: cur, Position: pos, Radio: radio,
	})
	// The tabs are the app's, over the wall's left.
	reveal(npTabsRow(c, a.topBar(c), w), pointerIn || a.fullscreen).Children(func() { a.paneTabs(c) })
}
