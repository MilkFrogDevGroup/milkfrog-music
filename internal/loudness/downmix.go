package loudness

import "math"

// These are the same ITU-R BS.775 coefficients the player's effect chain uses
// for its N-to-2 downmix. The two packages cannot import each other (player
// imports loudness), so the table is repeated here and both have a test that
// pins the center and surround gain at 1/√2 and the LFE at zero.
const (
	downmixCenter   = math.Sqrt2 / 2
	downmixSurround = math.Sqrt2 / 2
	downmixLFE      = 0.0
)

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

// downmixLayouts follows the FLAC channel order, as the player's table does:
// 5.1 is FL/FR/FC/LFE/BL/BR and 7.1 is FL/FR/FC/LFE/BL/BR/SL/SR.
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
