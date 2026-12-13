// Package analysis listens to a song: its tempo, where its beats and bars
// fall, what key it is in, how its energy rises and falls, and how loud it
// is. What it finds is what a mix between two songs is planned from: a bar
// to start on, a tempo to match, a key to stay in tune with, and a level
// for the two to meet at.
//
// It works on a song decoded into memory, mono, once: a few seconds of a
// core for a song of a few minutes, on a goroutine of its own.
package analysis

import "errors"

// Version is what the analysis means: bump it when the results change, so
// that what was kept of an older one is made again.
const Version = 8

// ErrShort reports a song too short to hear a tempo in.
var ErrShort = errors.New("analysis: the song is too short")

// Analysis is what a song was heard to be.
type Analysis struct {
	Version int   `json:"version"`
	ID      int64 `json:"id"`

	// BPM is the tempo, folded into 70 to 180, and Beat is where the first
	// beat falls, in seconds. Confidence says how surely the song was in
	// that tempo rather than another: how far its grid beat the best one at
	// a different tempo, and how much of the song falls on it. It is not
	// how much of the song lands on the beat, which syncopation lowers
	// however clear the tempo is.
	BPM        float64 `json:"bpm"`
	Beat       float64 `json:"beat"`
	Period     float64 `json:"period"` // seconds a beat takes
	Confidence float64 `json:"confidence"`

	// Downbeats are where the bars start, and Phrases every fourth bar:
	// where a mix may begin.
	Downbeats []float64 `json:"downbeats,omitempty"`
	Phrases   []float64 `json:"phrases,omitempty"`

	// Key is the tonic and the mode as a listener names them, "A minor",
	// and Camelot the number a DJ mixes by, 8 for A minor.
	Key     string  `json:"key"`
	Mode    string  `json:"mode"`  // major or minor
	Tonic   int     `json:"tonic"` // 0 for C, 1 for C sharp, and so on
	Camelot int     `json:"camelot"`
	Keyness float64 `json:"keyness"` // how much the key stood out, 0 to 1

	// Energy is the loudness every half second, from 0 to 1 of the
	// loudest, and IntroEnd and OutroStart where the song fills out and
	// thins away, in seconds.
	Energy     []float32 `json:"energy,omitempty"`
	IntroEnd   float64   `json:"introEnd"`
	OutroStart float64   `json:"outroStart"`

	Duration float64 `json:"duration"` // seconds
	Loudness float64 `json:"loudness"` // LUFS, as BS.1770 hears it
}

// Analyze hears out what a song is, from its samples, mono, at rate a
// second.
func Analyze(mono []float32, rate int) (Analysis, error) {
	if rate <= 0 {
		return Analysis{}, errors.New("analysis: no sample rate")
	}
	d := float64(len(mono)) / float64(rate)
	if d < 6 {
		return Analysis{}, ErrShort
	}
	f := features(mono, rate)
	g := grid(f)
	if g.conf < 0.02 {
		// No beat to speak of: the key and the energy still count, but no
		// mix is planned from it. Chords alone land on about one percent
		// of the grid they are heard in, and a soft mix with its drums
		// under the voice on five: two is the least a beat is played on.
		g = beatGrid{bpm: 0, period: 0}
	}
	a := Analysis{
		Version:    Version,
		BPM:        g.bpm,
		Beat:       g.beat,
		Period:     g.period,
		Confidence: g.sure,
		Duration:   d,
	}
	if g.period > 0 {
		a.Downbeats, a.Phrases = bars(f, g, d)
	}
	a.Key, a.Mode, a.Tonic, a.Camelot, a.Keyness = key(f.chroma)
	a.Energy, a.IntroEnd, a.OutroStart = envelope(mono, rate)
	a.Loudness = loudness(mono, rate)
	return a, nil
}

// PhraseAt returns the phrase at or before t, and false before the first.
func (a Analysis) PhraseAt(t float64) (float64, bool) {
	return atOrBefore(a.Phrases, t)
}

// PhraseAfter returns the phrase at or after t, and false past the last.
func (a Analysis) PhraseAfter(t float64) (float64, bool) {
	for _, p := range a.Phrases {
		if p >= t {
			return p, true
		}
	}
	return 0, false
}

func atOrBefore(times []float64, t float64) (float64, bool) {
	for i := len(times) - 1; i >= 0; i-- {
		if times[i] <= t {
			return times[i], true
		}
	}
	return 0, false
}
