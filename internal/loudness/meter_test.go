package loudness

import (
	"math"
	"testing"
)

// Generated fixed tones agree with independent FFmpeg ebur128 measurements;
// opposite-polarity channels must retain the same energy as in-phase stereo.
func TestReferenceProgrammes(t *testing.T) {
	cases := []struct {
		name              string
		rate, ch, seconds int
		hz, amp, want     float64
		inverse, gaps     bool
	}{
		{"mono", 48000, 1, 5, 1000, .1, -23, false, false},
		{"stereo", 48000, 2, 5, 1000, .1, -20, false, false},
		{"opposite polarity", 48000, 2, 5, 1000, .1, -20, true, false},
		{"long silence", 48000, 2, 20, 1000, .1, -20.3, false, true},
		{"44100", 44100, 2, 5, 1000, .1, -20, false, false},
		{"96000", 96000, 2, 5, 1000, .1, -20, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, err := New(c.rate, c.ch)
			if err != nil {
				t.Fatal(err)
			}
			buf := make([]float32, 1024*c.ch)
			for frame := 0; frame < c.rate*c.seconds; {
				n := min(1024, c.rate*c.seconds-frame)
				for i := range n {
					x := float32(c.amp * math.Sin(2*math.Pi*c.hz*float64(frame+i)/float64(c.rate)))
					if c.gaps && (frame+i < 2*c.rate || frame+i >= 6*c.rate) {
						x = 0
					}
					for ch := range c.ch {
						v := x
						if c.inverse && ch == 1 {
							v = -v
						}
						buf[i*c.ch+ch] = v
					}
				}
				if err = m.Write(buf[:n*c.ch]); err != nil {
					t.Fatal(err)
				}
				frame += n
			}
			r, err := m.Finish()
			if err != nil {
				t.Fatal(err)
			}
			if r.Silent || math.Abs(r.Integrated-c.want) > .3 {
				t.Fatalf("%+v, want %.1f LUFS", r, c.want)
			}
			if math.Abs(r.TruePeak+20) > .3 {
				t.Fatalf("peak %.3f, want -20 dBTP", r.TruePeak)
			}
		})
	}
}

// Interpolation detects inter-sample peaks within 0.3 dB of independent
// ebur128 measurements (-0.1 dBTP); ramps remove boundary-extension ambiguity.
func TestTruePeak(t *testing.T) {
	for _, rate := range []int{44100, 48000, 96000} {
		m, _ := New(rate, 1)
		buf := make([]float32, rate)
		for i := range buf {
			ramp := min(1, float64(i)/float64(rate/10), float64(rate-1-i)/float64(rate/10))
			buf[i] = float32(.99 * math.Sin(math.Pi/2*float64(i)+math.Pi/4) * ramp)
		}
		if err := m.Write(buf); err != nil {
			t.Fatal(err)
		}
		r, err := m.Finish()
		if err != nil {
			t.Fatal(err)
		}
		sampleDB := 20 * math.Log10(.99/math.Sqrt2)
		if r.TruePeak < sampleDB+2 || math.Abs(r.TruePeak+.1) > .3 {
			t.Errorf("rate %d: peak %.3f, sample %.3f", rate, r.TruePeak, sampleDB)
		}
	}
}

// Only complete, finite programmes qualify; silence must not be boosted.
func TestSilenceAndInvalid(t *testing.T) {
	m, _ := New(48000, 2)
	_ = m.Write(make([]float32, 48000*2))
	r, err := m.Finish()
	if err != nil || !r.Silent || r.Gain() != 1 || !r.Valid() {
		t.Fatalf("%+v %v", r, err)
	}
	m, _ = New(48000, 1)
	if _, err = m.Finish(); err == nil {
		t.Fatal("accepted missing audio")
	}
	if err = m.Write([]float32{float32(math.NaN())}); err == nil {
		t.Fatal("accepted NaN")
	}
	if _, err = m.Finish(); err == nil {
		t.Fatal("accepted invalid programme")
	}
}

