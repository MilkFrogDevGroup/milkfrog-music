package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
)

func TestNowPlayingClosesAsOneLayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("待播清单") {
		t.Fatal("now playing did not open")
	}
	// Mid-way out, it still covers the page and the sidebar alike.
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	img := tt.Image()
	sx, sy := img.Bounds().Dx(), img.Bounds().Dy()
	dark := func(x, y float32) bool {
		r, g, b, _ := img.At(int(x*float32(sx)/1200), int(y*float32(sy)/800)).RGBA()
		return (r+g+b)/3 < 0x9000
	}
	if !dark(900, 400) || !dark(100, 400) {
		t.Errorf("page %v, sidebar %v: the closing layer should cover both", dark(900, 400), dark(100, 400))
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.HasText("待播清单") {
		t.Error("now playing still shows after closing")
	}
}

func TestQueueStaysAsATrackIsPlayed(t *testing.T) {
	a := newTestApp()
	var tracks []netease.Track
	for i := range 12 {
		tracks = append(tracks, netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("歌%02d", i), Duration: 200000})
	}
	a.pl.Cue(tracks)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("歌05"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌05" {
		t.Fatalf("playing %q, want 歌05", got)
	}
	// The tracks before it are still listed, as they were.
	for _, s := range []string{"歌01", "歌04", "歌06", "歌09"} {
		if !tt.HasText(s) {
			t.Errorf("missing %q in %q", s, tt.Texts())
		}
	}
}

// The app chooses Now Playing's pane before it makes the player: it
// crashed on start when the choice asked the player what played.
func TestLyricsPaneBeforePlayer(t *testing.T) {
	a := &app{settings: settings{LyricsStage: true}}
	if pane := a.lyricsPaneChosen(); pane != paneStage {
		t.Errorf("pane %d", pane)
	}
}

// 上一首 plays the song before, however far this one has played: a few
// seconds in, it went back to this one's start, and took a second click.
func TestPrevGoesBackASong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 200000}, {ID: 2, Name: "二", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.pl.Next() // establish a departed entry in playback history
	a.pl.Hold(30 * time.Second)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("上一首"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id := a.pl.Current().ID; id != 1 {
		t.Errorf("playing %d, want the previous entry, 1", id)
	}
}

// Now Playing holds still as the quality's badge goes, while the next song
// loads, and comes back: the row of times grew with it, moving the column.
func TestNowPlayingHoldsStillWithoutBadge(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	var at []float32
	for _, st := range []*netease.Stream{{Level: "lossless"}, nil} {
		a.pl.SetStream(st)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r, ok := tt.Find("专辑封面")
		if !ok {
			t.Fatal("no cover")
		}
		at = append(at, r.Y)
	}
	if at[0] != at[1] {
		t.Errorf("the cover moved from %v to %v as the badge went", at[0], at[1])
	}
}

// ⌘ and a number choose Now Playing's tab in that place, for a song and
// for an episode, whose tabs are others: its last is the comments, wherever
// the captions it may have put it.
func TestCmdNumberChoosesTab(t *testing.T) {
	for _, c := range []struct {
		track netease.Track
		keys  []int // from 1, 0 for the last tab
		panes []int
	}{
		{netease.Track{ID: 1, Name: "宝船", Duration: 200000}, []int{5, 3, 2, 1}, []int{paneWall, paneAnalysis, paneStage, paneLyrics}},
		{netease.Track{ID: 2, Name: "节目", ProgramID: 9, Duration: 200000}, []int{0, 1}, []int{paneComments, paneProgram}},
	} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.ProMode = true
		a.pl.Cue([]netease.Track{c.track})
		a.pl.SetLyrics(nil)
		a.nowPlaying = true
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		for i, n := range c.keys {
			if n == 0 {
				n = len(a.npTabs())
			}
			tt.Key(ui.Cmd, ui.Key1+ui.Key(n-1))
			tt.Frame()
			if a.npPane != c.panes[i] {
				t.Errorf("%s: ⌘%d chose pane %d, want %d", c.track.Name, n, a.npPane, c.panes[i])
			}
		}
	}
}

