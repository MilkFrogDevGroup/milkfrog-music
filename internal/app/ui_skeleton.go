package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Skeletons stand in for what is loading: gray blocks in its shape, which
// it takes the place of without moving anything, and over them a lighter
// band sweeping, across all the blocks of a view in step.

// shimmer is how the blocks of a skeleton look.
type shimmer struct {
	base, sheen ui.Color
	span        float32 // the width the band crosses: the window's
	still       bool    // the desktop asks for less motion: no band
}

const (
	shimmerPeriod = 1600 * time.Millisecond
	shimmerSweep  = 1100 * time.Millisecond // of the period, the band crossing; then it rests
	shimmerBand   = 260                     // DIPs
)

// pageShimmer is the shimmer of the pages, on their background.
func (a *app) pageShimmer(c *ui.Context) shimmer {
	s := shimmer{base: ui.RGBA(0, 0, 0, 0.06), sheen: ui.RGBA(0, 0, 0, 0.022)}
	if a.palette(c).Dark {
		s.base, s.sheen = white.Alpha(0.07), white.Alpha(0.13)
	}
	return s.in(c)
}

// npShimmer is the shimmer over the now playing view's backdrop.
func npShimmer(c *ui.Context) shimmer {
	return shimmer{base: white.Alpha(0.1), sheen: white.Alpha(0.2)}.in(c)
}

func (s shimmer) in(c *ui.Context) shimmer {
	s.span, _ = c.Size()
	s.still = c.Preferences().ReduceMotion
	return s
}

// paint fills r, its corners rounded by radius, as a block of the skeleton.
func (s shimmer) paint(p *ui.Painter, r ui.Rect, radius float32) {
	if s.still || r.W <= 0 {
		p.Fill(r, s.base, radius)
		return
	}
	at := time.Duration(p.Now().UnixNano() % int64(shimmerPeriod))
	if at >= shimmerSweep {
		p.Fill(r, s.base, radius)
		p.After(shimmerPeriod - at)
		return
	}
	p.AnimationFrameRate(60)
	t := float32(at) / float32(shimmerSweep)
	x := -shimmerBand/2 + t*(s.span+shimmerBand)
	if x+shimmerBand/2 < r.X || x-shimmerBand/2 > r.X+r.W {
		p.Fill(r, s.base, radius)
		return
	}
	// The band's place along the block, which it may lie partly beyond.
	along := func(x float32) float32 { return (x - r.X) / r.W }
	p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: s.base, At: along(x - shimmerBand/2)},
		{Color: s.sheen, At: along(x)},
		{Color: s.base, At: along(x + shimmerBand/2)},
	}}, radius)
}

// bone is a block of the skeleton, as big as it is laid out.
func (s shimmer) bone(c *ui.Context, radius float32) ui.Element {
	return ui.Box(c).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { s.paint(p, r, radius) })
}

// text is a line of text at size, as tall as the line and as wide as it
// is laid out, its block the height of the letters.
func (s shimmer) text(c *ui.Context, size, lineHeight float32) ui.Element {
	return ui.Box(c).Shrink(0).Height(size * lineHeight).Draw(func(p *ui.Painter, r ui.Rect) {
		h := size * 0.78
		s.paint(p, ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}, h*0.32)
	})
}

// boneWidths vary the lines of a skeleton, as the lengths of what they
// stand for do, as percentages.
var boneWidths = [...]float32{62, 44, 78, 53, 70, 38, 66, 49, 82, 57, 41, 73}

func boneWidth(i int) float32 { return boneWidths[i%len(boneWidths)] }

// Skeletons of the pages, shaped as homePage, chartsPage, trackRows and
// the cards they show.

func (a *app) homeSkeleton(c *ui.Context, s shimmer) {
	s.bone(c.Key("daily"), dailyRadius).Height(dailyHeight)
	cards := a.columns(c, 168)
	if a.profile != nil {
		a.section(c, "今日为你推荐")
		a.playlistCardsSkeleton(c.Key("rec"), s, cards, 168, false)
	}
	a.section(c, "官方榜单")
	a.chartCardsSkeleton(c, s)
	a.section(c, "推荐歌单")
	a.playlistCardsSkeleton(c.Key("featured"), s, cards*2, 168, false)
}

