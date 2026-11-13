package island

import (
	"bytes"
	_ "embed"
	"image/png"

	"github.com/egoist/mygo/ui"
)

// User-supplied sprite, authorized for inclusion in this public repository.
// Preserve its alpha and animation frames; do not replace it with blurred blobs.
// See docs/lyrics-island.md for its provenance and the recorded permission.
//
//go:embed assets/glow-atlas.png
var glowAtlasBytes []byte

func glowAtlas() *ui.Bitmap {
	glowAtlasOnce.Do(func() {
		img, err := png.Decode(bytes.NewReader(glowAtlasBytes))
		if err != nil {
			panic(err) // A corrupt embedded build asset is a packaging error.
		}
		glowAtlasBitmap = ui.NewBitmap(img)
	})
	return glowAtlasBitmap
}
