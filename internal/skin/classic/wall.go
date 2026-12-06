package classic

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// The wall lays the queue out as a wall of its covers, under the song
// playing: dragged, it moves every way and, thrown, glides on; swiped
// across the trackpad, it follows the fingers; a click on a cover plays
// it. Where the wall meets the song above, its covers fade into a frost
// as they go under it.

// The wall's covers, the gaps between them, and how far one is from the
// next.
const (
	wallTile  = 112
	wallGap   = 14
	wallPitch = wallTile + wallGap
)

// wallGlide is how the wall glides on once thrown, and to the song
// playing.
var wallGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 800 * time.Millisecond}}

// photoLayout is how the wall lays out its covers in an area: as many
// columns as rows, and the offsets it rests at, within bounds.
type photoLayout struct {
	cols, rows int
	bounds     ui.Rect
}

// layWall lays n covers out in an area w×h, keeping the first row top
// down from the area's top, out of the frost, and the last foot up from
// its foot, above the controls. A long queue makes a wall wider than tall,
// and wider than the area, which the pointer then moves along both axes;
// a short one is centered, as wide as it needs.
func layWall(n int, w, h, top, foot float32) photoLayout {
	const pad = 48
	fit := max(1, int((w-2*pad+wallGap)/wallPitch))
	cols := max(min(n, fit), int(math.Ceil(math.Sqrt(float64(n)*2.5))))
	cols = max(1, min(cols, n))
	rows := (n + cols - 1) / cols
	cw, ch := float32(cols)*wallPitch-wallGap, float32(rows)*wallPitch-wallGap
	b := ui.Rect{X: w - pad - cw, W: cw + 2*pad - w, Y: h - foot - ch, H: ch + top + foot - h}
	if b.W < 0 {
		b.X, b.W = (w-cw)/2, 0
	}
	if b.H < 0 {
		b.Y, b.H = top, 0
	}
	return photoLayout{cols, rows, b}
}

// clamp returns p held within the offsets the wall rests at.
func (l photoLayout) clamp(p ui.Point) ui.Point {
	b := l.bounds
	return ui.Point{X: max(b.X, min(p.X, b.X+b.W)), Y: max(b.Y, min(p.Y, b.Y+b.H))}
}

// cell returns where the cover of the i-th song is on the wall.
func (l photoLayout) cell(i int) ui.Point {
	return ui.Point{X: float32(i%l.cols) * wallPitch, Y: float32(i/l.cols) * wallPitch}
}

// centre returns the offset that brings the i-th song's cover to the
// middle of the area w×h between top and foot, as near as the wall goes.
func (l photoLayout) centre(i int, w, h, top, foot float32) ui.Point {
	at := l.cell(i)
	return l.clamp(ui.Point{X: w/2 - at.X - wallTile/2, Y: (top+h-foot)/2 - at.Y - wallTile/2})
}

// shows reports whether the i-th song's cover is wholly in the area w×h
// between top and foot, with the wall at off.
func (l photoLayout) shows(i int, off ui.Point, w, h, top, foot float32) bool {
	at := l.cell(i)
	x, y := off.X+at.X, off.Y+at.Y
	return x >= 0 && x+wallTile <= w && y >= top && y+wallTile <= h-foot
}

// wallPane fills Now Playing with the wall, the song playing over it and
// the controls along its foot.
func wallPane(e *skin.Env, s scene.Wall) ui.Element {
	w, h := s.Width, s.Height
	top := s.Top
	songH := min(max(h*0.36, 200), 320)
	wallY := top + songH - s.Frost/2
	root := ui.Box(e.Context.Key("wall-root")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough()
	root.Children(func() {
		wall(e, s, wallY)
		// Up into the frost, covers blur more and more and fade into the
		// backdrop, painted again over them, opaque by the frost's top: there
		// it shows what shows above it, so that no edge does.
		ui.Box(e.Context.Key("wall-frost")).Absolute().Top(wallY).Left(0).Right(0).Height(s.Frost).PassThrough().
			Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{From: ui.RGB(0, 0, 0), To: ui.Transparent, Angle: 180}}).
			Draw(func(p *ui.Painter, r ui.Rect) {
				if e.WallBackdrop != nil {
					e.WallBackdrop(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 {
						return 1 - smoothstep(0.1, 0.85, t)
					})
				}
			})
		// Down under the controls, they blur and fade most of the way, for
		// the controls to read over them.
		ui.Box(e.Context.Key("wall-foot")).Absolute().Left(0).Right(0).Bottom(0).Height(s.Foot).PassThrough().
			Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: ui.RGB(0, 0, 0), To: ui.Transparent, Angle: 0}}).
			Draw(func(p *ui.Painter, r ui.Rect) {
				if e.WallBackdrop != nil {
					e.WallBackdrop(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 { return 0.7 * smoothstep(0, 0.9, t) })
				}
			})
		wallSong(e, s, songH)
		wallBar(e, s)
	})
	return root
}

