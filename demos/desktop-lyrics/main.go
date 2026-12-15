// Desktop lyrics review app. Its clock and preferences never touch the player.
package main

import (
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/island"
	"milkfrog-music/internal/lyrics"
)

// Each sample has a language, not a per-character Han test: Japanese lines
// may consist entirely of kanji. Durations below are individual vocal cues.
type sample struct {
	title   string
	chinese bool
	lines   []lyrics.Line
}

func cue(text, translation string, durations ...int) lyrics.Line {
	l := lyrics.Line{Text: strings.ReplaceAll(text, "|", ""), Translation: translation, Timed: true}
	for i, part := range strings.Split(text, "|") {
		end := l.End + time.Duration(durations[i])*time.Millisecond
		l.Words = append(l.Words, lyrics.Word{Text: part, Start: l.End, End: end})
		l.End = end
	}
	return l
}

func track(title string, chinese bool, lines ...lyrics.Line) sample {
	var at time.Duration
	for i := range lines {
		l := &lines[i]
		l.At = at
		l.End += at
		for j := range l.Words {
			l.Words[j].Start += at
			l.Words[j].End += at
		}
		at = l.End + 360*time.Millisecond
	}
	return sample{title, chinese, lines}
}

var samples = []sample{
	track("中文", true,
		cue("晚|风|把|夏|天|吹|进|了|耳|机", "The evening breeze carries summer into my headphones", 390, 640, 310, 420, 620, 410, 320, 230, 360, 940),
		cue("我|们|沿|着|河|岸|慢|慢|骑", "", 330, 350, 310, 390, 450, 580, 440, 460, 1100),
		cue("路|灯|一|盏|一|盏|亮|起", "", 460, 530, 340, 430, 340, 430, 520, 1100),
		cue("把|回|家|的|路|照|成|了|星|系", "", 280, 330, 450, 280, 590, 440, 420, 230, 480, 910)),
	track("英文 · 有译文", false,
		cue("We |ride |into |the |afterglow", "我们骑进落日的余晖", 450, 740, 610, 370, 2100),
		cue("The |river |keeps |a |little |light", "河面藏着一点微光", 320, 870, 660, 280, 720, 1450),
		cue("Save |me |a |seat |beside |the |moon", "在月亮旁为我留个位置", 620, 380, 200, 670, 840, 350, 1350),
		cue("Let |the |city |drift |away", "让整座城市慢慢远去", 480, 380, 810, 990, 1680)),
	track("日文 · 无译文", false,
		cue("夜|の|川|に|星|が|降|る", "", 550, 320, 670, 350, 650, 370, 420, 830),
		cue("小|さ|な|光|を|追|い|か|け|て", "", 460, 370, 320, 780, 310, 390, 290, 390, 440, 790),
		cue("風|の|中|で|笑|っ|た", "", 650, 410, 740, 420, 590, 280, 990),
		cue("ま|だ|帰|り|た|く|な|い", "", 410, 430, 630, 350, 410, 350, 410, 1030)),
}

type demo struct {
	resizeContent                          func(int, int)
	overlay, panel                         *mygo.Window
	editing, paletteOpen, hidden           bool
	desktopBounds                          mygo.Rectangle
	islandMode, locked, translated, paused bool
	sampleIndex                            int
	origin                                 time.Time
	offset, duration                       time.Duration
	model                                  *island.Model
	notch                                  *island.Renderer
	karaoke                                layoutCache
	sung, pending, subtitle                ui.Color
	size, backdrop                         float64
}

func newDemo(now time.Time) *demo {
	preset := palettes[0]
	d := &demo{translated: true, size: 44, sung: preset.sung, pending: preset.pending, subtitle: preset.subtitle}
	d.load(0, now)
	return d
}

func (d *demo) load(i int, now time.Time) {
	d.sampleIndex = i
	s := samples[i]
	d.duration = s.lines[len(s.lines)-1].End + 360*time.Millisecond
	d.origin, d.offset = now, 0
	d.model = island.NewModel(now)
	d.model.SetLines(s.lines, 0, !d.paused, now)
	d.notch = nil
	d.karaoke = layoutCache{}
	d.updateInput()
	d.refresh()
}

