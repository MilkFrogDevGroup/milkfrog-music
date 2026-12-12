package app

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/effects"
	"milkfrog-music/internal/netease"
)

// A strip and an EQ saved as user presets come back field for field, including
// every band in the EQ array.
func TestPresetStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "presets.json")
	store := loadPresetStore(path)

	strip := effects.Default()
	strip.InputTrimDB = 6
	strip.OutputDB = -3
	strip.Phase = true
	strip.BypassEQ = false
	strip.EQ.HPFHz = 80
	strip.EQ.LPFHz = 15200
	strip.EQ.HF = effects.Band{Hz: 6400, GainDB: 7.25, Q: 0.9, Bell: true}
	strip.Dyn.Ratio = 8
	strip.Dyn.Gate.On = true

	eq := effects.EQDefault()
	eq.OutputDB = -4.5
	eq.Bands = [effects.EQBandCount]effects.EQBand{
		{Type: effects.EQTypeHighpass, FreqHz: 35, GainDB: 0, Q: 0.8, On: true},
		{Type: effects.EQTypeLowShelf, FreqHz: 95, GainDB: 2.5, Q: 0.7, On: true},
		{Type: effects.EQTypePeak, FreqHz: 420, GainDB: -1.5, Q: 1.1, On: true},
		{Type: effects.EQTypePeak, FreqHz: 1600, GainDB: 5.5, Q: 1.4, On: true},
		{Type: effects.EQTypePeak, FreqHz: 5200, GainDB: -3, Q: 2.2, On: false},
		{Type: effects.EQTypeHighShelf, FreqHz: 10500, GainDB: 4, Q: 0.6, On: true},
		{Type: effects.EQTypeLowpass, FreqHz: 17500, GainDB: 0, Q: 0.75, On: true},
	}

	stripID, err := store.putStrip("我的鼓", strip)
	if err != nil {
		t.Fatal(err)
	}
	eqID, err := store.putEQ("暖场", eq)
	if err != nil {
		t.Fatal(err)
	}
	if stripID == "" || eqID == "" {
		t.Fatalf("ids = %q / %q, want both", stripID, eqID)
	}

	loaded := loadPresetStore(path)
	if len(loaded.strip()) != 1 || len(loaded.eq()) != 1 {
		t.Fatalf("loaded %d strip / %d eq presets, want 1 / 1", len(loaded.strip()), len(loaded.eq()))
	}
	if got := loaded.strip()[0]; got.ID != stripID || got.Name != "我的鼓" || !reflect.DeepEqual(got.Params, strip.Sanitize(0)) {
		t.Fatalf("strip preset = %+v, want %q with the saved params", got, "我的鼓")
	}
	if got := loaded.eq()[0]; got.ID != eqID || got.Name != "暖场" || !reflect.DeepEqual(got.Params, eq.Sanitize(0)) {
		t.Fatalf("EQ preset = %+v, want %q with the saved params", got, "暖场")
	}

	// A repeated name overwrites the old preset instead of making a second
	// one with the same label; its id stays put for an open menu or rename.
	strip.EQ.HF.GainDB = 1.25
	if got, err := store.putStrip("我的鼓", strip); err != nil || got != stripID {
		t.Fatalf("overwrite id = %q, %v; want %q, nil", got, err, stripID)
	}
	if len(store.strip()) != 1 || !reflect.DeepEqual(store.strip()[0].Params, strip.Sanitize(0)) {
		t.Fatalf("overwrite kept %+v, want the new params in one preset", store.strip())
	}
}

// Deleting a preset rewrites presets.json without that entry, and leaves the
// other kind alone.
func TestPresetStoreDeleteRemovesFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "presets.json")
	store := loadPresetStore(path)
	stripID, err := store.putStrip("我的鼓", effects.Default())
	if err != nil {
		t.Fatal(err)
	}
	eqID, err := store.putEQ("暖场", effects.EQDefault())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.remove(stripChannelStrip, stripID); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file presetFile
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Strip) != 0 || len(file.EQ) != 1 || file.EQ[0].ID != eqID {
		t.Fatalf("file after delete = %+v, want the EQ only", file)
	}
	if strings.Contains(string(b), stripID) || strings.Contains(string(b), "我的鼓") {
		t.Fatalf("deleted strip preset still in %s", b)
	}

	loaded := loadPresetStore(path)
	if len(loaded.strip()) != 0 || len(loaded.eq()) != 1 {
		t.Fatalf("reloaded %d strip / %d eq, want 0 / 1", len(loaded.strip()), len(loaded.eq()))
	}
}

