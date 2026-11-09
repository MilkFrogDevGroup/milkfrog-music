package analysis

import "math"

// The notes a major and a minor key lean on, as Krumhansl and Kessler
// measured them: the tonic most, the third and the fifth after it.
var (
	majorProfile = [12]float64{6.35, 2.23, 3.48, 2.33, 4.38, 4.09, 2.52, 5.19, 2.39, 3.66, 2.29, 2.88}
	minorProfile = [12]float64{6.33, 2.68, 3.52, 5.38, 2.60, 3.53, 2.54, 4.75, 3.98, 2.69, 3.34, 3.17}
)

// noteNames are the twelve notes, sharps only, from C.
var noteNames = [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// camelot numbers a key by where it sits on the circle of fifths, so that
// neighbours mix: 8A is A minor, 8B C major, and either goes with 7 and 9.
var (
	majorCamelot = [12]int{8, 3, 10, 5, 12, 7, 2, 9, 4, 11, 6, 1}
	minorCamelot = [12]int{5, 12, 7, 2, 9, 4, 11, 6, 1, 8, 3, 10}
)

// key names the key the song's notes lean to, and how well they did.
func key(chroma [12]float64) (name, mode string, tonic, camelot int, keyness float64) {
	var best, second float64
	bestTonic, bestMajor := 0, true
	for t := range 12 {
		for _, major := range []bool{true, false} {
			profile := minorProfile
			if major {
				profile = majorProfile
			}
			// The profile as this tonic would have it.
			var turned [12]float64
			for i := range 12 {
				turned[i] = profile[(i-t+12)%12]
			}
			c := correlate(chroma[:], turned[:])
			if c > best {
				second = best
				best, bestTonic, bestMajor = c, t, major
			} else if c > second {
				second = c
			}
		}
	}
	mode = "minor"
	camelot = minorCamelot[bestTonic]
	if bestMajor {
		mode = "major"
		camelot = majorCamelot[bestTonic]
	}
	return noteNames[bestTonic] + " " + mode, mode, bestTonic, camelot, clamp01(best)
}

// keySure is how much a key must stand out to be told apart from its
// neighbours: a song with no key to speak of would otherwise rub against
// everything it is crossed with.
const keySure = 0.3

// KeyGap is how far apart two keys sit on the circle of fifths, as a DJ
// mixes by: 0 for the same key or the relative major or minor of it, 1 for
// a neighbour, and 2 or more for keys that rub against each other. A key
// that was heard too faintly to tell is a neighbour, which is a crossing
// neither helped nor hurt.
func KeyGap(a, b Analysis) int {
	if a.Camelot < 1 || a.Camelot > 12 || b.Camelot < 1 || b.Camelot > 12 {
		return 1
	}
	if a.Keyness < keySure || b.Keyness < keySure {
		return 1
	}
	d := a.Camelot - b.Camelot
	if d < 0 {
		d = -d
	}
	d = min(d, 12-d) // the wheel goes round
	if d == 0 {
		// The same key, or 8A and 8B: A minor and C major.
		return 0
	}
	if a.Mode == b.Mode {
		return d
	}
	// A step across the wheel, and from major to minor with it: the
	// energy boost a DJ takes, not a neighbour.
	return d + 1
}

// correlate is Pearson's: how much two sets of values move together, from
// -1 to 1.
func correlate(a, b []float64) float64 {
	var sa, sb float64
	for i := range a {
		sa += a[i]
		sb += b[i]
	}
	ma, mb := sa/float64(len(a)), sb/float64(len(b))
	var num, da, db float64
	for i := range a {
		x, y := a[i]-ma, b[i]-mb
		num += x * y
		da += x * x
		db += y * y
	}
	if da == 0 || db == 0 {
		return 0
	}
	return num / math.Sqrt(da*db)
}
