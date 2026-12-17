package app

import (
	"bytes"
	"image/png"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/assets"
	"milkfrog-music/internal/source"
)

// Source logos are artwork, not app-made glyphs: the brand SVGs come from
// assets/sources and are drawn at their own colours. The local source is the
// one linear icon that follows the surrounding text colour.
type sourceLogo struct {
	svg        *ui.SVG
	monochrome bool
}

func loadSourceLogo(id string, monochrome bool) sourceLogo {
	data, ok := assets.SourceSVG(id)
	if !ok {
		return sourceLogo{}
	}
	return sourceLogo{svg: ui.MustParseSVG(data), monochrome: monochrome}
}

var sourceLogos = map[source.SourceID]sourceLogo{
	source.SourceNetEase:       loadSourceLogo("netease", false),
	source.SourceID("qqmusic"): loadSourceLogo("qqmusic", false),
	source.SourceLocal:         loadSourceLogo("local", true),
}

func rasterLogo(name string) func() *ui.Bitmap {
	return sync.OnceValue(func() *ui.Bitmap {
		data, err := assets.SourcePNG(name)
		if err != nil {
			panic(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			panic(err)
		}
		return ui.NewBitmap(img)
	})
}

var bilibiliLogo = rasterLogo("bilibili")
var localRecordLogo = rasterLogo("local")
var navidromeLogo = rasterLogo("navidrome")
var subsonicLogo = rasterLogo("subsonic")

func (a *app) sourceBitmap(id source.SourceID) *ui.Bitmap {
	switch {
	case id == source.SourceBilibili:
		return bilibiliLogo()
	case id == source.SourceLocal && !phone:
		return localRecordLogo()
	case !id.Private():
		return nil
	}
	for _, cfg := range a.settings.Private {
		if cfg.ID == id && strings.EqualFold(strings.TrimSpace(cfg.Server), "navidrome") {
			return navidromeLogo()
		}
	}
	return subsonicLogo()
}

// sourceMark draws a source's logo at size, or its first character when no
// artwork is installed. color is used only by a monochrome logo and the
// character fallback; opacity is the artwork's state weight.
func (a *app) sourceMark(c *ui.Context, id source.SourceID, name string, size float32, color ui.Color, opacity float32) ui.Element {
	if bitmap := a.sourceBitmap(id); bitmap != nil {
		return ui.Image(c, bitmap).Size(size, size).Opacity(opacity)
	}
	if logo, ok := sourceLogos[id]; ok && logo.svg != nil {
		image := ui.Image(c, logo.svg).Size(size, size).Opacity(opacity)
		if logo.monochrome {
			image.TextColor(color)
		}
		return image
	}
	return ui.Box(c).Size(size, size).Center().Opacity(opacity).Children(func() {
		ui.Text(c, sourceInitial(name)).FontSize(size * 0.66).FontWeight(600).TextColor(color).SingleLine()
	})
}
