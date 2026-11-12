package island

import (
	"math"
	"sort"
	"time"
)

const wordWaveTime = 750 * time.Millisecond
const longWordThreshold = time.Second
const wordSinkDepth float32 = 1.3
const longWordRise float32 = .55

type wordID struct{ line, word int }

// The main rise runs on UI time, independent of word playback duration.
// Future glyphs already rest at the low point; there is no onset drop.
func wordWave(age time.Duration) float32 {
	if age < 0 || age >= wordWaveTime {
		return 0
	}
	return wordSinkDepth * (1 - wordRiseProgress(float32(age)/float32(wordWaveTime)))
}

// Only the extra rise follows transport: after the first second, make one
// smooth excursion above the settled point, returning exactly at word end.
func longWordOffset(w Word, pos time.Duration) float32 {
	start := w.Start + longWordThreshold
	if w.End <= start || pos <= start || pos >= w.End {
		return 0
	}
	u := float64(pos-start) / float64(w.End-start)
	v := math.Sin(math.Pi * u)
	return -longWordRise * float32(v*v)
}

func (m *Model) updateWaves(now time.Time, pos time.Duration) {
	for id, start := range m.waves {
		if now.Sub(start) >= wordWaveTime {
			delete(m.waves, id)
		}
	}
	if m.Playing && pos >= m.wavePosition {
		first := max(0, sort.Search(len(m.Lines), func(i int) bool { return m.Lines[i].At > m.wavePosition })-1)
		for li := first; li < len(m.Lines) && m.Lines[li].At <= pos; li++ {
			line := m.Lines[li]
			for wi, w := range line.Words {
				if w.Start > m.wavePosition && w.Start <= pos {
					// Reconstruct the onset time after skipped frames; do not replay stale waves.
					age := pos - w.Start
					if age < wordWaveTime {
						m.waves[wordID{li, wi}] = now.Add(-age)
					}
				}
			}
		}
	}
	m.wavePosition = pos
}
func (m *Model) waveOffset(line, word int, now time.Time) float32 {
	if start, ok := m.waves[wordID{line, word}]; ok && now.Sub(start) < wordWaveTime {
		return wordWave(now.Sub(start))
	}
	if m.Position(now) < m.Lines[line].Words[word].Start {
		return wordSinkDepth
	}
	return longWordOffset(m.Lines[line].Words[word], m.Position(now))
}
func (m *Model) wavesAnimating(now time.Time) bool {
	for _, start := range m.waves {
		if now.Sub(start) < wordWaveTime {
			return true
		}
	}
	return false
}
