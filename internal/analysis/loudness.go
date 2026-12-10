package analysis

import (
	"math"

	loud "github.com/cwbudde/algo-dsp/measure/loudness"
)

// loudness is the song's loudness as LUFS measures it: what the ear hears
// of it, weighted, in blocks of 400 ms stepped by 100 ms, gated absolutely
// at -70 LUFS and relatively at 10 under the rest, so that a long quiet
// intro does not make a song read quiet. The library hears it, to BS.1770.
func loudness(mono []float32, rate int) float64 {
	if len(mono) == 0 || rate <= 0 {
		return math.Inf(-1)
	}
	an, err := loud.NewIntegratedAnalyzer(loud.IntegratedConfig{
		SampleRate: float64(rate),
		Channels:   1,
		MaxFrames:  int64(len(mono)),
	})
	if err != nil {
		return math.Inf(-1)
	}
	const block = 4096
	buf := make([]float64, block)
	for i := 0; i < len(mono); i += block {
		end := min(i+block, len(mono))
		x := buf[:end-i]
		for j, v := range mono[i:end] {
			x[j] = float64(v)
		}
		if err := an.ProcessPlanar([][]float64{x}); err != nil {
			return math.Inf(-1)
		}
	}
	for {
		done, err := an.FinishStep(64)
		if err != nil {
			return math.Inf(-1)
		}
		if done {
			break
		}
	}
	res, err := an.Result()
	if err != nil {
		return math.Inf(-1)
	}
	return res.LUFS
}
