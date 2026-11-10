package player

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
)

// How long pausing and resuming fade the music out and in.
const (
	fadeOut = 180 * time.Millisecond
	fadeIn  = 260 * time.Millisecond
)

// fader sets the volume of the player playing: the listener's volume and
// the track's normalizing gain, times a level that fades as playback
// pauses and resumes. It ramps the level on a goroutine of its own, since
// package audio lets any goroutine change a player, and the main thread
// would redraw the windows with each step.
type fader struct {
	mu    sync.Mutex
	out   *audio.Player
	gain  float64 // the listener's volume and the track's gain, together
	from  float64 // the level faded from at start, to to over dur
	to    float64
	start time.Time
	dur   time.Duration
	gen   int  // counts fades, to stop the goroutine of one overtaken
	power bool // equal in power, as one song crosses into another
	// trim is the level the track plays at against its own, as a song
	// brought to the loudness of the one it crosses into comes in: it eases
	// back to 1 over the fade, so that the song settles to its own as it
	// takes over.
	trim float64
}

// level returns the level at now, easing in and out.
func (f *fader) level(now time.Time) float64 {
	t := 1.0
	if f.dur > 0 {
		t = min(1, now.Sub(f.start).Seconds()/f.dur.Seconds())
	}
	if f.power {
		// Equal power: two songs crossing neither dips where they meet,
		// as one leaves on the cosine and the other arrives on the sine.
		theta := math.Pi / 2 * t
		return f.from*math.Cos(theta) + f.to*math.Sin(theta)
	}
	return f.from + (f.to-f.from)*(0.5-0.5*math.Cos(math.Pi*t))
}

func (f *fader) apply(now time.Time) {
	if f.out != nil {
		f.out.SetVolume(f.gain * f.level(now) * f.trimAt(now))
	}
}

// trimAt is the level the track plays at against its own at now, easing
// back to 1 over the fade.
func (f *fader) trimAt(now time.Time) float64 {
	if f.trim == 1 {
		return 1
	}
	t := 1.0
	if f.dur > 0 {
		t = min(1, now.Sub(f.start).Seconds()/f.dur.Seconds())
	}
	return f.trim + (1-f.trim)*(0.5-0.5*math.Cos(math.Pi*t))
}

// attach makes out the player faded, at level.
func (f *fader) attach(out *audio.Player, level float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gen++
	f.out, f.from, f.to, f.dur = out, level, level, 0
	f.power, f.trim = false, 1
	f.apply(time.Now())
}

// setGain changes the volume and gain, at once.
func (f *fader) setGain(g float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gain = g
	f.apply(time.Now())
}

// silent reports whether the level is at nothing, faded out.
func (f *fader) silent() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.level(time.Now()) == 0
}

// cross ramps the level equal in power, as one song crosses into another:
// together the two keep the same loudness where they meet. trim is the
// level the track comes in at against its own, easing back to it.
func (f *fader) cross(to, trim float64, d time.Duration, done func()) {
	f.ramp(to, true, trim, d, done)
}

// fade ramps the level from where it is to to, over d at most, then calls
// done on its goroutine, unless another fade overtook it.
func (f *fader) fade(to float64, d time.Duration, done func()) {
	f.ramp(to, false, 1, d, done)
}

// ramp is the one ramp both take, reading the level where it is before
// taking the curve asked for, so that a fade beginning mid-way does not
// jump it.
func (f *fader) ramp(to float64, power bool, trim float64, d time.Duration, done func()) {
	f.mu.Lock()
	now := time.Now()
	from := f.level(now)
	f.gen++
	gen := f.gen
	// Part of the way already: the rest of the time.
	if span := math.Abs(to - from); span < 1 {
		d = time.Duration(float64(d) * span)
	}
	f.from, f.to, f.start, f.dur = from, to, now, d
	f.power, f.trim = power, trim
	f.mu.Unlock()
	go func() {
		tick := time.NewTicker(8 * time.Millisecond)
		defer tick.Stop()
		for {
			f.mu.Lock()
			if f.gen != gen {
				f.mu.Unlock()
				return
			}
			now := time.Now()
			f.apply(now)
			finished := now.Sub(f.start) >= f.dur
			f.mu.Unlock()
			if finished {
				if done != nil {
					done()
				}
				return
			}
			<-tick.C
		}
	}()
}
