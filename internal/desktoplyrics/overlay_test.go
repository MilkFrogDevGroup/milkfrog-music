package desktoplyrics

import (
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/lyrics"
)

func testOverlay() (*Overlay, *Frame) {
	opts := Defaults()
	f := &Frame{Position: time.Second, Lines: []lyrics.Line{
		{Text: "Summer breeze", Translation: "夏日微风", Timed: true, Words: []lyrics.Word{{Text: "Summer", End: 2 * time.Second}, {Text: "breeze", Start: 2 * time.Second, End: 3 * time.Second}}},
		{Text: "Over the lake", At: 4 * time.Second},
	}}
	d := &Overlay{Options: &opts, Subtitles: &lyrics.Subtitles{Translation: true}, Playback: func() Frame { return *f }}
	d.Close = d.Hide
	d.Previous, d.Next = func() {}, func() {}
	d.TogglePlay = func() { f.Playing = !f.Playing }
	return d, f
}

// Replacing an equal-length source, seeking and turning translation off must reselect the correct pair.
func TestDesktopLyricsRows(t *testing.T) {
	d, f := testOverlay()
	tt := ui.NewTester(d.view, 790, 156)
	tt.Frame()
	l := d.karaoke.lines[0]
	if d.karaoke.rows[1].subtitle == "" || len(d.karaoke.lines[1].words) != 0 || len(l.words) != 2 {
		t.Fatal("translated row inherited timings or lost source")
	}
	x, shine := l.sweep(f.Position)
	if x != l.words[0].x+l.words[0].width/2 || shine <= 0 {
		t.Fatal("wrong position inside first word")
	}
	d.Translation = false
	tt.Frame()
	if d.karaoke.rows[1].index != 1 || d.karaoke.rows[1].active {
		t.Fatal("next row not previewed")
	}
	f.Position = 4 * time.Second
	tt.Frame()
	if d.karaoke.rows[0].index != -1 || !d.karaoke.rows[1].active {
		t.Fatal("outro wrapped to the first line")
	}
	f.Position = time.Second
	d.Translation = true
	f.Lines = []lyrics.Line{{Text: "听见风", Translation: "Wind"}, {Text: "穿过林间", At: 3 * time.Second}}
	tt.Frame()
	if d.karaoke.rows[1].index != 1 || len(d.karaoke.lines[0].words) != 0 {
		t.Fatal("old source geometry leaked into Chinese lyrics")
	}
	f.Lines = []lyrics.Line{{Text: "夏空", Translation: "夏日天空"}, {Text: "風が吹いている", At: 3 * time.Second}}
	tt.Frame()
	if d.karaoke.rows[1].subtitle == "" {
		t.Fatal("Japanese verse was mistaken for Chinese")
	}
}

// Click, palette, resize, lock, and close must operate on the overlay, not its playback clock.
func TestDesktopLyricsEditor(t *testing.T) {
	d, f := testOverlay()
	tt := ui.NewTester(d.view, 460, 160)
	tt.Frame()
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	tt.ClickAt(180, 52)
	click("调色板")
	click("樱粉")
	if !d.editing || d.Sung != palettes[2].sung || d.Pending != palettes[2].pending || d.Subtitle != palettes[2].subtitle {
		t.Fatal("palette did not update the editor")
	}
	bounds := mygo.Rectangle{X: 100, Y: 100, Width: 460, Height: 160}
	pt := mygo.Point{X: 548, Y: 248}
	d.resize = editorResize{
		bounds: func() mygo.Rectangle { return bounds },
		cursor: func() mygo.Point { return pt },
		apply:  func(b mygo.Rectangle) { bounds = b },
	}
	tt.Press(448, 148)
	pt.X, pt.Y = 520, 238
	tt.Move(420, 138)
	tt.Release(420, 138)
	if bounds.Width != 432 || bounds.Height != 150 {
		t.Fatalf("resize requested %+v", bounds)
	}
	if runtime.GOOS == "windows" {
		pt.X, pt.Y = 109, 109
		tt.Press(9, 9)
		pt.X, pt.Y = 149, 119
		tt.Move(49, 19)
		pt.X, pt.Y = 229, 169
		tt.Move(89, 59)
		tt.Release(89, 59)
		if bounds != (mygo.Rectangle{X: 172, Y: 112, Width: minWidth, Height: minHeight + toolsHeight}) {
			t.Fatalf("opposite corner moved or minimum size ignored: %+v", bounds)
		}
	}
	click("完成编辑")
	click("编辑桌面歌词")
	click("锁定并穿透")
	tt.ClickAt(180, 52)
	if d.editing || !d.Locked {
		t.Fatal("locked lyrics reopened")
	}
	d.Lock(false)
	tt.Frame()
	click("编辑桌面歌词")
	click("关闭歌词")
	if !d.hidden || d.editing || f.Position != time.Second {
		t.Fatal("close changed playback or left the editor visible")
	}
}