// A broken file is an empty store at startup, not an error, and the next save
// replaces it with valid JSON.
func TestPresetStoreCorruptFileStartsEmptyAndSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "presets.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := loadPresetStore(path)
	if len(store.strip()) != 0 || len(store.eq()) != 0 {
		t.Fatalf("corrupt file loaded %d strip / %d eq presets, want none", len(store.strip()), len(store.eq()))
	}
	if _, err := store.putStrip("新的", effects.Default()); err != nil {
		t.Fatal(err)
	}
	reloaded := loadPresetStore(path)
	if len(reloaded.strip()) != 1 || reloaded.strip()[0].Name != "新的" {
		t.Fatalf("after saving over the broken file: %+v", reloaded.strip())
	}
}

// Deleting a node drops its values from the pane and from the chain written to
// settings.json; the next node starts at the defaults, not the deleted ones.
func TestRemovingEffectNodeDropsParameters(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.effects = newStripState()
	id := a.effects.insert(stripChannelStrip, len(a.effects.Chain))
	n := a.effects.node(id)
	if n == nil {
		t.Fatal("the inserted strip is missing")
	}
	n.Params.HighGain = 12.75
	n.Params.HighFreq = 0.9
	n.Params.CompThreshold = -33
	// No player is the path where the old sync returned before updating the
	// saved chain, leaving the deleted node on disk.
	a.pl = nil
	a.effects.remove(id)
	a.syncEffectsAudio()

	if a.effects.node(id) != nil {
		t.Fatalf("removed node %d is still in the chain", id)
	}
	if a.settings.EffectsChain == nil || strings.Contains(fmtChain(*a.settings.EffectsChain), stripNodeIDFor(stripChannelStrip, id)) {
		t.Fatalf("saved chain still names removed node %d: %+v", id, a.settings.EffectsChain)
	}
	again := a.effects.insert(stripChannelStrip, len(a.effects.Chain))
	if got := a.effects.node(again).Params; got != defaultChannelStrip() {
		t.Fatalf("reinserted strip = %+v, want the display defaults", got)
	}

	if err := a.settings.save(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "12.75") || strings.Contains(string(b), stripNodeIDFor(stripChannelStrip, id)) {
		t.Fatalf("settings.json still carries the removed strip: %s", b)
	}
}

// Removing a node drops the gesture cache that held a copy of its knob values.
func TestRemovingEffectNodeForgetsGestureValues(t *testing.T) {
	a := newTestApp()
	a.effects = newStripState()
	id := a.effects.insert(stripChannelStrip, len(a.effects.Chain))
	key := stripNodeIDFor(stripChannelStrip, id) + "-high-gain"
	a.effects.gesture(key).startValue = 12.75
	a.effects.remove(id)
	if _, ok := a.effects.drags[key]; ok {
		t.Fatalf("gesture %q survived the node", key)
	}
}

func fmtChain(c effects.Chain) string {
	b, _ := json.Marshal(c)
	return string(b)
}

// A user strip preset applies to the selected node, and reaches the player on
// the click's own frame.
func TestUserStripPresetReachesPlayerSameFrame(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.effects.presets = loadPresetStore(filepath.Join(t.TempDir(), "presets.json"))
	p := effects.Default()
	p.InputTrimDB = 6
	p.EQ.HF.GainDB = 9
	p.BypassEQ = false
	if _, err := a.effects.presets.putStrip("我的鼓", p); err != nil {
		t.Fatal(err)
	}
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1400)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("我的预设 我的鼓"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	node := a.pl.EffectChain().Nodes[0]
	if node.Bypass {
		t.Fatal("applying a user preset left the player node bypassed")
	}
	if node.Params.InputTrimDB != 6 || node.Params.EQ.HF.GainDB != 9 || node.Params.BypassEQ {
		t.Fatalf("player strip = %+v, want the saved trim, HF gain and EQ on", node.Params)
	}
}

