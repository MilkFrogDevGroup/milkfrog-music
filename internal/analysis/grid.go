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
	sure   float64 // how far the grid beat the best one at another tempo
}

// beatRatios are the other ways a listener may count the same pulse: whole,
// half and double, three against two, and five against four.
var beatRatios = [...]float64{1, 2, 0.5, 3.0 / 2, 2.0 / 3, 4.0 / 3, 3.0 / 4, 5.0 / 4, 4.0 / 5}

// grid finds the pulse in what changes: the library's novelty curve, its
// tempo search and a phase fitted to the onsets. The octave of the tempo is
// chosen here, because a beat that repeats over three of another, as a
// triplet hat over a straight beat does, is heard as either by an
// autocorrelation. So is the tempo itself: an estimator is surest of the
// rate the sound changes at, which in a busy mix is a hat or a rattle and
// not the beat, so every tempo it offered, and every one of those counted
// another way, is scored by how much of the song falls on it, and the song
// decides.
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
	// The phase is fitted to the onsets, not to the low band: a song whose
	// kick is a click and whose bass sits above 150 Hz has nothing below to
	// fit to, and a phase fitted to that silence is no phase at all.
	sums := onsetSums(nov)

	bases := []float64{tempo.BPM}
	for _, c := range tempo.Candidates {
		if c.BPM > 0 && c.Correlation > 0 {
			bases = append(bases, c.BPM)
		}
	}
	seen := map[float64]bool{}
	var fits []gridFit
	bpm, beat, conf := 0.0, 0.0, 0.0
	best := -1.0
	for _, base := range bases {
		for _, ratio := range beatRatios {
			seed := base * ratio
			if seed < 70 || seed > 180 || seen[math.Round(seed)] {
				continue
			}
			seen[math.Round(seed)] = true
			c, b, on := walk(sums, seed, fps)
			fits = append(fits, gridFit{bpm: c, on: on})
			// Tempo alone cannot say which of two grids is the beat, so it
			// only leans: what the song falls on decides.
			if score := on * math.Pow(tempoPrior(c), 0.25); score > best {
				best, bpm, beat, conf = score, c, b, on
			}
		}
	}
	if conf <= 0 {
		return beatGrid{}
	}
	// A grid the song is only sometimes played on may be the grid its
	// chords change on and not its beat, so how many of the beats are
	// played counts for as much as how much falls on them.
	density := beatDensity(sums, beat, 60/bpm, fps)
	conf *= density * density * density
	// How surely the song is in this tempo at all: how much of it falls on
	// the grid, and by how much the grid beats the best one at another
	// tempo. A lead is a ratio, and what it is shown as is a confidence.
	sure := math.Sqrt(leadOf(fits, bpm)) * math.Sqrt(conf)
	return beatGrid{bpm: bpm, beat: beat, period: 60 / bpm, conf: conf, sure: sure}
}

// A gridFit is a tempo the song was scored against and how much of it fell
// on that tempo's grid.
type gridFit struct {
	bpm float64
	on  float64
}

// walk moves a tempo to the grid nearby that more of the song falls on, and
// answers the tempo, where its first beat falls and how much of the song is
// there. An estimate is close but not exact: a grid two fifths of a percent
// off drifts the width of a window over a minute, so the first pass tries
// steps of a fifth of a percent, and the second a fiftieth of that.
func walk(sums []float64, seed, fps float64) (bpm, beat, on float64) {
	bpm = seed
	for _, span := range [...]struct {
		step  float64
		reach int
	}{{0.002, 15}, {0.0002, 15}} {
		bpm, beat, on = climb(sums, bpm, span.step, span.reach, fps)
	}
	return bpm, beat, on
}

// climb scores the grids from a tempo out to a few percent either side of
// it, and answers the one more of the song falls on. The phase is fitted
// afresh at each: a tempo that drifted would otherwise be scored by a phase
// it never had.
func climb(sums []float64, bpm, step float64, reach int, fps float64) (best, beat, on float64) {
	best, beat, on = bpm, 0, -1
	for k := -reach; k <= reach; k++ {
		c := bpm * (1 + float64(k)*step)
		if c < 70 || c > 180 {
			continue
		}
		p, o := fitPhase(sums, 60/c, fps)
		if o > on {
			best, beat, on = c, p, o
		}
	}
	return best, beat, on
}

