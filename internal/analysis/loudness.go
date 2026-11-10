package analysis

import "math"

// loudness is the song's loudness as LUFS measures it: what the ear hears
// of it, weighted, in blocks of a fifth of a second, and only where it is
// loud, gated, so that a long quiet intro does not make a song read quiet.
//
// It is heard at the analysis rate, which keeps nothing above 4.5 kHz: the
// shelf above that is heard in what is there, and two songs are brought to
// one loudness by the same measure either way.
func loudness(mono []float32, rate int) float64 {
	if len(mono) == 0 || rate <= 0 {
		return math.Inf(-1)
	}
	x := make([]float64, len(mono))
	for i, s := range mono {
		x[i] = float64(s)
	}
	shelf(1681.974450955533, 3.999843853973347, 0.7071752369554196, rate).run(x)
	highPass(38.13547087602444, 0.5003270373238773, rate).run(x)
	// A block of 400ms, stepped by a quarter of one, as BS.1770 hears it.
	n := max(1, int(0.4*float64(rate)))
	step := max(1, n/4)
	var blocks []float64
	for at := 0; at+n <= len(x); at += step {
		blocks = append(blocks, meanPower(x[at:at+n]))
	}
	if len(blocks) == 0 {
		blocks = []float64{meanPower(x)}
	}
	// The absolute gate: what is not a song at all, silence and breath.
	var kept []float64
	for _, z := range blocks {
		if z > 0 && lufs(z) > -70 {
			kept = append(kept, z)
		}
	}
	if len(kept) == 0 {
		return math.Inf(-1)
	}
	// The relative gate: the blocks within ten of the loudness of the rest,
	// which leaves a quiet verse out of a loud song.
	quiet := lufs(mean(kept)) - 10
	var gated []float64
	for _, z := range kept {
		if lufs(z) > quiet {
			gated = append(gated, z)
		}
	}
	if len(gated) == 0 {
		gated = kept
	}
	return lufs(mean(gated))
}

// lufs is a mean square heard as loudness.
func lufs(z float64) float64 { return -0.691 + 10*math.Log10(z) }

func meanPower(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	var sum float64
	for _, v := range x {
		sum += v * v
	}
	return sum / float64(len(x))
}

func mean(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	var sum float64
	for _, v := range x {
		sum += v
	}
	return sum / float64(len(x))
}

// A biquad is one of the two filters the weighting is made of.
type biquad struct{ b0, b1, b2, a1, a2 float64 }

// run filters x in place, direct form two.
func (b biquad) run(x []float64) {
	var z1, z2 float64
	for i, v := range x {
		y := b.b0*v + z1
		z1 = b.b1*v - b.a1*y + z2
		z2 = b.b2*v - b.a2*y
		x[i] = y
	}
}

// shelf lifts what the ear hears above a kilohertz and a half, and highPass
// drops what it does not hear at all, below 38 Hz: the two together are the
// weighting BS.1770 hears a song through. Both are the filters of the
// standard, read at the rate the song is heard at.
func shelf(f0, gainDB, q float64, rate int) biquad {
	k := math.Tan(math.Pi * f0 / float64(rate))
	vh := math.Pow(10, gainDB/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/q + k*k
	return biquad{
		b0: (vh + vb*k/q + k*k) / a0,
		b1: 2 * (k*k - vh) / a0,
		b2: (vh - vb*k/q + k*k) / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/q + k*k) / a0,
	}
}

func highPass(f0, q float64, rate int) biquad {
	k := math.Tan(math.Pi * f0 / float64(rate))
	a0 := 1 + k/q + k*k
	return biquad{
		b0: 1 / a0, b1: -2 / a0, b2: 1 / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/q + k*k) / a0,
	}
}
