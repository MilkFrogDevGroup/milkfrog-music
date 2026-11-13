package island

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

const Width = 800
const overlayWidth = Width
const Height = 120
const overlayHeight = Height

var ink = ui.Hex("#f1f4fa")
var muted = ui.Hex("#8994aa")
var accent = ui.Hex("#a6d9ed")
var panel = ui.Hex("#151b28")

// Retained text geometry is safe across frames; Elements and Contexts are never retained.
type lineLayout struct {
	text, translation *ui.TextLayout
	words             [][]ui.Rect
	width             float32
}
type Renderer struct {
	Idle         string
	lines        []lineLayout
	family       string // what the lines were shaped with
	gradient     *shader.Values
	halo         *ui.Bitmap
	sprites      *ui.Bitmap
	glowSprites  *ui.Bitmap
	cover        *ui.Bitmap
	particleTint ui.Color
}

func NewRenderer(lines []Line) *Renderer {
	// A new renderer is what a font change needs: the lines below keep the
	// family they were shaped with.
	family := Family()
	r := &Renderer{Idle: "间奏 · 等待下一句", family: family, gradient: lyricGradient.NewValues(), sprites: particleAtlas(), glowSprites: glowAtlas(), halo: particleHalo()}
	r.SetArtwork(nil, ui.RGB(205, 212, 222))
	for _, l := range lines {
		font := ui.Font{Family: family, Size: 23, Weight: 400}
		layout := ui.ShapeText(l.Text, font, 0)
		w, _ := layout.Size()
		if w > 560 {
			font.Size *= 560 / w
			layout = ui.ShapeText(l.Text, font, 0)
			w, _ = layout.Size()
		}
		subFont := ui.Font{Family: family, Size: 15, Weight: 400}
		sub := ui.ShapeText(l.Translation, subFont, 0)
		sw, _ := sub.Size()
		if sw > 560 {
			subFont.Size *= 560 / sw
			sub = ui.ShapeText(l.Translation, subFont, 0)
			sw, _ = sub.Size()
		}
		ll := lineLayout{text: layout, translation: sub, width: min(730, max(330, max(w, sw)+140))}
		for _, word := range l.Words {
			ll.words = append(ll.words, layout.SelectionRects(ui.TextInputRange{Start: word.From, End: word.To}))
		}
		r.lines = append(r.lines, ll)
	}
	return r
}

// Family is what the lines were shaped with: shaped again only by a new
// Renderer, so a font that came in needs one.
func (r *Renderer) Family() string { return r.family }

type Visual struct {
	Levels                                                     [4]float32 // Actual player spectrum, not a synthetic transport animation.
	TrailPoses                                                 []trailPose
	ParticleLine                                               int
	ParticlePoses                                              []particlePose
	Index                                                      int
	Width, Height, TextAlpha, TextScale, Reveal, Alpha, Hidden float32
	Position                                                   time.Duration
	WaveOffsets                                                []float32
	WordLights                                                 []wordLight
	Playing, Translation, Floating, Lift, Shine                bool
}

func (r *Renderer) lineWidth(index int) float32 {
	if index < 0 {
		return 300
	}
	return r.lines[index].width
}
func (r *Renderer) Visual(m *Model, now time.Time) Visual {
	motion := m.Motion(now)
	width := r.lineWidth(motion.Index)
	switch motion.Phase {
	case motionCollapse:
		width = lerp(r.lineWidth(motion.From), r.lineWidth(motion.To)*foldWidthRatio, motion.Amount)
	case motionHold:
		width = r.lineWidth(motion.To) * foldWidthRatio
	case motionExpand:
		width = r.lineWidth(motion.To) * lerp(foldWidthRatio, 1, motion.Amount)
		// Smoothly bound wide housing overshoot without clipping native side flares.
		if target := r.lineWidth(motion.To); width > target {
			room, excess := float64(overlayWidth-24-target), float64(width-target)
			width = target + float32(room*math.Tanh(excess/room))
		}
	}
	hidden := m.Hidden(now)
	height := float32(72)
	if !m.Translation {
		height = 60
	}
	var offsets []float32
	var lights []wordLight
	if motion.Index >= 0 {
		offsets = make([]float32, len(m.Lines[motion.Index].Words))
		lights = make([]wordLight, len(offsets))
		for i := range offsets {
			offsets[i] = m.waveOffset(motion.Index, i, now)
			lights[i] = lightAt(m.Lines[motion.Index].Words[i], m.Position(now))
		}
	}
	var poses []particlePose
	particleLine := -1
	if m.Particles && m.particles != nil && !m.hoverTarget && hidden < .01 {
		particleLine = m.particles.line
		poses = m.particles.poses(now)
	}
	var trails []trailPose
	if m.Particles && !m.hoverTarget && hidden < .01 {
		trails = m.trailPoses(now)
	}
	return Visual{TrailPoses: trails, ParticleLine: particleLine, ParticlePoses: poses, WaveOffsets: offsets, WordLights: lights, Index: motion.Index, Width: width * (1 - .17*hidden), Height: height,
		TextAlpha: motion.TextAlpha, TextScale: motion.TextScale, Reveal: motion.Reveal,
		Alpha: 1 - hidden, Hidden: hidden, Position: m.Position(now), Playing: m.Playing,
		Translation: m.Translation && motion.Index >= 0 && m.Lines[motion.Index].Translation != "", Floating: m.Floating, Lift: m.Lift, Shine: m.Shine}
}

