package island

import "github.com/egoist/mygo/ui"

// SetArtwork reuses the player's decoded cover and palette. No network or
// image decoding work is started by the island renderer.
func (r *Renderer) SetArtwork(cover *ui.Bitmap, tint ui.Color) {
	r.cover = cover
	if !r.tintSet || r.artworkTint != tint {
		r.artworkTint, r.tintSet = tint, true
		r.particleTint = particleColor(tint)
	}
}
func (r *Renderer) drawAlbumCover(p *ui.Painter, b ui.Rect, a float32) {
	if r.cover == nil {
		drawCover(p, b, a)
		return
	}
	w, h := r.cover.Size()
	side := min(w, h)
	p.Clip(b, 9, func() {
		p.ImageRegion(r.cover, ui.Rect{X: float32(w-side) / 2, Y: float32(h-side) / 2, W: float32(side), H: float32(side)}, b, ui.ImageOptions{Tint: ui.RGB(255, 255, 255).Alpha(a)})
	})
}
