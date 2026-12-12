package player

import (
	"math"
	"sync/atomic"

	"github.com/cwbudde/algo-dsp/dsp/effects/dynamics"
	"github.com/cwbudde/algo-dsp/dsp/filter/biquad"

	"milkfrog-music/internal/effects"
)

const (
	// fxRampMS is how long a gain step takes: long enough not to click, short
	// enough to feel immediate.
	fxRampMS = 8
	// fxMeterFloorDB is what a silent meter reports.
	fxMeterFloorDB = -120.0
)

// The sections in processing order: the cuts outside the four bands, low to
// high, so that the shelves shape what the bells leave.
const (
	fxHPF = iota
	fxLF
	fxLMF
	fxHMF
	fxHF
	fxLPF
	fxSections
)

// fxNode is one strip in a chain, with its own filters, dynamics, gain ramp
// and bypass state. Nodes are kept by ID, so reordering a chain keeps each
// node's state and only a changed node is reconfigured.
type fxNode struct {
	id     string
	kind   string
	bypass bool
	rate   int
	params effects.Params
	eq     effects.EQParams
	ready  bool

	sections [fxSections][]*biquad.Section
	eqSecs   [][effects.EQBandCount]*biquad.Section
	gates    []*dynamics.Gate
	comps    []*dynamics.Compressor

	gain     float64
	target   float64
	step     float64
	rampLeft int

	eqWasActive  bool
	dynWasActive bool
	gateWasOn    bool
}

// fxStage is the effect chain as a source: what the song plays through on its
// way to the output. The whole chain is replaced with one atomic pointer; the
// UI thread writes a new snapshot and the audio thread reads it. Everything
// with state stays on the audio thread.
type fxStage struct {
	src   source
	rate  int
	ch    int // the source's real channels
	outCh int // what the output can play: 2 for anything wider than stereo
	chain *atomic.Pointer[effects.Chain]

	spectrum   *atomic.Pointer[spectrumCollector]
	collecting atomic.Bool

	currentPtr *effects.Chain
	nodes      []*fxNode
	matrices   []fxMatrix

	// in holds a block read from a source wider than stereo, interleaved at
	// the source's channel count. Stereo and mono read straight into dst.
	in []float32

	// work holds the whole block planar (channel-major) in float64, so every
	// node works in place and no node allocates. warm is the discarded wet
	// copy used to keep bypassed nodes' state current; gains is one node's
	// ramp for the block. All three are reused.
	work  []float64
	warm  []float64
	gains []float64

	peakHist  [][4]float64
	peakSeen  []int
	blockPeak float64
	peakHold  float64
	grHold    float64

	peakBits atomic.Uint64
	grBits   atomic.Uint64
}

// fxMatrix is a node that sees the whole planar block once per call, for work
// that cannot be done a channel at a time: the final N-to-2 downmix, and
// later spatial effects that route every channel. Per-channel nodes keep
// going through processAudible.
type fxMatrix interface {
	matrix(work []float64, frames int, gains, warm []float64) float64
	transparent() bool
	reset()
}

// newFXStage plays src through the chain. It reports the chain's output peak
// and its accumulated gain reduction through Metrics.
func newFXStage(src source, chain *atomic.Pointer[effects.Chain]) *fxStage {
	return newFXStageWithHeadphone(src, chain, nil)
}

// newFXStageWithHeadphone is newFXStage plus the headphone virtualization
// switch. The switch is owned by the Player so a newly loaded stage keeps it.
func newFXStageWithHeadphone(src source, chain *atomic.Pointer[effects.Chain], headphone *atomic.Bool) *fxStage {
	rate := src.SampleRate()
	if rate <= 0 {
		rate = 48000
	}
	ch := max(src.Channels(), 1)
	outCh := ch
	if ch > 2 {
		outCh = 2
	}
	f := &fxStage{
		src:      src,
		rate:     rate,
		ch:       ch,
		outCh:    outCh,
		chain:    chain,
		work:     make([]float64, 4096*ch),
		warm:     make([]float64, 4096),
		gains:    make([]float64, 4096),
		peakHist: make([][4]float64, outCh),
		peakSeen: make([]int, outCh),
	}
	if ch > 2 {
		f.matrices = append(f.matrices, newFXDownmix(rate, ch, headphone))
	}
	f.peakBits.Store(math.Float64bits(fxMeterFloorDB))
	f.applyChain(f.snapshot())
	return f
}