// wallSong is the song playing, over the wall: its cover, which breathes
// as Now Playing's does, its name, and the line of its lyrics sung, with
// the next.
func wallSong(e *skin.Env, s scene.Wall, songH float32) {
	body := s.Player
	size := songH - 48
	ui.Row(e.Context.Key("wall-song")).Absolute().Top(s.Top).Left(0).Right(0).Height(songH).Padding(0, 72).Gap(36).
		Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		// Not Now Playing's cover, which the pointer tilts and flings: here
		// the wall is what the pointer moves.
		cov := ui.Box(e.Context.Key(body.Title)).Size(size, size).Radius(16).Shadow(0, 24, 50, -12, ui.RGBA(0, 0, 0, 0.55))
		scale := float32(1)
		if !body.Playing {
			scale = 0.92
		}
		cov.AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
		cov.Children(func() {
			if e.WallCover != nil {
				e.WallCover(e.Context, size)
			} else {
				e.Thumb(e.Context, skin.Cover{URL: body.Picture.URL, PX: body.Picture.PX}, size, 16)
			}
		})
		ui.Column(e.Context).Width(440).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			if s.Radio != nil {
				radioChip(e, *s.Radio)
			}
			ui.Row(e.Context).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(e.Context, body.Title).FontSize(26).FontWeight(800).LetterSpacing(-0.4).SingleLine().Shrink(1).MinWidth(0)
				if body.Like.Valid() {
					e.Style.Like(e, skin.Like{On: body.Like.On, Enabled: body.Like.Enabled, Size: 20, Color: white.Alpha(0.7), Toggle: body.Like.Toggle})
				}
				if len(body.Menu.Items) > 0 {
					moreButton(e, 20, white.Alpha(0.7), body.Menu).Margin(0, -8, 0, 0)
				}
			})
			nowPlayingArtists(e, body.Artists, body.Album, white.Alpha(0.6), white).FontSize(14).SingleLine()
			if len(s.Lines) == 0 {
				return
			}
			cur := s.Active
			// Redraw as the next line begins.
			if body.Playing && cur+1 < len(s.Lines) {
				e.Context.After(s.Lines[cur+1].At - s.Position + 20*time.Millisecond)
			}
			sung := ""
			if cur >= 0 {
				sung = s.Lines[cur].Text
			}
			ui.Text(e.Context, sung).FontSize(17).FontWeight(700).TextColor(white.Alpha(0.85)).MaxLines(2).Margin(14, 0, 0, 0)
			if cur+1 < len(s.Lines) {
				ui.Text(e.Context, s.Lines[cur+1].Text).FontSize(14).FontWeight(600).TextColor(white.Alpha(0.38)).SingleLine()
			}
		})
	})
}

// radioChip says which radio plays, over the title: a click on it leaves
// the radio, playing on the song.
func radioChip(e *skin.Env, r scene.Radio) {
	icon, exit := skin.IconRadio, "退出私人 FM"
	if r.Heart {
		icon, exit = skin.IconHeartFill, "退出心动模式"
	}
	c := e.Context
	chip := ui.ButtonBase(c.Key("radio-chip")).Gap(5).Padding(3, 6, 3, 8).Margin(0, 0, 4, -8).Radius(999).
		AlignItems(ui.Center).AlignSelf(ui.Start).FocusRing(false).Label(exit).Tooltip(exit)
	bg, fg, cross := ui.Transparent, white.Alpha(0.6), float32(0.5)
	if chip.Hovered() {
		bg, fg, cross = white.Alpha(0.12), white.Alpha(0.85), 1
	}
	chip.Background(chip.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).TextColor(fg)
	chip.Children(func() {
		ui.Icon(c, e.Icon(icon)).Size(12, 12)
		ui.Text(c, r.Name).FontSize(11.5).FontWeight(700).LetterSpacing(0.3)
		ui.Icon(c, e.Icon(skin.IconX)).Size(11, 11).Opacity(cross)
	})
	if chip.Clicked() && r.Exit.Valid() {
		e.Do(r.Exit)
	}
}

