package app

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/effects"
)

// stripEffectKind names an effect the chain can hold. The chain, the drags
// and the snapshot all key off this kind, so another effect joins them by
// adding a case to the whitelist below.
type stripEffectKind string

const (
	stripChannelStrip stripEffectKind = "channel-strip"
	stripDigitalEQ    stripEffectKind = "eq"
)

// channelStrip holds every control of the channel strip in the display
// domain: physical units for gains, thresholds, ratios and times, and 0..1
// for the controls Ferrite maps exponentially (filters and band frequencies).
// The audio layer is not imported here; stripSnapshot is where its values
// will be translated.
type channelStrip struct {
	HPF float32 // 0..1, 20 Hz to 350 Hz
	LPF float32 // 0..1, 3 kHz to 20 kHz

	HighGain float32 // dB
	HighFreq float32 // 0..1, 1.5 kHz to 16 kHz
	HighBell bool

	HighMidGain float32 // dB
	HighMidFreq float32 // 0..1, 0.6 kHz to 7 kHz
	HighMidQ    float32

	LowMidGain float32 // dB
	LowMidFreq float32 // 0..1, 200 Hz to 2.5 kHz
	LowMidQ    float32

	LowGain float32 // dB
	LowFreq float32 // 0..1, 30 Hz to 450 Hz
	LowBell bool

	CompRatio     float32 // 1..20
	CompThreshold float32 // dB
	CompRelease   float32 // seconds
	CompAttack    float32 // seconds

	GateThreshold float32 // dB
	GateRange     float32 // dB
	GateRelease   float32 // 0..1, Ferrite's display domain
	Gate          bool

	FilterSplit bool
	EQBypass    bool
	DynBypass   bool
	Phase       bool
	InputTrim   float32 // dB

	MeterOut    bool    // the meter shows the output, rather than the input
	OutputFader float32 // dB

	// The rest are carried through the display domain without a control, so
	// a loaded effects.Params comes back out as it went in.
	highQ                   float32
	lowQ                    float32
	highMidBell, lowMidBell bool
	compKnee                float32
	compMakeup              float32
}

func defaultChannelStrip() channelStrip {
	d := effects.Default()
	return channelStrip{
		HPF: 0.02, LPF: 1,
		HighGain: 3, HighFreq: 0.6, HighBell: false,
		HighMidGain: -2, HighMidFreq: 0.55, HighMidQ: 1.2,
		LowMidGain: 0, LowMidFreq: 0.4, LowMidQ: 1,
		LowGain: 1.5, LowFreq: 0.35, LowBell: true,
		CompRatio: 4, CompThreshold: -14, CompRelease: 0.4, CompAttack: 0.01,
		GateThreshold: -28, GateRange: 12, GateRelease: 0.5, Gate: true,
		MeterOut: true, OutputFader: 0,
		highQ: float32(d.EQ.HF.Q), lowQ: float32(d.EQ.LF.Q),
		highMidBell: d.EQ.HMF.Bell, lowMidBell: d.EQ.LMF.Bell,
		compKnee: float32(d.Dyn.KneeDB), compMakeup: float32(d.Dyn.MakeupDB),
	}
}

// resetToNeutral flattens the strip into values that do not change the audio:
// unity gains, open filters, no dynamics and both stages bypassed. It is
// deliberately not Ferrite's voicing, so a fresh reset is sample-exact
// pass-through. Frequencies, Q and Bell keep the pane's defaults.
func (c *channelStrip) resetToNeutral() {
	d := defaultChannelStrip()
	c.HPF, c.LPF = d.HPF, d.LPF
	c.HighGain, c.HighFreq, c.HighBell = 0, d.HighFreq, d.HighBell
	c.HighMidGain, c.HighMidFreq, c.HighMidQ = 0, d.HighMidFreq, d.HighMidQ
	c.LowMidGain, c.LowMidFreq, c.LowMidQ = 0, d.LowMidFreq, d.LowMidQ
	c.LowGain, c.LowFreq, c.LowBell = 0, d.LowFreq, d.LowBell
	c.CompRatio, c.CompThreshold, c.CompRelease, c.CompAttack = 1, 0, d.CompRelease, d.CompAttack
	c.GateThreshold, c.GateRange, c.GateRelease, c.Gate = 0, 0, d.GateRelease, false
	c.FilterSplit = d.FilterSplit
	c.EQBypass, c.DynBypass, c.Phase = true, true, false
	c.InputTrim, c.OutputFader = 0, 0
	c.MeterOut = d.MeterOut
	c.highQ, c.lowQ = d.highQ, d.lowQ
	c.highMidBell, c.lowMidBell = d.highMidBell, d.lowMidBell
	c.compKnee, c.compMakeup = 0, 0
}

