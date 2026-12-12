package player

import (
	"math"
	"testing"

	"github.com/egoist/mygo/audio"
)

// tone is a song of one frequency, for hearing what a split does to it.
type tone struct {
	hz   float64
	rate int
	ch   int
	n    int64
	f    int64
}

func (t *tone) SampleRate() int                { return t.rate }
func (t *tone) Channels() int                  { return t.ch }
func (t *tone) Len() int64                     { return t.n }
func (t *tone) Close() error                   { return nil }
func (t *tone) source() (*download, *spectrum) { return nil, nil }
func (t *tone) SetPosition(f int64) error      { t.f = f; return nil }

func (t *tone) Read(dst []float32) (int, error) {
	for i := 0; i < len(dst); i += t.ch {
		v := float32(math.Sin(2 * math.Pi * t.hz * float64(t.f) / float64(t.rate)))
		for c := range t.ch {
			dst[i+c] = v
		}
		t.f++
	}
	return len(dst), nil
}

// peak is the loudest of what src reads once the filter has settled.
func peak(t *testing.T, src audio.Decoder) float64 {
	t.Helper()
	buf := make([]float32, 4096)
	for range 8 {
		src.Read(buf)
	}
	var p float64
	for _, v := range buf {
		p = math.Max(p, math.Abs(float64(v)))
	}
	return p
}

// A split leaves the song whole at full, and a cut takes its kick and bass
// line down while the drums' body and the voices stay: what a mix does to
// the song leaving, so that two kicks never play over each other.
func TestSplitCut(t *testing.T) {
	for _, tc := range []struct {
		name string
		hz   float64
		gone bool
	}{
		{"kick", 55, true},
		{"bass", 90, true},
		{"snare", 4000, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			whole := peak(t, &tone{hz: tc.hz, rate: 48000, ch: 2, n: 1 << 20})
			if math.Abs(whole-1) > 0.01 {
				t.Fatalf("read at %v, want 1", whole)
			}
			s := newSplit(&tone{hz: tc.hz, rate: 48000, ch: 2, n: 1 << 20})
			if got := peak(t, s); math.Abs(got-1) > 0.01 {
				t.Errorf("at full %v, want the song whole", got)
			}
			s.cut(0)
			got := peak(t, s)
			if tc.gone && got > 0.5 {
				t.Errorf("cut to %v, want its low end well down", got)
			}
			if !tc.gone && got < 0.9 {
				t.Errorf("cut to %v, want it left as it was", got)
			}
		})
	}
}

// Cut 5.1, the low band goes but the LFE does not: it is effects-only and is
// dropped by the stereo downmix, so the split must not filter it.
func TestSplitLeavesLFE(t *testing.T) {
	s := newSplit(&tone{hz: 60, rate: 48000, ch: 6, n: 1 << 20})
	s.cut(0)
	buf := make([]float32, 4096*6)
	for range 8 {
		s.Read(buf)
	}
	var low, lfe float64
	for i := 0; i < len(buf); i += 6 {
		low = max(low, math.Abs(float64(buf[i])))
		lfe = max(lfe, math.Abs(float64(buf[i+3])))
	}
	if low > 0.5 {
		t.Errorf("front left low end = %v, want it cut", low)
	}
	if math.Abs(lfe-1) > 0.05 {
		t.Errorf("LFE = %v, want it left whole", lfe)
	}
}

// level is how loud src reads at hz, in decibels against the tone alone:
// the band a mix moves, measured rather than worked out from the gains.
func level(t *testing.T, src audio.Decoder, hz float64, n int) float64 {
	t.Helper()
	ch, rate := src.Channels(), src.SampleRate()
	// Let the filter settle: what it held before says nothing of what it
	// holds now.
	drop := make([]float32, 8192*ch)
	for range 4 {
		src.Read(drop)
	}
	buf := make([]float32, n*ch)
	if _, err := src.Read(buf); err != nil {
		t.Fatal(err)
	}
	var re, im float64
	for i := range n {
		w := 2 * math.Pi * hz * float64(i) / float64(rate)
		v := float64(buf[i*ch])
		re += v * math.Cos(w)
		im -= v * math.Sin(w)
	}
	return 20 * math.Log10(2*math.Hypot(re, im)/float64(n))
}

// A mix takes the low end out of the song leaving and leaves the rest of
// it where it was, measured by the spectrum rather than worked out from the
// gains: no part of the song comes up as the low end goes, and the kick and
// the bass line go under the ones arriving.
//
// The rest is the song less its low end, so the two do not add back to
// quite the same thing once one of them is moved: what is left of the low
// end at the corner lags it, and subtracting that lags the body up by
// under a decibel. Well under the three a crossing may take.
func TestSplitHandover(t *testing.T) {
	const rate, n = 48000, 4096
	// Every frequency sits on a bin of its own, so that what is measured
	// at it is the song and not its neighbours.
	bin := func(k int) float64 { return float64(k) * rate / n }
	for _, tc := range []struct {
		name string
		k    int
		down float64 // decibels it goes down, at least, or 0 for any
	}{
		{"kick", 5, 8},    // 58.6 Hz, down 9.4
		{"bass", 10, 5},   // 117.2 Hz, down 5.9
		{"body", 20, 0},   // 234.4 Hz, down 1.9
		{"corner", 38, 0}, // 445.3 Hz, where the low end ends, up 0.4
		{"voice", 85, 0},  // 996.1 Hz, up 0.6
		{"hat", 256, 0},   // 3000 Hz, up 0.1
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSplit(&tone{hz: bin(tc.k), rate: rate, ch: 2, n: 1 << 22})
			whole := level(t, s, bin(tc.k), n)
			s.cut(0)
			d := level(t, s, bin(tc.k), n) - whole
			if d > 3 {
				t.Errorf("%.1f Hz came up %+.1f dB, want no more than 3", bin(tc.k), d)
			}
			if tc.down > 0 && -d < tc.down {
				t.Errorf("%.1f Hz went down %+.1f dB, want %.0f at least", bin(tc.k), d, tc.down)
			}
		})
	}
}
