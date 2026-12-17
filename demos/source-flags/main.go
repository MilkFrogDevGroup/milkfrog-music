// Command source-flags previews the desktop source picker without changing the player's library.
package main

import (
	"bytes"
	"image/png"
	"log"
	"math/rand/v2"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"milkfrog-music/assets"
	"milkfrog-music/internal/sourceflags"
)

type source = sourceflags.Item
type demo struct {
	*sourceflags.Picker
	wipe *transition
}

func newDemo(items []source, rng *rand.Rand) *demo { return &demo{Picker: sourceflags.New(items, rng)} }
func svg(id string) ui.ImageSource {
	data, ok := assets.SourceSVG(id)
	if !ok {
		panic(id)
	}
	return ui.MustParseSVG(data)
}
func pngLogo(id string) ui.ImageSource {
	b, err := assets.SourcePNG(id)
	if err != nil {
		panic(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	return ui.NewBitmap(img)
}

var catalog = []source{
	{Name: "网易云音乐", Sub: "NETEASE CLOUD", Ink: ui.Hex("#fa3949"), Logo: svg("netease")},
	{Name: "QQ 音乐", Sub: "QQ MUSIC", Ink: ui.Hex("#16d986"), Logo: svg("qqmusic")},
	{Name: "Navidrome", Sub: "PRIVATE SERVER", Ink: ui.Hex("#398dff"), Logo: pngLogo("navidrome")},
	{Name: "本地音乐", Sub: "LOCAL LIBRARY", Ink: gold, Logo: pngLogo("local")},
	{Name: "哔哩哔哩", Sub: "BILIBILI", Ink: ui.Hex("#fb7299"), RestTint: .58, Logo: pngLogo("bilibili")},
}

func (d *demo) selectSource(now time.Time, i int) {
	if !d.Open || d.wipe != nil {
		return
	}
	if i == d.Current {
		d.Toggle(now)
		return
	}
	d.Frozen = true
	d.wipe = &transition{at: now, next: i}
}

func (d *demo) view(c *ui.Context) {
	now := c.Now()
	w, h := c.Size()
	c.Root().Background(bg)
	if len(d.Sources) == 0 || w <= 0 || h <= 0 {
		return
	}
	if tr := d.wipe; tr != nil {
		t := sourceflags.Phase(now, tr.at, sourceflags.WipeDuration)
		if t < 1 {
			c.AnimationFrame()
			// Hold the complete picker at the instant of selection, including hover and the old badge.
			ui.Box(c.Key("page")).Absolute().Size(w, h).Clip().IgnoreInput(true).Children(func() { d.page(c, tr.at, w, h, false) })
			tr.reveal(c, d, w, h, t)
			return
		}
		d.Current, d.wipe, d.Open = tr.next, nil, false
		d.Reset()
	}
	ui.Box(c.Key("page")).Absolute().Size(w, h).Children(func() { d.page(c, now, w, h, false) })
}

func (d *demo) page(c *ui.Context, now time.Time, w, h float32, incoming bool) {
	s := min(w/1120, h/720)
	side, top := (1120-w/s)/2, (720-h/s)/2
	v, open, current := d.Veil(now), d.Open, d.Current
	if incoming {
		v, open, current = 0, false, d.wipe.next
	}
	interactive := d.wipe == nil
	if interactive && (open && v < 1 || !open && v > 0) {
		c.AnimationFrame()
	}
	if open && interactive {
		c.OnWindowShortcut(0, ui.KeyEscape, func() { d.Toggle(now) })
	}
	src := d.Sources[current]
	ui.Box(c.Key("stage")).Absolute().Size(1120, 720).Left((w-1120)/2).Top((h-720)/2).Scale(s, s).Children(func() {
		if open && interactive {
			ui.Box(c.Key("dismiss")).Absolute().Left(side).Top(top).Size(w/s, h/s).OnClick(func() { d.Toggle(now) })
		}
		if v < 1 {
			home(c, src, v)
		}
		if open || v > 0 {
			ui.Box(c.Key("backdrop")).Absolute().Size(1120, 720).IgnoreInput(true).Cache().Opacity(v).Draw(sourceflags.Backdrop).Children(func() {
				sourceflags.Label(c, "选择音源", 0, 620, 1120, 24, 600, paper)
				sourceflags.Label(c, "点击旗帜切换     /     ESC 返回", 0, 661, 1120, 13, 400, muted)
			})
			for slot := range d.Sources {
				// Match the desktop slots while keeping the default source at index zero.
				i := slot
				if len(d.Sources) == 5 {
					i = [5]int{3, 4, 0, 1, 2}[slot]
				}
				choose := func() { d.selectSource(now, i) }
				if open && interactive {
					c.OnWindowShortcut(0, sourceflags.Keys[slot], choose)
				}
				d.Banner(c, now, top, slot, i, choose)
			}
		}
		ui.Row(c.Key("brand")).Absolute().Top(top + 24).Left(side + 38).Height(40).Gap(12).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
			ui.Box(c).Size(38, 26).Draw(frog)
			if !open && v == 0 {
				ui.Text(c, "奶蛙音乐").FontSize(18).FontWeight(600).TextColor(paper)
			}
		})
		trigger := ui.ButtonBase(c.Key("source")).Label("切换音源").Tooltip("当前音源："+src.Name).Absolute().Top(top+20).Right(side+36).Size(48, 48).Radius(15).Center().Cursor(ui.CursorPointer).OnClick(func() { d.Toggle(now) })
		tint := paper.Alpha(.075)
		if (interactive && trigger.Hovered()) || open {
			tint = src.Ink.Alpha(.20)
		}
		trigger.Background(tint).Children(func() { sourceflags.Logo(c, src, 28) })
	})
}

func main() {
	mygo.App.WhenReady(func() {
		d := newDemo(catalog, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
		win := mygo.NewWindow(mygo.WindowOptions{Title: "奶蛙音乐 · 音源切换预览", Width: 1120, Height: 720, MinWidth: 760, MinHeight: 500, Content: ui.View(d.view)})
		win.OnClosed(mygo.App.Quit)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