func (a *app) chartCardsSkeleton(c *ui.Context, s shimmer) {
	cols := min(4, max(2, a.columns(c, 260)))
	ui.Grid(c).Columns(cols).Gap(20).Children(func() {
		for i := range 4 {
			ui.Row(c.Key(i)).Gap(14).Padding(12).Radius(14).AlignItems(ui.Center).Background(a.palette(c).Hover).Children(func() {
				s.bone(c, 9).Size(84, 84)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
					s.text(c, 14, 1.3).WidthPercent(46)
					for j := range 3 {
						s.text(c, 12, 1.3).WidthPercent(boneWidth(i*3 + j))
					}
				})
			})
		}
	})
}

// playlistCardsSkeleton is n of playlistCard's cards, in columns at least
// min DIPs wide, with a line for how often they update if freq.
func (a *app) playlistCardsSkeleton(c *ui.Context, s shimmer, n int, min float32, freq bool) {
	ui.Grid(c).Columns(a.columns(c, min)).GapX(20).GapY(28).Children(func() {
		for i := range n {
			ui.Column(c.Key(i)).Gap(10).AlignItems(ui.Stretch).Children(func() {
				s.bone(c, 10).AspectRatio(1)
				ui.Column(c).Gap(0).Children(func() {
					s.text(c, 13, 1.35).WidthPercent(92)
					s.text(c, 13, 1.35).WidthPercent(boneWidth(i))
				})
				if freq {
					s.text(c, 12, 1.3).WidthPercent(40).Margin(-6, 0, 0, 0)
				}
			})
		}
	})
}

// trackSkeleton is trackRows while its tracks load: rows of blocks under
// the header, which may hold blocks of its own.
func (a *app) trackSkeleton(c *ui.Context, s shimmer, covers bool, header func(c *ui.Context)) {
	w, h := c.Size()
	wide := w-a.sideWidth() > 820
	top, bottom := a.insets(c)
	a.underTop, a.underBottom = false, true
	// Playlists, artists and albums list their songs as the phone's compact
	// rows, without the sidebar through which a desktop page is inset.
	compact := phone && (a.route.page == pagePlaylist || a.route.page == pageArtist || a.route.page == pageAlbum)
	inset, gap := a.pageInset(), float32(pageGap)
	rows := max(8, int(h/54))
	if compact {
		inset, gap, rows = 0, 0, max(8, int(h/65))
	}
	ui.Column(c.Key("skeleton")).Grow(1).Padding(top+gap, inset, bottom+32, inset).Children(func() {
		a.startMark(c)
		header(c)
		for i := range rows {
			if compact {
				phoneCollectionSongSkeleton(c, s, i)
				continue
			}
			if a.route.page == pagePodcast {
				programSkeleton(c, s, i)
				continue
			}
			ui.Row(c.Key(i)).Height(54).Shrink(0).PaddingX(12).Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(26).Center().Children(func() { s.text(c, 13, 1.3).Width(12) })
				if covers {
					s.bone(c, 6).Size(38, 38)
				}
				ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
					s.text(c, 14, 1.3).WidthPercent(boneWidth(i) * 0.8)
					s.text(c, 12.5, 1.3).WidthPercent(boneWidth(i+5) * 0.55)
				})
				if wide {
					ui.Box(c).Grow(2).Basis(0).MinWidth(0).Children(func() {
						s.text(c, 12.5, 1.3).WidthPercent(boneWidth(i+3) * 0.8)
					})
				}
				ui.Box(c).Size(32, 32)
				ui.Row(c).Width(44).Justify(ui.End).Children(func() { s.text(c, 12.5, 1.3).Width(30) })
			})
		}
	})
}

