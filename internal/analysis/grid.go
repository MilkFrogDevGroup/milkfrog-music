package analysis

import (
	"math"
	"sort"
)

// A beatGrid is the song's pulse: how fast it beats, where the first beat
// falls, and how steadily the beats held to it.
type beatGrid struct {
	bpm    float64
	beat   float64 // seconds to the first beat
	period float64 // seconds a beat takes
	conf   float64 // 0 to 1
}

// grid finds the pulse in what changes in the spectrum, then fits a line
// through the onsets nearest the grid it suggests: the slope is the
// period, the intercept where the first beat falls.
//
// The lag the song repeats at most is only where the search starts. A
// beat that repeats over three of it, as a triplet hat over a straight
// beat does, repeats more often than the beat; half of it, as a snare on
// three does, repeats less. So every lag it repeats at is tried doubled,
// halved and both ways between, and the one the most of the song falls on
// wins.
func grid(s spectral) beatGrid {
	n := len(s.flux)
	fps := s.fps
	if fps <= 0 || n < int(fps*4) {
		return beatGrid{}
	}
	odf := onsetStrength(s.flux, fps)

	// How much the song repeats itself a lag apart, over the lags a beat
	// of 60 to 200 a minute takes.
	lo, hi := int(math.Round(fps*60/200)), int(math.Round(fps*60/60))
	if hi >= n/2 {
		hi = n/2 - 1
	}
	if lo < 1 || hi <= lo {
		return beatGrid{}
	}
	ac := make([]float64, hi+2)
	for lag := lo; lag <= hi; lag++ {
		var sum float64
		for i := 0; i+lag < n; i++ {
			sum += odf[i] * odf[i+lag]
		}
		ac[lag] = sum / float64(n-lag)
	}

	var best beatGrid
	bestScore := math.Inf(-1)
	for _, period := range candidates(ac, lo, hi, fps) {
		beat, fitted := refine(odf, period, fps)
		// The line through the onsets gives a period finer than the
		// search.
		if b, p, ok := fitOnce(odf, beat, fitted, fps); ok {
			beat, fitted = b, p
		}
		conf := onGrid(odf, beat, fitted, fps)
		bpm := 60 / fitted
		// Tempo alone cannot say which of two grids is the beat, so it
		// only leans: what the song falls on decides.
		if score := conf * math.Pow(tempoPrior(bpm), 0.25); score > bestScore {
			bestScore = score
			best = beatGrid{bpm: bpm, beat: beat, period: fitted, conf: conf}
		}
	}
	return best
}

// candidates is the periods a beat may take: each lag the song repeats at,
// doubled, halved, and both ways between, within the tempos music is in.
func candidates(ac []float64, lo, hi int, fps float64) []float64 {
	var lags []int
	for lag := lo; lag <= hi; lag++ {
		if ac[lag] > ac[lag-1] && ac[lag] >= ac[lag+1] {
			lags = append(lags, lag)
		}
	}
	sort.Slice(lags, func(i, j int) bool { return ac[lags[i]] > ac[lags[j]] })
	if len(lags) > 8 {
		lags = lags[:8]
	}
	var out []float64
	for _, lag := range lags {
		// Between the lags: the peak is rarely on one.
		period := float64(lag)
		if y0, y1, y2 := ac[lag-1], ac[lag], ac[lag+1]; y0-2*y1+y2 != 0 {
			period += 0.5 * (y0 - y2) / (y0 - 2*y1 + y2)
		}
		if period <= 0 {
			continue
		}
		period /= fps
		for _, ratio := range [...]float64{1, 2, 0.5, 1.5, 2.0 / 3} {
			p := period * ratio
			bpm := 60 / p
			for bpm < 70 {
				bpm *= 2
			}
			for bpm > 180 {
				bpm /= 2
			}
			p = 60 / bpm
			near := false
			for _, q := range out {
				if math.Abs(q-p)/p < 0.01 {
					near = true
					break
				}
			}
			if !near {
				out = append(out, p)
			}
		}
	}
	return out
}

// onsetStrength takes the song's change from frame to frame and lifts it
// over a running average, so that a quiet passage counts as much as a loud
// one.
func onsetStrength(flux []float32, fps float64) []float64 {
	n := len(flux)
	out := make([]float64, n)
	w := max(int(fps/2), 1)
	sum := make([]float64, n+1)
	for i, v := range flux {
		sum[i+1] = sum[i] + float64(v)
	}
	for i := range n {
		lo, hi := max(i-w, 0), min(i+w+1, n)
		mean := (sum[hi] - sum[lo]) / float64(hi-lo)
		out[i] = math.Max(0, float64(flux[i])-mean)
	}
	return out
}