func newFXNode(rate, ch int) *fxNode {
	n := &fxNode{rate: rate, gain: 1, target: 1}
	for c := 0; c < ch; c++ {
		for s := 0; s < fxSections; s++ {
			n.sections[s] = append(n.sections[s], biquad.NewSection(biquad.Identity()))
		}
		var eq [effects.EQBandCount]*biquad.Section
		for i := range eq {
			eq[i] = biquad.NewSection(biquad.Identity())
		}
		n.eqSecs = append(n.eqSecs, eq)
		gate, err := dynamics.NewGate(float64(rate))
		if err != nil {
			gate = nil
		}
		comp, err := dynamics.NewCompressor(float64(rate))
		if err != nil {
			comp = nil
		} else {
			// The strip applies makeup itself, after the compressor and with
			// the same ramp as trim and output gain.
			_ = comp.SetMakeupGain(0)
		}
		n.gates = append(n.gates, gate)
		n.comps = append(n.comps, comp)
	}
	return n
}

func (f *fxStage) SampleRate() int { return f.src.SampleRate() }
func (f *fxStage) Channels() int   { return f.outCh }
func (f *fxStage) Len() int64      { return f.src.Len() }

func (f *fxStage) SetPosition(frame int64) error {
	// Nothing filtered before a jump says anything of what comes after it.
	for _, n := range f.nodes {
		n.resetState()
	}
	for _, m := range f.matrices {
		m.reset()
	}
	if f.spectrum != nil && f.collecting.Load() {
		if c := f.spectrum.Load(); c != nil {
			c.clear()
		}
	}
	return f.src.SetPosition(frame)
}

func (f *fxStage) Close() error {
	return f.src.Close()
}

func (f *fxStage) Read(dst []float32) (int, error) {
	if f.ch > f.outCh {
		return f.readDownmixed(dst)
	}
	n, err := f.src.Read(dst)
	if n <= 0 {
		return n, err
	}
	f.loadChain()
	frames := n / f.ch
	if frames == 0 {
		return n, err
	}
	if f.transparent() {
		f.measure(dst[:n])
	} else {
		f.process(dst[:n])
	}
	f.captureSpectrum(dst[:n])
	return n, err
}

// readDownmixed reads a wide source into a scratch block, runs the chain and
// the matrix node over all its channels, and leaves the two-channel result in
// dst. A source wider than stereo cannot take the zero-copy path, because the
// downmix has to see every channel.
func (f *fxStage) readDownmixed(dst []float32) (int, error) {
	frames := len(dst) / f.outCh
	if frames == 0 {
		return 0, nil
	}
	need := frames * f.ch
	if cap(f.in) < need {
		f.in = make([]float32, need)
	}
	f.in = f.in[:need]
	n, err := f.src.Read(f.in)
	n -= n % f.ch
	if n <= 0 {
		return 0, err
	}
	f.loadChain()
	f.process(f.in[:n])
	outN := n / f.ch * f.outCh
	copy(dst, f.in[:outN])
	f.captureSpectrum(dst[:outN])
	return outN, err
}

// captureSpectrum appends the post-chain output to the collector. Only the
// current song's stage collects: a prepared mix stage runs silently and must
// not replace the frame the listener is looking at.
func (f *fxStage) captureSpectrum(buf []float32) {
	if f.spectrum == nil || !f.collecting.Load() {
		return
	}
	if c := f.spectrum.Load(); c != nil {
		c.add(buf, f.outCh, f.rate)
	}
}

// Metrics returns the chain's last output peak and accumulated gain reduction
// in dB, for a UI polling a few times a second. Gain reduction is positive
// while compressing.
func (f *fxStage) Metrics() (peakDB, grDB float64) {
	return math.Float64frombits(f.peakBits.Load()), math.Float64frombits(f.grBits.Load())
}