// frameRect is shared by painting and input; the hidden hit area is latched separately.
func frameRect(v Visual, area ui.Rect) ui.Rect {
	y := area.Y
	if v.Floating {
		y += 16
	}
	return ui.Rect{X: area.X + (area.W-v.Width)/2, Y: y, W: v.Width, H: v.Height}
}
func (r *Renderer) Draw(p *ui.Painter, area ui.Rect, v Visual, lines []Line) {
	if v.Alpha < .002 {
		return
	}
	b := frameRect(v, area)
	// The host notch paints its original housing; only content and particles go here.
	// Accessories belong to the housing, not the disappearing text layer. Keeping
	// them visible makes the minimum-width moment feel like a fold, not a blank box.
	p.Clip(b, 20, func() {
		coverSize := float32(38)
		if b.H < 65 {
			coverSize = 30
		}
		cx, cy := b.X+18, b.Y+(b.H-coverSize)/2
		r.drawAlbumCover(p, ui.Rect{X: cx, Y: cy, W: coverSize, H: coverSize}, v.Alpha)
		drawBars(p, b.X+b.W-36, b.Y+b.H/2, v.Levels, v.Alpha)
		if v.TextAlpha < .002 || v.TextScale <= .002 {
			return
		}
		a := v.Alpha * v.TextAlpha
		center := b.X + b.W/2
		// Text is confined to its own lane, so the stronger spring cannot paint
		// on the cover/equalizer even for a maximally wide line.
		lane := ui.Rect{X: cx + coverSize + 12, Y: b.Y + 6, W: b.W - coverSize - 82, H: b.H - 12}
		p.Clip(lane, 0, func() {
			drawText := func() {
				if v.Index < 0 {
					p.Text(center-65, b.Y+(b.H-18)/2, r.Idle, 15, muted.Alpha(a))
					return
				}
				ll := r.lines[v.Index]
				tw, _ := ll.text.Size()
				tx, ty, th := lineTextOrigin(ll, b, v.Translation)
				sw, _ := ll.translation.Size()
				span := max(tw, sw) + 12
				// Incoming text opens from the center in addition to its horizontal
				// spring; old text compresses toward the same stationary center.
				p.Clip(ui.Rect{X: center - span*v.Reveal/2, Y: b.Y, W: span * v.Reveal, H: b.H}, 0, func() {

					for i := range lines[v.Index].Words {
						lift := float32(0)
						if v.Lift {
							lift = v.WaveOffsets[i]
						}
						axis := wordAxis(ll.words[i], v.WordLights[i].fraction)
						drawGlyph := func() {
							for _, sel := range ll.words[i] {
								r.drawWord(p, ll.text, sel, tx, ty, th, axis, v.WordLights[i], a, v.Shine)
							}
						}
						if lift == 0 {
							drawGlyph()
						} else {
							// Preserve subpixel movement instead of rounding a tiny wave into steps.
							p.Transform(ui.Translation(0, lift), tx, ty, drawGlyph)
						}
					}
					if v.Translation {
						p.TextLayout(ll.translation, center-sw/2, ty+th+3, ui.Hex("#b1b3ba").Alpha(a))
					}
				})
			}
			if v.TextScale == 1 {
				drawText() // Identity transforms otherwise disable native text clip-culling.
			} else {
				p.Transform(ui.Scaling(v.TextScale, 1), center, b.Y, drawText)
			}
		})
	})
	r.drawParticles(p, area, v)
	r.drawTrails(p, area, v)
}

