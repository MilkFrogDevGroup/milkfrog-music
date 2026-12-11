package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
)

// fakeSpectrumFeed supplies a spectrum frame and records the capture calls,
// so the page lifecycle is testable without audio.
type fakeSpectrumFeed struct {
	playing bool
	frame   player.Spectrum
	calls   []bool
}

func (f *fakeSpectrumFeed) Playing() bool              { return f.playing }
func (f *fakeSpectrumFeed) Spectrum() player.Spectrum  { return f.frame }
func (f *fakeSpectrumFeed) SetSpectrumEnabled(on bool) { f.calls = append(f.calls, on) }

func (f *fakeSpectrumFeed) lastCall() (bool, bool) {
	if len(f.calls) == 0 {
		return false, false
	}
	return f.calls[len(f.calls)-1], true
}

// fakeSpectrumBands is a broad low-mid shape with a presence lift, enough to
// show the analyzer's curve in a screenshot.
func fakeSpectrumBands() [player.SpectrumBands]float32 {
	var b [player.SpectrumBands]float32
	for i := range b {
		f := float64(i) / float64(player.SpectrumBands-1)
		low := 0.86 * math.Exp(-math.Pow((f-0.16)/0.15, 2))
		mid := 0.62 * math.Exp(-math.Pow((f-0.54)/0.16, 2))
		air := 0.38 * math.Exp(-math.Pow((f-0.84)/0.11, 2))
		b[i] = float32(min(1, max(0, low+mid+air+0.06)))
	}
	return b
}

// The 64 player bands become 256 monotone points: endpoints copied exactly,
// no overshoot, and every value inside [0,1].
func TestUpsampleSpectrum(t *testing.T) {
	var ramp [player.SpectrumBands]float32
	for i := range ramp {
		ramp[i] = float32(i) / float32(player.SpectrumBands-1)
	}
	out := upsampleSpectrum(ramp)
	if out[0] != 0 || math.Abs(float64(out[spectrumPoints-1])-1) > 1e-6 {
		t.Fatalf("endpoints = %.4f..%.4f, want 0..1", out[0], out[spectrumPoints-1])
	}
	for i, v := range out {
		if v < 0 || v > 1 {
			t.Fatalf("point %d = %.4f, outside [0,1]", i, v)
		}
		if i > 0 && v < out[i-1]-1e-6 {
			t.Fatalf("ramp not monotone at %d: %.4f then %.4f", i, out[i-1], v)
		}
	}

	var spike [player.SpectrumBands]float32
	spike[10] = 1
	out = upsampleSpectrum(spike)
	if out[0] != 0 || out[spectrumPoints-1] != 0 {
		t.Fatalf("spike endpoints = %.4f..%.4f, want 0..0", out[0], out[spectrumPoints-1])
	}
	for i, v := range out {
		if v < 0 || v > 1 {
			t.Fatalf("spike point %d = %.4f, overshot [0,1]", i, v)
		}
	}
}

// A rise follows the quick tau and a fall the slow one.
func TestSmoothSpectrum(t *testing.T) {
	var target, prev [spectrumPoints]float32
	target[0] = 1
	rise := smoothSpectrum(prev, target, 16*time.Millisecond)
	wantRise := 1 - math.Exp(-16.0/60.0)
	if math.Abs(float64(rise[0])-wantRise) > 1e-4 {
		t.Fatalf("rise = %.4f, want %.4f", rise[0], wantRise)
	}

	fall := smoothSpectrum(target, prev, 16*time.Millisecond)
	wantFall := math.Exp(-16.0 / 260.0)
	if math.Abs(float64(fall[0])-wantFall) > 1e-4 {
		t.Fatalf("fall = %.4f, want %.4f", fall[0], wantFall)
	}
}

