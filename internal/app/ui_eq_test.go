package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/effects"
	"milkfrog-music/internal/netease"
)

func newEQTestApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1500)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	dropEQIntoChain(t, tt)
	tt.Frame()
	return a, tt
}

func dropEQIntoChain(t *testing.T, tt *ui.Tester) {
	t.Helper()
	src, ok := tt.Find("拖动 Digital EQ 到效果器链")
	if !ok {
		t.Fatalf("no Digital EQ library item in %q", tt.Texts())
	}
	dst, ok := tt.Find("Channel Strip 效果器节点 1")
	if !ok {
		t.Fatalf("no channel strip node in %q", tt.Texts())
	}
	x, y := src.X+src.W/2, src.Y+src.H/2
	tx, ty := dst.X+dst.W*0.8, dst.Y+dst.H/2
	tt.Press(x, y)
	tt.Move(x+8, y)
	tt.Move(tx, ty)
	tt.Frame()
	tt.Release(tx, ty)
	tt.Frame()
	tt.Frame()
}

func selectedEQ(t *testing.T, a *app) *stripNode {
	t.Helper()
	n := a.effects.selectedNode()
	if n == nil || n.Kind != stripDigitalEQ {
		t.Fatalf("selected node = %+v, want a digital EQ", n)
	}
	return n
}

// Every band's type, frequency, gain, Q and enabled state, plus the output
// trim, survives the trip to the DSP and back, endpoints included.
func TestEQPanelEffectsRoundTrip(t *testing.T) {
	e := defaultEQPanel()
	e.Output = -18
	e.Bands = [7]eqBand{
		{Type: eqTypeHP, Freq: eqFMin, Gain: -eqMaxDB, Q: eqQMin, On: true},
		{Type: eqTypeLS, Freq: 110, Gain: eqMaxDB, Q: eqQMax, On: false},
		{Type: eqTypePK, Freq: 350, Gain: -3.5, Q: 1, On: true},
		{Type: eqTypeHS, Freq: 9000, Gain: 6.25, Q: 0.71, On: true},
		{Type: eqTypeLP, Freq: eqFMax, Gain: 2, Q: 0.5, On: false},
		{Type: eqTypePK, Freq: 1200, Gain: -12.5, Q: 2.5, On: false},
		{Type: eqTypePK, Freq: 3800, Gain: 9, Q: 12, On: true},
	}
	got := eqPanelFromEffects(e.toEffectsEQ())
	if got.Output != e.Output || got.Bands != e.Bands {
		t.Fatalf("round trip = output %v bands %+v\nwant output %v bands %+v",
			got.Output, got.Bands, e.Output, e.Bands)
	}
}

// A band type this build does not know becomes a peak in both directions,
// rather than an unnamed filter.
func TestEQUnknownBandTypeFallsBackToPeak(t *testing.T) {
	e := defaultEQPanel()
	e.Bands[3].Type = eqBandType("bogus")
	if got := e.toEffectsEQ().Bands[3].Type; got != effects.EQTypePeak {
		t.Errorf("panel unknown type became %q, want %q", got, effects.EQTypePeak)
	}

	p := effects.EQDefault()
	p.Bands[3].Type = "bogus"
	if got := eqPanelFromEffects(p).Bands[3].Type; got != eqTypePK {
		t.Errorf("DSP unknown type became %q, want %q", got, eqTypePK)
	}
}

// An off band is identity whatever gain it stores; an enabled cut or output
// trim is not. Reset flattens the curve and leaves the node bypassed.
func TestEQNeutralAndReset(t *testing.T) {
	e := defaultEQPanel()
	if !e.isNeutral() {
		t.Fatal("the flat default was not neutral")
	}
	e.Bands[0].Gain = 5 // HP is off, so its stale gain does not matter.
	if !e.isNeutral() {
		t.Fatal("an off band's gain made the panel non-neutral")
	}
	e.Bands[0].On = true
	if e.isNeutral() {
		t.Fatal("an enabled cut reported neutral")
	}
	e.Bands[0].On = false
	e.Bands[3].Gain = 1.5
	if e.isNeutral() {
		t.Fatal("an enabled peak's gain reported neutral")
	}
	e.Output = 2
	e.resetToNeutral()
	if !e.isNeutral() || e.Output != 0 {
		t.Fatalf("reset panel = %+v, want neutral at 0 dB", e)
	}

	n := stripNode{Kind: stripDigitalEQ, Bypass: false}
	n.EQ.Bands[3] = eqBand{Type: eqTypePK, Freq: 1200, Gain: 4, Q: 1, On: true}
	n.resetToNeutral()
	if !n.Bypass || !n.isNeutral() {
		t.Fatalf("reset node = bypass %v neutral %v, want bypassed and neutral", n.Bypass, n.isNeutral())
	}
}

