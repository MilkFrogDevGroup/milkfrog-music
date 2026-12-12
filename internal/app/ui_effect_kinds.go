package app

import (
	"strconv"

	"milkfrog-music/internal/effects"
)

// effectKindMeta is the single place that knows how an effect is named, which
// DSP kind it maps to, how its node id is prefixed and how wide its editor is.
// The audio dispatch stays a plain switch on effects.Node.Kind; this table is
// only for the pane.
type effectKindMeta struct {
	Kind        stripEffectKind
	EffectsKind effects.Kind
	Label       string
	Subtitle    string
	IDPrefix    string
	PanelWidth  float32
}

var effectKindMetas = []effectKindMeta{
	{
		Kind: stripChannelStrip, EffectsKind: effects.KindStrip,
		Label: "Channel Strip", Subtitle: "EQ · 动态 · 电平表",
		IDPrefix: "strip-", PanelWidth: effectsContentWidth,
	},
	{
		Kind: stripDigitalEQ, EffectsKind: effects.KindEQ,
		Label: "Digital EQ", Subtitle: "7 段参量 · 频响曲线",
		IDPrefix: "eq-", PanelWidth: effectsPageMaxWidth,
	},
}

func effectKindMetaFor(k stripEffectKind) (effectKindMeta, bool) {
	for _, m := range effectKindMetas {
		if m.Kind == k {
			return m, true
		}
	}
	return effectKindMeta{}, false
}

func effectKindMetaFromEffects(k effects.Kind) (effectKindMeta, bool) {
	for _, m := range effectKindMetas {
		if m.EffectsKind == k {
			return m, true
		}
	}
	return effectKindMeta{}, false
}

// info returns the table row, or a renderable fallback for a kind a hand-built
// node invented. An unknown kind never reaches the player: known(), the maps
// and Validate all reject it.
func (k stripEffectKind) info() effectKindMeta {
	if m, ok := effectKindMetaFor(k); ok {
		return m
	}
	return effectKindMeta{Kind: k, Label: string(k), IDPrefix: string(k) + "-", PanelWidth: effectsContentWidth}
}

func (k stripEffectKind) label() string { return k.info().Label }

func (k stripEffectKind) known() bool {
	_, ok := effectKindMetaFor(k)
	return ok
}

func (k stripEffectKind) effectsKind() (effects.Kind, bool) {
	m, ok := effectKindMetaFor(k)
	return m.EffectsKind, ok
}

func stripKindFromEffects(k effects.Kind) (stripEffectKind, bool) {
	m, ok := effectKindMetaFromEffects(k)
	return m.Kind, ok
}

func stripNodeIDFor(kind stripEffectKind, id uint64) string {
	return kind.info().IDPrefix + strconv.FormatUint(id, 10)
}

func effectsPanelWidth(kind stripEffectKind) float32 { return kind.info().PanelWidth }