// The tab Now Playing fills is the one of the pane it shows: the tabs put
// the stage before the queue and the wall before the comments, so a pane's
// own number is not its tab's. Choosing comments used to fill the wall's
// tab, and the queue the stage's.
func TestNowPlayingActiveTabFollowsPane(t *testing.T) {
	for _, c := range []struct {
		name  string
		track netease.Track
		panes []int
	}{
		{"song", netease.Track{ID: 1, Name: "宝船", Duration: 200000}, []int{paneLyrics, paneStage, paneAnalysis, paneQueue, paneWall, paneComments}},
		{"episode", netease.Track{ID: 2, Name: "节目", ProgramID: 9, Duration: 200000}, []int{paneProgram, paneQueue, paneComments}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.ProMode = true
			a.pl.Cue([]netease.Track{c.track})
			a.nowPlaying = true
			var shown, target int
			var ok bool
			tt := ui.NewTester(func(ctx *ui.Context) {
				ok = false
				tr := a.pl.Current()
				if tr == nil {
					return
				}
				p := a.nowPlayingScene(ctx, tr)
				if p.Active < 0 || p.Active >= len(p.Tabs) {
					return
				}
				shown, target, ok = p.Active, p.Tabs[p.Active].Open.Target.Index, true
			}, 1200, 800)
			for _, pane := range c.panes {
				a.npPane = pane
				tt.Frame()
				if !ok {
					t.Fatalf("pane %d: no tab is active", pane)
				}
				if target != pane {
					t.Errorf("pane %d fills tab %d, which shows pane %d", pane, shown, target)
				}
			}
		})
	}
}

// Now Playing's tabs stay where they are going from one pane to another,
// and as the comments' count changes: the lyrics, the queue and the
// comments had them over the pane, and the stage and the wall at the top
// on the right, where a longer count pushed the others along.
func TestNowPlayingTabsStayPut(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	settle := func() {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	settle()
	first, ok := tt.Find("歌词")
	if !ok {
		t.Fatal("no 歌词 tab")
	}
	for _, tab := range []string{"律动", "待播清单", "选歌", "歌词"} {
		tt.Click(tab)
		settle()
		if a.npPane == paneLyrics && tab != "歌词" {
			t.Fatalf("%s was not chosen", tab)
		}
		if r, _ := tt.Find("歌词"); r.X != first.X || r.Y != first.Y {
			t.Errorf("on %s the 歌词 tab is at %v,%v, was at %v,%v", tab, r.X, r.Y, first.X, first.Y)
		}
	}
	for _, pane := range []int{paneStage, paneLyrics} {
		a.npPane = pane
		a.comments.loaded, a.comments.total = true, 0
		settle()
		a.comments.total = 12345678
		settle()
		if r, _ := tt.Find("歌词"); r.X != first.X || r.Y != first.Y {
			t.Errorf("in pane %d, with the count, the 歌词 tab is at %v,%v, was at %v,%v", pane, r.X, r.Y, first.X, first.Y)
		}
	}
}

// Closing during entry and reopening during exit must not leave a cached player blocking taps or change playback.
func TestPhonePlayerInterruptedTransitions(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneApp()
			a.settings.MobileTheme = theme
			track, position := a.pl.Current().ID, a.pl.Position()
			tt := phoneFrame(a)
			tapLabel(t, tt, "打开正在播放")
			tt.Advance(100 * time.Millisecond)
			tt.Key(0, ui.KeyBack)
			tt.Frame()
			if a.nowPlaying {
				t.Fatal("back during entry did not dismiss the player")
			}
			// The closing texture must let the mini player's next tap through.
			tt.Advance(40 * time.Millisecond)
			tapLabel(t, tt, "打开正在播放")
			tt.Advance(time.Second)
			tt.Frame()
			if !a.nowPlaying {
				t.Fatal("exit transition blocked reopening")
			}
			tapLabel(t, tt, "查看歌词")
			tt.Advance(time.Second)
			tapLabel(t, tt, "关闭歌词")
			tt.Advance(40 * time.Millisecond)
			tapLabel(t, tt, "打开正在播放")
			tt.Advance(time.Second)
			tt.Frame()
			if !a.nowPlaying || a.phoneNow.lyrics {
				t.Fatal("reopening during lyrics exit did not restore the cover")
			}
			tapLabel(t, tt, "切换到歌词")
			tt.Advance(time.Second)
			if !a.phoneNow.lyrics {
				t.Fatal("reopened player no longer accepts tab input")
			}
			tapLabel(t, tt, "关闭歌词")
			tt.Advance(time.Second)
			tt.Frame()
			if a.nowPlaying || a.npOpen {
				t.Fatal("player remained open after the fade out")
			}
			if a.pl.Current().ID != track || a.pl.Position() != position {
				t.Fatal("view transitions changed playback")
			}
		})
	}
}