// isNeutral reports whether the strip's audio settings are exactly the ones
// resetToNeutral installs: flat bands, open filters, no dynamics, unity trim
// and both stages bypassed. UI-only modes such as Split and the meter source
// do not affect it.
func (c channelStrip) isNeutral() bool {
	return c.HighGain == 0 && c.HighMidGain == 0 && c.LowMidGain == 0 && c.LowGain == 0 &&
		c.HPF <= 0.03 && c.LPF >= 0.97 &&
		c.CompRatio == 1 && c.CompThreshold == 0 && c.compKnee == 0 && c.compMakeup == 0 &&
		!c.Gate && c.GateThreshold == 0 && c.GateRange == 0 &&
		c.InputTrim == 0 && c.OutputFader == 0 && !c.Phase &&
		c.EQBypass && c.DynBypass
}

// stripNode is one effect in the chain. Params belongs to the node, so two
// channel strips can hold different settings.
type stripNode struct {
	ID     uint64
	Kind   stripEffectKind
	Bypass bool
	Params channelStrip
	EQ     eqPanel

	// anchor and slot are the card's identity and its untransformed slot
	// this frame, for reordering without the displaced cards moving under
	// the pointer.
	anchor ui.Handle
	slot   ui.Rect
}

// resetToNeutral flattens the node's own effect. A digital EQ is left
// bypassed after reset, like a newly dropped one; the channel strip keeps the
// node bypass it already had.
func (n *stripNode) resetToNeutral() {
	switch n.Kind {
	case stripDigitalEQ:
		n.EQ.resetToNeutral()
		n.Bypass = true
	default:
		n.Params.resetToNeutral()
	}
}

// isNeutral reports whether the node's own parameters leave the signal as it
// found it. Node bypass is handled separately by the badge.
func (n stripNode) isNeutral() bool {
	switch n.Kind {
	case stripDigitalEQ:
		return n.EQ.isNeutral()
	default:
		return n.Params.isNeutral()
	}
}

// stripDragFrom says where a drag began: the library, or a node in the chain.
type stripDragFrom uint8

const (
	stripDragLibrary stripDragFrom = iota + 1
	stripDragChain
)

// stripDrag is the value the library and the node cards drag.
type stripDrag struct {
	From stripDragFrom
	Kind stripEffectKind
	Node uint64
}

// stripGesture is a knob's or fader's relative drag, kept across frames.
type stripGesture struct {
	held       bool
	startY     float32
	startValue float32
}

// stripMeterRun is the meter's 500 ms peak hold across frames.
type stripMeterRun struct {
	started bool
	peak    float32
	peakAt  time.Time
}

// stripMeterFrame is what the level meter, the peak readout and the GR lamps
// show for one frame.
type stripMeterFrame struct {
	InL, InR   float32
	OutL, OutR float32
	GR         float32
	Peak       float32
}

// stripState is the effects pane's own state: the chain, its selection, the
// scroll, and transient drag and meter state. Values live in the display
// domain until stripSnapshot hands them to the audio layer.
type stripState struct {
	Chain    []stripNode
	Seq      uint64
	Selected uint64
	Scroll   ui.ScrollState

	drags        map[string]*stripGesture
	meter        stripMeterRun
	presets      presetStore
	presetNaming presetNaming
}

func newStripState() stripState {
	s := stripState{
		Seq:      1,
		Selected: 1,
		drags:    map[string]*stripGesture{},
		Chain: []stripNode{{
			ID: 1, Kind: stripChannelStrip, Params: defaultChannelStrip(),
		}},
	}
	return s
}

