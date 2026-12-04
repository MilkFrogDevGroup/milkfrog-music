// Command tray draws internal/app/tray/tray-template.png, the app's icon in
// the macOS menu bar: the milk frog's head under its headphones, black on
// transparent for macOS to tint, the band held off the head so the two read
// apart and the eyes left as holes with the pupils in them. It draws from
// signed distances, supersampled, at 2× of the menu bar's 18 points.
//
// Run it from the repository root:
//
//	go run ./icon/tray
//
// With -preview dir, it also writes the icon over light and dark menu bars,
// enlarged, to check by eye. The colour icon for the notification area on
// Windows and Linux is the app icon itself, which scripts/make-icons.py
// renders from resources/milkfrog.svg.
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
)

type pt struct{ x, y float64 }

func sub(a, b pt) pt      { return pt{a.x - b.x, a.y - b.y} }
func length(a pt) float64 { return math.Hypot(a.x, a.y) }

// The glyph, in points, before it is fit to the square.
var (
	// The head: a soft blob, the frog's body, its sides nearly straight and
	// its corners round.
	headC = pt{9, 11.9}
	headA = 6.25
	headB = 5.3
	headN = 2.6

	// The eyes, knocked out of the head, each with its pupil left in, a
	// little above the middle and 2.5 points either side of it.
	eyeC   = pt{9, 9.3}
	eyeR   = 2.0
	pupilR = 0.8

	// The headphones: a band over the head, its inner edge about a point
	// clear of the head's, and a cup on each side where the band comes down
	// past the middle of the head.
	bandC    = pt{9, 11.9}
	bandIn   = pt{7.1, 6.2}
	bandOut  = pt{8.55, 7.75}
	bandEndY = 10.9

	cupC     = pt{1.45, 11.7}
	cupW     = 3.4
	cupH     = 5.1
	cupR     = 1.7
	cupInset = 0.55 // knocked out of the head around a cup, so they read apart
	glyphFit = 15.6
)

// glyphSamples is the grid of samples per pixel edge.
const glyphSamples = 16

// blob is the head's signed distance, negative inside: a superellipse, round
// at the corners and flat along the sides.
func blob(p pt) float64 {
	d := sub(p, headC)
	return math.Pow(math.Abs(d.x/headA), headN) + math.Pow(math.Abs(d.y/headB), headN) - 1
}

// ellipse is p's distance from the middle in the units of the ellipse a by
// b: below 1 inside it.
func ellipse(p pt, a, b float64) float64 {
	d := sub(p, bandC)
	return math.Hypot(d.x/a, d.y/b)
}

// box is the signed distance from p to a rounded box, negative inside.
func box(p, c pt, w, h, r float64) float64 {
	q := pt{math.Abs(p.x-c.x) - (w/2 - r), math.Abs(p.y-c.y) - (h/2 - r)}
	return length(pt{math.Max(q.x, 0), math.Max(q.y, 0)}) + math.Min(math.Max(q.x, q.y), 0) - r
}

func inside(p pt) bool {
	head := blob(p) < 0

	eye, pupil := false, false
	for _, side := range []float64{-1, 1} {
		c := pt{eyeC.x + side*2.5, eyeC.y}
		if length(sub(p, c)) < eyeR {
			eye = true
		}
		if length(sub(p, c)) < pupilR {
			pupil = true
		}
	}

	band := ellipse(p, bandIn.x, bandIn.y) > 1 && ellipse(p, bandOut.x, bandOut.y) < 1 && p.y < bandEndY
	cup := box(p, cupC, cupW, cupH, cupR) < 0 || box(p, pt{18 - cupC.x, cupC.y}, cupW, cupH, cupR) < 0

	// A cup sits on the head, cut a seam around it so the ear cup shows
	// against the body.
	seam := head && (box(p, cupC, cupW, cupH, cupR) < cupInset || box(p, pt{18 - cupC.x, cupC.y}, cupW, cupH, cupR) < cupInset)

	return cup || band || (head && !eye && !seam) || pupil
}

// frame is the scale and offset from the square to the glyph, which fit
// the glyph's bounds to the square.
func frame() (scale float64, off pt) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for y := -5.0; y < 25; y += 0.02 {
		for x := -5.0; x < 25; x += 0.02 {
			if inside(pt{x, y}) {
				x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
			}
		}
	}
	scale = glyphFit / math.Max(x1-x0, y1-y0)
	return scale, pt{(x0+x1)/2 - 9/scale, (y0+y1)/2 - 9/scale}
}

// render draws the icon px pixels square, each pixel's alpha the share of
// 16×16 samples inside the glyph.
func render(px int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, px, px))
	s := float64(px) / 18
	k, off := frame()
	const n = glyphSamples
	for y := 0; y < px; y++ {
		for x := 0; x < px; x++ {
			hit := 0
			for j := 0; j < n; j++ {
				for i := 0; i < n; i++ {
					p := pt{(float64(x)+(float64(i)+0.5)/n)/s/k + off.x, (float64(y)+(float64(j)+0.5)/n)/s/k + off.y}
					if inside(p) {
						hit++
					}
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, uint8(math.Round(float64(hit) * 255 / (n * n)))})
		}
	}
	return img
}

// preview puts the icon on a light menu bar and a dark one, tinted as
// macOS tints it, and enlarged with nearest pixels so each one shows.
func preview(icon *image.NRGBA, zoom int) *image.NRGBA {
	w := icon.Bounds().Dx()
	pad := w / 3
	side := w + 2*pad
	out := image.NewNRGBA(image.Rect(0, 0, side*2*zoom, side*zoom))
	grounds := []color.NRGBA{{236, 236, 238, 255}, {40, 40, 44, 255}}
	inks := []float64{0, 255}
	for g := range grounds {
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				c := grounds[g]
				if ix, iy := x-pad, y-pad; ix >= 0 && iy >= 0 && ix < w && iy < w {
					a := float64(icon.NRGBAAt(ix, iy).A) / 255
					mix := func(v uint8) uint8 { return uint8(float64(v)*(1-a) + inks[g]*a) }
					c = color.NRGBA{mix(c.R), mix(c.G), mix(c.B), 255}
				}
				for dy := 0; dy < zoom; dy++ {
					for dx := 0; dx < zoom; dx++ {
						out.SetNRGBA((g*side+x)*zoom+dx, y*zoom+dy, c)
					}
				}
			}
		}
	}
	return out
}

func save(name string, img image.Image) {
	f, err := os.Create(name)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func main() {
	out := flag.String("o", "internal/app/tray/tray-template.png", "where to write the icon")
	dir := flag.String("preview", "", "a directory for previews")
	flag.Parse()
	icon := render(36)
	save(*out, icon)
	if *dir != "" {
		save(filepath.Join(*dir, "preview-2x.png"), preview(icon, 8))
		save(filepath.Join(*dir, "preview-1x.png"), preview(render(18), 12))
		save(filepath.Join(*dir, "preview-large.png"), preview(render(360), 1))
	}
}