// The exponential follower gives the same result for the same elapsed time at
// 60fps and at 30fps.
func TestSmoothSpectrumFrameRate(t *testing.T) {
	var target [spectrumPoints]float32
	for i := range target {
		target[i] = 1
	}
	var a, b [spectrumPoints]float32
	for range 33 {
		a = smoothSpectrum(a, target, 16*time.Millisecond)
	}
	for range 16 {
		b = smoothSpectrum(b, target, 33*time.Millisecond)
	}
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1e-3 {
			t.Fatalf("point %d: 16ms frames %.5f, 33ms frames %.5f", i, a[i], b[i])
		}
	}
}

// A full-scale band reaches the 0 dB line, silence sits on the -78 dB floor,
// and the curve spans the well from edge to edge.
func TestSpectrumCurveGeometry(t *testing.T) {
	r := ui.Rect{X: 100, Y: 40, W: 934, H: 398}
	zeroY := r.Y + eqGainToY(0, r.H)
	if got := spectrumY(r, 1); math.Abs(float64(got-zeroY)) > 0.01 {
		t.Fatalf("full-scale y = %.2f, want %.2f", got, zeroY)
	}
	if got, want := spectrumY(r, 0), r.Y+r.H-1; math.Abs(float64(got-want)) > 0.01 {
		t.Fatalf("silent y = %.2f, want %.2f", got, want)
	}
	if spectrumX(0, r.W) != 0 || spectrumX(spectrumPoints-1, r.W) != r.W {
		t.Fatalf("curve x = %.2f..%.2f, want 0..%.2f", spectrumX(0, r.W), spectrumX(spectrumPoints-1, r.W), r.W)
	}
}

// Capture is on only for a visible, playing EQ panel; closing, stopping,
// selecting a strip, or switching SPEC off turns it back off.
func TestSpectrumCaptureLifecycle(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	eqID := a.effects.insert(stripDigitalEQ, 1)
	stripID := a.effects.Chain[0].ID
	a.nowPlaying, a.effectsOpen = true, true
	feed := &fakeSpectrumFeed{playing: true, frame: player.Spectrum{Valid: true, Bands: fakeSpectrumBands()}}
	a.spectrum.feed = feed
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if last, ok := feed.lastCall(); !ok || !last {
		t.Fatalf("opening the EQ page did not enable spectrum: calls %v", feed.calls)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if last, _ := feed.lastCall(); last {
		t.Fatalf("closing the page left spectrum enabled: calls %v", feed.calls)
	}

	a.effectsOpen, a.effectsClose = true, false
	tt.Frame()
	if last, _ := feed.lastCall(); !last {
		t.Fatalf("reopening the page did not enable spectrum: calls %v", feed.calls)
	}

	feed.playing = false
	tt.Frame()
	if last, _ := feed.lastCall(); last {
		t.Fatalf("stopping playback left spectrum enabled: calls %v", feed.calls)
	}
	feed.playing = true
	tt.Frame()
	if last, _ := feed.lastCall(); !last {
		t.Fatalf("resuming playback did not re-enable spectrum: calls %v", feed.calls)
	}

	a.effects.Selected = stripID
	tt.Frame()
	if last, _ := feed.lastCall(); last {
		t.Fatalf("a channel strip panel left spectrum enabled: calls %v", feed.calls)
	}
	a.effects.Selected = eqID
	tt.Frame()
	if last, _ := feed.lastCall(); !last {
		t.Fatalf("selecting the EQ did not re-enable spectrum: calls %v", feed.calls)
	}

	if err := tt.Click("频谱显示"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.spectrum.off {
		t.Fatal("SPEC did not switch off")
	}
	if a.spectrum.points != [spectrumPoints]float32{} || a.spectrum.target != [spectrumPoints]float32{} {
		t.Fatal("SPEC off left the analyzer curve on screen")
	}
	tt.Frame()
	if last, _ := feed.lastCall(); last {
		t.Fatalf("SPEC off left spectrum enabled: calls %v", feed.calls)
	}
}