// ensure gives a zero app's effects the default single-node chain. A chain
// the listener emptied keeps Seq above zero and stays empty.
func (s *stripState) ensure() {
	if s.Seq == 0 && s.Chain == nil {
		*s = newStripState()
	}
	if s.drags == nil {
		s.drags = map[string]*stripGesture{}
	}
}

func (s *stripState) gesture(key string) *stripGesture {
	s.ensure()
	if g, ok := s.drags[key]; ok {
		return g
	}
	g := &stripGesture{}
	s.drags[key] = g
	return g
}

func (s *stripState) node(id uint64) *stripNode {
	for i := range s.Chain {
		if s.Chain[i].ID == id {
			return &s.Chain[i]
		}
	}
	return nil
}

func (s *stripState) selectedNode() *stripNode {
	return s.node(s.Selected)
}

func (s *stripState) insert(kind stripEffectKind, at int) uint64 {
	s.ensure()
	if !kind.known() {
		return 0
	}
	s.Seq++
	n := stripNode{ID: s.Seq, Kind: kind}
	switch kind {
	case stripChannelStrip:
		n.Params = defaultChannelStrip()
	case stripDigitalEQ:
		// A dropped EQ starts as a bypassed, sample-neutral curve.
		n.EQ = defaultEQPanel()
		n.Bypass = true
	}
	at = min(max(at, 0), len(s.Chain))
	s.Chain = append(s.Chain, stripNode{})
	copy(s.Chain[at+1:], s.Chain[at:])
	s.Chain[at] = n
	s.Selected = n.ID
	return n.ID
}

func (s *stripState) remove(id uint64) {
	for i := range s.Chain {
		if s.Chain[i].ID != id {
			continue
		}
		s.Chain = append(s.Chain[:i], s.Chain[i+1:]...)
		// The gesture cache holds a copy of every knob's value from the press
		// that started the drag. A deleted node must not leave those behind
		// for a later node that happens to use the same key.
		purgePresetGestures(s, id)
		if s.Selected != id {
			return
		}
		switch {
		case len(s.Chain) == 0:
			s.Selected = 0
		case i < len(s.Chain):
			s.Selected = s.Chain[i].ID
		default:
			s.Selected = s.Chain[len(s.Chain)-1].ID
		}
		return
	}
}

func (s *stripState) move(from, to int) {
	if from < 0 || from >= len(s.Chain) {
		return
	}
	if to > from {
		to--
	}
	to = min(max(to, 0), len(s.Chain)-1)
	if from == to {
		return
	}
	n := s.Chain[from]
	if from < to {
		copy(s.Chain[from:to], s.Chain[from+1:to+1])
	} else {
		copy(s.Chain[to+1:from+1], s.Chain[to:from])
	}
	s.Chain[to] = n
}

func (s stripState) clone() stripState {
	s.Chain = append([]stripNode(nil), s.Chain...)
	for i := range s.Chain {
		s.Chain[i].anchor = ui.Handle{}
		s.Chain[i].slot = ui.Rect{}
	}
	s.drags = nil
	s.meter = stripMeterRun{}
	return s
}