func (f *fxStage) snapshot() *effects.Chain {
	if f.chain == nil {
		return nil
	}
	return f.chain.Load()
}

// loadChain notices a new immutable chain snapshot. It compares the pointer,
// so an unchanged chain costs one atomic load per buffer.
func (f *fxStage) loadChain() {
	p := f.snapshot()
	if p == f.currentPtr {
		return
	}
	f.applyChain(p)
}

// applyChain keeps the nodes whose IDs survive, in the new order, so a drag
// or a knob move does not restart the rest of the chain. Each node compares
// its own parameters and bypass flag, which is its version.
func (f *fxStage) applyChain(p *effects.Chain) {
	var c effects.Chain
	if p == nil {
		c = effects.DefaultChain()
	} else {
		c = *p
	}
	c = c.Sanitize(float64(f.rate))

	old := make(map[string]*fxNode, len(f.nodes))
	for _, n := range f.nodes {
		old[n.id] = n
	}
	nodes := make([]*fxNode, 0, len(c.Nodes))
	for _, spec := range c.Nodes {
		n := old[spec.ID]
		if n == nil {
			n = newFXNode(f.rate, f.ch)
			n.id = spec.ID
		}
		if n.kind != spec.Kind {
			n.kind, n.ready = spec.Kind, false
		}
		n.bypass = spec.Bypass
		switch spec.Kind {
		case effects.KindEQ:
			// Once the node has been audible its sections keep warming even
			// while it is bypassed, so re-enabling does not meet stale state.
			if !spec.Bypass {
				n.eqWasActive = true
			}
			if !n.ready || n.eq != spec.EQ {
				n.applyEQ(spec.EQ, f.rate)
			}
		default:
			if !n.ready || n.params != spec.Params {
				n.applyParams(spec.Params, f.rate)
			}
		}
		nodes = append(nodes, n)
	}
	f.nodes = nodes
	f.currentPtr = p
}

func (n *fxNode) applyParams(p effects.Params, rate int) {
	n.params, n.ready = p, true

	// Even while bypassed, the sections keep the real design; the bypassed
	// path feeds them in process so that re-enabling does not meet old state.
	c := p.DesignCoefficients(float64(rate))
	for ch := 0; ch < len(n.gates); ch++ {
		n.sections[fxHPF][ch].Coefficients = c.HPF
		n.sections[fxLF][ch].Coefficients = c.LF
		n.sections[fxLMF][ch].Coefficients = c.LMF
		n.sections[fxHMF][ch].Coefficients = c.HMF
		n.sections[fxHF][ch].Coefficients = c.HF
		n.sections[fxLPF][ch].Coefficients = c.LPF
	}

	n.eqWasActive = !p.BypassEQ
	dynActive := !p.BypassDyn
	if dynActive || n.dynWasActive {
		for ch := range n.gates {
			if gate := n.gates[ch]; gate != nil {
				_ = gate.SetThreshold(p.Dyn.Gate.ThresholdDB)
				_ = gate.SetRange(-p.Dyn.Gate.RangeDB)
				_ = gate.SetRelease(p.Dyn.Gate.ReleaseMS)
			}
		}
		for ch := range n.comps {
			if comp := n.comps[ch]; comp != nil {
				_ = comp.SetThreshold(p.Dyn.ThresholdDB)
				_ = comp.SetRatio(p.Dyn.Ratio)
				_ = comp.SetKnee(p.Dyn.KneeDB)
				_ = comp.SetAttack(p.Dyn.AttackMS)
				_ = comp.SetRelease(p.Dyn.ReleaseMS)
			}
		}
	}
	if !n.gateWasOn && p.Dyn.Gate.On {
		n.resetGates()
	}
	n.dynWasActive = dynActive
	n.gateWasOn = p.Dyn.Gate.On

	g := effects.DBToGain(p.InputTrimDB) * effects.DBToGain(p.OutputDB)
	if dynActive {
		g *= effects.DBToGain(p.Dyn.MakeupDB)
	}
	if g != n.target || n.rampLeft == 0 && g != n.gain {
		n.rampTo(g, rate)
	}
}