// A built-in strip preset applies to the selected node and reaches the player
// on the click's own frame.
func TestBuiltinStripPresetReachesPlayerSameFrame(t *testing.T) {
	a := proTestApp()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1500)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("预设 人声"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	node := a.pl.EffectChain().Nodes[0]
	if node.Bypass {
		t.Fatal("applying a built-in preset left the player node bypassed")
	}
	if node.Params.Dyn.Ratio != 3 || node.Params.EQ.HF.GainDB != 1.5 || !node.Params.Dyn.Gate.On {
		t.Fatalf("player strip = %+v, want the vocal ratio, HF gain and gate", node.Params)
	}
	if got := a.effects.Chain[0].Params; got != stripBuiltinPresets()[0].Params {
		t.Fatalf("pane strip = %+v, want the vocal preset", got)
	}
}

// A user EQ preset applies to the selected curve, and reaches the player on
// the click's own frame.
func TestUserEQPresetReachesPlayerSameFrame(t *testing.T) {
	a, tt := newEQTestApp(t)
	a.effects.presets = loadPresetStore(filepath.Join(t.TempDir(), "presets.json"))
	eq := effects.EQDefault()
	eq.OutputDB = -4.5
	eq.Bands[3] = effects.EQBand{Type: effects.EQTypePeak, FreqHz: 1800, GainDB: 7, Q: 1.5, On: true}
	if _, err := a.effects.presets.putEQ("暖场", eq); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if err := tt.Click("我的预设 暖场"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	node := playerEQNode(t, a)
	if node.Bypass {
		t.Fatal("applying a user EQ preset left the player node bypassed")
	}
	if node.EQ.OutputDB != -4.5 || node.EQ.Bands[3].GainDB != 7 {
		t.Fatalf("player EQ = %+v, want the saved output and band gain", node.EQ)
	}
}

// Saving from the strip panel opens the shared name box and writes the
// current snapshot to presets.json.
func TestPresetSaveDialogStoresStripSnapshot(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	path := filepath.Join(t.TempDir(), "presets.json")
	a.effects.presets = loadPresetStore(path)
	a.effects.Chain[0].Params.HighGain = 8.25
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1400)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("保存为预设"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("我的鼓")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	store := loadPresetStore(path)
	if len(store.strip()) != 1 {
		t.Fatalf("saved %d strip presets, want 1", len(store.strip()))
	}
	got := store.strip()[0]
	if got.Name != "我的鼓" || got.Params.EQ.HF.GainDB != 8.25 {
		t.Fatalf("saved preset = %+v, want 我的鼓 at 8.25 dB", got)
	}
}

// With NM_FRAMES set, saves the strip and EQ panels with their user presets.
func TestEffectPresetFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}})
	a.pl.SetLyrics(nil)
	a.effects = newStripState()
	a.effects.presets = loadPresetStore(filepath.Join(t.TempDir(), "presets.json"))
	drum := effects.Default()
	drum.InputTrimDB = 4
	drum.EQ.HF.GainDB = 6
	drum.BypassEQ = false
	vocal := effects.Default()
	vocal.EQ.HMF.GainDB = 3
	vocal.Dyn.ThresholdDB = -18
	vocal.BypassDyn = false
	if _, err := a.effects.presets.putStrip("我的鼓", drum); err != nil {
		t.Fatal(err)
	}
	if _, err := a.effects.presets.putStrip("人声", vocal); err != nil {
		t.Fatal(err)
	}
	warm := effects.EQDefault()
	warm.Bands[1].GainDB = 3
	warm.Bands[3].GainDB = 2
	warmID, err := a.effects.presets.putEQ("暖场", warm)
	if err != nil {
		t.Fatal(err)
	}
	night := effects.EQDefault()
	night.Bands[5].FreqHz = 12000
	night.Bands[5].GainDB = 4
	if _, err := a.effects.presets.putEQ("夜色", night); err != nil {
		t.Fatal(err)
	}
	a.nowPlaying, a.effectsOpen = true, true
	tt := ui.NewTester(a.view, 1440, 1500)
	tt.Advance(time.Second)
	tt.Frame()
	save := func(name string) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		err = pngEncodeFrame(f, tt)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	save("effect-presets-strip.png")
	a.effects.Selected = a.effects.insert(stripDigitalEQ, len(a.effects.Chain))
	if n := a.effects.selectedNode(); n != nil {
		n.Bypass = false
		n.applyUserEQPreset(warm, warmID)
	}
	tt.Frame()
	save("effect-presets-eq.png")
}

func pngEncodeFrame(f *os.File, tt *ui.Tester) error {
	return png.Encode(f, tt.Image())
}
