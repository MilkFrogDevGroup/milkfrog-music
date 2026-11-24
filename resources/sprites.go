// Package resources provides artwork shared by the phone and desktop renderers.
package resources

import (
	"bytes"
	_ "embed"
	"image/png"
	"sync"

	"github.com/egoist/mygo/ui"
)

// User-supplied sprite, authorized for inclusion in this public repository.
// Preserve its alpha and animation frames; do not replace it with blurred blobs.
// See docs/lyrics-island.md for its provenance and the recorded permission.
//
//go:embed glow-atlas.png
var glowAtlasBytes []byte

// GlowAtlas returns the original, alpha-preserving particle sprite sheet.
func GlowAtlas() *ui.Bitmap {
	glowAtlasOnce.Do(func() {
		img, err := png.Decode(bytes.NewReader(glowAtlasBytes))
		if err != nil {
			panic(err) // A corrupt embedded build asset is a packaging error.
		}
		glowAtlasBitmap = ui.NewBitmap(img)
	})
	return glowAtlasBitmap
}

var glowAtlasOnce sync.Once
var glowAtlasBitmap *ui.Bitmap

// GlowFrameCount is the number of diffusion frames in the shared sprite sheet.
const GlowFrameCount = 21

// GlowFrame selects one of the 21 diffusion frames in the sheet's last three rows.
// Progress is clamped so callers can share the same layout without magic offsets.
func GlowFrame(progress float32) ui.Rect {
	f := min(GlowFrameCount-1, int(max(0, min(1, progress))*GlowFrameCount))
	return ui.Rect{X: float32(f % 7 * 128), Y: float32((4 + f/7) * 128), W: 128, H: 128}
}