// applyEQ designs the digital EQ's seven sections for every channel and starts
// the output trim's ramp. The node's own Bypass drives eqWasActive, so a node
// that is switched out still runs the sections into warm and keeps its state.
func (n *fxNode) applyEQ(p effects.EQParams, rate int) {
	n.eq, n.ready = p, true
	san := p.Sanitize(float64(rate))
	c := san.Coefficients(float64(rate))
	for ch := range n.eqSecs {
		for i := range n.eqSecs[ch] {
			n.eqSecs[ch][i].Coefficients = c[i]
		}
	}
	n.eqWasActive = !n.bypass
	g := effects.DBToGain(san.OutputDB)
	if g != n.target || n.rampLeft == 0 && g != n.gain {
		n.rampTo(g, rate)
	}
}

// rampTo starts an 8 ms linear move from wherever the gain is now, so a
// changed trim or output does not step across the buffer.
func (n *fxNode) rampTo(g float64, rate int) {
	n.target = g
	if g == n.gain {
		n.rampLeft, n.step = 0, 0
		return
	}
	steps := rate * fxRampMS / 1000
	if steps <= 0 {
		steps = 1
	}
	n.rampLeft = steps
	n.step = (g - n.gain) / float64(steps)
}

func (n *fxNode) nextGain() float64 {
	if n.rampLeft <= 0 {
		return n.gain
	}
	n.gain += n.step
	n.rampLeft--
	if n.rampLeft == 0 {
		n.gain = n.target
	}
	return n.gain
}

func (n *fxNode) resetState() {
	for s := range n.sections {
		for _, sec := range n.sections[s] {
			sec.Reset()
		}
	}
	for _, byCh := range n.eqSecs {
		for _, sec := range byCh {
			sec.Reset()
		}
	}
	n.resetGates()
	for _, comp := range n.comps {
		if comp != nil {
			comp.Reset()
		}
	}
}

func (n *fxNode) resetGates() {
	for _, gate := range n.gates {
		if gate != nil {
			gate.Reset()
		}
	}
}

// transparent reports whether this node leaves the audible signal exactly as
// it found it and has no state that still needs feeding.
func (n *fxNode) transparent() bool {
	switch n.kind {
	case effects.KindEQ:
		if n.bypass {
			return !n.eqWasActive
		}
		return n.eq.Neutral() && n.rampLeft == 0 && n.gain == 1
	}
	if n.bypass {
		return !n.eqWasActive && !n.dynWasActive
	}
	p := n.params
	return p.BypassEQ && p.BypassDyn && !p.Phase &&
		p.InputTrimDB == 0 && p.OutputDB == 0 &&
		n.rampLeft == 0 && n.gain == 1
}

func (f *fxStage) transparent() bool {
	for _, n := range f.nodes {
		if !n.transparent() {
			return false
		}
	}
	for _, m := range f.matrices {
		if !m.transparent() {
			return false
		}
	}
	return true
}

func (f *fxStage) ensure(frames int) {
	if cap(f.work) < frames*f.ch {
		f.work = make([]float64, frames*f.ch)
	}
	f.work = f.work[:frames*f.ch]
	if cap(f.warm) < frames {
		f.warm = make([]float64, frames)
	}
	f.warm = f.warm[:frames]
	if cap(f.gains) < frames {
		f.gains = make([]float64, frames)
	}
	f.gains = f.gains[:frames]
}

