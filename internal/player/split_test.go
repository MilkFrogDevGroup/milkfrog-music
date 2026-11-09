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
