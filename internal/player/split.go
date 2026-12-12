package player

import (
	"math"
	"sync"
	"time"
)

// A split plays a song in two bands: the low end, where the kick and the
// bass line are, and the rest. A mix takes the low end out of the song
// leaving, over a bar, while the other fades in, so that two kicks and two
// bass lines never play over each other. That, more than the levels, is
// what makes a crossing sound like one song rather than two.
//
// The bands are put back together as they were read: at full the low end
// and the rest add up to exactly the song, so a song played on its own is
// untouched by it.
type split struct {
	src source
	ch  int
	a   float64   // the low pass's coefficient, for its corner
	z   []float64 // two poles of it, a channel each

	mu    sync.Mutex
	from  float64 // the low end's gain at start, to to over dur
	to    float64
	start time.Time
	dur   time.Duration
}

// lowCut is where the low end ends: below it the kick and the bass line,
// above it the body of the drums, the voices and the rest. It sits well
// above the kick's own, not at it: the two bands are one the song less
// the other, so a corner low enough to lag the low end in phase leaves
// most of a kick in the rest, where a cut cannot reach it.
const lowCut = 450.0

// lowGone is how far the low end of the song leaving is taken down, in
// gain: a quarter of it, which takes a kick's own down by about ten
// decibels, heard but out of the way of the one arriving.
const lowGone = 0.25

// newSplit plays what src plays, in two bands, the low one at full.
func newSplit(src source) *split {
	ch := max(src.Channels(), 1)
	s := &split{src: src, ch: ch, from: 1, to: 1, z: make([]float64, 2*ch)}
	if rate := src.SampleRate(); rate > 0 {
		// Two poles at the corner: twelve decibels an octave below it,
		// and flat above.
		s.a = 1 - math.Exp(-2*math.Pi*lowCut/float64(rate))
	}
	return s
}

func (s *split) SampleRate() int { return s.src.SampleRate() }
func (s *split) Channels() int   { return s.ch }
func (s *split) Len() int64      { return s.src.Len() }

func (s *split) Read(dst []float32) (int, error) {
	// Read first: the song may still be coming in, and the low end may be
	// cut meanwhile, on the main thread.
	n, err := s.src.Read(dst)
	if n <= 0 {
		return n, err
	}
	now := time.Now()
	frames := n / s.ch

	s.mu.Lock()
	g := s.levelAt(now)
	// Over the buffer, the low end goes on fading: a step every buffer
	// would be heard as a click.
	step := 0.0
	if rate := s.src.SampleRate(); rate > 0 && frames > 0 && now.Sub(s.start) < s.dur {
		after := now.Add(time.Duration(float64(frames) / float64(rate) * float64(time.Second)))
		step = (s.levelAt(after) - g) / float64(frames)
	}
	ch, a := s.ch, s.a
	for i := 0; i < n; i += ch {
		for c := range ch {
			x := float64(dst[i+c])
			// The LFE is effects-only and is dropped by the stereo downmix,
			// so cutting the low band must not take it with the kick and the
			// bass line. A 5.1 split leaves it as it is; stereo is unchanged.
			if isLFEChannel(ch, c) {
				continue
			}
			s.z[c] += a * (x - s.z[c])
			s.z[ch+c] += a * (s.z[c] - s.z[ch+c])
			low := s.z[ch+c]
			dst[i+c] = float32(low*g + (x - low))
		}
		g += step
	}
	s.mu.Unlock()
	return n, err
}

func (s *split) SetPosition(frame int64) error {
	// Where the song is gone, what was filtered before says nothing of
	// what comes next.
	s.mu.Lock()
	clear(s.z)
	s.mu.Unlock()
	return s.src.SetPosition(frame)
}

func (s *split) Close() error { return s.src.Close() }

// cut takes the low end out of the song, as a mix begins: it goes over d,
// rather than at once, so that the kick does not stop dead.
func (s *split) cut(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.from, s.to, s.start, s.dur = s.levelAt(now), lowGone, now, d
}

// levelAt is the low end's gain at now, with the lock held.
func (s *split) levelAt(now time.Time) float64 {
	if s.dur <= 0 {
		return s.to
	}
	t := min(1, now.Sub(s.start).Seconds()/s.dur.Seconds())
	return s.from + (s.to-s.from)*t
}
