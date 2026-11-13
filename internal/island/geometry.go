package island

import "github.com/egoist/mygo/ui"

// One retained snapshot drives glyph clipping, the light axis and particle births.
// mapWords excludes surrounding whitespace before these selections are shaped.
type wordGeometry struct {
	rects           []ui.Rect
	width, fontSize float32
}

func newWordGeometry(rects []ui.Rect, fontSize float32) wordGeometry {
	g := wordGeometry{rects: rects, fontSize: fontSize}
	for _, r := range rects {
		g.width += r.W
	}
	return g
}
func (g wordGeometry) radius() float32 { return max(1, min(g.width*.65, g.fontSize*.65)) }
func (g wordGeometry) axis(fraction float32) float32 {
	distance := g.width * clamp(fraction)
	for i, part := range g.rects {
		if distance <= part.W || i == len(g.rects)-1 {
			return part.X + min(part.W, distance)
		}
		distance -= part.W
	}
	return 0
}

// WordWidths passes only numeric layout data to the clock-driven animation model.
// No shaping is performed while rendering or ticking, and the model owns its copy.
func (r *Renderer) WordWidths() [][]float32 {
	widths := make([][]float32, len(r.lines))
	for i, l := range r.lines {
		widths[i] = make([]float32, len(l.words))
		for j, g := range l.words {
			widths[i][j] = g.width
		}
	}
	return widths
}
func (m *Model) SetWordWidths(widths [][]float32) {
	m.wordWidths = make([][]float32, len(widths))
	for i, line := range widths {
		m.wordWidths[i] = append([]float32(nil), line...)
	}
	m.wind = wordWind{}
}
