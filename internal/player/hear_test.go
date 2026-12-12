package player

import (
	"io"
	"math"
	"testing"

	"milkfrog-music/internal/analysis"
	"milkfrog-music/internal/netease"
)

// clickSong is a song of clicks on the beat, with a kick on every bar, as
// the analysis hears it: not a file, so that what is heard is known.
type clickSong struct {
	rate    int
	bpm     float64
	seconds float64
	at      int
}

func (c *clickSong) SampleRate() int         { return c.rate }
func (c *clickSong) Channels() int           { return 2 }
func (c *clickSong) SetPosition(int64) error { return nil }
func (c *clickSong) Close() error            { return nil }

func (c *clickSong) Read(dst []float32) (int, error) {
	total := int(c.seconds * float64(c.rate))
	if c.at >= total {
		return 0, io.EOF
	}
	n := min(len(dst)/2, total-c.at)
	for i := range n {
		v := float32(clickSample(float64(c.at+i)/float64(c.rate), c.bpm))
		dst[2*i], dst[2*i+1] = v, v
	}
	c.at += n
	return n * 2, nil
}

// blockSong is a decoded block of any channel count, for readMono's downmix.
type blockSong struct {
	rate, ch int
	data     []float32
	at       int
}

func (b *blockSong) SampleRate() int         { return b.rate }
func (b *blockSong) Channels() int           { return b.ch }
func (b *blockSong) SetPosition(int64) error { return nil }
func (b *blockSong) Close() error            { return nil }
func (b *blockSong) Read(dst []float32) (int, error) {
	n := copy(dst, b.data[b.at:])
	n -= n % b.ch
	b.at += n
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

// clickSample is a beat of a song of the tempo given at t seconds.
func clickSample(t, bpm float64) float64 {
	per := 60 / bpm
	beat := int(t / per)
	phase := t - float64(beat)*per
	hz, amp, tau := 1500.0, 0.5, 0.02
	if beat%4 == 0 {
		hz, amp, tau = 60, 1, 0.12
	}
	if phase > 0.3 {
		return 0
	}
	return amp * math.Exp(-phase/tau) * math.Sin(2*math.Pi*hz*phase)
}

// A song is heard once, and what it is kept: the tempo a mix into it is
// matched to.
func TestHearSong(t *testing.T) {
	p := &Player{post: func(fn func()) { fn() }, at: -1}
	p.Analyses = analysis.NewStore(t.TempDir())
	track := netease.Track{ID: 42, Name: "click", Duration: 12000}
	p.hear(track, &clickSong{rate: 44100, bpm: 120, seconds: 12})

	a, ok := p.Analyses.Get(42)
	if !ok {
		t.Fatal("the song was not kept")
	}
	if a.ID != 42 {
		t.Errorf("kept as song %d", a.ID)
	}
	if math.Abs(a.BPM-120)/120 > 0.02 {
		t.Errorf("120 bpm heard as %v", a.BPM)
	}
	if a.Duration < 11 || a.Duration > 13 {
		t.Errorf("12 seconds heard as %v", a.Duration)
	}
	if len(a.Phrases) == 0 {
		t.Error("no phrases to mix on")
	}
}

// A song heard already is not heard again.
func TestHearOnce(t *testing.T) {
	p := &Player{post: func(fn func()) { fn() }, at: -1}
	p.Analyses = analysis.NewStore(t.TempDir())
	track := netease.Track{ID: 7, Name: "click", Duration: 12000}
	if err := p.Analyses.Put(analysis.Analysis{ID: 7, BPM: 90}); err != nil {
		t.Fatal(err)
	}
	// A song of nothing would be heard as no tempo, were it heard.
	p.hear(track, &clickSong{rate: 44100, bpm: 120, seconds: 12})
	if a, _ := p.Analyses.Get(7); a.BPM != 90 {
		t.Errorf("heard again, as %v bpm", a.BPM)
	}
}

// readMono folds a 5.1 song down by the playback table: the center is heard,
// the LFE is not, and a stereo equivalent gives the same mono samples.
func TestReadMonoDownmix(t *testing.T) {
	const rate = 48000
	wide := make([]float32, rate*6)
	stereo := make([]float32, rate*2)
	for i := 0; i < rate; i++ {
		c := float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/rate))
		wide[i*6+2] = c  // FC, the voice
		wide[i*6+3] = 20 // LFE, must be ignored
		v := float32(float64(c) * downmixCenter)
		stereo[i*2], stereo[i*2+1] = v, v
	}
	gotWide, _, err := readMono(&blockSong{rate: rate, ch: 6, data: wide})
	if err != nil {
		t.Fatal(err)
	}
	gotStereo, _, err := readMono(&blockSong{rate: rate, ch: 2, data: stereo})
	if err != nil {
		t.Fatal(err)
	}
	if len(gotWide) != len(gotStereo) {
		t.Fatalf("mono lengths %d and %d", len(gotWide), len(gotStereo))
	}
	if len(gotWide) == 0 {
		t.Fatal("nothing was read")
	}
	for i := range gotWide {
		if gotWide[i] != gotStereo[i] {
			t.Fatalf("sample %d = %v, want %v", i, gotWide[i], gotStereo[i])
		}
	}
}
