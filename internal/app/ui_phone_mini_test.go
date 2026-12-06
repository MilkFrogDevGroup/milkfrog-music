package app

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/artcolor"
	"milkfrog-music/internal/skin"
)

// Pausing freezes rotation, while resume and track changes preserve the independent animation phase.
func TestPhoneMiniClock(t *testing.T) {
	var state phoneMiniState
	start := time.Unix(100, 0)
	state.tick(start, 7, true)
	state.tick(start.Add(time.Second), 7, false)
	if got := state.clock.at(start.Add(time.Hour)); got != 1 {
		t.Fatalf("paused clock advanced to %v", got)
	}
	state.tick(start.Add(time.Hour), 7, true)
	if got := state.clock.at(start.Add(time.Hour + 250*time.Millisecond)); got != 1.25 {
		t.Fatalf("resumed clock jumped to %v", got)
	}
	state.tick(start.Add(2*time.Hour), 8, true)
	if got := state.clock.at(start.Add(2 * time.Hour)); got != 3601 {
		t.Fatalf("track change reset the independent animation: %v", got)
	}
}

// Emitted particles keep their direction, travel only a short distance, and fade before expiring.
func TestPhoneMiniParticles(t *testing.T) {
	for serial := int64(0); serial < 100; serial++ {
		born := float64(serial) * phoneMiniEmission
		early, ok := phoneMiniParticleAt(7, serial, born+.1)
		if !ok {
			t.Fatal("particle missing after emission")
		}
		later, ok := phoneMiniParticleAt(7, serial, born+.5)
		if !ok || later.alpha >= early.alpha {
			t.Fatal("particle failed to fade")
		}
		if math.Abs(float64(early.x*later.y-early.y*later.x)) > .001 {
			t.Fatal("particle changed its random direction between frames")
		}
		if radius := math.Hypot(float64(later.x), float64(later.y)); radius <= 22 || radius > 32 {
			t.Fatalf("particle drifted beyond the cover: %v", radius)
		}
		if _, ok := phoneMiniParticleAt(7, serial, born+1); ok {
			t.Fatal("expired particle remained visible")
		}
		if _, ok := phoneMiniParticleAt(7, serial, born-.01); ok {
			t.Fatal("particle emitted before its birth")
		}
		repainted, _ := phoneMiniParticleAt(7, serial, born+.1)
		if early != repainted {
			t.Fatal("repainting rerolled a particle")
		}
	}
	one, _ := phoneMiniParticleAt(7, 0, .1)
	two, _ := phoneMiniParticleAt(7, 1, phoneMiniEmission+.1)
	if one.x == two.x && one.y == two.y {
		t.Fatal("successive particles have the same direction")
	}
}

// Tapping the rotating cover opens Now Playing without particles swallowing the tap or changing playback.
func TestPhoneMiniCoverOpensPlayer(t *testing.T) {
	asPhone(t)
	for _, theme := range []string{"milk", "system"} {
		t.Run(theme, func(t *testing.T) {
			a := phoneArtwork()
			a.settings.MobileTheme = theme
			track, position := a.pl.Current().ID, a.pl.Position()
			tt := phoneFrame(a)
			tt.Frame()
			tt.Advance(time.Second)
			r, ok := tt.Find("打开正在播放")
			if !ok {
				t.Fatal("mini player is missing")
			}
			// The 58-DIP artwork canvas is the first child of the open button.
			tt.ClickAt(r.X+29, r.Y+r.H/2)
			tt.Frame()
			tt.Advance(time.Second)
			if !a.nowPlaying || a.phoneMini.clock.moving {
				t.Fatal("cover tap did not open the player and suspend the hidden cover")
			}
			tt.Key(0, ui.KeyBack)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			if a.nowPlaying || !a.phoneMini.clock.moving {
				t.Fatal("returning from the player did not resume the mini cover")
			}
			if a.pl.Current().ID != track || a.pl.Position() != position {
				t.Fatal("opening the rotating cover changed playback")
			}
		})
	}
}

// Mini particles follow replacement artwork and theme instead of always using the app accent.
func TestPhoneMiniParticleTint(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := skin.Lookup(skin.Native).Tokens(ui.LightTheme())
		low, high := 0.0, .58
		if dark {
			p = skin.Lookup(skin.Native).Tokens(ui.DarkTheme())
			low, high = .72, 1
		}
		fallback := artcolor.ClampLightness(p.Accent, low, high)
		for _, missing := range []*artwork{nil, {}, {failed: true}} {
			if phoneMiniParticleTint(missing, p) != fallback {
				t.Fatal("unavailable artwork did not use theme-corrected fallback")
			}
		}
		var previous ui.Color
		for _, rgb := range []color.RGBA{{20, 40, 110, 255}, {255, 200, 220, 255}, {255, 255, 255, 255}, {0, 0, 0, 255}} {
			img := image.NewRGBA(image.Rect(0, 0, 2, 2))
			for y := range 2 {
				for x := range 2 {
					img.SetRGBA(x, y, rgb)
				}
			}
			art := &artwork{bmp: ui.NewBitmap(img), tint: dominantColor(img)}
			original := art.tint
			got := phoneMiniParticleTint(art, p)
			if got != artcolor.ClampLightness(original, low, high) {
				t.Fatalf("dark=%v: particle tint did not use cover color: %v", dark, got)
			}
			if got == fallback || got == previous {
				t.Fatal("new artwork retained an unrelated tint")
			}
			if art.tint != original {
				t.Fatal("particle correction changed the source palette")
			}
			previous = got
		}
	}
}