// Editing a band's gain in the dropped Digital EQ reaches the player as a
// KindEQ node with that band's new gain.
func TestEQGainEditReachesPlayer(t *testing.T) {
	a, tt := newEQTestApp(t)
	n := selectedEQ(t, a)
	band := n.EQ.Selected
	field, ok := tt.Find("频段增益数值")
	if !ok {
		t.Fatalf("no gain field in %q", tt.Texts())
	}
	tt.ClickAt(field.X+field.W/2, field.Y+field.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("6")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	c := a.pl.EffectChain()
	var eq *effects.Node
	for i := range c.Nodes {
		if c.Nodes[i].Kind == effects.KindEQ {
			eq = &c.Nodes[i]
		}
	}
	if eq == nil {
		t.Fatalf("player chain = %+v, want a KindEQ node", c.Nodes)
	}
	wantClose(t, "player EQ band gain", eq.EQ.Bands[band].GainDB, 6)
	if eq.Bypass {
		t.Error("editing the curve left the player node bypassed")
	}
}

// Applying a preset is a discrete edit, but the player must have the new
// curve on the commit's own frame.
func TestEQPresetReachesPlayerSameFrame(t *testing.T) {
	a, tt := newEQTestApp(t)
	n := selectedEQ(t, a)
	if err := tt.Click("预设 VOCAL"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	eq := playerEQNode(t, a)
	if eq.Bypass {
		t.Fatal("the preset left the player node bypassed")
	}
	wantEQParams(t, eq.EQ, n.EQ.toEffectsEQ())
}

// Dragging a node changes its frequency and gain; Shift makes the same move
// five times finer.
func TestEQNodeDragAndShift(t *testing.T) {
	t.Run("normal", func(t *testing.T) {
		a, tt := newEQTestApp(t)
		r, ok := tt.Find("数字 EQ 频响曲线")
		if !ok {
			t.Fatalf("no EQ curve in %q", tt.Texts())
		}
		n := selectedEQ(t, a)
		b := &n.EQ.Bands[n.EQ.Selected]
		b.Freq, b.Gain, b.On = 1200, 0, true
		x := r.X + eqFreqToX(b.Freq, r.W)
		y := r.Y + eqGainToY(0, r.H)
		dx, dy := r.W*0.132, -r.H*0.161
		tt.Press(x, y)
		tt.Move(x+dx, y+dy)
		tt.Frame()
		tt.Release(x+dx, y+dy)
		tt.Frame()
		if b.Freq < 2000 {
			t.Errorf("frequency after drag = %.0f Hz, want above 2000", b.Freq)
		}
		if b.Gain < 5 || b.Gain > 7 {
			t.Errorf("gain after drag = %.1f dB, want about 5.8", b.Gain)
		}
		if n.Bypass {
			t.Error("dragging a node did not lift the node bypass")
		}
	})

	t.Run("shift", func(t *testing.T) {
		a, tt := newEQTestApp(t)
		r, ok := tt.Find("数字 EQ 频响曲线")
		if !ok {
			t.Fatalf("no EQ curve in %q", tt.Texts())
		}
		n := selectedEQ(t, a)
		b := &n.EQ.Bands[n.EQ.Selected]
		b.Freq, b.Gain, b.On = 1200, 0, true
		x := r.X + eqFreqToX(b.Freq, r.W)
		y := r.Y + eqGainToY(0, r.H)
		dx, dy := r.W*0.132, -r.H*0.161
		tt.HoldModifiers(ui.Shift)
		tt.Press(x, y)
		tt.Move(x+dx, y+dy)
		tt.Frame()
		tt.Release(x+dx, y+dy)
		tt.HoldModifiers(0)
		tt.Frame()
		if b.Freq < 1300 || b.Freq > 1600 {
			t.Errorf("shifted frequency = %.0f Hz, want about 1440", b.Freq)
		}
		if b.Gain < 0.5 || b.Gain > 2 {
			t.Errorf("shifted gain = %.2f dB, want about 1.2", b.Gain)
		}
	})
}

func playerEQNode(t *testing.T, a *app) *effects.Node {
	t.Helper()
	c := a.pl.EffectChain()
	for i := range c.Nodes {
		if c.Nodes[i].Kind == effects.KindEQ {
			return &c.Nodes[i]
		}
	}
	t.Fatalf("player chain = %+v, want a KindEQ node", c.Nodes)
	return nil
}

// Dragging a curve node pushes every intermediate move to the player before
// the pointer is let go, not only the release.
func TestEQNodeDragReachesPlayerWhilePressed(t *testing.T) {
	a, tt := newEQTestApp(t)
	n := selectedEQ(t, a)
	band := n.EQ.Selected
	b := &n.EQ.Bands[band]
	b.Freq, b.Gain, b.On = 1200, 0, true
	tt.Frame()
	r, ok := tt.Find("数字 EQ 频响曲线")
	if !ok {
		t.Fatalf("no EQ curve in %q", tt.Texts())
	}
	x := r.X + eqFreqToX(b.Freq, r.W)
	y := r.Y + eqGainToY(0, r.H)
	dx, dy := r.W*0.08, -r.H*0.09

	tt.Press(x, y)
	tt.Move(x+dx, y+dy)
	tt.Frame()
	if b.Freq == 1200 && b.Gain == 0 {
		t.Fatal("the app did not take the pointer move")
	}
	eq := playerEQNode(t, a)
	wantClose(t, "player frequency mid-drag", eq.EQ.Bands[band].FreqHz, float64(b.Freq))
	wantClose(t, "player gain mid-drag", eq.EQ.Bands[band].GainDB, float64(b.Gain))
	midFreq, midGain := b.Freq, b.Gain

	tt.Move(x+dx*2, y+dy*2)
	tt.Frame()
	if b.Freq == midFreq && b.Gain == midGain {
		t.Fatal("the second pointer move did not reach the app")
	}
	eq = playerEQNode(t, a)
	wantClose(t, "player frequency after a second move", eq.EQ.Bands[band].FreqHz, float64(b.Freq))
	wantClose(t, "player gain after a second move", eq.EQ.Bands[band].GainDB, float64(b.Gain))
	tt.Release(x+dx*2, y+dy*2)
	tt.Frame()
}

// The editor's slider also reaches the player on each move while held.
func TestEQSliderReachesPlayerWhilePressed(t *testing.T) {
	a, tt := newEQTestApp(t)
	n := selectedEQ(t, a)
	band := n.EQ.Selected
	b := &n.EQ.Bands[band]
	b.Freq = 1200
	b.On = true
	tt.Frame()
	slider, ok := tt.Find("中心频率滑杆")
	if !ok {
		t.Fatalf("no frequency slider in %q", tt.Texts())
	}
	y := slider.Y + slider.H/2
	tt.Press(slider.X+slider.W*0.5, y)
	tt.Frame()
	if b.Freq == 1200 {
		t.Fatal("the slider press did not change the frequency")
	}
	eq := playerEQNode(t, a)
	wantClose(t, "player frequency on slider press", eq.EQ.Bands[band].FreqHz, float64(b.Freq))
	mid := b.Freq

	tt.Move(slider.X+slider.W*0.75, y)
	tt.Frame()
	if b.Freq == mid {
		t.Fatal("the slider move did not change the frequency before release")
	}
	eq = playerEQNode(t, a)
	wantClose(t, "player frequency on slider move", eq.EQ.Bands[band].FreqHz, float64(b.Freq))
	tt.Release(slider.X+slider.W*0.75, y)
	tt.Frame()
}

// A second click on a node toggles the band, as the design's double click.
func TestEQDoubleClickTogglesBand(t *testing.T) {
	a, tt := newEQTestApp(t)
	r, ok := tt.Find("数字 EQ 频响曲线")
	if !ok {
		t.Fatalf("no EQ curve in %q", tt.Texts())
	}
	n := selectedEQ(t, a)
	b := &n.EQ.Bands[n.EQ.Selected]
	b.Freq, b.Gain, b.On = 1200, 0, true
	x := r.X + eqFreqToX(b.Freq, r.W)
	y := r.Y + eqGainToY(0, r.H)
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	if b.On {
		t.Fatal("double click left the band enabled")
	}
}

// The wheel changes Q only when the pointer is over a node; elsewhere it
// scrolls the page instead.
func TestEQWheelOnlyOnNode(t *testing.T) {
	a, tt := newEQTestApp(t)
	n := selectedEQ(t, a)
	b := &n.EQ.Bands[n.EQ.Selected]
	b.Freq, b.Gain, b.Q, b.On = 1200, 0, 1, true
	r, ok := tt.Find("数字 EQ 频响曲线")
	if !ok {
		t.Fatalf("no EQ curve in %q", tt.Texts())
	}
	before := b.Q
	tt.Wheel(r.X+20, r.Y+20, 0, -1)
	tt.Frame()
	if b.Q != before {
		t.Fatalf("wheel away from a node changed Q from %.2f to %.2f", before, b.Q)
	}
	r, ok = tt.Find("数字 EQ 频响曲线")
	if !ok {
		t.Fatalf("no EQ curve after scrolling in %q", tt.Texts())
	}
	x := r.X + eqFreqToX(b.Freq, r.W)
	y := r.Y + eqGainToY(0, r.H)
	tt.Wheel(x, y, 0, -1)
	tt.Frame()
	if b.Q <= before {
		t.Fatalf("wheel over the node left Q at %.2f, want above %.2f", b.Q, before)
	}
}

// The number field commits on Enter, reverts illegal text, and follows the
// slider back when the slider is dragged.
func TestEQNumberFieldAndSliderStayInSync(t *testing.T) {
	a, tt := newEQTestApp(t)
	n := selectedEQ(t, a)
	b := &n.EQ.Bands[n.EQ.Selected]
	b.Freq = 1200
	tt.Frame()
	field, ok := tt.Find("中心频率数值")
	if !ok {
		t.Fatalf("no frequency field in %q", tt.Texts())
	}
	click := func() {
		tt.ClickAt(field.X+field.W/2, field.Y+field.H/2)
		tt.Key(ui.Cmd, ui.KeyA)
	}
	click()
	tt.Type("5000")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if b.Freq != 5000 {
		t.Fatalf("typed frequency = %.0f, want 5000", b.Freq)
	}
	if got, ok := tt.Access("中心频率数值"); !ok || got.Value != "5000" {
		t.Fatalf("field value = %+v, want 5000", got.Value)
	}

	click()
	tt.Type("not a number")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if b.Freq != 5000 {
		t.Fatalf("illegal text changed frequency to %.0f", b.Freq)
	}
	if got, ok := tt.Access("中心频率数值"); !ok || got.Value != "5000" {
		t.Fatalf("illegal text left value %q, want 5000", got.Value)
	}

	slider, ok := tt.Find("中心频率滑杆")
	if !ok {
		t.Fatalf("no frequency slider in %q", tt.Texts())
	}
	tt.ClickAt(slider.X+slider.W*0.75, slider.Y+slider.H/2)
	tt.Frame()
	if b.Freq == 5000 {
		t.Fatal("slider did not change the frequency")
	}
	if got, _ := tt.Access("中心频率数值"); got.Value == "" || got.Value == "5000" {
		t.Fatalf("field did not follow the slider: %q", got.Value)
	}
}

// With NM_FRAMES set, saves the chain card and the Digital EQ panel.
func TestEQFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	id := a.effects.insert(stripDigitalEQ, 1)
	if n := a.effects.node(id); n != nil {
		n.Bypass = false
		n.EQ.applyPreset("vocal")
	}
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1500)
	tt.Advance(time.Second)
	tt.Frame()
	saveTester := func(tt *ui.Tester, name string) {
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
	save := func(name string) { saveTester(tt, name) }
	save("eq-chain.png")
	a.effects.Scroll.Y = 360
	tt.Frame()
	save("eq-panel.png")
	if n := a.effects.node(id); n != nil {
		n.EQ.Hover = n.EQ.Selected
	}
	tt.Frame()
	save("eq-hover.png")

	// Both panel styles on one frame: the cold channel strip and the warm
	// Digital EQ, each 480 px wide.
	strip := a.effects.node(1)
	eq := a.effects.node(id)
	if strip == nil || eq == nil {
		t.Fatal("missing strip or EQ node for the combined frame")
	}
	combined := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Grow(1).Padding(16).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				col := ui.Column(c).Width(effectsContentWidth).Gap(14)
				col.Children(func() {
					ui.Text(c, "CHANNEL STRIP").FontSize(11).FontWeight(700).LetterSpacing(2.2).TextColor(stripDim)
					stripPanel(c, "shot-strip", &strip.Params, stripMeterFrame{
						InL: -24, InR: -24, OutL: -18, OutR: -18, GR: 4, Peak: -18,
					}, false, a.effects.gesture)
					ui.Text(c, "DIGITAL EQ").FontSize(11).FontWeight(700).LetterSpacing(2.2).TextColor(stripDim)
					eqPanelView(c, "shot-eq", eq)
				})
			})
		})
	}, 1200, 1750)
	combined.Frame()
	saveTester(combined, "eq-and-strip.png")
}
