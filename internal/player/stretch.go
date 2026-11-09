package player

import (
	"io"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
)

// A source is what a song plays from, as the player wraps it: frames
// decoded, and where in the song they are.
type source interface {
	audio.Decoder
	Close() error
}

// A stretch plays a song longer or shorter without changing its pitch, as
// a record player does not: WSOLA, which cuts the song into segments that
// overlap and lays them down a little further apart or nearer, taking each
// segment where it goes on with the one before it, so that the joins are
// not heard as a flutter.
//
// A mix uses it to bring two songs to one tempo: the one leaving is
// stretched to the beat of the one arriving, over a moment, and then plays
// out there, so that their beats fall together for as long as they cross.
type stretch struct {
	src  source
	ch   int
	n    int // frames a segment takes
	hop  int // frames a block gives out
	seek int // frames either way a segment may be taken from
	win  []float64

	mu     sync.Mutex
	from   float64 // how much longer the song played at start, to target over dur
	target float64
	flat   bool // whether the song has played at its own tempo all along
	start  time.Time
	dur    time.Duration

	buf    []float32 // what was read of the song, from at on
	at     int64     // the song's frame buf[0] is
	pos    float64   // where the next segment would go on from, were the song not stretched
	cont   []float32 // what the next segment's overlap should go on with
	acc    []float32 // the block being built
	out    []float32 // what is mixed but not played yet
	primed bool      // whether a segment was laid down already
	ended  bool      // whether the song ran out
	srcEnd bool
	tmp    []float32
}

// How a stretch is cut: a segment of about 45 ms holds a bass note's
// period, and is short enough that the joins are not heard; a segment may
// be taken from five milliseconds either way of where it would go.
const (
	stretchFrame = 2048
	stretchSeek  = 220
)

func newStretch(src source) *stretch {
	ch := max(src.Channels(), 1)
	n := stretchFrame
	s := &stretch{
		src: src, ch: ch, n: n, hop: n / 2, seek: stretchSeek,
		from: 1, target: 1, flat: true,
		win: make([]float64, n),
		acc: make([]float32, n*ch),
	}
	// A periodic Hann window: two of them half a segment apart add up to
	// one, so a song laid down again is not quieter where they meet.
	for i := range s.win {
		s.win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
	}
	return s
}

func (s *stretch) SampleRate() int { return s.src.SampleRate() }
func (s *stretch) Channels() int   { return s.ch }

// Len is how many frames the song plays for stretched, which is how long
// the player counts it as.
func (s *stretch) Len() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(float64(s.src.Len()) * s.target)
}

func (s *stretch) Read(dst []float32) (int, error) {
	frames := len(dst) / s.ch
	for len(s.out) < frames*s.ch && !s.ended {
		s.block()
	}
	n := min(frames, len(s.out)/s.ch)
	if n == 0 {
		return 0, io.EOF
	}
	copy(dst, s.out[:n*s.ch])
	s.out = s.out[n*s.ch:]
	return n * s.ch, nil
}

// block lays down one segment and gives out the part of the block that is
// whole: the song goes on where it was, or a little further on or back, by
// as much as its tempo is stretched.
func (s *stretch) block() {
	n, hop, ch := s.n, s.hop, s.ch
	// Where the segment would go on from, were the song not stretched:
	// the search moves it a hair either way, but never the song along, or
	// it would undo the stretch it is there to smooth.
	pa := s.pos
	if s.cont != nil && !s.flatTempo() {
		// The segment that goes on best with the one before it: taken a
		// hair off, the two would meet out of phase, which is heard as a
		// flutter in everything that has a pitch. Where the segment would
		// go on naturally is tried first, so that a search finding nothing
		// better, or finding a tie, leaves it there.
		best, bestAt := math.Inf(-1), int(pa)
		if s.have(int(pa), n) {
			best = s.corr(int(pa))
		}
		for at := int(pa) - s.seek; at <= int(pa)+s.seek; at++ {
			if at == int(pa) || !s.have(at, n) {
				continue
			}
			if c := s.corr(at); c > best {
				best, bestAt = c, at
			}
		}
		pa = float64(bestAt)
	}
	if !s.have(int(pa), n) {
		// The song has run out: what is left of the last block is all.
		if !s.ended {
			s.out = append(s.out, s.acc[:hop*ch]...)
			s.ended = true
		}
		return
	}
	base := (int(pa) - int(s.at)) * ch
	for i := range n {
		w := s.win[i]
		for c := range ch {
			s.acc[i*ch+c] += float32(float64(s.buf[base+i*ch+c]) * w)
		}
	}
	if s.primed {
		s.out = append(s.out, s.acc[:hop*ch]...)
	} else {
		// The first block is whole, as it is: the window would fade the
		// song in, and it is the block after it that goes on from there.
		s.out = append(s.out, s.buf[base:base+hop*ch]...)
		s.primed = true
	}
	copy(s.acc, s.acc[hop*ch:])
	clear(s.acc[(n-hop)*ch:])
	s.cont = append(s.cont[:0], s.buf[base+hop*ch:base+n*ch]...)
	s.pos += float64(hop) / s.ratio()
	s.trim()
}

