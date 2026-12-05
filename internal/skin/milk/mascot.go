package milk

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// Mascot is the character the skin shows beside a phone's ways into music,
// decoded once from the skin's own artwork.
//
//go:embed assets/milkfrog-mascot.png
var mascotPNG []byte

var Mascot *ui.Bitmap

func init() {
	bmp, err := ui.DecodeBitmap(mascotPNG)
	if err != nil {
		panic("milk: mascot: " + err.Error())
	}
	Mascot = bmp
}
