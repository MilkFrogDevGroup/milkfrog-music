package resources

import (
	"bytes"
	_ "embed"
	"image/png"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed milkfrog.png
var appIconPNG []byte

var appIconOnce sync.Once
var appIconBitmap *ui.Bitmap

// AppIcon returns the same artwork used by the installed app, decoded once.
func AppIcon() *ui.Bitmap {
	appIconOnce.Do(func() {
		img, err := png.Decode(bytes.NewReader(appIconPNG))
		if err != nil {
			panic(err) // A corrupt embedded build asset is a packaging error.
		}
		appIconBitmap = ui.NewBitmap(img)
	})
	return appIconBitmap
}