// Each transport click must reach playback exactly once without closing or moving the editor.
func TestDesktopLyricsTransport(t *testing.T) {
	for _, width := range []int{minWidth, 420, 500, 790} {
		d, f := testOverlay()
		var calls string
		d.Previous = func() { calls += "<" }
		d.Next = func() { calls += ">" }
		d.TogglePlay = func() { calls += "|"; f.Playing = !f.Playing }
		d.edit(true)
		tt := ui.NewTester(d.view, width, 160)
		tt.Frame()
		for i, name := range []string{"上一首", "播放", "暂停", "下一首"} {
			f.Loading = i == 2
			tt.Frame()
			if err := tt.Click(name); err != nil {
				t.Fatalf("%d: %v", width, err)
			}
			if calls != "<||>"[:i+1] || !d.editing || d.hidden || f.Playing != (i == 1) {
				t.Fatalf("%d after %s: calls=%q, playing=%t, editing=%t", width, name, calls, f.Playing, d.editing)
			}
		}
		img := tt.Image()
		for _, x := range []int{1, width - 2} {
			for _, y := range []int{1, 158} {
				if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
					t.Fatalf("editor covers corner at %d,%d", x, y)
				}
			}
		}
	}
}

// Render the real overlay with a partial word for manual review, without creating native windows.
func TestDesktopLyricsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	d, frame := testOverlay()
	frame.Lines[0].Romanization = "sa maa buriizu"
	d.edit(true)
	for _, shot := range []struct {
		name    string
		width   int
		playing bool
	}{
		{"pair-editor.png", 790, false}, {"pair-compact.png", minWidth, true},
	} {
		frame.Playing = shot.playing
		tt := ui.NewTester(d.view, shot.width, 202)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, shot.name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// At minimum width the editor changes just the subtitle and can restore the upcoming line.
func TestDesktopLyricsSubtitles(t *testing.T) {
	d, f := testOverlay()
	f.Lines[0].Romanization = "sa maa buriizu"
	d.edit(true)
	tt := ui.NewTester(d.view, 360, 160)
	tt.Frame()
	first := d.karaoke.lines[0].text
	check := func(button, want string, index int) {
		t.Helper()
		before := d.karaoke.lines[1].text
		if err := tt.Click(button); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		row := d.karaoke.rows[1]
		if row.subtitle != want || row.index != index || before == d.karaoke.lines[1].text {
			t.Fatalf("wrong second row: %+v", row)
		}
		if d.karaoke.lines[0].text != first || f.Position != time.Second {
			t.Fatal("original restarted")
		}
	}
	check("切换音译", f.Lines[0].Romanization, 0)
	check("切换翻译", f.Lines[0].Translation, 0)
	check("切换翻译", "", 1)
}

// Double-clicking a locked pair offers an explicit, temporary unlock without moving playback.
func TestLockedPairUnlock(t *testing.T) {
	d, f := testOverlay()
	tt := ui.NewTester(d.view, 640, 156)
	tt.Frame()
	d.Lock(true)
	var g unlockGesture
	pt := mygo.Point{X: 210, Y: 71}
	click := func() {
		if g.sample(tt.Now(), pt, true) {
			d.showUnlock(tt.Now())
		}
		g.sample(tt.Now(), pt, false)
		tt.Frame()
	}
	click()
	tt.Advance(600 * time.Millisecond)
	click()
	pt.X += 60
	click()
	if !d.unlockUntil.IsZero() {
		t.Fatal("slow or distant clicks opened unlock control")
	}
	tt.Advance(120 * time.Millisecond)
	click()
	if d.unlockUntil.IsZero() || !d.Locked || d.editing {
		t.Fatal("double click should only offer unlock")
	}
	tt.Advance(4100 * time.Millisecond)
	tt.Frame()
	if !d.unlockUntil.IsZero() || !d.Locked {
		t.Fatal("timeout did not restore click-through lock")
	}
	click()
	tt.Advance(100 * time.Millisecond)
	click()
	if err := tt.Click("解锁歌词"); err != nil {
		t.Fatal(err)
	}
	if d.Locked || !d.editing || !d.unlockUntil.IsZero() || f.Position != time.Second {
		t.Fatal("unlock did not restore editing in place")
	}
}