// phoneCollectionSongSkeleton is phoneCollectionSong while the tracks load:
// its 43 DIP cover, name and artist, then the time and the menu.
func phoneCollectionSongSkeleton(c *ui.Context, s shimmer, i int) {
	ui.Row(c.Key(i)).FillWidth().Height(65).Shrink(0).PaddingX(12).Gap(6).AlignItems(ui.Center).Children(func() {
		s.bone(c, 5).Size(43, 43).Margin(0, 5, 0, 0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			s.text(c, 14, 1.3).WidthPercent(38 + boneWidth(i)*0.3)
			s.text(c, 10.5, 1.3).WidthPercent(20 + boneWidth(i+5)*0.3)
		})
		s.text(c, 10, 1.3).Width(20)
		ui.Box(c).Size(22, 18).Shrink(0)
	})
}

// programSkeleton is programRow while a podcast's episodes load.
func programSkeleton(c *ui.Context, s shimmer, i int) {
	ui.Row(c.Key(i)).Height(60).Shrink(0).PaddingX(12).Gap(14).AlignItems(ui.Center).Children(func() {
		s.bone(c, 6).Size(40, 40)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			s.text(c, 13.5, 1.3).WidthPercent(boneWidth(i) * 0.7)
			s.text(c, 12, 1.3).WidthPercent(boneWidth(i+4) * 0.4)
		})
		ui.Box(c).Size(32, 32)
		s.text(c, 12, 1.3).Width(38)
	})
}

// collectionHeaderSkeleton is collectionHeaderPhone while a playlist, an
// artist or an album loads: the same compact cover, title, metadata and
// two lines of description.
func (a *app) collectionHeaderSkeleton(c *ui.Context, s shimmer, artist bool) {
	size, radius := float32(76), float32(9)
	if artist {
		size, radius = 68, 34
	}
	ui.Column(c).FillWidth().Padding(20, 16, 16, 16).Gap(13).Children(func() {
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
			s.bone(c, radius).Size(size, size)
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				s.text(c, 9, 1.35).Width(34)
				s.text(c, 23, 1.08).WidthPercent(62)
				s.text(c, 11, 1.3).WidthPercent(46)
			})
		})
		ui.Column(c).Gap(3).Children(func() {
			s.text(c, 12, 1.6).WidthPercent(88)
			s.text(c, 12, 1.6).WidthPercent(61)
		})
	})
}

// phoneTrackHeadingSkeleton is phoneTrackHeading while its list loads.
func phoneTrackHeadingSkeleton(c *ui.Context, s shimmer) {
	ui.Row(c).FillWidth().Padding(8, 16, 13, 16).Gap(7).AlignItems(ui.Center).Children(func() {
		s.text(c, 19, 1.3).Width(46)
		s.text(c, 12, 1.3).Width(14)
		ui.Spacer(c)
		// The menu's three dots, as wide as they read and no taller.
		s.bone(c, 2).Size(15, 4)
		s.bone(c, 22).Size(76, 40)
	})
}

// playlistHeaderSkeleton is playlistHeader while the playlist loads.
func (a *app) playlistHeaderSkeleton(c *ui.Context, s shimmer) {
	if phone {
		a.collectionHeaderSkeleton(c, s, false)
		phoneTrackHeadingSkeleton(c, s)
		return
	}
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		s.bone(c, 14).Size(212, 212)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			s.text(c, 12, 1.3).Width(36)
			s.text(c, 30, 1.2).WidthPercent(48)
			s.text(c, 13, 1.3).Width(180)
			ui.Column(c).Margin(2, 0, 0, 0).Children(func() {
				s.text(c, 12.5, 1.45).WidthPercent(78)
				s.text(c, 12.5, 1.45).WidthPercent(52)
			})
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				s.bone(c, 18).Size(92, 36)
				s.bone(c, 18).Size(120, 36)
			})
		})
	})
}

// Skeletons of the now playing view.

// commentSkeleton is n of commentRow's comments.
func commentSkeleton(c *ui.Context, s shimmer, n int) {
	for i := range n {
		ui.Row(c.Key(i)).Padding(12).Gap(12).AlignItems(ui.Start).Children(func() {
			s.bone(c, 17).Size(34, 34)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
				s.text(c, 13, 1.3).Width(60 + boneWidth(i))
				ui.Column(c).Children(func() {
					s.text(c, 15, 1.55).WidthPercent(94)
					if i%3 != 2 {
						s.text(c, 15, 1.55).WidthPercent(boneWidth(i + 2))
					}
				})
				s.text(c, 11.5, 1.3).Width(96)
			})
		})
	}
}

