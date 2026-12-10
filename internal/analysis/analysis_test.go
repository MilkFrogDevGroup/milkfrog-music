package analysis

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// A click track of the tempo given, with a kick on every bar: what a mix
// has to find, its tempo, its beats and where its bars start.
func clickTrack(bpm float64, bars, rate int) []float32 {
	per := 60 / bpm * float64(rate)
	out := make([]float32, int(per*float64(bars*4)))
	for i := range bars * 4 {
		at := int(float64(i) * per)
		if i%4 == 0 {
			// The bar: a kick, low and long enough to be heard below.
			add(out, at, rate, 60, 1, 0.12, 0.3)
		} else {
			add(out, at, rate, 1500, 0.5, 0.02, 0.06)
		}
	}
	return out
}

// add sums a decaying sine of hz into out from sample at, for length
// seconds, quieter by tau each second.
func add(out []float32, at, rate int, hz, amp, tau, length float64) {
	n := int(length * float64(rate))
	for i := range n {
		if at+i >= len(out) {
			return
		}
		t := float64(i) / float64(rate)
		out[at+i] += float32(amp * math.Exp(-t/tau) * math.Sin(2*math.Pi*hz*t))
	}
}

// A cadence in C major, C, F, G, C, twice: a key a listener would name.
func cadence(rate int) []float32 {
	chords := [][]float64{
		{261.63, 329.63, 392.00}, // C
		{349.23, 440.00, 523.25}, // F
		{392.00, 493.88, 587.33}, // G
		{261.63, 329.63, 392.00}, // C
	}
	const each = 2.0
	out := make([]float32, int(each*float64(len(chords))*2*float64(rate)))
	for round := range 2 {
		for c, chord := range chords {
			start := int((float64(round*len(chords)+c) * each) * float64(rate))
			for _, f := range chord {
				for h, amp := range []float64{1, 0.5, 0.25} {
					add(out, start, rate, f*float64(h+1), amp, 1.2, each)
				}
			}
		}
	}
	return out
}

// The tempo, the beats and the bars of a click track are heard as they
// were played.
func TestClickTrack(t *testing.T) {
	const rate = 44100
	for _, bpm := range []float64{100, 120, 128, 140} {
		a, err := Analyze(clickTrack(bpm, 16, rate), rate)
		if err != nil {
			t.Fatalf("%v bpm: %v", bpm, err)
		}
		if math.Abs(a.BPM-bpm)/bpm > 0.01 {
			t.Errorf("%v bpm heard as %v", bpm, a.BPM)
		}
		// The beats are on the clicks, as closely as a frame of the
		// spectrum (23 ms) can say.
		if off := offGrid(a.Beat, a.Period); off > 0.03 {
			t.Errorf("%v bpm: beats %v off the clicks", bpm, off)
		}
		if len(a.Downbeats) == 0 {
			t.Fatalf("%v bpm: no bars", bpm)
		}
		// The bars are in phase with the kick, wherever the grid starts
		// counting from.
		if off := offGrid(a.Downbeats[0], 4*a.Period); off > 0.05 {
			t.Errorf("%v bpm: bars start %v off the kick", bpm, off)
		}
		// A bar is four beats, and a phrase four bars.
		if len(a.Downbeats) > 1 {
			if bar := a.Downbeats[1] - a.Downbeats[0]; math.Abs(bar-4*a.Period) > 0.02 {
				t.Errorf("%v bpm: bars %v apart, beats %v", bpm, bar, a.Period)
			}
		}
		if len(a.Phrases) > 1 && math.Abs(a.Phrases[1]-a.Phrases[0]-16*a.Period) > 0.05 {
			t.Errorf("%v bpm: phrases %v apart", bpm, a.Phrases[1]-a.Phrases[0])
		}
		if a.Confidence < 0.5 {
			t.Errorf("%v bpm: a steady track heard with %v confidence", bpm, a.Confidence)
		}
	}
}

// A cadence in C major is heard as C major, 8 on the Camelot wheel.
func TestCadenceKey(t *testing.T) {
	a, err := Analyze(cadence(44100), 44100)
	if err != nil {
		t.Fatal(err)
	}
	if a.Key != "C major" || a.Camelot != 8 {
		t.Errorf("heard %v (%v), want C major (8)", a.Key, a.Camelot)
	}
	if a.Keyness < 0.5 {
		t.Errorf("key heard with %v confidence", a.Keyness)
	}
}

