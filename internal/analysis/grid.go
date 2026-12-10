package analysis

import (
	"math"

	feat "github.com/cwbudde/algo-dsp/measure/music/features"
	"github.com/cwbudde/algo-dsp/measure/music/rhythm"
)

// A beatGrid is the song's pulse: how fast it beats, where the first beat
// falls, how steadily the beats held to it, and how surely that grid was
// the one the song is in.
type beatGrid struct {
	bpm    float64
	beat   float64 // seconds to the first beat
	period float64 // seconds a beat takes
	conf   float64 // how much of what the song does falls on the grid
	sure   float64 // how far the grid beat the one at another tempo
}

// grid finds the pulse in what changes: the library's novelty curve, its
// tempo search and its beat phase. The octave of the tempo is chosen here,
// because a beat that repeats over three of another, as a triplet hat over
// a straight beat does, is heard as either by an autocorrelation.
func grid(s spectral) beatGrid {
	fps := s.fps
	if fps <= 0 || len(s.flux) < int(fps*4) {
		return beatGrid{}
	}
	timing := feat.Timing{SampleRate: float64(s.rate), Hop: hopSize}
	nov := rhythm.Novelty(f64s(s.flux), 30)
	tempo, err := rhythm.EstimateTempo(nov, timing, rhythm.WithRange(70, 180, 0.5))
	if err != nil || tempo.BPM <= 0 {
		return beatGrid{}
	}
	duration := float64(len(nov)) / fps
	low := f64s(s.low)

	bpm, beat, bestScore, cov := 0.0, 0.0, -1.0, 0.0
	for _, ratio := range [...]float64{1, 2, 0.5, 1.5, 2.0 / 3} {
		c := tempo.BPM * ratio
		if c < 70 || c > 180 {
			continue
		}
		b := rhythm.FitBeatPhase(low, timing, c, duration)
		on := onGrid(nov, b, 60/c, fps)
		// Tempo alone cannot say which of two grids is the beat, so it
		// only leans: what the song falls on decides.
		if score := on * math.Pow(tempoPrior(c), 0.25); score > bestScore {
			bpm, beat, bestScore, cov = c, b, score, on
		}
	}
	if bestScore <= 0 {
		return beatGrid{}
	}
	// How surely the song is in this tempo at all: a grid the song does
	// not fit, however alone it stands, is no grid. Twice the evidence of
	// the next tempo reads as 71%, not 50: a lead is a ratio, and what it
	// is shown as is a confidence.
	lead, fit := leadOf(tempo, bpm)
	sure := math.Sqrt(lead) * clamp01((fit-0.45)/0.35)
	return beatGrid{bpm: bpm, beat: beat, period: 60 / bpm, conf: cov, sure: sure}
}

// leadOf is how much better the grid is than the best one at a tempo that
// is not a multiple or a fraction of it, and how well the grid fits at all:
// a song whose beat could as well be five quarters of it is heard, less
// surely, however much of it falls here. Its own octave is no doubt at all —
// half of a beat is the same beat.
func leadOf(t rhythm.Tempo, bpm float64) (lead, fit float64) {
	best, second := 0.0, 0.0
	cands := append([]rhythm.Candidate{{BPM: t.BPM, Correlation: t.Correlation}}, t.Candidates...)
	for _, c := range cands {
		if c.BPM <= 0 || c.Correlation <= 0 {
			continue
		}
		if math.Abs(c.BPM-bpm)/bpm < 0.03 {
			best = math.Max(best, c.Correlation)
			continue
		}
		if sameBeat(c.BPM, bpm) {
			continue // its octave, or three against two: the same pulse
		}
		second = math.Max(second, c.Correlation)
	}
	if best <= 0 {
		return 0, 0
	}
	return math.Max(0, (best-second)/best), best
}

// sameBeat reports whether two tempos are the same pulse counted another
// way: doubled, halved, or three against two.
func sameBeat(a, b float64) bool {
	for _, ratio := range [...]float64{1, 2, 0.5, 3.0 / 2, 2.0 / 3, 4.0 / 3, 3.0 / 4} {
		if math.Abs(a/b-ratio) < 0.04 {
			return true
		}
	}
	return false
}

// tempoPrior weighs tempos towards the ones most music is in: an octave
// wrong is the mistake to avoid, and 120 is the middle of them.
func tempoPrior(bpm float64) float64 {
	d := math.Log2(bpm / 120)
	return math.Exp(-0.5 * (d / 0.9) * (d / 0.9))
}

// onGrid is how much of what the song does falls on a beat grid: the part
// of the onset curve inside a quarter of a beat of a beat, over what chance
// would put there.
func onGrid(odf []float64, beat, period, fps float64) float64 {
	pf := period * fps
	if pf < 2 || len(odf) == 0 {
		return 0
	}
	var total float64
	for _, v := range odf {
		total += v
	}
	if total <= 0 {
		return 0
	}
	// A window a quarter of a beat wide, centred on each beat.
	w := math.Max(1, 0.12*pf)
	var on float64
	beats := 0
	for t := beat * fps; t < float64(len(odf)); t += pf {
		lo := int(math.Max(0, t-w))
		hi := int(math.Min(float64(len(odf)-1), t+w))
		for i := lo; i <= hi; i++ {
			on += odf[i]
		}
		beats++
	}
	chance := math.Min(1, float64(beats)*(2*w+1)/float64(len(odf)))
	if chance >= 1 {
		return 0
	}
	return clamp01((on/total - chance) / (1 - chance))
}

// bars finds which beat of four the bars start on, by the low sound that
// usually lands there, and returns where the bars and the phrases begin.
func bars(s spectral, g beatGrid, duration float64) (downbeats, phrases []float64) {
	if g.period <= 0 || s.fps <= 0 {
		return nil, nil
	}
	beats, err := rhythm.BeatGrid(g.beat, g.bpm, duration)
	if err != nil || len(beats) < 4 {
		return nil, nil
	}
	// The kick is the accent a bar starts on.
	accents := make([]rhythm.Accent, len(beats))
	for i, t := range beats {
		accents[i] = rhythm.Accent{Time: t, Weight: math.Sqrt(sampleF(s.low, t*s.fps))}
	}
	first := rhythm.Downbeat(beats, accents, 4, g.period/2)
	for i := first; i < len(beats); i += 4 {
		downbeats = append(downbeats, beats[i])
	}
	for i := 0; i+3 < len(downbeats); i += 4 {
		phrases = append(phrases, downbeats[i])
	}
	return downbeats, phrases
}

// sampleF reads a fractional frame of a float slice.
func sampleF(x []float32, at float64) float64 {
	i := int(at)
	if i < 0 || i+1 >= len(x) {
		return 0
	}
	f := at - float64(i)
	return float64(x[i])*(1-f) + float64(x[i+1])*f
}

func clamp01(v float64) float64 { return math.Min(1, math.Max(0, v)) }