// tempoPrior weighs tempos towards the ones most music is in: an octave
// wrong is the mistake to avoid, and 120 is the middle of them.
func tempoPrior(bpm float64) float64 {
	d := math.Log2(bpm / 120)
	return math.Exp(-0.5 * (d / 0.9) * (d / 0.9))
}

// An onset is where the song changes, at frame at, the k'th beat of the
// grid it was looked for on.
type onset struct {
	k, at float64
}

// refine searches the periods around the one the song repeats at for the
// grid the onsets fall on most: a period a hair off drifts out of step by
// the end of a song, and every beat after that is wrong.
func refine(odf []float64, period, fps float64) (beat, fitted float64) {
	best, bestScore := period, -1.0
	for _, step := range []float64{0.002, 0.0002} {
		around := best
		for k := -15; k <= 15; k++ {
			p := around * (1 + float64(k)*step)
			b := phaseOf(odf, p, fps)
			if sc := onGrid(odf, b, p, fps); sc > bestScore {
				best, bestScore = p, sc
			}
		}
	}
	return phaseOf(odf, best, fps), best
}

// phaseOf finds where the beats fall on a grid a period apart, by trying
// each offset within a beat and keeping the one the onsets gather on.
func phaseOf(odf []float64, period, fps float64) float64 {
	pf := period * fps
	if pf < 2 {
		return 0
	}
	bestOff, bestSum := 0.0, math.Inf(-1)
	for off := 0.0; off < pf; off += 0.5 {
		var sum float64
		for t := off; t < float64(len(odf)); t += pf {
			sum += sample(odf, t)
		}
		if sum > bestSum {
			bestOff, bestSum = off, sum
		}
	}
	beat := math.Mod(bestOff/fps, period)
	if beat < 0 {
		beat += period
	}
	return beat
}

// fitOnce fits a line through the onsets nearest the grid, and reports
// whether they fitted it closely enough to be the beats.
func fitOnce(odf []float64, beat, period, fps float64) (float64, float64, bool) {
	pf := period * fps
	if pf < 2 {
		return beat, period, false
	}
	n := len(odf)
	window := 0.15 * pf
	var sx, sy, sxx, sxy float64
	count := 0
	for k, t := 0, beat*fps; t < float64(n); k, t = k+1, t+pf {
		lo := int(math.Max(0, t-window))
		hi := int(math.Min(float64(n-1), t+window))
		peak, at := math.Inf(-1), lo
		for i := lo; i <= hi; i++ {
			if odf[i] > peak {
				peak, at = odf[i], i
			}
		}
		if peak <= 0 {
			continue
		}
		x, y := float64(k), float64(at)
		sx, sy, sxx, sxy = sx+x, sy+y, sxx+x*x, sxy+x*y
		count++
	}
	if count < 8 {
		return beat, period, false
	}
	c := float64(count)
	d := c*sxx - sx*sx
	if d == 0 {
		return beat, period, false
	}
	b := (c*sxy - sx*sy) / d
	a := (sy - b*sx) / c
	if b <= 0 || math.Abs(b-pf)/pf >= 0.1 {
		return beat, period, false
	}
	next := math.Mod(a/fps, b/fps)
	if next < 0 {
		next += b / fps
	}
	return next, b / fps, true
}

// onGrid is how much of what changes in the song falls on its beats, over
// how much would by chance: a song with a steady beat puts most of it
// there, one without spreads it everywhere, and one that merely has many
// onsets gains nothing.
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

// sample reads a fractional frame.
func sample(x []float64, at float64) float64 {
	i := int(at)
	if i < 0 || i+1 >= len(x) {
		return 0
	}
	f := at - float64(i)
	return x[i]*(1-f) + x[i+1]*f
}

// bars finds which beat of four the bars start on, by the low sound that
// usually lands there, and returns where the bars and the phrases begin.
func bars(s spectral, g beatGrid, duration float64) (downbeats, phrases []float64) {
	if g.period <= 0 || s.fps <= 0 {
		return nil, nil
	}
	var scores [4]float64
	var counts [4]int
	for k, t := 0, g.beat; t < duration; k, t = k+1, t+g.period {
		i := t * s.fps
		if i < 0 || int(i)+1 >= len(s.low) {
			continue
		}
		// The amplitude of the low end: a kick lands on the bar.
		scores[k%4] += math.Sqrt(sampleF(s.low, i))
		counts[k%4]++
	}
	best := 0
	for p := 1; p < 4; p++ {
		if avg(scores[p], counts[p]) > avg(scores[best], counts[best]) {
			best = p
		}
	}
	for t := g.beat + float64(best)*g.period; t < duration; t += 4 * g.period {
		downbeats = append(downbeats, t)
	}
	for i := 0; i+3 < len(downbeats); i += 4 {
		phrases = append(phrases, downbeats[i])
	}
	return downbeats, phrases
}

func avg(sum float64, n int) float64 {
	if n == 0 {
		return 0
	}
	return sum / float64(n)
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
