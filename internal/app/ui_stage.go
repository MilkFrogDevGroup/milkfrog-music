package app

import (
	"math"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/artcolor"
	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// The stage shows lyrics as Folia's classic visualizer does: one line at a
// time, its words scattered a little, each springing in as it is sung,
// lighting up with a glow, then settling and drifting. Everything follows
// from where playback is, so seeking shows the same frame playing would.

// stageLight returns the color the stage lights its words, sparks and
// guides with: the cover's own, made bright enough to glow over the
// backdrop, so a gray cover glows white and a blue one blue; accent
// stands in while there is no cover.
func stageLight(art *artwork, accent ui.Color) ui.Color {
	if art == nil || art.failed {
		return accent
	}
	return artcolor.ClampLightness(art.tint, .8, 1)
}

// stagePane draws the stage, and the bar under it, from what plays.
func (a *app) stagePane(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color) {
	lines, loaded := a.pl.Lyrics()
	w, _ := c.Size()
	f := min(64, max(36, w*0.045))
	e := a.env(c)
	e.Do = a.do
	e.StageLight = stageLight(art, accent)
	e.StageQuiet = func(c *ui.Context, el ui.Element) (float32, bool) {
		return a.quietShown(c, el, tr, lines, loaded)
	}
	e.StageCard = func(c *ui.Context, dim, f, w float32) { a.stageQuiet(c, dim, f, w) }
	e.StageSkeleton = func(c *ui.Context, f, w float32) { stageSkeleton(c, npShimmer(c), f, w) }
	e.PlayerLike = func(c *ui.Context, size float32, color ui.Color) ui.Element {
		return a.likeButton(c.Key("like"), tr, size, color)
	}
	e.NowPlayingMenu = func(c *ui.Context, size float32, color ui.Color) ui.Element {
		return a.songMenu(c.Key("more"), tr, size, color)
	}
	e.PlayerScrubber = func(c *ui.Context, s skin.Scrubber) ui.Element {
		return a.scrubber(c.Key(s.Key), &a.npScrub, s.Track, s.Fill, s.Height, s.Smoke)
	}
	a.styleOf().Stage(e, a.stageScene(tr, lines, loaded, f))
}

// stageScene converts what plays and its words into what a skin draws.
func (a *app) stageScene(tr *netease.Track, lines []lyrics.Line, loaded bool, f float32) scene.Stage {
	pos := a.pl.Position()
	cur := lyrics.Index(lines, pos)
	return scene.Stage{
		Lines:    lyricsScene(lines, pos, cur, f, false, 0).Lines,
		Loaded:   loaded,
		Position: pos,
		Active:   cur,
		Size:     f,
		Style:    a.settings.StageStyle,
		Sparks:   a.settings.StageSparks,
		Player:   a.playerScene(tr),
	}
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

// lineRandom is a small random number generator seeded by a line and a word,
// so a line is laid out the same way every time it shows.
func lineRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return float32(x - math.Floor(x))
}