// effectsParams translates the display domain into the DSP's physical one.
// Every exponential control goes through internal/effects' own mapping, and
// Clamp keeps NaN, infinities and stale values out of the audio thread.
func (c channelStrip) effectsParams() effects.Params {
	hpf := effects.NormToHPF(float64(c.HPF))
	if c.HPF <= 0.03 {
		hpf = 0
	}
	lpf := effects.NormToLPF(float64(c.LPF))
	if c.LPF >= 0.97 {
		lpf = 0
	}
	p := effects.Default()
	p.InputTrimDB = float64(c.InputTrim)
	p.OutputDB = float64(c.OutputFader)
	p.Phase = c.Phase
	p.BypassEQ = c.EQBypass
	p.BypassDyn = c.DynBypass
	p.EQ.HPFHz = hpf
	p.EQ.LPFHz = lpf
	p.EQ.HF = effects.Band{Hz: effects.NormToHF(float64(c.HighFreq)), GainDB: float64(c.HighGain), Q: float64(c.highQ), Bell: c.HighBell}
	p.EQ.HMF = effects.Band{Hz: effects.NormToHMF(float64(c.HighMidFreq)), GainDB: float64(c.HighMidGain), Q: float64(c.HighMidQ), Bell: c.highMidBell}
	p.EQ.LMF = effects.Band{Hz: effects.NormToLMF(float64(c.LowMidFreq)), GainDB: float64(c.LowMidGain), Q: float64(c.LowMidQ), Bell: c.lowMidBell}
	p.EQ.LF = effects.Band{Hz: effects.NormToLF(float64(c.LowFreq)), GainDB: float64(c.LowGain), Q: float64(c.lowQ), Bell: c.LowBell}
	p.Dyn = effects.DynParams{
		ThresholdDB: float64(c.CompThreshold),
		Ratio:       float64(c.CompRatio),
		KneeDB:      float64(c.compKnee),
		AttackMS:    float64(c.CompAttack) * 1000,
		ReleaseMS:   float64(c.CompRelease) * 1000,
		MakeupDB:    float64(c.compMakeup),
		Gate: effects.GateParams{
			On:          c.Gate,
			ThresholdDB: float64(c.GateThreshold),
			RangeDB:     float64(c.GateRange),
			ReleaseMS:   effects.NormToReleaseS(float64(c.GateRelease)) * 1000,
		},
	}
	return p.Clamp()
}

// channelStripFromEffects is effectsParams' inverse. Off cuts stay off in the
// display domain, where a low-pass at the top is drawn as "Out".
func channelStripFromEffects(p effects.Params) channelStrip {
	p = p.Clamp()
	c := defaultChannelStrip()
	c.HPF = float32(effects.FreqToNorm(p.EQ.HPFHz, effects.HPFMinHz, effects.HPFMaxHz))
	if p.EQ.HPFHz <= 0 {
		c.HPF = 0
	}
	c.LPF = float32(effects.FreqToNorm(p.EQ.LPFHz, effects.LPFMinHz, effects.LPFMaxHz))
	if p.EQ.LPFHz <= 0 {
		c.LPF = 1
	}
	c.HighGain = float32(p.EQ.HF.GainDB)
	c.HighFreq = float32(effects.FreqToNorm(p.EQ.HF.Hz, effects.HFMinHz, effects.HFMaxHz))
	c.HighBell = p.EQ.HF.Bell
	c.highQ = float32(p.EQ.HF.Q)
	c.HighMidGain = float32(p.EQ.HMF.GainDB)
	c.HighMidFreq = float32(effects.FreqToNorm(p.EQ.HMF.Hz, effects.HMFMinHz, effects.HMFMaxHz))
	c.HighMidQ = float32(p.EQ.HMF.Q)
	c.highMidBell = p.EQ.HMF.Bell
	c.LowMidGain = float32(p.EQ.LMF.GainDB)
	c.LowMidFreq = float32(effects.FreqToNorm(p.EQ.LMF.Hz, effects.LMFMinHz, effects.LMFMaxHz))
	c.LowMidQ = float32(p.EQ.LMF.Q)
	c.lowMidBell = p.EQ.LMF.Bell
	c.LowGain = float32(p.EQ.LF.GainDB)
	c.LowFreq = float32(effects.FreqToNorm(p.EQ.LF.Hz, effects.LFMinHz, effects.LFMaxHz))
	c.LowBell = p.EQ.LF.Bell
	c.lowQ = float32(p.EQ.LF.Q)
	c.CompRatio = float32(p.Dyn.Ratio)
	c.CompThreshold = float32(p.Dyn.ThresholdDB)
	c.CompRelease = float32(p.Dyn.ReleaseMS / 1000)
	c.CompAttack = float32(p.Dyn.AttackMS / 1000)
	c.compKnee = float32(p.Dyn.KneeDB)
	c.compMakeup = float32(p.Dyn.MakeupDB)
	c.GateThreshold = float32(p.Dyn.Gate.ThresholdDB)
	c.GateRange = float32(p.Dyn.Gate.RangeDB)
	c.GateRelease = float32(effects.ReleaseSToNorm(p.Dyn.Gate.ReleaseMS / 1000))
	c.Gate = p.Dyn.Gate.On
	c.EQBypass = p.BypassEQ
	c.DynBypass = p.BypassDyn
	c.Phase = p.Phase
	c.InputTrim = float32(p.InputTrimDB)
	c.OutputFader = float32(p.OutputDB)
	return c
}