// The button beside the volume opens the full-screen effects page, and a
// library item dropped on its chain joins it; Bypass greys that node out, and
// its cross removes it.
func TestEffectsChainDropBypassRemove(t *testing.T) {
	a := proTestApp()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = stripState{Seq: 1} // an emptied chain keeps its sequence
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("效果器链"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.effectsOpen {
		t.Fatal("the volume button did not open the effects page")
	}
	src, ok := tt.Find("拖动 Channel Strip 到效果器链")
	if !ok {
		t.Fatalf("no library item in %q", tt.Texts())
	}
	dst, ok := tt.Find("空效果器槽")
	if !ok {
		t.Fatal("no chain drop target")
	}
	x, y := src.X+src.W/2, src.Y+src.H/2
	tx, ty := dst.X+dst.W*0.55, dst.Y+dst.H/2
	tt.Press(x, y)
	tt.Move(x+8, y)
	tt.Move(tx, ty)
	tt.Frame()
	tt.Release(tx, ty)
	tt.Frame()
	tt.Frame()
	if n := len(a.effects.Chain); n != 1 {
		t.Fatalf("dropped into the chain: %d nodes, want 1", n)
	}
	if a.effects.Selected != a.effects.Chain[0].ID {
		t.Error("the dropped effect is not selected")
	}
	if err := tt.Click("Bypass"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.effects.Chain[0].Bypass {
		t.Error("Bypass did not bypass the node")
	}
	if err := tt.Click("移除 Channel Strip"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.effects.Chain) != 0 || a.effects.Selected != 0 {
		t.Fatalf("removed node: %d left, selected %d", len(a.effects.Chain), a.effects.Selected)
	}
}

// Dragging one chain node past another reorders the chain.
func TestEffectsChainReordersNodes(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.effects.insert(stripChannelStrip, 1)
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	first, ok := tt.Find("Channel Strip 效果器节点 1")
	if !ok {
		t.Fatalf("no first node in %q", tt.Texts())
	}
	second, ok := tt.Find("Channel Strip 效果器节点 2")
	if !ok {
		t.Fatal("no second node")
	}
	x, y := first.X+first.W/2, first.Y+first.H/2
	tx, ty := second.X+second.W*0.8, second.Y+second.H/2
	tt.Press(x, y)
	tt.Move(x+8, y)
	tt.Move(tx, ty)
	tt.Frame()
	tt.Release(tx, ty)
	tt.Frame()
	tt.Frame()
	if len(a.effects.Chain) != 2 || a.effects.Chain[0].ID != 2 || a.effects.Chain[1].ID != 1 {
		t.Fatalf("order after drag: %+v", []uint64{a.effects.Chain[0].ID, a.effects.Chain[1].ID})
	}
}

// A knob moves by a relative vertical drag: the control beside the chain
// takes the pointer, rather than the draggable card under it.
func TestStripKnobDragIsRelative(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1000)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	knob, ok := tt.Find("High Gain")
	if !ok {
		t.Fatalf("no High Gain knob in %q", tt.Texts())
	}
	was := a.effects.Chain[0].Params.HighGain
	x, y := knob.X+knob.W/2, knob.Y+knob.H/2
	tt.Press(x, y)
	tt.Move(x, y-20)
	tt.Frame()
	tt.Release(x, y-20)
	tt.Frame()
	want := was + 20.0/160*30
	if got := a.effects.Chain[0].Params.HighGain; got < want-0.2 || got > want+0.2 {
		t.Errorf("High Gain after 20 px up: %.2f dB, want %.2f", got, want)
	}
	// The arrows step a fortieth of the range once the dial has the focus.
	beforeKey := a.effects.Chain[0].Params.HighGain
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if got, want := a.effects.Chain[0].Params.HighGain, beforeKey+30.0/40; got < want-0.05 || got > want+0.05 {
		t.Errorf("High Gain after ArrowUp: %.2f dB, want %.2f", got, want)
	}
	// A double click restores the default.
	tt.Advance(600 * time.Millisecond)
	if err := tt.Click("High Gain"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("High Gain"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.effects.Chain[0].Params.HighGain; got != 3 {
		t.Errorf("double click left High Gain at %.2f dB, want its 3 dB default", got)
	}
}

// With NM_FRAMES set, saves the effects page with its chain and strip.
func TestEffectsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1000)
	tt.Advance(time.Second)
	tt.Frame()
	save := func(name string) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	save("effects-top.png")
	a.effects.Scroll.Y = 430
	tt.Frame()
	save("effects-strip.png")
	a.effects.Scroll.Y = 900
	tt.Frame()
	save("effects-level.png")
}
