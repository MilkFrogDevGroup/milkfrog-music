package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A preview stays in its lane when it starts, even when Chinese lyrics have translations.
func TestAlternatingRows(t *testing.T) {
	now := time.Unix(0, 0)
	d := newDemo(now)
	boundary := samples[0].lines[1].At
	before, after := d.rows(boundary-1), d.rows(boundary)
	if !before[0].active || before[1].translation || before[1].index != 1 || !after[1].active || after[1].index != 1 || after[0].index != 2 {
		t.Fatalf("%+v -> %+v", before, after)
	}
	d.load(2, now)
	if b := d.rows(0)[1]; b.translation || b.index != 1 {
		t.Fatal(b)
	}
}

// The highlighted area follows original cue timings including pauses and zero-length cues.
func TestWordEdge(t *testing.T) {
	l := shaped{w: 120, words: []span{{0, 60, 0, 100}, {70, 10, 125, 125}, {90, 30, 150, 300}}}
	for p, want := range map[time.Duration]float32{0: 0, 25: 15, 50: 30, 100: 60, 120: 60, 125: 80, 150: 90, 225: 105, 300: 122} {
		if got, _ := l.sweep(p); got != want {
			t.Fatalf("edge at %v: %v, want %v", p, got, want)
		}
	}
}

// Switching modes, disabling the translation and stepping while paused must preserve the clock.
func TestDemoInteraction(t *testing.T) {
	var d *demo
	tt := ui.NewTester(func(c *ui.Context) {
		if d == nil {
			d = newDemo(c.Now())
		}
		d.controls(c)
	}, panelW, panelH)
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("英文 · 有译文")
	if r := d.rows(0); !r[1].translation || r[1].index != r[0].index {
		t.Fatal(r)
	}
	tt.Advance(time.Second)
	click("暂停")
	pos := d.position(tt.Now())
	click("灵动词岛")
	if !d.islandMode {
		t.Fatal("island did not open")
	}
	tt.Advance(time.Second)
	click("双排歌词")
	click("显示翻译")
	if r := d.rows(pos); d.islandMode || !d.paused || d.position(tt.Now()) != pos || r[1].translation || r[1].index != 1 {
		t.Fatalf("unexpected state %+v at %v", r, pos)
	}
	click("下一句")
	tt.Advance(time.Second)
	if d.position(tt.Now()) != samples[1].lines[1].At {
		t.Fatal("step did not hold")
	}
	click("薄荷")
	if d.sung != palettes[1].sung || d.pending != palettes[1].pending || d.subtitle != palettes[1].subtitle {
		t.Fatal("palette was not applied")
	}
	click("锁定位置")
	if !d.locked {
		t.Fatal("failed to lock")
	}
	click("锁定位置")
	if d.locked {
		t.Fatal("failed to unlock")
	}
	click("继续")
	tt.Advance(time.Second)
	if d.position(tt.Now()) <= samples[1].lines[1].At {
		t.Fatal("clock did not resume")
	}
}

// Capture real MyGo output for reviewing alignment, readability and color changes.
func TestReviewFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	save := func(name string, tt *ui.Tester) {
		t.Helper()
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "demo-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	d := newDemo(time.Unix(0, 0))
	d.paused = true
	panel := ui.NewTester(d.controls, panelW, panelH)
	save("panel", panel)
	if err := panel.Click("已唱颜色"); err != nil {
		t.Fatal(err)
	}
	save("picker", panel)
	view := ui.NewTester(d.overlayView, 940, 156)
	d.offset = 2050 * time.Millisecond
	save("chinese", view)
	d.edit(true)
	editor := ui.NewTester(d.overlayView, 790, 202)
	save("editor", editor)
	d.paletteOpen = true
	save("palette", editor)
	save("narrow", ui.NewTester(d.overlayView, minWidth, minHeight+toolsHeight))
	d.edit(false)
	d.offset = samples[0].lines[1].At + 2*time.Second
	save("second", view)
	d.load(1, view.Now())
	d.offset = 3100 * time.Millisecond
	d.backdrop = 60
	save("translation", view)
	d.size = 48
	d.sung = ui.Hex("#78f1d6")
	d.translated = false
	save("custom", view)
	d.setMode(true, view.Now())
	save("island", ui.NewTester(d.overlayView, 800, 120))
}

// A click opens the editor, whose controls must not act as window drag handles.
func TestOverlayEditor(t *testing.T) {
	d := newDemo(time.Unix(0, 0))
	d.paused = true
	d.offset = 2100 * time.Millisecond
	tt := ui.NewTester(d.overlayView, 460, 160)
	tt.Frame()
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	tt.ClickAt(180, 52)
	if !d.editing {
		t.Fatal("clicking the lyric did not open its editor")
	}
	click("调色板")
	click("樱粉")
	if !d.paletteOpen || d.sung != palettes[2].sung || d.pending != palettes[2].pending {
		t.Fatal("palette did not change both colors")
	}
	var width, height int
	d.resizeContent = func(w, h int) { width, height = w, h }
	tt.Press(448, 148)
	tt.Move(420, 138)
	tt.Release(420, 138)
	if width != 432 || height != 150 {
		t.Fatalf("resize request %dx%d", width, height)
	}
	click("完成编辑")
	if d.editing || d.paletteOpen || d.hidden || d.locked {
		t.Fatal("done must leave lyrics visible and clickable")
	}
	click("编辑桌面歌词")
	click("锁定并穿透")
	tt.ClickAt(180, 52)
	if d.editing || !d.locked {
		t.Fatal("locked lyrics reopened")
	}
	d.lock(false)
	tt.Frame()
	click("编辑桌面歌词")
	click("关闭歌词")
	if !d.hidden || d.editing {
		t.Fatal("lyrics remained open")
	}
	panel := ui.NewTester(d.controls, panelW, panelH)
	panel.Frame()
	if err := panel.Click("显示歌词"); err != nil {
		t.Fatal(err)
	}
	if d.hidden || d.position(panel.Now()) != 2100*time.Millisecond || d.sung != palettes[2].sung {
		t.Fatal("reopening lost the clock or colors")
	}
}

// The same syllable stays at the same vocal fraction when the window scales.
func TestResizeProgress(t *testing.T) {
	d := newDemo(time.Unix(0, 0))
	var last float32
	for _, sz := range [][2]float32{{360, 92}, {770, 156}, {1240, 280}} {
		d.prepare(sz[0], sz[1])
		l := d.karaoke.originals[0]
		x, glint := l.sweep(195 * time.Millisecond)
		if l.w > sz[0]-46 || l.h+d.karaoke.size*1.34 > sz[1] || l.w <= last || glint <= 0 || x != l.words[0].x+l.words[0].width/2 {
			t.Fatalf("incorrect sweep or dimensions at %v: %v,%v, %v", sz, l.w, l.h, x)
		}
		last = l.w
		if _, glint = l.sweep(samples[0].lines[0].End); glint != 0 {
			t.Fatal("highlight shimmered after the cue ended")
		}
	}
}
