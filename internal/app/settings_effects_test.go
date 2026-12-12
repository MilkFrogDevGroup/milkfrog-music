package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"milkfrog-music/internal/effects"
)

// The whole chain, with each node's own parameters and bypass, survives the
// settings file.
func TestEffectsSettingsSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := defaultSettings()
	s.path = path
	c := *s.EffectsChain
	first := c.Nodes[0].Params
	first.EQ.HF.GainDB = 7.25
	first.BypassEQ = false
	c.Nodes[0].Params = first
	c.Nodes[0].Bypass = false
	second := effects.Default()
	second.Dyn.Ratio = 8
	second.Dyn.Gate.On = true
	c.Nodes = append(c.Nodes, effects.Node{ID: "strip-2", Kind: effects.KindStrip, Bypass: true, Params: second})
	s.EffectsChain = &c
	if err := s.save(); err != nil {
		t.Fatal(err)
	}

	got := loadSettingsFile(path)
	if got.EffectsChain == nil || !sameEffectChains(*got.EffectsChain, c) {
		t.Fatalf("chain = %+v, want %+v", got.EffectsChain, c)
	}
}

// A Digital EQ's seven bands and output trim survive the file and come back
// into the pane and the player, in the same place as the strip.
func TestEffectsSettingsEQRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := defaultSettings()
	s.path = path
	strip := effects.Default()
	strip.EQ.HF.GainDB = -3.25
	strip.BypassEQ = false
	eq := effects.EQDefault()
	eq.OutputDB = -4.5
	eq.Bands = [7]effects.EQBand{
		{Type: effects.EQTypeHighpass, FreqHz: 25, GainDB: -7.5, Q: 0.75, On: true},
		{Type: effects.EQTypeLowShelf, FreqHz: 80, GainDB: 3.5, Q: 0.5, On: true},
		{Type: effects.EQTypePeak, FreqHz: 400, GainDB: -2, Q: 1, On: false},
		{Type: effects.EQTypePeak, FreqHz: 2000, GainDB: 6, Q: 2, On: true},
		{Type: effects.EQTypePeak, FreqHz: 5000, GainDB: -9, Q: 4, On: true},
		{Type: effects.EQTypeHighShelf, FreqHz: 10000, GainDB: 12, Q: 0.25, On: false},
		{Type: effects.EQTypeLowpass, FreqHz: 18000, GainDB: 0, Q: 0.75, On: true},
	}
	c := effects.Chain{Nodes: []effects.Node{
		{ID: "strip-1", Kind: effects.KindStrip, Bypass: false, Params: strip},
		{ID: "eq-9", Kind: effects.KindEQ, Bypass: true, EQ: eq},
	}}
	s.EffectsChain = &c
	if err := s.save(); err != nil {
		t.Fatal(err)
	}

	loaded := loadSettingsFile(path)
	if loaded.EffectsChain == nil || len(loaded.EffectsChain.Nodes) != 2 {
		t.Fatalf("loaded chain = %+v, want strip then EQ", loaded.EffectsChain)
	}
	if got := loaded.EffectsChain.Nodes[1].EQ; got != eq {
		t.Fatalf("loaded EQ = %+v, want %+v", got, eq)
	}

	a := newTestApp()
	a.settings = loaded
	a.loadEffectsSettings()
	if len(a.effects.Chain) != 2 {
		t.Fatalf("pane chain = %+v, want strip then EQ", a.effects.Chain)
	}
	n := a.effects.Chain[1]
	if n.Kind != stripDigitalEQ || n.ID != 9 || !n.Bypass {
		t.Fatalf("pane EQ = %+v, want eq-9 bypassed", n)
	}
	if got := n.EQ.toEffectsEQ(); got != eq {
		t.Errorf("pane EQ mapped back to %+v, want %+v", got, eq)
	}
	pc := a.pl.EffectChain()
	if len(pc.Nodes) != 2 || pc.Nodes[1].EQ != eq {
		t.Fatalf("player chain = %+v, want the saved EQ", pc.Nodes)
	}
}

// The unreleased single-strip file reads as one active node.
func TestEffectsSettingsReadsLegacySingleStrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	p := effects.Default()
	p.EQ.HF.GainDB = 5.5
	p.BypassEQ = false
	b, err := json.Marshal(map[string]any{"effects": p})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}

	got := loadSettingsFile(path)
	if got.EffectsChain == nil || len(got.EffectsChain.Nodes) != 1 {
		t.Fatalf("chain = %+v, want one node", got.EffectsChain)
	}
	n := got.EffectsChain.Nodes[0]
	if n.Bypass {
		t.Error("the legacy strip should stay audible")
	}
	wantClose(t, "legacy HF gain", n.Params.EQ.HF.GainDB, 5.5)
}

// Missing, null or broken effects values fall back to the bypassed defaults
// rather than panicking or leaving NaN in the player.
func TestEffectsSettingsFallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"missing", `{"quality":"exhigh"}`},
		{"null", `{"effects":null,"effectsChain":null}`},
		{"broken values", `{"effects":null,"effectsChain":"nope"}`},
		{"broken file", `{not json`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			got := loadSettingsFile(path)
			if got.EffectsChain == nil || !reflect.DeepEqual(*got.EffectsChain, effects.DefaultChain()) {
				t.Fatalf("chain = %+v, want the default chain", got.EffectsChain)
			}
		})
	}
}

// A file saved while the four removed effects existed still loads: their nodes
// disappear silently, and the strip and EQ remain in order.
func TestEffectsSettingsDropsRemovedKinds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	body := `{"effectsChain":{"nodes":[
		{"id":"compressor-1","kind":"compressor","compressor":{"thresholdDB":-18}},
		{"id":"strip-1","kind":"strip","params":{}},
		{"id":"widener-1","kind":"widener","widener":{"width":2}},
		{"id":"eq-9","kind":"eq","eq":{}},
		{"id":"reverb-1","kind":"reverb","reverb":{"wet":0.5}},
		{"id":"surround-1","kind":"surround","surround":{"orbit":true}}
	]}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	loaded := loadSettingsFile(path)
	if loaded.EffectsChain == nil || len(loaded.EffectsChain.Nodes) != 2 {
		t.Fatalf("loaded chain = %+v, want strip and EQ only", loaded.EffectsChain)
	}

	a := newTestApp()
	a.settings = loaded
	a.loadEffectsSettings()
	if len(a.effects.Chain) != 2 {
		t.Fatalf("pane chain = %+v, want strip and EQ only", a.effects.Chain)
	}
	if a.effects.Chain[0].Kind != stripChannelStrip || a.effects.Chain[1].Kind != stripDigitalEQ {
		t.Fatalf("pane kinds = %q, %q, want strip then EQ", a.effects.Chain[0].Kind, a.effects.Chain[1].Kind)
	}
	if pc := a.pl.EffectChain(); len(pc.Nodes) != 2 ||
		pc.Nodes[0].Kind != effects.KindStrip || pc.Nodes[1].Kind != effects.KindEQ {
		t.Fatalf("player chain = %+v, want strip and EQ only", pc.Nodes)
	}
}