// wall lays the queue's covers out in an area from y down to the window's
// foot, w×h, its first row top down from the area's top and its last foot
// above its foot, frost the height of the frost over its top.
func wall(e *skin.Env, s scene.Wall, y float32) {
	ctx := e.Context
	ws := e.WallView
	if ws == nil {
		ws = &skin.WallState{}
	}
	w, h := s.Width, s.Height-y
	queue := s.Queue.Rows
	l := layWall(len(queue), w, h, s.Frost, s.Foot)
	playing := -1
	if s.Player.HasTrack && len(queue) > 0 {
		playing = 0 // the player keeps its current occurrence at the queue head
	}
	// Shown, the wall brings the song playing to its middle; after, it
	// glides to the next as little as shows it, unless held.
	if s.Queue.CurrentID != 0 && ws.Track != int64(s.Queue.CurrentID) && playing >= 0 {
		if ws.Track == 0 {
			ws.Pan, ws.Off = ui.Point{}, l.centre(playing, w, h, s.Frost, s.Foot)
		} else if !l.shows(playing, addPoint(ws.Shown, ws.Pan), w, h, s.Frost, s.Foot) {
			ws.Off = subPoint(l.centre(playing, w, h, s.Frost, s.Foot), ws.Pan)
		}
		ws.Track = int64(s.Queue.CurrentID)
	}

	// Covers go only into the frost, never past it over the song: the area
	// clips them, standing still as they move in it.
	area := ui.Box(ctx.Key("wall")).Absolute().Top(y).Left(0).Right(0).Bottom(0).Clip()
	// The trackpad and the wheel move it at once: the fingers carry it,
	// and their momentum, as far as it goes.
	area.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll {
			return false
		}
		ws.Off = ws.Shown // a glide stops where it shows
		at := addPoint(ws.Shown, ws.Pan)
		ws.Pan = subPoint(l.clamp(ui.Point{X: at.X - ev.DX, Y: at.Y - ev.DY}), ws.Shown)
		return true
	})
	area.Children(func() {
		bounds := l.bounds
		bounds.X -= ws.Pan.X
		bounds.Y -= ws.Pan.Y
		plane := ui.Box(ctx.Key("wall-plane")).Absolute().Top(0).Left(0).
			Size(float32(l.cols)*wallPitch, float32(l.rows)*wallPitch).
			Translate(ws.Pan.X, ws.Pan.Y).
			Draggable(&ws.Off, ui.DraggableOptions{Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return p }, Animation: wallGlide})
		ws.Shown = plane.DragOffset()
		at := addPoint(ws.Shown, ws.Pan)
		// The rows sway while the song plays, and settle while it is paused.
		swaying := s.Player.Playing && !ctx.Preferences().ReduceMotion
		now := ctx.Now()
		if swaying {
			_, turn := rowSwayTarget(0, now)
			ctx.After(turn)
		}
		// The covers take no press of their own, which would keep it from
		// dragging the wall: the wall finds the one under the pointer, in
		// the row under it, where that row showed in the last frame. Not one
		// under the controls, nor deep in the frost, nor one a control over
		// it takes the pointer from.
		pointRow, pointX := -1, float32(0)
		if px, py, over := plane.PointerPosition(); over && plane.Hovered() && !plane.Dragging() && px >= 0 && py >= 0 &&
			at.Y+py > s.Frost/2 && at.Y+py < h-s.Foot && py-float32(int(py/wallPitch))*wallPitch < wallTile {
			pointRow, pointX = int(py/wallPitch), px
		}
		planeX := plane.Bounds().X
		hover := -1
		pressed := plane.Pressed()
		// Only the covers in view, or nearly, as far as the rows sway.
		c0 := max(0, int(math.Floor(float64((-at.X-wallSway)/wallPitch))))
		c1 := min(l.cols-1, int(math.Floor(float64((w-at.X+wallSway)/wallPitch))))
		r0 := max(0, int(math.Floor(float64(-at.Y/wallPitch))))
		r1 := min(l.rows-1, int(math.Floor(float64((h-at.Y)/wallPitch))))
		plane.Children(func() {
			for r := r0; r <= r1; r++ {
				// Under the frost's opaque top, a row is not built.
				if at.Y+float32(r)*wallPitch+wallTile < s.Frost*0.1 {
					continue
				}
				// A row sways as a pose, in frames that only paint.
				row := ui.Box(ctx.Key(wallRow(r))).Absolute().Top(float32(r)*wallPitch).Left(0).
					Size(float32(l.cols)*wallPitch, wallTile)
				if swaying {
					to, _ := rowSwayTarget(r, now)
					row.AnimatePose(ui.Pose{X: to}, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})
				} else {
					row.AnimatePose(ui.Pose{}, ui.Animation{Spring: ui.SpringOptions{Duration: 1200 * time.Millisecond}})
				}
				if r == pointRow {
					x := pointX
					if b := row.Bounds(); b.W > 0 {
						x -= b.X - planeX // how far it had swayed
					}
					col := int(math.Floor(float64(x / wallPitch)))
					if i := r*l.cols + col; x >= 0 && col < l.cols && i < len(queue) && x-float32(col)*wallPitch < wallTile {
						hover = i
						plane.Cursor(ui.CursorPointer)
					}
				}
				row.Children(func() {
					for col := c0; col <= c1; col++ {
						i := r*l.cols + col
						if i >= len(queue) {
							break
						}
						lift := float32(1)
						switch {
						case i == playing:
							lift = 1.08
						case i == hover && pressed:
							lift = 0.96
						case i == hover:
							lift = 1.04
						}
						wallTileOf(e, s, i, float32(col)*wallPitch, i == playing, i == hover, lift)
					}
				})
			}
		})
		if plane.Clicked() && hover >= 0 && hover != playing && queue[hover].Playable {
			e.Do(scene.Action{Kind: scene.QueueJump, Entry: queue[hover].Entry, Revision: s.Queue.Revision})
		}
	})
}

