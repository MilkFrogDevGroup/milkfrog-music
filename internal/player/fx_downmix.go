package player

import (
	"math"
	"sync/atomic"

	"github.com/cwbudde/algo-dsp/dsp/effects/spatial"
)

const (
	// downmixCenter and downmixSurround are 1/√2, the ITU-R BS.775 stereo
	// downmix gain for the center and each surround channel.
	downmixCenter   = math.Sqrt2 / 2
	downmixSurround = math.Sqrt2 / 2
	// downmixLFE is zero: the LFE is an effects channel, not part of the
	// stereo programme. BS.775 leaves it out, and folding it in would add
	// sub-bass most headphones and small speakers cannot reproduce while
	// spending headroom the center and surrounds already need. A caller that
	// wants it can change this constant or a future node's gain; the rule is
	// kept here so every consumer uses one table.
	downmixLFE = 0.0
)

// downmixRole names the place a channel has in its layout.
type downmixRole uint8

const (
	roleFrontLeft downmixRole = iota
	roleFrontRight
	roleCenter
	roleLFE
	roleBackLeft
	roleBackRight
	roleBackCenter
	roleSideLeft
	roleSideRight
)

// downmixLayouts maps a channel count to its channels' roles, in FLAC order:
// 5.1 is FL/FR/FC/LFE/BL/BR, 7.0 is FL/FR/FC/LFE/BC/SL/SR, and so on. 1 and 2
// are listed only so callers can use the table for every source; the downmix
// node itself is transparent there.
var downmixLayouts = [...][8]downmixRole{
	1: {roleCenter},
	2: {roleFrontLeft, roleFrontRight},
	3: {roleFrontLeft, roleFrontRight, roleCenter},
	4: {roleFrontLeft, roleFrontRight, roleBackLeft, roleBackRight},
	5: {roleFrontLeft, roleFrontRight, roleCenter, roleBackLeft, roleBackRight},
	6: {roleFrontLeft, roleFrontRight, roleCenter, roleLFE, roleBackLeft, roleBackRight},
	7: {roleFrontLeft, roleFrontRight, roleCenter, roleLFE, roleBackCenter, roleSideLeft, roleSideRight},
	8: {roleFrontLeft, roleFrontRight, roleCenter, roleLFE, roleBackLeft, roleBackRight, roleSideLeft, roleSideRight},
}

type downmixGain struct{ left, right float64 }

// downmixGains is the coefficient table: front left and right pass through at
// unity, center and surrounds fold into both at 1/√2, and LFE is dropped.
var downmixGains = [...]downmixGain{
	roleFrontLeft:  {left: 1, right: 0},
	roleFrontRight: {left: 0, right: 1},
	roleCenter:     {left: downmixCenter, right: downmixCenter},
	roleLFE:        {left: downmixLFE, right: downmixLFE},
	roleBackLeft:   {left: downmixSurround, right: 0},
	roleBackRight:  {left: 0, right: downmixSurround},
	roleBackCenter: {left: downmixSurround, right: downmixSurround},
	roleSideLeft:   {left: downmixSurround, right: 0},
	roleSideRight:  {left: 0, right: downmixSurround},
}

// downmixFrame folds one interleaved frame to stereo by the same table the
// effect chain uses. ReadMono and export transcoding share it so a 5.1 file
// keeps its center channel where a naive first-two-channels read would lose it.
func downmixFrame(ch int, frame []float32) (left, right float64) {
	if ch < 1 || ch >= len(downmixLayouts) || len(frame) < ch {
		return 0, 0
	}
	for c := 0; c < ch; c++ {
		g := downmixGains[downmixLayouts[ch][c]]
		left += float64(frame[c]) * g.left
		right += float64(frame[c]) * g.right
	}
	return left, right
}

// stereoFromFrame leaves mono and stereo untouched, including mono's usual
// duplication to both outputs, and downmixes anything wider.
func stereoFromFrame(ch int, frame []float32) (left, right float64) {
	switch {
	case ch < 1 || len(frame) < ch:
		return 0, 0
	case ch == 1:
		v := float64(frame[0])
		return v, v
	case ch == 2:
		return float64(frame[0]), float64(frame[1])
	default:
		return downmixFrame(ch, frame)
	}
}

// isLFEChannel reports whether channel c of a ch-channel frame is the LFE.
func isLFEChannel(ch, c int) bool {
	if ch < 1 || ch >= len(downmixLayouts) || c < 0 || c >= ch {
		return false
	}
	return downmixLayouts[ch][c] == roleLFE
}

// fxDownmix is the matrix node that turns the chain's real channel count into
// the two channels the output can play. It is transparent for mono and stereo,
// so a stereo chain keeps the zero-copy path. The optional crosstalk simulator
// adds ITD and crossfeed for headphone listening after the downmix.
type fxDownmix struct {
	inCh  int
	rate  int
	on    *atomic.Bool
	cross *spatial.CrosstalkSimulator
}

func newFXDownmix(rate, inCh int, on *atomic.Bool) *fxDownmix {
	d := &fxDownmix{inCh: inCh, rate: rate, on: on}
	if inCh > 2 {
		// The simulator's delay is its ITD (from the head diameter) and its
		// shaped crossfeed is the frequency-dependent part of the same cue.
		if cross, err := spatial.NewCrosstalkSimulator(float64(rate),
			spatial.WithSimulatorCrossfeedMix(0.25),
			spatial.WithSimulatorPreset(spatial.CrosstalkPresetHDPHX)); err == nil {
			d.cross = cross
		}
	}
	return d
}

func (d *fxDownmix) transparent() bool { return d.inCh <= 2 }

func (d *fxDownmix) reset() {
	if d.cross != nil {
		d.cross.Reset()
	}
}

// matrix folds the planar block in place: work[0:frames] and
// work[frames:2*frames] become left and right. The per-channel nodes have
// already run over every real channel, so only center, LFE and surrounds are
// added here; FL and FR are already in the first two planes at unity.
func (d *fxDownmix) matrix(work []float64, frames int, gains, warm []float64) float64 {
	if d.inCh <= 2 || d.inCh >= len(downmixLayouts) || frames <= 0 || len(work) < 2*frames {
		return 1
	}
	left, right := work[:frames], work[frames:2*frames]
	for c := 2; c < d.inCh; c++ {
		g := downmixGains[downmixLayouts[d.inCh][c]]
		if g.left == 0 && g.right == 0 {
			continue
		}
		b := work[c*frames : (c+1)*frames]
		for i := 0; i < frames; i++ {
			left[i] += b[i] * g.left
			right[i] += b[i] * g.right
		}
	}
	if d.cross != nil && d.on != nil && d.on.Load() {
		_ = d.cross.ProcessInPlace(left, right)
	}
	return 1
}