// Chords alone have no beat: plenty of what they do falls on some grid,
// but the grid the song is in is not one of them, and it is heard as
// unsure however much lands on it.
func TestCadenceIsUnsure(t *testing.T) {
	a, err := Analyze(cadence(44100), 44100)
	if err != nil {
		t.Fatal(err)
	}
	if a.Confidence > 0.3 {
		t.Errorf("a cadence was heard at %v confidence", a.Confidence)
	}
}

// A beat under triplet hats is heard at the beat: the hats repeat three
// to it, so what repeats fastest is the hat, and a song of 168 a minute
// was heard as 112, three quarters of it, with its bars counted in the
// wrong places and too unsure to mix on.
func TestTripletHats(t *testing.T) {
	const rate = 44100
	const bpm = 168.0
	a, err := Analyze(band(bpm, 12, rate, 3), rate)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(a.BPM-bpm)/bpm > 0.01 {
		t.Errorf("%v bpm heard as %v", bpm, a.BPM)
	}
	if a.Confidence < 0.25 {
		t.Errorf("%v bpm heard with %v confidence", bpm, a.Confidence)
	}
}

// offGrid is how far t is from the nearest multiple of period.
func offGrid(t, period float64) float64 {
	r := math.Mod(math.Abs(t), period)
	return math.Min(r, period-r)
}

// A song too short to beat in is refused, not guessed at.
func TestShortSong(t *testing.T) {
	if _, err := Analyze(make([]float32, 44100*3), 44100); err == nil {
		t.Error("three seconds was analyzed")
	}
}

// What was heard of a song is kept and read back, but not across a change
// of what the analysis means.
func TestStore(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, ok := s.Get(7); ok {
		t.Fatal("a song never heard was found")
	}
	want := Analysis{ID: 7, BPM: 128, Key: "A minor", Camelot: 8, Phrases: []float64{0, 7.5}}
	if err := s.Put(want); err != nil {
		t.Fatal(err)
	}
	got, ok := s.Get(7)
	if !ok {
		t.Fatal("the song heard was not found")
	}
	if got.BPM != want.BPM || got.Key != want.Key || len(got.Phrases) != 2 {
		t.Errorf("read back %+v", got)
	}
	// An older meaning of the analysis is made again, not trusted.
	old := want
	old.Version = Version - 1
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir(), "7.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get(7); ok {
		t.Error("an older analysis was read back")
	}
	if err := s.Forget(7); err != nil {
		t.Fatal(err)
	}
}

// A band, of kick, snare, hats, bass and chords, is heard at its tempo:
// what a mix has to count bars in. The hats come hats to the beat: two for
// eighths, three for triplets.
func band(bpm float64, bars, rate, hats int) []float32 {
	per := 60 / bpm * float64(rate)
	out := make([]float32, int(per*4*float64(bars)))
	for bar := range bars {
		for beat := range 4 {
			at := int(float64(bar*4+beat) * per)
			switch beat {
			case 0, 2:
				add(out, at, rate, 55, 0.9, 0.10, 0.25) // kick
			case 1, 3:
				noise(out, at, rate, 0.5, 0.08, 0.12) // snare
			}
			for h := range hats {
				noise(out, at+int(float64(h)*per/float64(hats)), rate, 0.18, 0.02, 0.03)
			}
			add(out, at, rate, 110, 0.35, 0.25, 0.4) // bass
		}
		for i, f := range []float64{261.63, 329.63, 392.00} {
			add(out, int(float64(bar*4)*per), rate, f, 0.12-0.02*float64(i), 0.6, 1.8)
		}
	}
	return out
}

// noise sums a burst of noise into out, from sample at.
func noise(out []float32, at, rate int, amp, tau, length float64) {
	seed := uint32(at + 1)
	for i := range int(length * float64(rate)) {
		if at+i >= len(out) {
			return
		}
		seed = seed*1664525 + 1013904223
		v := float64(int32(seed)) / math.MaxInt32
		t := float64(i) / float64(rate)
		out[at+i] += float32(amp * math.Exp(-t/tau) * v * 0.3)
	}
}

