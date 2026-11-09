package analysis

import "math"

// energyWindow is how much of the song each energy value covers.
const energyWindow = 0.5

// envelope measures how loud the song is every half second, from 0 to 1 of
// its loudest, and finds where it fills out and where it thins away: the
// intro and the outro a mix keeps clear of.
func envelope(mono []float32, rate int) (energy []float32, introEnd, outroStart float64) {
	n := int(float64(len(mono)) / float64(rate) / energyWindow)
	if n < 4 {
		return nil, 0, float64(len(mono)) / float64(rate)
	}
	energy = make([]float32, n)
	per := int(energyWindow * float64(rate))
	var loudest float64
	for i := range n {
		var sum float64
		for _, s := range mono[i*per : min((i+1)*per, len(mono))] {
			sum += float64(s) * float64(s)
		}
		e := math.Sqrt(sum / float64(per))
		energy[i] = float32(e)
		loudest = math.Max(loudest, e)
	}
	if loudest == 0 {
		return energy, 0, float64(len(mono)) / float64(rate)
	}
	for i := range energy {
		energy[i] /= float32(loudest)
	}
	// Loud enough to be the song, rather than a fade or a breath.
	const full = 0.55
	for i := range n {
		if energy[i] < full {
			continue
		}
		if i+8 > n || !allAbove(energy[i:], 8, full) {
			continue
		}
		introEnd = float64(i) * energyWindow
		break
	}
	last := -1
	for i := n - 1; i >= 0; i-- {
		if energy[i] >= full {
			last = i
			break
		}
	}
	switch {
	case last < 0:
		outroStart = float64(len(mono)) / float64(rate)
	case last == n-1:
		outroStart = float64(len(mono)) / float64(rate)
	default:
		outroStart = float64(last+1) * energyWindow
	}
	return energy, introEnd, outroStart
}

func allAbove(e []float32, n int, floor float32) bool {
	for _, v := range e[:min(n, len(e))] {
		if v < floor {
			return false
		}
	}
	return true
}
