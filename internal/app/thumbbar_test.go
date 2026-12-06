package app

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/egoist/mygo"

	"milkfrog-music/internal/skin"
)

// The toolbar's icons are the app's own artwork, drawn square, dark and
// unlike each other: blank, stretched or white ones are what the shell would
// show otherwise, and a white one is invisible on the preview's light
// surface, which is what went wrong before.
func TestThumbBarIcons(t *testing.T) {
	a := newTestApp()
	icons := a.thumbBarIcons()
	all := map[string][]byte{
		"prev":        icons[skin.IconPrev],
		"play":        icons[skin.IconPlay],
		"pause":       icons[skin.IconPause],
		"next":        icons[skin.IconNext],
		"heart":       icons[skin.IconHeart],
		"heartFilled": icons[skin.IconHeartFill],
	}
	for name, data := range all {
		if len(data) == 0 {
			t.Fatalf("%s: no icon", name)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if cfg.Width != thumbBarIconSize || cfg.Height != thumbBarIconSize {
			t.Fatalf("%s: %dx%d, want a square", name, cfg.Width, cfg.Height)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		lit, dark := 0, 0
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				r, g, b, alpha := img.At(x, y).RGBA()
				if alpha > 0xc000 {
					lit++
					if r < 0x8000 && g < 0x8000 && b < 0x8000 {
						dark++
					}
				}
			}
		}
		if lit < 200 {
			t.Errorf("%s: %d opaque pixels, want a glyph", name, lit)
		}
		if dark < 200 {
			t.Errorf("%s: %d dark pixels, want a glyph the light preview shows", name, dark)
		}
	}
	if bytes.Equal(icons[skin.IconPlay], icons[skin.IconPause]) {
		t.Error("play and pause are one icon")
	}
	if bytes.Equal(icons[skin.IconHeart], icons[skin.IconHeartFill]) {
		t.Error("a liked song shows a hollow heart")
	}
}

// The toolbar is the same four buttons in the same order, as it takes its
// count from the first call, and what the player does shows in them.
func TestThumbBarButtons(t *testing.T) {
	a := newTestApp()
	icons := a.thumbBarIcons()

	idle := a.thumbBarButtons(thumbBarState{})
	if len(idle) != 4 {
		t.Fatalf("%d buttons, want four", len(idle))
	}
	for i, b := range idle {
		if !b.Disabled {
			t.Errorf("button %d is live with no song", i)
		}
	}

	playing := a.thumbBarButtons(thumbBarState{track: true, playing: true})
	if playing[1].Disabled || !bytes.Equal(playing[1].Icon, icons[skin.IconPause]) {
		t.Error("a song playing does not offer pause")
	}
	paused := a.thumbBarButtons(thumbBarState{track: true})
	if paused[1].Disabled || !bytes.Equal(paused[1].Icon, icons[skin.IconPlay]) {
		t.Error("a paused song does not offer play")
	}
	if !bytes.Equal(paused[3].Icon, icons[skin.IconHeart]) {
		t.Error("an unliked song shows a filled heart")
	}
	if liked := a.thumbBarButtons(thumbBarState{track: true, liked: true}); !bytes.Equal(liked[3].Icon, icons[skin.IconHeartFill]) {
		t.Error("a liked song shows a hollow heart")
	}
	for i, b := range playing {
		if b.Click == nil {
			t.Errorf("button %d does nothing", i)
		}
	}
}

// New buttons reach the window with nothing playing, and the same ones
// aren't sent twice while the player stays put.
func TestSyncThumbBar(t *testing.T) {
	a := newTestApp()
	win, windows, set := a.win, thumbBarWindows, setThumbBar
	t.Cleanup(func() { a.win, thumbBarWindows, setThumbBar = win, windows, set })
	a.win = &mygo.Window{}
	thumbBarWindows = true
	var sent [][]mygo.ThumbButton
	setThumbBar = func(w *mygo.Window, buttons []mygo.ThumbButton) error {
		sent = append(sent, buttons)
		return nil
	}

	a.syncThumbBar()
	if len(sent) != 1 || len(sent[0]) != 4 {
		t.Fatalf("%d calls of %d buttons, want one of four", len(sent), len(sent[0]))
	}
	if !sent[0][1].Disabled {
		t.Error("the play button is live with no song")
	}
	a.syncThumbBar()
	if len(sent) != 1 {
		t.Fatalf("%d calls, want no second: nothing changed", len(sent))
	}
}