// lyricsSkeleton is lyricsPane's lines while they load.
func lyricsSkeleton(c *ui.Context, s shimmer) {
	ui.Column(c).Gap(6).Padding(0, 8, 0, 0).Children(func() {
		for i := range 7 {
			ui.Box(c.Key(i)).Padding(10, 12).Children(func() {
				s.text(c, 30, 1.25).WidthPercent(boneWidth(i+1) * 0.9)
			})
		}
	})
}

// stageSkeleton is stageLine's words while the lyrics load.
func stageSkeleton(c *ui.Context, s shimmer, f, w float32) {
	ui.Row(c).Wrap().Justify(ui.Center).AlignItems(ui.Center).Padding(0, w*0.1).Gap(f * 0.35).Children(func() {
		for i, n := range []float32{2.2, 1.3, 3.1, 1.8} {
			s.bone(c.Key(i), f*0.22).Size(f*n, f*0.85)
		}
	})
}

// qrSkeleton fills a QR code's room with what looks like one, at its
// size, its quiet zone pad: three finders, and modules between them.
func qrSkeleton(c *ui.Context, s shimmer, pad float32) ui.Element {
	return ui.Box(c).Draw(func(p *ui.Painter, r ui.Rect) {
		const n = 25
		cell := (min(r.W, r.H) - 2*pad) / n
		x0, y0 := r.X+(r.W-cell*n)/2, r.Y+(r.H-cell*n)/2
		at := func(x, y, w, h int) ui.Rect {
			return ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: float32(w) * cell, H: float32(h) * cell}
		}
		finder := func(x, y int) bool { return (x < 8 || x >= n-8) && y < 8 || x < 8 && y >= n-8 }
		for _, f := range [][2]int{{0, 0}, {n - 7, 0}, {0, n - 7}} {
			x, y := f[0], f[1]
			for _, e := range []ui.Rect{at(x, y, 7, 1), at(x, y+6, 7, 1), at(x, y+1, 1, 5), at(x+6, y+1, 1, 5)} {
				s.paint(p, e, 0)
			}
			s.paint(p, at(x+2, y+2, 3, 3), cell*0.4)
		}
		// Modules, a run of them at a time, in a fixed pattern.
		for y := range n {
			run := -1
			for x := 0; x <= n; x++ {
				h := uint32(x*73856093^y*19349663) * 2654435761
				on := x < n && !finder(x, y) && h>>29 < 4
				switch {
				case on && run < 0:
					run = x
				case !on && run >= 0:
					s.paint(p, at(run, y, x-run, 1), cell*0.3)
					run = -1
				}
			}
		}
	})
}

// podcastHeaderSkeleton is podcastHeader while the podcast loads: its
// cover over the page on a phone, beside it on a desktop.
func (a *app) podcastHeaderSkeleton(c *ui.Context, s shimmer) {
	if !phone {
		a.playlistHeaderSkeleton(c, s)
		return
	}
	ui.Column(c).AlignItems(ui.Center).Gap(6).Padding(4, 0, 14, 0).Children(func() {
		s.bone(c, 12).Size(150, 150)
		s.text(c, 11, 1.3).Width(58).Margin(6, 0, 0, 0)
		s.text(c, 22, 1.2).WidthPercent(52)
		s.text(c, 12.5, 1.3).WidthPercent(42)
		s.text(c, 12.5, 1.3).WidthPercent(78)
		ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
			s.bone(c, 18).Size(84, 36)
			s.bone(c, 18).Size(96, 36)
		})
	})
	a.sectionSkeleton(c, s)
}

// sectionSkeleton is section while the page under it loads.
func (a *app) sectionSkeleton(c *ui.Context, s shimmer) {
	ui.Row(c).AlignItems(ui.Center).Gap(7).Margin(a.m().sectionTop, 0, 14, 0).Children(func() {
		s.bone(c, 7).Size(21, 14)
		s.text(c, 19, 1.3).Width(46)
	})
}