func (f *fxStage) process(buf []float32) {
	frames := len(buf) / f.ch
	f.ensure(frames)

	for ch := 0; ch < f.ch; ch++ {
		base := ch * frames
		for i := 0; i < frames; i++ {
			f.work[base+i] = float64(buf[i*f.ch+ch])
		}
	}

	f.blockPeak = 0
	grDB := 0.0
	for _, n := range f.nodes {
		for i := 0; i < frames; i++ {
			f.gains[i] = n.nextGain()
		}
		if n.transparent() {
			continue
		}
		minGain := 1.0
		for ch := 0; ch < f.ch; ch++ {
			b := f.work[ch*frames : (ch+1)*frames]
			if n.bypass {
				n.processBypassed(ch, b, f.warm)
				continue
			}
			g := n.processAudible(ch, b, f.gains, f.warm)
			if n.reportsGR() {
				minGain = min(minGain, g)
			}
		}
		if !n.bypass && n.reportsGR() && minGain < 1 {
			grDB += -effects.GainToDB(minGain)
		}
	}

	for _, m := range f.matrices {
		if !m.transparent() {
			m.matrix(f.work, frames, f.gains, f.warm)
		}
	}

	for ch := 0; ch < f.outCh; ch++ {
		base := ch * frames
		for i := 0; i < frames; i++ {
			v := f.work[base+i]
			buf[i*f.outCh+ch] = float32(v)
			f.measureSample(ch, v)
		}
	}
	f.finishMetrics(frames, grDB)
}

func (n *fxNode) processAudible(ch int, buf, gains, warm []float64) float64 {
	if n.kind == effects.KindEQ {
		n.runDigitalEQ(ch, buf)
		for i := range buf {
			buf[i] *= gains[i]
		}
		return 0 // the digital EQ has no gain reduction of its own
	}
	p := n.params
	if !p.BypassEQ {
		n.runEQ(ch, buf)
	} else if n.eqWasActive {
		copy(warm, buf)
		n.runEQ(ch, warm)
	}

	minGain := 1.0
	if !p.BypassDyn {
		minGain = n.runDyn(ch, buf)
	} else if n.dynWasActive {
		copy(warm, buf)
		n.runDyn(ch, warm)
	}

	sign := 1.0
	if p.Phase {
		sign = -1
	}
	for i := range buf {
		buf[i] = buf[i] * gains[i] * sign
	}
	return minGain
}

// processBypassed keeps the node's state current on the song while the node
// itself is out of the audible path; the wet result is discarded.
func (n *fxNode) processBypassed(ch int, buf, warm []float64) {
	if n.kind == effects.KindEQ {
		if n.eqWasActive {
			copy(warm, buf)
			n.runDigitalEQ(ch, warm)
		}
		return
	}
	if n.eqWasActive {
		copy(warm, buf)
		n.runEQ(ch, warm)
	}
	if n.dynWasActive {
		if !n.eqWasActive {
			copy(warm, buf)
		}
		n.runDyn(ch, warm)
	}
}

// reportsGR says whose gain reduction belongs in the chain meter. Only the
// strip's dynamics stage compresses the signal; the digital EQ does not.
func (n *fxNode) reportsGR() bool {
	return n.kind == effects.KindStrip
}

func (n *fxNode) runEQ(ch int, buf []float64) {
	n.sections[fxHPF][ch].ProcessBlock(buf)
	n.sections[fxLF][ch].ProcessBlock(buf)
	n.sections[fxLMF][ch].ProcessBlock(buf)
	n.sections[fxHMF][ch].ProcessBlock(buf)
	n.sections[fxHF][ch].ProcessBlock(buf)
	n.sections[fxLPF][ch].ProcessBlock(buf)
}

// runDigitalEQ runs the seven fixed sections in order.
func (n *fxNode) runDigitalEQ(ch int, buf []float64) {
	for _, sec := range n.eqSecs[ch] {
		sec.ProcessBlock(buf)
	}
}

// runDyn gates and compresses buf, returning the compressor's minimum gain.
func (n *fxNode) runDyn(ch int, buf []float64) float64 {
	if n.params.Dyn.Gate.On && n.gates[ch] != nil {
		n.gates[ch].ProcessInPlace(buf)
	}
	comp := n.comps[ch]
	if comp == nil {
		return 1
	}
	comp.ResetMetrics()
	comp.ProcessInPlace(buf)
	return comp.GetMetrics().GainReduction
}

// measure reads a bypassed buffer as it is, without touching it.
func (f *fxStage) measure(buf []float32) {
	f.blockPeak = 0
	frames := len(buf) / f.outCh
	for i := 0; i < frames; i++ {
		for ch := 0; ch < f.outCh; ch++ {
			f.measureSample(ch, float64(buf[i*f.outCh+ch]))
		}
	}
	f.finishMetrics(frames, 0)
}

