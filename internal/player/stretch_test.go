package player

import (
	"io"
	"math"
	"math/cmplx"
	"testing"
)

// bufSource plays a song held in memory, as a decoder does.
type bufSource struct {
	data []float32
	ch   int
	rate int
	f    int64
}

func (b *bufSource) SampleRate() int { return b.rate }
func (b *bufSource) Channels() int   { return b.ch }
func (b *bufSource) Len() int64      { return int64(len(b.data) / b.ch) }
func (b *bufSource) Close() error    { return nil }
func (b *bufSource) SetPosition(f int64) error {
	b.f = f
	return nil
}

func (b *bufSource) Read(dst []float32) (int, error) {
	n := copy(dst, b.data[b.f*int64(b.ch):])
	n -= n % b.ch
	b.f += int64(n / b.ch)
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

// beat is clicks a second apart each of the seconds given: a drum, and
// nothing else.
func beat(rate, seconds int, each float64) []float32 {
	n := rate * seconds
	out := make([]float32, n*2)
	for i := 0; i < seconds; i++ {
		at := int(float64(i) * each * float64(rate))
		for j := range rate / 50 { // 20 ms
			if at+j >= n {
				break
			}
			v := float32(math.Sin(2*math.Pi*1000*float64(j)/float64(rate)) * math.Exp(-float64(j)/float64(rate)/0.005))
			out[(at+j)*2], out[(at+j)*2+1] = v, v
		}
	}
	return out
}

// sine is a tone of hz for the seconds given.
func sine(rate, seconds int, hz float64) []float32 {
	out := make([]float32, rate*seconds*2)
	for i := range rate * seconds {
		v := float32(math.Sin(2 * math.Pi * hz * float64(i) / float64(rate)))
		out[i*2], out[i*2+1] = v, v
	}
	return out
}

// drain reads what src plays to its end.
func drain(src interface {
	Read([]float32) (int, error)
}) []float32 {
	var out []float32
	buf := make([]float32, 4096)
	for {
		n, err := src.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil || n == 0 {
			return out
		}
	}
}

// beats finds where what plays is loud, a click at a time.
func beats(x []float32, ch, rate int) []float64 {
	win := rate / 200 // 5 ms
	var env []float64
	for i := 0; i+win*ch <= len(x); i += win * ch {
		var s float64
		for j := range win * ch {
			s += math.Abs(float64(x[i+j]))
		}
		env = append(env, s/float64(win*ch))
	}
	var loud float64
	for _, e := range env {
		loud = math.Max(loud, e)
	}
	var at []float64
	const gap = 100 // ms between one click and the next
	last := -gap
	for i, e := range env {
		if e < 0.2*loud {
			continue
		}
		if i-last < gap/5 {
			continue
		}
		at = append(at, float64(i)/200)
		last = i
	}
	return at
}

// pitch is the loudest frequency in what plays, over a window of it.
func pitch(x []float32, ch, rate int) float64 {
	const n = 32768
	if len(x) < n*ch {
		return 0
	}
	buf := make([]complex128, n)
	for i := range n {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
		buf[i] = complex(float64(x[i*ch])*w, 0)
	}
	fft(buf)
	best, at := 0.0, 0
	for i := 1; i < n/2; i++ {
		if m := cmplx.Abs(buf[i]); m > best {
			best, at = m, i
		}
	}
	return float64(at) * float64(rate) / float64(n)
}

// A beat stretched by a few percent comes out that much further apart, and
// a tone at the same pitch: what brings two songs to one tempo without
// dragging one of them up or down.
func TestStretchTempo(t *testing.T) {
	const rate = 48000
	for _, ratio := range []float64{1, 1.05, 0.95} {
		sig := beat(rate, 8, 0.5)
		src := &bufSource{data: sig, ch: 2, rate: rate}
		s := newStretch(src)
		s.to(ratio, 0)
		out := drain(s)
		want := float64(len(sig)/2) * ratio
		if got := float64(len(out) / 2); math.Abs(got-want)/want > 0.01 {
			t.Errorf("at %v: %v frames, want %v", ratio, got, want)
		}
		at := beats(out, 2, rate)
		if len(at) < 7 {
			t.Fatalf("at %v: %d clicks, want 8", ratio, len(at))
		}
		// Half a second apart, stretched by the ratio.
		gap := (at[len(at)-1] - at[0]) / float64(len(at)-1)
		if want := 0.5 * ratio; math.Abs(gap-want) > 0.02 {
			t.Errorf("at %v: clicks %v apart, want %v", ratio, gap, want)
		}
	}
}

// A tone stretched by a few percent is the same tone, not a higher or a
// lower one: the pitch is what a record player changes and a mix must not.
func TestStretchPitch(t *testing.T) {
	const rate = 48000
	const hz = 440.0
	for _, ratio := range []float64{1, 1.06, 0.94} {
		src := &bufSource{data: sine(rate, 2, hz), ch: 2, rate: rate}
		s := newStretch(src)
		s.to(ratio, 0)
		out := drain(s)
		// From the middle, where the joins have settled.
		mid := len(out) / 2
		got := pitch(out[mid:], 2, rate)
		if math.Abs(got-hz)/hz > 0.01 {
			t.Errorf("at %v: heard %v Hz, want %v", ratio, got, hz)
		}
	}
}