func stripNodeIDSuffix(id string, fallback uint64) uint64 {
	suffix := id
	if i := strings.LastIndexByte(id, '-'); i >= 0 {
		suffix = id[i+1:]
	}
	if v, err := strconv.ParseUint(suffix, 10, 64); err == nil && v > 0 {
		return v
	}
	return fallback
}

// stripChainEffects keeps every node, in order, with its own parameters and
// bypass. The DSP plays nodes serially, so folding them into the selected
// node would silently drop every effect after the first.
func stripChainEffects(nodes []stripNode) effects.Chain {
	c := effects.Chain{Nodes: make([]effects.Node, 0, len(nodes))}
	for _, n := range nodes {
		kind, ok := n.Kind.effectsKind()
		if !ok {
			continue
		}
		node := effects.Node{
			ID:     stripNodeIDFor(n.Kind, n.ID),
			Kind:   kind,
			Bypass: n.Bypass,
		}
		switch n.Kind {
		case stripDigitalEQ:
			node.EQ = n.EQ.toEffectsEQ()
		default:
			node.Params = n.Params.effectsParams()
		}
		c.Nodes = append(c.Nodes, node)
	}
	return c
}

func stripNodesFromChain(c effects.Chain) []stripNode {
	nodes := make([]stripNode, 0, len(c.Nodes))
	used := make(map[uint64]bool, len(c.Nodes))
	for i, n := range c.Nodes {
		kind, ok := stripKindFromEffects(n.Kind)
		if !ok {
			continue
		}
		id := stripNodeIDSuffix(n.ID, uint64(i+1))
		for id == 0 || used[id] {
			id++
		}
		used[id] = true
		node := stripNode{ID: id, Kind: kind, Bypass: n.Bypass}
		switch kind {
		case stripChannelStrip:
			node.Params = channelStripFromEffects(n.Params)
		case stripDigitalEQ:
			node.EQ = eqPanelFromEffects(n.EQ)
		}
		nodes = append(nodes, node)
	}
	return nodes
}

func stripStateFromChain(c effects.Chain) stripState {
	s := stripState{Chain: stripNodesFromChain(c), drags: map[string]*stripGesture{}}
	if len(s.Chain) == 0 {
		s.Seq, s.Selected = 1, 0
		return s
	}
	s.Selected = s.Chain[0].ID
	for _, n := range s.Chain {
		s.Seq = max(s.Seq, n.ID)
	}
	return s
}

// stripWiring remembers what the player already has, so a frame that changed
// nothing costs a comparison rather than another atomic store and a save.
type stripWiring struct {
	ready bool
	chain effects.Chain
	on    bool
}

const effectsSaveDelay = 200 * time.Millisecond

// loadEffectsSettings restores the saved chain and hands it to the player
// once, before the first frame. Without a saved chain the default bypassed
// strip keeps the sound exactly as it was before the pane existed.
func (a *app) loadEffectsSettings() {
	c := effects.DefaultChain()
	if a.settings.EffectsChain != nil {
		c = a.settings.EffectsChain.Sanitize(0)
	}
	presets := a.effects.presets
	naming := a.effects.presetNaming
	a.effects = stripStateFromChain(c)
	a.effects.presets, a.effects.presetNaming = presets, naming
	if !a.effects.presets.loaded {
		a.loadEffectPresets()
	}
	a.effects.ensure()
	// Hand the player the same rounded display-domain chain the first frame
	// will rebuild, so loading does not cause a second write on that frame.
	c = stripChainEffects(a.effects.Chain).Sanitize(0)
	if a.pl != nil {
		a.pl.SetEffectChain(a.effectsChainForPlayer(c))
	}
	a.settings.EffectsChain = &c
	a.effectsWire = stripWiring{ready: true, chain: c, on: a.settings.EffectsOn}
}

