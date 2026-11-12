package loudness

import "math"

// BS.1770-5 Annex 2, order-48, four-phase interpolation coefficients.
// Floating point needs neither the fixed-point attenuation nor its inverse.
var annex2 = [4][]float64{
	{0.001708984375, 0.010986328125, -0.0196533203125, 0.033203125, -0.0594482421875, 0.1373291015625, 0.97216796875, -0.102294921875, 0.047607421875, -0.026611328125, 0.014892578125, -0.00830078125},
	{-0.0291748046875, 0.029296875, -0.0517578125, 0.089111328125, -0.16650390625, 0.465087890625, 0.77978515625, -0.2003173828125, 0.1015625, -0.0582275390625, 0.0330810546875, -0.0189208984375},
	{-0.0189208984375, 0.0330810546875, -0.0582275390625, 0.1015625, -0.2003173828125, 0.77978515625, 0.465087890625, -0.16650390625, 0.089111328125, -0.0517578125, 0.029296875, -0.0291748046875},
	{-0.00830078125, 0.014892578125, -0.026611328125, 0.047607421875, -0.102294921875, 0.97216796875, 0.1373291015625, -0.0594482421875, 0.033203125, -0.0196533203125, 0.010986328125, 0.001708984375},
}

type peakMeter struct {
	coeff    [][]float64
	delay    [][]float64
	at, taps int
}

func newPeakMeter(rate, ch int) peakMeter {
	p := peakMeter{coeff: annex2[:], taps: 12}
	if rate < 48000 {
		// At lower rates use a windowed-sinc interpolator with enough phases to
		// reach at least 192 kHz. Normalize each phase for unity DC response.
		factor := int(math.Ceil(192000 / float64(rate)))
		p.taps = 24
		p.coeff = make([][]float64, factor)
		for phase := range p.coeff {
			p.coeff[phase] = make([]float64, p.taps)
			sum := 0.0
			for j := range p.taps {
				x := float64(j) - float64(p.taps-1)/2 + float64(phase)/float64(factor)
				v := 1.0
				if x != 0 {
					v = math.Sin(math.Pi*x) / (math.Pi * x)
				}
				v *= 0.5 + 0.5*math.Cos(math.Pi*x/(float64(p.taps)/2))
				p.coeff[phase][j] = v
				sum += v
			}
			for j := range p.taps {
				p.coeff[phase][j] /= sum
			}
		}
	}
	p.delay = make([][]float64, ch)
	for i := range p.delay {
		p.delay[i] = make([]float64, p.taps*2)
	}
	return p
}
func (p *peakMeter) sample(ch int, x float64) float64 {
	d := p.delay[ch]
	d[p.at], d[p.at+p.taps] = x, x
	peak := 0.0
	for _, c := range p.coeff {
		y := 0.0
		for i, v := range c {
			y += v * d[p.at+p.taps-i]
		}
		peak = max(peak, math.Abs(y))
	}
	return peak
}
func (p *peakMeter) advance() { p.at = (p.at + 1) % p.taps }