// fitPhase is where a grid of this period starts: the offset that puts the
// most of the song on its beats. The period is tried in a quarter of a
// hundred steps, and the best of those refined between its neighbours, so
// that a grid which sits between two frames is still found.
func fitPhase(sums []float64, period, fps float64) (beat, on float64) {
	beat, on = 0, -1
	const steps = 24
	for i := range steps {
		p := period * float64(i) / steps
		if o := onGrid(sums, p, period, fps); o > on {
			beat, on = p, o
		}
	}
	around := beat
	for i := range steps {
		p := around + period*(float64(i)/steps-0.5)/steps
		if p < 0 {
			p += period
		}
		if o := onGrid(sums, p, period, fps); o > on {
			beat, on = p, o
		}
	}
	return beat, on
}

// leadOf is how much better the grid is than the best one at a tempo that
// is not the same pulse counted another way: a song whose beat could as
// well be five quarters of it is heard, less surely, however much of it
// falls here. Its own octave is no doubt at all — half of a beat is the
// same beat.
func leadOf(fits []gridFit, bpm float64) float64 {
	var best, second float64
	for _, f := range fits {
		if f.bpm <= 0 || f.on <= 0 {
			continue
		}
		if samePulse(f.bpm, bpm) {
			best = math.Max(best, f.on)
		} else {
			second = math.Max(second, f.on)
		}
	}
	if best <= 0 {
		return 0
	}
	return clamp01((best - second) / best)
}

// samePulse reports whether two tempos are one pulse: the same beat, or
// the same beat counted another way, or a walk that settled a percent or
// two off the one it started from.
func samePulse(a, b float64) bool {
	return math.Abs(a-b)/b < 0.03 || sameBeat(a, b)
}

func sameBeat(a, b float64) bool {
	for _, ratio := range [...]float64{1, 2, 0.5, 3.0 / 2, 2.0 / 3, 4.0 / 3, 3.0 / 4, 5.0 / 4, 4.0 / 5} {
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

// beatDensity is the part of the beats something is played on: a grid the
// song only changes on is no beat, however exactly the changes fall on it.
func beatDensity(sums []float64, beat, period, fps float64) float64 {
	n := len(sums) - 1
	pf := period * fps
	if pf < 2 || n <= 0 {
		return 0
	}
	w := math.Max(1, 0.12*pf)
	var on []float64
	for t := beat * fps; t < float64(n); t += pf {
		lo := int(math.Max(0, t-w))
		hi := int(math.Min(float64(n-1), t+w))
		on = append(on, sums[hi+1]-sums[lo])
	}
	if len(on) == 0 {
		return 0
	}
	var mean float64
	for _, v := range on {
		mean += v
	}
	mean /= float64(len(on))
	if mean <= 0 {
		return 0
	}
	played := 0
	for _, v := range on {
		if v > 0.25*mean {
			played++
		}
	}
	return float64(played) / float64(len(on))
}

// onsetSums is the onset curve added up, so that how much of it falls in a
// window is one subtraction.
func onsetSums(odf []float64) []float64 {
	sums := make([]float64, len(odf)+1)
	for i, v := range odf {
		sums[i+1] = sums[i] + v
	}
	return sums
}

// onGrid is how much of what the song does falls on a beat grid: the part
// of the onset curve inside a quarter of a beat of a beat, over what chance
// would put there. The curve comes as running sums.
func onGrid(sums []float64, beat, period, fps float64) float64 {
	n := len(sums) - 1
	pf := period * fps
	if pf < 2 || n <= 0 {
		return 0
	}
	total := sums[n]
	if total <= 0 {
		return 0
	}
	// A window a quarter of a beat wide, centred on each beat.
	w := math.Max(1, 0.12*pf)
	var on float64
	beats := 0
	for t := beat * fps; t < float64(n); t += pf {
		lo := int(math.Max(0, t-w))
		hi := int(math.Min(float64(n-1), t+w))
		on += sums[hi+1] - sums[lo]
		beats++
	}
	chance := math.Min(1, float64(beats)*(2*w+1)/float64(n))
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