// flatTempo reports whether the song has played at its own tempo all
// along, and so needs no searching for where its segments go on from.
func (s *stretch) flatTempo() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flat
}

// corr is how well the segment at the song's frame at goes on with the one
// before it.
func (s *stretch) corr(at int) float64 {
	base := (at - int(s.at)) * s.ch
	var c float64
	for i := 0; i < s.hop; i++ {
		c += float64(s.cont[i*s.ch]) * float64(s.buf[base+i*s.ch])
	}
	return c
}

// ratio is how much longer the song plays now, easing from what it was to
// what it is to be.
func (s *stretch) ratio() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dur <= 0 {
		return s.target
	}
	t := min(1, time.Since(s.start).Seconds()/s.dur.Seconds())
	return s.from + (s.target-s.from)*t
}

// to stretches the song to r over d, easing there: a tempo that jumps is
// heard as a stumble, one that slides is heard as a hand on a fader.
func (s *stretch) to(r float64, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	from := s.target
	if s.dur > 0 {
		t := min(1, now.Sub(s.start).Seconds()/s.dur.Seconds())
		from = s.from + (s.target-s.from)*t
	}
	if r != 1 {
		// From here the segments have to be searched for, however near
		// the song comes back to its own tempo.
		s.flat = false
	}
	s.from, s.target, s.start, s.dur = from, r, now, d
}

func (s *stretch) SetPosition(frame int64) error {
	s.mu.Lock()
	target := s.target
	s.mu.Unlock()
	// The player counts in what it plays, which is the song stretched: a
	// song played a fifth longer takes a fifth more of it to get there.
	at := int64(float64(frame) / target)
	s.buf, s.cont, s.out = nil, nil, nil
	clear(s.acc)
	s.at, s.pos = at, float64(at)
	s.primed, s.ended, s.srcEnd = false, false, false
	return s.src.SetPosition(at)
}

func (s *stretch) Close() error { return s.src.Close() }

// have reads until the song's frames at to at+n are here.
func (s *stretch) have(at, n int) bool {
	if at < int(s.at) {
		return false
	}
	for s.at+int64(len(s.buf)/s.ch) < int64(at+n) {
		if !s.read() {
			return false
		}
	}
	return true
}

// read takes more of the song in, and reports whether any came.
func (s *stretch) read() bool {
	if s.srcEnd {
		return false
	}
	if s.tmp == nil {
		s.tmp = make([]float32, 8192*s.ch)
	}
	n, err := s.src.Read(s.tmp)
	n -= n % s.ch
	s.buf = append(s.buf, s.tmp[:n]...)
	if err != nil {
		s.srcEnd = true
	}
	return n > 0
}

// trim drops what the song has played past, so that a long one is not held
// in memory a segment at a time.
func (s *stretch) trim() {
	keep := int(s.pos) - s.seek - 1
	if drop := keep - int(s.at); drop > 4*s.n {
		s.buf = s.buf[drop*s.ch:]
		s.at += int64(drop)
	}
}