// wallRow keys a row of the wall.
type wallRow int

// How far the rows sway across, either way, and how long one takes to
// sway from one side to the other.
const (
	wallSway     = 36
	wallSwayHalf = 7 * time.Second
)

// rowSwayTarget returns the side row r sways to at now, rows next to each
// other going opposite ways, and when it turns for the other.
func rowSwayTarget(r int, now time.Time) (float32, time.Duration) {
	half := int64(wallSwayHalf)
	k := now.UnixNano() / half
	to := float32(wallSway)
	if (k+int64(r))%2 != 0 {
		to = -to
	}
	return to, time.Duration(half - now.UnixNano()%half)
}

// wallTileOf is the cover of the i-th song of the queue, x along its row,
// scaled to lift: the song playing stands out, ringed, and the one under
// the pointer says what it is.
func wallTileOf(e *skin.Env, s scene.Wall, i int, x float32, playing, hovered bool, lift float32) {
	ctx := e.Context
	row := s.Queue.Rows[i]
	tile := ui.Box(ctx.Key(i)).Absolute().Left(x).Top(0).Size(wallTile, wallTile).Radius(12).Label(row.Title)
	if len(row.Menu.Items) > 0 {
		tile.ContextMenu(func(m *ui.Menu) { e.Style.Menu(e, m, row.Menu) })
	}
	tile.AnimatePose(ui.Pose{Scale: lift}, ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}})
	if !row.Playable {
		tile.Opacity(0.4)
	}
	if playing {
		tile.Shadow(0, 14, 30, -8, ui.RGBA(0, 0, 0, 0.6))
	}
	tile.Children(func() {
		e.Thumb(ctx, skin.Cover{URL: row.Picture.URL, PX: row.Picture.PX}, wallTile, 12)
		if hovered {
			// Its name and artists over a shade along its foot, on the cover,
			// so that they move with it.
			ui.Column(ctx.Key("caption")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(12).Padding(8).Gap(1).
				Justify(ui.End).PassThrough().TextColor(white).
				Gradient(ui.RGBA(0, 0, 0, 0.78), ui.Transparent, 0).
				Children(func() {
					ui.Text(ctx, row.Title).FontSize(12).FontWeight(700).SingleLine()
					if names := wallArtistNames(row.Artists); names != "" {
						ui.Text(ctx, names).FontSize(10.5).TextColor(white.Alpha(0.7)).SingleLine()
					}
				})
		}
		if playing {
			ui.Box(ctx).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(12).Border(2, white.Alpha(0.9)).PassThrough()
		}
	})
}

// wallArtistNames joins a song's artists, as the caption over its cover
// says them.
func wallArtistNames(artists []scene.Link) string {
	names := make([]string, 0, len(artists))
	for _, ar := range artists {
		names = append(names, ar.Name)
	}
	return strings.Join(names, ", ")
}

// wallBar is the controls along the foot of the wall: where the song is,
// and the transport between how far it has gone and how far it has left.
func wallBar(e *skin.Env, s scene.Wall) {
	ctx := e.Context
	p := s.Player
	accent := e.NowPlayingAccent
	ui.Column(ctx.Key("wall-bar")).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 48, 24, 48).Gap(10).Children(func() {
		if e.Style.Scrubber != nil {
			e.Style.Scrubber(e, skin.Scrubber{
				Key: "wall-scrub", Height: 14,
				Track: white.Alpha(0.18), Fill: white.Alpha(0.9),
				Smoke: accent.Mix(white, 0.35), Progress: p.Progress,
			})
		}
		ui.Row(ctx).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Row(ctx).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Text(ctx, p.Position).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			})
			playerControls(e, p, white, white.Alpha(0.45), white, 22)
			ui.Row(ctx).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).Children(func() {
				ui.Text(ctx, "-"+p.Remaining).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			})
		})
	})
}

func addPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X + q.X, Y: p.Y + q.Y} }

func subPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X - q.X, Y: p.Y - q.Y} }

// smoothstep goes from 0 at a to 1 at b, easing in and out.
func smoothstep(a, b, t float32) float32 {
	t = clamp01((t - a) / (b - a))
	return t * t * (3 - 2*t)
}
