package analysis

import "github.com/cwbudde/algo-dsp/measure/music/harmony"

// noteNames are the twelve notes, sharps only, from C.
var noteNames = [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// camelot numbers a key by where it sits on the circle of fifths, so that
// neighbours mix: 8A is A minor, 8B C major, and either goes with 7 and 9.
var (
	majorCamelot = [12]int{8, 3, 10, 5, 12, 7, 2, 9, 4, 11, 6, 1}
	minorCamelot = [12]int{5, 12, 7, 2, 9, 4, 11, 6, 1, 8, 3, 10}
)

// key names the key the song's notes lean to, and how well they did: the
// Krumhansl–Kessler profiles in all twenty-four rotations, as the library
// hears them, and where that key sits on the wheel a DJ mixes by.
func key(chroma [12]float64) (name, mode string, tonic, camelot int, keyness float64) {
	k, err := harmony.EstimateKey(harmony.Normalize(chroma))
	if err != nil {
		return "", "", 0, 0, 0
	}
	tonic = int(k.Tonic)
	mode = k.Mode.String()
	if k.Mode == harmony.Major {
		camelot = majorCamelot[tonic]
	} else {
		camelot = minorCamelot[tonic]
	}
	return noteNames[tonic] + " " + mode, mode, tonic, camelot, clamp01(k.Correlation)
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