// Both light and the wave onset use Word.Start. No radius can light a future
// character ahead of that onset; completion is a stable color, not a moving tail.
type wordLight struct {
	active, complete bool
	fraction         float32
}

func lightAt(w Word, pos time.Duration) wordLight {
	if pos >= w.End {
		return wordLight{complete: true}
	}
	if pos < w.Start {
		return wordLight{}
	}
	return wordLight{active: true, fraction: progress(pos, w.Start, w.End)}
}

// Shared layout-local axis for glyph shading and particle birth, including
// shaped selections with multiple pieces. Never restart the axis in each piece.
func wordAxis(rects []ui.Rect, fraction float32) float32 {
	width := float32(0)
	for _, part := range rects {
		width += part.W
	}
	distance := width * clamp(fraction)
	for i, part := range rects {
		if distance <= part.W || i == len(rects)-1 {
			return part.X + min(part.W, distance)
		}
		distance -= part.W
	}
	return 0
}
func lineTextOrigin(ll lineLayout, b ui.Rect, translation bool) (tx, ty, th float32) {
	tw, th := ll.text.Size()
	tx, ty = b.X+b.W/2-tw/2, b.Y+(b.H-th)/2
	if translation {
		_, sh := ll.translation.Size()
		// Center the two-line group, not the main line with an arbitrary offset.
		ty = b.Y + (b.H-th-3-sh)/2
	}
	return tx, ty, th
}

// Draw one native glyph mask. Only the active character receives a soft axis;
// its selection clips the effect before it can reach adjacent characters.
func (r *Renderer) drawWord(p *ui.Painter, layout *ui.TextLayout, sel ui.Rect, tx, ty, th, axis float32, light wordLight, alpha float32, shine bool) {
	if sel.W <= 0 {
		return
	}
	tw, _ := layout.Size()
	box := ui.Rect{X: tx, Y: ty, W: tw, H: th}
	clip := ui.Rect{X: tx + sel.X, Y: ty - 4, W: sel.W, H: th + 8}
	glow := float32(0)
	if shine && light.active {
		glow = 1
	}
	active, complete := float32(0), float32(0)
	if light.active {
		active = 1
	}
	if light.complete {
		complete = 1
	}
	values := r.gradient.Float(gradientAxis, axis).
		Float(gradientRadius, max(1, sel.W*.65)).Float(gradientProgress, light.fraction).
		Float(gradientActive, active).Float(gradientComplete, complete).
		Float(gradientAlpha, alpha).Float(gradientShine, glow)
	p.Clip(clip, 0, func() {
		lyricGradient.Fill(p, box, shader.Options{Values: values}, func() {
			// Shader.Fill replaces source glyph colors/alpha. Extra text copies
			// here would all be full-strength, not a translucent glow.
			p.TextLayout(layout, tx, ty, ui.RGB(255, 255, 255))
		})
	})
}

func drawCover(p *ui.Painter, b ui.Rect, a float32) {
	p.Fill(b, ui.Hex("#244759").Alpha(a), 9)
	p.Clip(b, 9, func() {
		p.Fill(ui.Rect{X: b.X + b.W*.2, Y: b.Y - b.H*.25, W: b.W * 1.2, H: b.H * 1.2}, ui.Hex("#5a9cba").Alpha(a), b.W)
		p.Fill(ui.Rect{X: b.X - b.W*.35, Y: b.Y + b.H*.55, W: b.W * 1.5, H: b.H}, ui.Hex("#173044").Alpha(a), b.W)
		p.Fill(ui.Rect{X: b.X + b.W*.56, Y: b.Y + b.H*.23, W: b.W * .14, H: b.H * .14}, ui.Hex("#e1dec5").Alpha(a), b.W)
	})
}
func drawBars(p *ui.Painter, x, y float32, levels [4]float32, a float32) {
	for i := 0; i < 4; i++ {
		h := max(float32(5), min(float32(18), levels[i]*levels[i]*21))
		p.Fill(ui.Rect{X: x + float32(i)*5, Y: y - h/2, W: 2.5, H: h}, accent.Alpha(a*.9), 1.25)
	}
}

// HitSize excludes the hover fade so hiding cannot shrink the region under the pointer.
func (r *Renderer) HitSize(m *Model, now time.Time) (float32, float32) {
	v := r.Visual(m, now)
	return v.Width / (1 - .17*v.Hidden), v.Height
}