// A constant gain preserves intra-song dynamics and cancels an overall
// level difference unless a peak/boost protection constraint is reached.
func TestFrozenProgrammeGain(t *testing.T) {
	measure := func(scale float64) Result {
		m, _ := New(48000, 2)
		b := make([]float32, 48000*2)
		for second := 0; second < 4; second++ {
			amplitude := .05 * scale
			if second >= 2 {
				amplitude *= 2
			}
			for i := 0; i < len(b); i += 2 {
				x := float32(amplitude * math.Sin(2*math.Pi*1000*float64(i/2)/48000))
				b[i], b[i+1] = x, x
			}
			_ = m.Write(b)
		}
		r, err := m.Finish()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b := measure(1), measure(2)
	if math.Abs(a.Integrated+a.GainDB()-b.Integrated-b.GainDB()) > .0001 {
		t.Fatal("different normalized loudness")
	}
	if math.Abs(a.Gain()/b.Gain()-2) > .0001 {
		t.Fatal("level difference not compensated")
	}
	for _, c := range []struct {
		r    Result
		want float64
	}{
		{Result{Integrated: -60, TruePeak: -40}, 12},
		{Result{Integrated: -30, TruePeak: -2}, 1},
		{Result{Integrated: -10, TruePeak: 0}, -6},
		{Result{Integrated: -200, TruePeak: -200, Silent: true}, 0},
	} {
		if math.Abs(c.r.GainDB()-c.want) > .0001 {
			t.Fatalf("gain %+v = %f", c.r, c.r.GainDB())
		}
	}
}

// True peaks delayed beyond the last input sample are still counted: adding
// explicit zero padding must give the same result as flushing the filter tail.
func TestTruePeakFlushesTail(t *testing.T) {
	measure := func(padding int) Result {
		m, _ := New(48000, 1)
		b := make([]float32, 24000+8+padding)
		for i := range 8 {
			b[24000+i] = float32(.99 * math.Sin(math.Pi/2*float64(i)+math.Pi/4))
		}
		if err := m.Write(b); err != nil {
			t.Fatal(err)
		}
		r, err := m.Finish()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b := measure(0), measure(32)
	if math.Abs(a.TruePeak-b.TruePeak) > .0001 {
		t.Fatalf("lost delayed peak: %v vs %v", a.TruePeak, b.TruePeak)
	}
	if a.TruePeak < -1 {
		t.Fatal("missed between-sample peak")
	}
}

// The loudness meter folds 5.1 to the same stereo rule as playback, and a loud
// LFE changes nothing because it is dropped.
func TestMultichannelDownmix(t *testing.T) {
	const rate, frames = 48000, 48000
	wide := make([]float32, frames*6)
	noLFE := make([]float32, frames*6)
	stereo := make([]float32, frames*2)
	for i := 0; i < frames; i++ {
		fl := 0.10 * math.Sin(2*math.Pi*300*float64(i)/rate)
		fr := 0.12 * math.Sin(2*math.Pi*500*float64(i)/rate)
		fc := 0.20 * math.Sin(2*math.Pi*1000*float64(i)/rate)
		lfe := 0.90 * math.Sin(2*math.Pi*60*float64(i)/rate)
		bl := 0.15 * math.Sin(2*math.Pi*700*float64(i)/rate)
		br := 0.14 * math.Sin(2*math.Pi*900*float64(i)/rate)
		wide[i*6+0], wide[i*6+1], wide[i*6+2], wide[i*6+3], wide[i*6+4], wide[i*6+5] =
			float32(fl), float32(fr), float32(fc), float32(lfe), float32(bl), float32(br)
		noLFE[i*6+0], noLFE[i*6+1], noLFE[i*6+2], noLFE[i*6+3], noLFE[i*6+4], noLFE[i*6+5] =
			float32(fl), float32(fr), float32(fc), 0, float32(bl), float32(br)
		l := fl + downmixCenter*fc + downmixSurround*bl
		r := fr + downmixCenter*fc + downmixSurround*br
		stereo[i*2], stereo[i*2+1] = float32(l), float32(r)
	}
	measure := func(ch int, pcm []float32) Result {
		m, err := New(rate, ch)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Write(pcm); err != nil {
			t.Fatal(err)
		}
		r, err := m.Finish()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b, c := measure(6, wide), measure(2, stereo), measure(6, noLFE)
	if math.Abs(a.Integrated-b.Integrated) > 0.001 || math.Abs(a.TruePeak-b.TruePeak) > 0.01 {
		t.Fatalf("5.1 %+v, stereo equivalent %+v", a, b)
	}
	if a != c {
		t.Fatalf("LFE changed the measurement: %+v vs %+v", a, c)
	}
	if downmixCenter != math.Sqrt2/2 || downmixSurround != math.Sqrt2/2 || downmixLFE != 0 {
		t.Fatalf("weights center=%v surround=%v lfe=%v", downmixCenter, downmixSurround, downmixLFE)
	}
}
