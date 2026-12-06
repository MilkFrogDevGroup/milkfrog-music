package app

import (
	"bytes"
	"image/color"
	"image/png"
	"sync"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// The thumbnail toolbar's icons are the app's own artwork, the glyphs the
// views draw, rendered to the PNGs the toolbar takes: the row looks like the
// controls inside the window rather than like a second set of them.

const thumbBarIconSize = 64

// thumbBarInk is what the toolbar's icons are drawn in. The preview Explorer
// shows under the taskbar button is light, whatever the theme, and its own
// controls are near-black there.
var thumbBarInk = color.NRGBA{R: 0x1d, G: 0x1d, B: 0x1f, A: 0xff}

var (
	thumbBarIconMu  sync.Mutex
	thumbBarIconPNG = map[*ui.SVG][]byte{}
)

// thumbBarIcon is one of the app's icons as the PNG a thumbnail toolbar
// button takes, drawn the first time it is asked for.
func thumbBarIcon(svg *ui.SVG) []byte {
	thumbBarIconMu.Lock()
	defer thumbBarIconMu.Unlock()
	if data, ok := thumbBarIconPNG[svg]; ok {
		return data
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, svg.Image(thumbBarIconSize, thumbBarIconSize, thumbBarInk)); err != nil {
		buf.Reset()
	}
	data := buf.Bytes()
	thumbBarIconPNG[svg] = data
	return data
}

// thumbBarIcons is the artwork of the four buttons, in the skin's own icons
// where it replaces the app's.
func (a *app) thumbBarIcons() map[skin.Icon][]byte {
	s := a.skinOf()
	icons := make(map[skin.Icon][]byte, 6)
	for _, i := range []skin.Icon{
		skin.IconPrev, skin.IconPlay, skin.IconPause, skin.IconNext,
		skin.IconHeart, skin.IconHeartFill,
	} {
		icons[i] = thumbBarIcon(iconFor(s, i))
	}
	return icons
}