// measureSample keeps the last four samples of a channel and looks between
// them, so a peak that falls between samples is still seen.
func (f *fxStage) measureSample(ch int, v float64) {
	f.blockPeak = max(f.blockPeak, math.Abs(v))
	h := &f.peakHist[ch]
	h[0], h[1], h[2], h[3] = h[1], h[2], h[3], v
	if f.peakSeen[ch] < 4 {
		f.peakSeen[ch]++
		return
	}
	for _, t := range [...]float64{0.25, 0.5, 0.75} {
		f.blockPeak = max(f.blockPeak, math.Abs(cubic(h[0], h[1], h[2], h[3], t)))
	}
}

func cubic(x0, x1, x2, x3, t float64) float64 {
	return 0.5 * (2*x1 + (-x0+x2)*t + (2*x0-5*x1+4*x2-x3)*t*t + (-x0+3*x1-3*x2+x3)*t*t*t)
}

func (f *fxStage) finishMetrics(frames int, grDB float64) {
	secs := float64(frames) / float64(f.rate)
	decay := math.Pow(0.5, secs/0.5)
	f.peakHold = max(f.blockPeak, f.peakHold*decay)
	f.grHold = max(grDB, f.grHold*decay)
	peak := fxMeterFloorDB
	if f.peakHold > 0 {
		peak = max(fxMeterFloorDB, 20*math.Log10(f.peakHold))
	}
	f.peakBits.Store(math.Float64bits(peak))
	f.grBits.Store(math.Float64bits(f.grHold))
}

// newFXStageForPlayer wraps src and, when primary, makes it the stage whose
// meters the UI reads.
func (p *Player) newFXStageForPlayer(src source, primary bool) *fxStage {
	f := newFXStageWithHeadphone(src, &p.fxChain, &p.headphone)
	f.spectrum = &p.spectrum
	if primary {
		f.collecting.Store(true)
		p.fxStage.Store(f)
	}
	return f
}

// SetHeadphoneVirtualization turns the crossfeed/ITD stage on after a wide
// source has been folded down to stereo. It has no effect on stereo sources,
// which keep the zero-copy path.
func (p *Player) SetHeadphoneVirtualization(on bool) { p.headphone.Store(on) }

// HeadphoneVirtualization reports whether the switch is on.
func (p *Player) HeadphoneVirtualization() bool { return p.headphone.Load() }

// SetEffectChain replaces the chain. It is safe to call from the UI thread
// while audio reads the previous snapshot. Unknown kinds and duplicate IDs
// are dropped here, before the audio thread sees them.
func (p *Player) SetEffectChain(v effects.Chain) {
	v = v.Sanitize(0)
	p.fxChain.Store(&v)
}

// EffectChain returns the current chain, or the default bypassed strip if
// none was set.
func (p *Player) EffectChain() effects.Chain {
	if v := p.fxChain.Load(); v != nil {
		c := *v
		c.Nodes = append([]effects.Node(nil), v.Nodes...)
		return c
	}
	return effects.DefaultChain()
}

// SetEffects is the old single-strip entry point: it replaces the chain with
// one active strip. DefaultChain's node is bypassed, so this flips that node
// on to keep the old callers' parameters audible.
func (p *Player) SetEffects(v effects.Params) {
	v = v.Clamp()
	c := effects.DefaultChain()
	c.Nodes[0].Bypass = false
	c.Nodes[0].Params = v
	p.fxChain.Store(&c)
}

// Effects returns the first node's settings for callers of the old single
// strip API, or the defaults if the chain is empty.
func (p *Player) Effects() effects.Params {
	c := p.EffectChain()
	if len(c.Nodes) > 0 {
		return c.Nodes[0].Params
	}
	return effects.Default()
}

// EffectMetrics returns the chain's output peak and accumulated strip
// gain reduction in dB, or a silent meter when nothing plays through a chain.
func (p *Player) EffectMetrics() (peakDB, grDB float64) {
	if f := p.fxStage.Load(); f != nil {
		return f.Metrics()
	}
	return fxMeterFloorDB, 0
}