// A band's tempo and bars are heard, and heard with confidence: a mix is
// planned from them, so a grid that is a hair off, or unsure, is no use.
func TestBandTempo(t *testing.T) {
	const rate = 44100
	for _, bpm := range []float64{100, 128} {
		a, err := Analyze(band(bpm, 8, rate, 2), rate)
		if err != nil {
			t.Fatalf("%v bpm: %v", bpm, err)
		}
		if math.Abs(a.BPM-bpm)/bpm > 0.01 {
			t.Errorf("%v bpm heard as %v", bpm, a.BPM)
		}
		if a.Confidence < 0.3 {
			t.Errorf("%v bpm heard with %v confidence", bpm, a.Confidence)
		}
		if len(a.Phrases) == 0 {
			t.Errorf("%v bpm: no phrases", bpm)
		}
	}
}

// Keys are told apart the way a DJ mixes them: the same key or its
// relative is one thing, the neighbour along the wheel another, and a
// crossing between keys further apart is what a mix has to keep short.
func TestKeyGap(t *testing.T) {
	at := func(camelot int, mode string, keyness float64) Analysis {
		return Analysis{Camelot: camelot, Mode: mode, Keyness: keyness}
	}
	const sure = 0.8
	for _, c := range []struct {
		name string
		a, b Analysis
		want int
	}{
		{"the same key", at(8, "minor", sure), at(8, "minor", sure), 0},
		{"the relative major", at(8, "minor", sure), at(8, "major", sure), 0},
		{"a neighbour", at(8, "minor", sure), at(9, "minor", sure), 1},
		{"a neighbour round the wheel", at(12, "minor", sure), at(1, "minor", sure), 1},
		{"a step across", at(8, "minor", sure), at(9, "major", sure), 2},
		{"two along", at(8, "minor", sure), at(10, "minor", sure), 2},
		{"across the wheel", at(8, "minor", sure), at(5, "minor", sure), 3},
		{"a key never heard", at(0, "", 0), at(8, "minor", sure), 1},
		{"a key heard faintly", at(8, "minor", 0.1), at(1, "minor", sure), 1},
	} {
		if got := KeyGap(c.a, c.b); got != c.want {
			t.Errorf("%s: %d apart, want %d", c.name, got, c.want)
		}
		if got := KeyGap(c.b, c.a); got != c.want {
			t.Errorf("%s, the other way round: %d apart, want %d", c.name, got, c.want)
		}
	}
}

// tone is hz at amp for seconds, at rate.
func tone(hz, amp, seconds float64, rate int) []float32 {
	out := make([]float32, int(seconds*float64(rate)))
	add(out, 0, rate, hz, amp, 1e9, seconds)
	return out
}

// A tone the ear hears plainly reads its level, while one it hardly hears
// reads quieter, though both are as loud in volts: loudness is what is
// heard, not what is there, and two songs are brought together by it.
func TestLoudnessWeighsWhatIsHeard(t *testing.T) {
	const rate = 11025
	loud := loudness(tone(1000, 0.5, 4, rate), rate)
	bass := loudness(tone(60, 0.5, 4, rate), rate)
	if math.Abs(loud-(-9.2)) > 0.3 {
		t.Errorf("a tone at a kilohertz reads %.1f, want about -9.2", loud)
	}
	if d := loud - bass; math.Abs(d-3.5) > 0.3 {
		t.Errorf("a tone at 60 hertz reads %.1f under one at a kilohertz, want about 3.5", d)
	}
}

// A song loud for half of it and silent for the rest reads the loudness of
// the loud half, not the average of the two: a quiet stretch must not make
// a song read quiet, and be brought up over the one it crosses into.
func TestLoudnessGatesQuiet(t *testing.T) {
	const rate = 11025
	half := tone(1000, 0.5, 4, rate)
	whole := append(half, make([]float32, 4*rate)...)
	alone, mixed := loudness(half, rate), loudness(whole, rate)
	if d := math.Abs(alone - mixed); d > 0.5 {
		t.Errorf("half a song loud reads %.1f alone and %.1f with the silence, want the same", alone, mixed)
	}
}