func (d *demo) position(now time.Time) time.Duration {
	pos := d.offset
	if !d.paused {
		pos += max(0, now.Sub(d.origin))
	}
	return pos % d.duration
}

func (d *demo) toggle(now time.Time) {
	d.offset, d.origin = d.position(now), now
	d.paused = !d.paused
	d.refresh()
}

func (d *demo) next(now time.Time) {
	lines := samples[d.sampleIndex].lines
	i := lyrics.Index(lines, d.position(now))
	d.offset, d.origin = lines[(i+1)%len(lines)].At, now
	d.model.Seek(d.offset, now)
	d.refresh()
}

func (d *demo) refresh() {
	if d.panel != nil {
		d.panel.Invalidate()
	}
	if d.overlay != nil && !d.hidden {
		d.overlay.Invalidate()
	}
}

func (d *demo) setMode(notch bool, now time.Time) {
	if d.hidden {
		d.showLyrics()
	}
	if d.islandMode == notch {
		return
	}
	d.edit(false)
	d.islandMode = notch
	d.model.Seek(d.position(now), now)
	if d.overlay == nil {
		return
	}
	if notch {
		d.desktopBounds = d.overlay.ContentBounds()
	}
	d.place()
}

func (d *demo) place() {
	bounds := d.desktopBounds
	if d.islandMode {
		screen := mygo.Screen.PrimaryDisplay().Bounds
		bounds = mygo.Rectangle{X: screen.X + (screen.Width-island.Width)/2, Y: screen.Y, Width: island.Width, Height: island.Height}
	}
	d.overlay.SetContentBounds(bounds)
	d.updateInput()
	d.refresh()
}

func (d *demo) overlayView(c *ui.Context) {
	c.Root().Background(ui.Transparent)
	if d.hidden {
		return
	}
	now := c.Now()
	pos := d.position(now)
	if !d.paused {
		c.AnimationFrame()
	}
	box := ui.Box(c).Fill()
	if d.islandMode {
		if d.notch == nil {
			d.notch = island.NewRenderer(d.model.Lines)
			d.model.SetWordWidths(d.notch.WordWidths())
		}
		d.model.Translation = d.translated && !samples[d.sampleIndex].chinese
		d.model.Update(pos, !d.paused, false, now)
		v := d.notch.Visual(d.model, now)
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + (r.W-v.Width)/2, Y: r.Y, W: v.Width, H: v.Height}, ui.RGB(0, 0, 0), 20)
			d.notch.Draw(p, r, v, d.model.Lines)
		})
		return
	}
	width, height := c.Size()
	if d.editing {
		height -= toolsHeight
		box.Radius(16).Background(ui.Hex("#171a24").Alpha(.89)).Border(1, ui.Hex("#a8b1ca").Alpha(.5))
	} else if !d.locked {
		box.Label("编辑桌面歌词").Cursor(ui.CursorPointer).OnClick(func() { d.edit(true) })
	}
	d.prepare(width, height)
	rows := d.rows(pos)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if d.editing {
			r.Y += toolsHeight
			r.H -= toolsHeight
			drawGrip(p, r)
		}
		d.paint(p, r, rows, pos)
	})
	if d.editing {
		box.Children(func() { d.toolbar(c) })
	}
}

func main() {
	mygo.App.WhenReady(func() {
		area := mygo.Screen.PrimaryDisplay().WorkArea
		w := min(940, area.Width-24)
		d := newDemo(time.Now())
		d.desktopBounds = mygo.Rectangle{X: area.X + (area.Width-w)/2, Y: area.Y + area.Height - 182, Width: w, Height: 156}
		d.panel = mygo.NewWindow(mygo.WindowOptions{Title: "奶蛙音乐 · 桌面歌词预览", Width: panelW, Height: panelH, DisableResize: true, Content: ui.View(d.controls)})
		d.overlay = mygo.NewWindow(mygo.WindowOptions{Title: "奶蛙音乐 · 歌词浮窗", Panel: true, Hidden: true, Frameless: true, Transparent: true, DisableShadow: true, DisableResize: true, Width: w, Height: 156, Content: ui.View(d.overlayView)})
		d.resizeContent = d.overlay.SetContentSize
		d.overlay.SetAlwaysOnTop(true)
		d.place()
		d.overlay.ShowInactive()
		d.panel.OnClosed(mygo.App.Quit)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