// syncEffectsAudio runs after the pane builds, so every knob, fader, toggle
// and chain change that frame has already landed in a.effects. Audio follows
// now; only the disk write waits out the debounce.
func (a *app) syncEffectsAudio() {
	a.effects.ensure()
	c := stripChainEffects(a.effects.Chain).Sanitize(0)
	if a.effectsWire.ready && a.effectsWire.on == a.settings.EffectsOn && sameEffectChains(a.effectsWire.chain, c) {
		return
	}
	a.effectsWire = stripWiring{ready: true, chain: c, on: a.settings.EffectsOn}
	a.settings.EffectsChain = &c
	a.scheduleEffectsSave()
	if a.pl != nil {
		a.pl.SetEffectChain(a.effectsChainForPlayer(c))
	}
}

// effectsChainForPlayer is the chain the audio thread should run: the pane's
// full chain while the power switch is on, an empty one while it is off.
func (a *app) effectsChainForPlayer(c effects.Chain) effects.Chain {
	if !a.settings.EffectsOn {
		return effects.Chain{}
	}
	return c
}

// toggleEffectsOn switches the whole chain without touching the pane's nodes,
// so turning it back on restores every parameter unchanged.
func (a *app) toggleEffectsOn() {
	if !a.settings.ProMode {
		return
	}
	a.settings.EffectsOn = !a.settings.EffectsOn
	a.syncEffectsAudio()
	a.redraw()
}

func sameEffectChains(a, b effects.Chain) bool {
	if len(a.Nodes) != len(b.Nodes) {
		return false
	}
	for i := range a.Nodes {
		if a.Nodes[i].ID != b.Nodes[i].ID || a.Nodes[i].Kind != b.Nodes[i].Kind ||
			a.Nodes[i].Bypass != b.Nodes[i].Bypass || a.Nodes[i].Params != b.Nodes[i].Params ||
			a.Nodes[i].EQ != b.Nodes[i].EQ {
			return false
		}
	}
	return true
}

func (a *app) scheduleEffectsSave() {
	if a.effectsSaveTimer != nil {
		a.effectsSaveTimer.Stop()
	}
	a.effectsSaveTimer = time.AfterFunc(effectsSaveDelay, func() {
		a.post(func() { _ = a.settings.save() })
	})
}

// stripSnapshot is the display-domain copy the pane builds from.
func (a *app) stripSnapshot() stripState {
	a.effects.ensure()
	return a.effects.clone()
}

const (
	stripMeterFloorDB = -60
	stripPeakHold     = 500 * time.Millisecond
)

func meterClamp(v, lo, hi float64) float32 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return float32(lo)
	}
	return float32(min(max(v, lo), hi))
}

// stripMeterSource reads the playing stage's output peak and gain reduction.
// Input is the output plus the compressor's reduction, the last real values
// the tap reports; the held peak stays put for half a second.
func (a *app) stripMeterSource(now time.Time) stripMeterFrame {
	frame := stripMeterFrame{
		InL: stripMeterFloorDB, InR: stripMeterFloorDB,
		OutL: stripMeterFloorDB, OutR: stripMeterFloorDB,
		Peak: stripMeterFloorDB,
	}
	if a.pl == nil || !a.pl.Playing() {
		a.effects.meter = stripMeterRun{}
		return frame
	}
	peakDB, grDB := a.pl.EffectMetrics()
	peak := meterClamp(peakDB, stripMeterFloorDB, 24)
	gr := meterClamp(grDB, 0, 60)

	m := &a.effects.meter
	if !m.started {
		m.started, m.peak, m.peakAt = true, peak, now
	} else if peak >= m.peak || now.Sub(m.peakAt) >= stripPeakHold {
		m.peak, m.peakAt = peak, now
	}
	input := meterClamp(float64(peak)+float64(gr), stripMeterFloorDB, 24)
	frame.InL, frame.InR = input, input
	frame.OutL, frame.OutR = peak, peak
	frame.GR = gr
	frame.Peak = m.peak
	return frame
}
