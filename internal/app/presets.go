package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/effects"
	"milkfrog-music/internal/skin"
)

// presetStoreVersion is the layout of presets.json. A file from a newer
// version is read as far as its fields match, rather than keeping the app
// from starting.
const presetStoreVersion = 1

// stripPreset is a whole channel strip, including the four bands, the cuts,
// the compressor and the gate. The sample file calls the object a strip's
// params; effects.Params is that object, with its own EQ object inside it.
type stripPreset struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Created string         `json:"created"`
	Params  effects.Params `json:"params"`
}

// eqUserPreset is a digital EQ curve and its output trim.
type eqUserPreset struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Created string           `json:"created"`
	Params  effects.EQParams `json:"params"`
}

type presetFile struct {
	Version int            `json:"version"`
	Strip   []stripPreset  `json:"strip"`
	EQ      []eqUserPreset `json:"eq"`
}

var (
	errPresetNameEmpty = errors.New("preset name is empty")
	errPresetNameTaken = errors.New("preset name is already used")
)

// presetStore owns presets.json. Its path is the settings directory, so the
// two files sit together; it is kept apart from settings.json so two writers
// never rewrite each other's file.
type presetStore struct {
	path   string
	loaded bool
	file   presetFile
}

func defaultPresetsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "presets.json"), nil
}

func loadPresetStore(path string) presetStore {
	s := presetStore{path: path, loaded: true}
	s.reload()
	return s
}

// reload reads the file. A missing or broken file is an empty store, never an
// error at startup: the preset area is still usable and the next save
// replaces the broken file.
func (s *presetStore) reload() {
	s.file = presetFile{Version: presetStoreVersion}
	b, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var f presetFile
	if err := json.Unmarshal(b, &f); err != nil {
		return
	}
	if f.Version == 0 {
		f.Version = presetStoreVersion
	}
	s.file = f
}

func (s *presetStore) strip() []stripPreset {
	return s.file.Strip
}

func (s *presetStore) eq() []eqUserPreset {
	return s.file.EQ
}

func (s *presetStore) putStrip(name string, p effects.Params) (string, error) {
	name, err := cleanPresetName(name)
	if err != nil {
		return "", err
	}
	p = p.Sanitize(0)
	now := time.Now().Format(time.RFC3339)
	for i := range s.file.Strip {
		if s.file.Strip[i].Name != name {
			continue
		}
		s.file.Strip[i].Params = p
		s.file.Strip[i].Created = now
		return s.file.Strip[i].ID, s.save()
	}
	pst := stripPreset{ID: newPresetID(), Name: name, Created: now, Params: p}
	s.file.Strip = append(s.file.Strip, pst)
	return pst.ID, s.save()
}

func (s *presetStore) putEQ(name string, p effects.EQParams) (string, error) {
	name, err := cleanPresetName(name)
	if err != nil {
		return "", err
	}
	p = p.Sanitize(0)
	now := time.Now().Format(time.RFC3339)
	for i := range s.file.EQ {
		if s.file.EQ[i].Name != name {
			continue
		}
		s.file.EQ[i].Params = p
		s.file.EQ[i].Created = now
		return s.file.EQ[i].ID, s.save()
	}
	pst := eqUserPreset{ID: newPresetID(), Name: name, Created: now, Params: p}
	s.file.EQ = append(s.file.EQ, pst)
	return pst.ID, s.save()
}

func (s *presetStore) rename(kind stripEffectKind, id, name string) error {
	name, err := cleanPresetName(name)
	if err != nil {
		return err
	}
	switch kind {
	case stripDigitalEQ:
		for i := range s.file.EQ {
			if s.file.EQ[i].ID == id {
				for j := range s.file.EQ {
					if j != i && s.file.EQ[j].Name == name {
						return errPresetNameTaken
					}
				}
				s.file.EQ[i].Name = name
				return s.save()
			}
		}
	default:
		for i := range s.file.Strip {
			if s.file.Strip[i].ID == id {
				for j := range s.file.Strip {
					if j != i && s.file.Strip[j].Name == name {
						return errPresetNameTaken
					}
				}
				s.file.Strip[i].Name = name
				return s.save()
			}
		}
	}
	return nil
}

func (s *presetStore) remove(kind stripEffectKind, id string) error {
	switch kind {
	case stripDigitalEQ:
		for i := range s.file.EQ {
			if s.file.EQ[i].ID != id {
				continue
			}
			s.file.EQ = append(s.file.EQ[:i], s.file.EQ[i+1:]...)
			return s.save()
		}
	default:
		for i := range s.file.Strip {
			if s.file.Strip[i].ID != id {
				continue
			}
			s.file.Strip = append(s.file.Strip[:i], s.file.Strip[i+1:]...)
			return s.save()
		}
	}
	return nil
}

func cleanPresetName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errPresetNameEmpty
	}
	return name, nil
}

func newPresetID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return time.Now().Format("20060102150405.000000000")
}

// save writes the store atomically: a temporary file in the same directory is
// synced, closed, then renamed over presets.json. A reader therefore sees
// either the old file or the whole new one, never a half-written JSON file.
func (s *presetStore) save() error {
	if s.path == "" {
		return nil
	}
	s.file.Version = presetStoreVersion
	b, err := json.MarshalIndent(s.file, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".presets-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync() // not every platform supports fsync on a directory
		d.Close()
	}
	return nil
}

// presetNaming is the one name box shared by saving a new preset and
// renaming an old one.
type presetNaming struct {
	open  bool
	kind  stripEffectKind
	id    string
	name  string
	strip effects.Params
	eq    effects.EQParams
}

func (a *app) loadEffectPresets() {
	path, err := defaultPresetsPath()
	if err != nil {
		a.effects.presets = presetStore{loaded: true}
		return
	}
	a.effects.presets = loadPresetStore(path)
}

func (a *app) openPresetSave(n *stripNode) {
	if n == nil {
		return
	}
	d := &a.effects.presetNaming
	d.open, d.kind, d.id, d.name = true, n.Kind, "", ""
	if n.Kind == stripDigitalEQ {
		d.eq = n.EQ.toEffectsEQ()
		d.strip = effects.Params{}
		return
	}
	d.strip = n.Params.effectsParams()
	d.eq = effects.EQParams{}
}

func (a *app) openPresetRename(kind stripEffectKind, id, name string) {
	d := &a.effects.presetNaming
	d.open, d.kind, d.id, d.name = true, kind, id, name
	d.strip, d.eq = effects.Params{}, effects.EQParams{}
}

func (a *app) submitPresetName() {
	d := &a.effects.presetNaming
	if !d.open {
		return
	}
	name, err := cleanPresetName(d.name)
	if err != nil {
		return
	}
	if d.id == "" {
		if d.kind == stripDigitalEQ {
			_, err = a.effects.presets.putEQ(name, d.eq)
		} else {
			_, err = a.effects.presets.putStrip(name, d.strip)
		}
	} else {
		err = a.effects.presets.rename(d.kind, d.id, name)
	}
	if err != nil {
		switch {
		case errors.Is(err, errPresetNameEmpty):
			a.toast = "预设名称不能为空"
		case errors.Is(err, errPresetNameTaken):
			a.toast = "已有同名预设"
		default:
			a.toast = "预设保存失败"
		}
		return
	}
	d.open, d.id, d.name = false, "", ""
	a.redraw()
}

// presetNameDialog draws the name box over the effects page: saving the
// selected node's snapshot, or renaming one user preset.
func (a *app) presetNameDialog(c *ui.Context) {
	d := &a.effects.presetNaming
	p := a.palette(c)
	title, action := "保存为预设", "保存"
	if d.id != "" {
		title, action = "重命名预设", "保存"
	}
	a.styleOf().Dialog(a.env(c), skin.Dialog{
		Key: "effect-preset-name", Open: &d.open, Label: title, Width: 360, Radius: 18, Gap: 16,
		Padding: skin.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24},
		Content: func(c *ui.Context) {
			ui.Text(c, title).FontSize(17).FontWeight(700)
			ui.Text(c, "保存当前参数作为用户预设。").FontSize(12.5).TextColor(p.Muted)
			in := ui.TextInput(c.Key("name"), &d.name).Placeholder("预设名称").Label("预设名称").FontSize(14).AutoFocus()
			if in.Submitted() {
				a.submitPresetName()
			}
			ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
				if pillButton(c.Key("cancel"), nil, "取消", p.Hover.Over(p.BG), p.Text).Clicked() {
					d.open = false
				}
				ok := pillButton(c.Key("ok"), nil, action, p.Accent, p.OnAccent)
				if strings.TrimSpace(d.name) == "" {
					ok.Disabled(true).Opacity(0.5)
				}
				if ok.Clicked() {
					a.submitPresetName()
				}
			})
		},
	})
}

var stripPresetPalette = effectPalette{
	App: stripBG, Chassis: stripPanelFill, Panel: stripPanelFill, Scope: stripBlack,
	Subtle: stripLine, Strong: stripDim.Alpha(0.55), Text: stripFG, Muted: stripDim,
	Accent: stripAmber, Accent2: stripLime, Danger: stripRed, Grid: stripTrack, GridHead: stripLine,
	DisplayFont: stripDisplayFont, MonoFont: stripMonoFont,
}

// stripBuiltinPreset is a factory voicing of the channel strip. The presets
// are display-domain values so applying one is a copy, and the chip can tell
// it is still active by comparing the node's params.
type stripBuiltinPreset struct {
	Name, Label string
	Params      channelStrip
}

func stripBuiltinPresets() []stripBuiltinPreset {
	base := channelStripFromEffects(effects.Default())
	base.EQBypass, base.DynBypass = false, false

	vocal := base
	vocal.HPF, vocal.LPF = 0.10, 0.94
	vocal.HighGain, vocal.HighFreq, vocal.HighBell = 1.5, 0.62, false
	vocal.HighMidGain, vocal.HighMidFreq, vocal.HighMidQ = 2.5, 0.55, 1.1
	vocal.LowMidGain, vocal.LowMidFreq, vocal.LowMidQ = -2.5, 0.42, 1
	vocal.LowGain, vocal.LowFreq, vocal.LowBell = 0, 0.35, false
	vocal.CompRatio, vocal.CompThreshold = 3, -18
	vocal.CompRelease, vocal.CompAttack = 0.25, 0.008
	vocal.Gate, vocal.GateThreshold, vocal.GateRange, vocal.GateRelease = true, -38, 18, 0.35
	vocal.OutputFader = 0.5

	drums := base
	drums.HPF, drums.LPF = 0.03, 0.88
	drums.HighGain, drums.HighFreq = 3.5, 0.7
	drums.HighMidGain, drums.HighMidFreq, drums.HighMidQ = 1, 0.5, 0.9
	drums.LowMidGain, drums.LowMidFreq = -1, 0.32
	drums.LowGain, drums.LowFreq, drums.LowBell = 3.5, 0.28, true
	drums.CompRatio, drums.CompThreshold = 4, -18
	drums.CompRelease, drums.CompAttack = 0.12, 0.02
	drums.Gate, drums.GateThreshold, drums.GateRange, drums.GateRelease = true, -32, 24, 0.18
	drums.OutputFader = 0.5

	bass := base
	bass.HPF, bass.LPF = 0.02, 1
	bass.HighGain, bass.HighFreq = 0.5, 0.5
	bass.HighMidGain, bass.HighMidFreq = -1, 0.42
	bass.LowMidGain, bass.LowMidFreq = 1.5, 0.33
	bass.LowGain, bass.LowFreq, bass.LowBell = 4, 0.25, true
	bass.CompRatio, bass.CompThreshold = 4, -18
	bass.CompRelease, bass.CompAttack = 0.2, 0.015
	bass.Gate = false

	guitar := base
	guitar.HPF, guitar.LPF = 0.07, 0.95
	guitar.HighGain, guitar.HighFreq = 2, 0.65
	guitar.HighMidGain, guitar.HighMidFreq = 1.5, 0.55
	guitar.LowMidGain, guitar.LowMidFreq = -1.5, 0.4
	guitar.LowGain, guitar.LowFreq = 1, 0.3
	guitar.CompRatio, guitar.CompThreshold = 2.5, -16
	guitar.CompRelease, guitar.CompAttack = 0.2, 0.01
	guitar.Gate = false

	return []stripBuiltinPreset{
		{Name: "vocal", Label: "人声", Params: vocal},
		{Name: "drums", Label: "鼓组", Params: drums},
		{Name: "bass", Label: "贝斯", Params: bass},
		{Name: "guitar", Label: "吉他", Params: guitar},
	}
}

// presetChip is the built-in preset button both the strip and the EQ use:
// the active one fills with the panel's accent, the rest sit on the chassis.
func presetChip(c *ui.Context, key, label string, active bool, pal effectPalette) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(22).Padding(3, 9).Radius(4).
		Grow(1).FocusRing(false).Label("预设 " + label).Role(ui.RoleButton)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if active {
			p.Fill(r, pal.Accent, 4)
		} else {
			p.Fill(r, pal.Chassis, 4)
			p.Stroke(r, pal.Subtle, 4, 1)
		}
	})
	if b.Hovered() && !active {
		b.Border(1, pal.Strong)
	}
	b.Children(func() {
		col := pal.Muted
		if active {
			col = ui.Hex("#17120c")
		}
		ui.Text(c.Key(key+"-text"), label).Font(pal.DisplayFont).FontSize(11.5).
			FontWeight(600).LetterSpacing(0.4).TextColor(col).SingleLine()
	})
	return b
}

func (a *app) stripPresetStrip(c *ui.Context, key string, n *stripNode) ui.Element {
	pal := stripPresetPalette
	p := &a.effects.presets
	wrap := ui.Row(c.Key(key+"-wrap")).FillWidth().Padding(8, 8, 4, 8)
	wrap.Children(func() {
		bar := ui.Column(c.Key(key)).FillWidth().Padding(9, 12).Background(stripBG).
			Border(1, stripLine).Radius(8).Gap(6)
		bar.Children(func() {
			builtin := ui.Row(c.Key(key + "-builtin")).FillWidth().Gap(6).AlignItems(ui.Center).Wrap()
			builtin.Children(func() {
				ui.Text(c.Key(key+"-label"), "预设").Font(pal.DisplayFont).FontSize(11).FontWeight(700).
					LetterSpacing(1.1).TextColor(pal.Muted).Margin(0, 4, 0, 0)
				for _, preset := range stripBuiltinPresets() {
					item := preset
					b := presetChip(c, key+"-builtin-"+item.Name, item.Label, n.Params == item.Params, pal)
					if b.Clicked() {
						purgePresetGestures(&a.effects, n.ID)
						n.Params = item.Params
						n.Bypass = false
					}
				}
			})
			user := ui.Row(c.Key(key + "-user")).FillWidth().Gap(6).AlignItems(ui.Center).Wrap()
			user.Children(func() {
				a.userPresetLabel(c, key+"-user", pal)
				for _, preset := range p.strip() {
					preset := preset
					active := n.Params == channelStripFromEffects(preset.Params)
					b := a.userPresetChip(c, key+"-"+preset.ID, preset.Name, pal, active)
					b.Grow(1)
					b.ContextMenu(func(m *ui.Menu) {
						if m.Item("重命名").Chosen() {
							a.openPresetRename(stripChannelStrip, preset.ID, preset.Name)
						}
						m.Separator()
						if m.Item("删除").Chosen() {
							_ = p.remove(stripChannelStrip, preset.ID)
							a.redraw()
						}
					})
					if b.Clicked() {
						purgePresetGestures(&a.effects, n.ID)
						n.applyUserStripPreset(preset.Params)
					}
				}
				save := a.savePresetButton(c, key+"-save", pal)
				save.Grow(1)
				if save.Clicked() {
					a.openPresetSave(n)
				}
			})
		})
	})
	return wrap
}

func (a *app) eqPresetArea(c *ui.Context, key string, n *stripNode) ui.Element {
	e := &n.EQ
	bypass := &n.Bypass
	pal := eqWidgetPalette
	p := &a.effects.presets
	wrap := ui.Row(c.Key(key+"-wrap")).FillWidth().Padding(12, 12, 0, 12)
	wrap.Children(func() {
		bar := ui.Column(c.Key(key)).FillWidth().Padding(9, 12).
			Background(eqConsole).Border(1, eqSubtle).Radius(8).Gap(6)
		bar.Children(func() {
			builtin := ui.Row(c.Key(key + "-builtin")).FillWidth().Gap(6).AlignItems(ui.Center).Wrap()
			builtin.Children(func() {
				ui.Text(c.Key(key+"-label"), "预设").Font(eqDisplayFont).FontSize(11).FontWeight(700).
					LetterSpacing(1.1).TextColor(eqMuted).Margin(0, 4, 0, 0)
				for _, preset := range eqPresetList() {
					item := preset
					active := e.Preset == item.Name
					b := presetChip(c, key+"-"+item.Name, item.Label, active, pal)
					if b.Clicked() {
						e.applyPreset(item.Name)
						*bypass = false
					}
				}
			})
			user := ui.Row(c.Key(key + "-user")).FillWidth().Gap(6).AlignItems(ui.Center).Wrap()
			user.Children(func() {
				a.userPresetLabel(c, key+"-user", pal)
				for _, preset := range p.eq() {
					preset := preset
					active := e.Preset == "user:"+preset.ID
					b := a.userPresetChip(c, key+"-"+preset.ID, preset.Name, pal, active)
					b.Grow(1)
					b.ContextMenu(func(m *ui.Menu) {
						if m.Item("重命名").Chosen() {
							a.openPresetRename(stripDigitalEQ, preset.ID, preset.Name)
						}
						m.Separator()
						if m.Item("删除").Chosen() {
							_ = p.remove(stripDigitalEQ, preset.ID)
							a.redraw()
						}
					})
					if b.Clicked() {
						n.applyUserEQPreset(preset.Params, preset.ID)
					}
				}
				save := a.savePresetButton(c, key+"-save", pal)
				save.Grow(1)
				if save.Clicked() {
					a.openPresetSave(n)
				}
			})
		})
	})
	return wrap
}

func (a *app) userPresetLabel(c *ui.Context, key string, pal effectPalette) {
	ui.Text(c.Key(key+"-mine"), "★ 我的预设").Font(pal.DisplayFont).FontSize(10).FontWeight(700).
		LetterSpacing(0.6).TextColor(pal.Accent).Padding(2, 5).Radius(3).
		Border(1, pal.Accent.Alpha(0.4))
}

func (a *app) userPresetChip(c *ui.Context, key, name string, pal effectPalette, active bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(22).Padding(3, 9).Radius(4).
		FocusRing(false).Label("我的预设 " + name).Role(ui.RoleButton)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		switch {
		case active:
			p.Fill(r, pal.Accent, 4)
		case b.Hovered():
			p.Fill(r, pal.Accent.Alpha(0.2), 4)
			p.Stroke(r, pal.Accent.Alpha(0.7), 4, 1)
		default:
			p.Fill(r, pal.Accent.Alpha(0.1), 4)
			p.Stroke(r, pal.Accent.Alpha(0.35), 4, 1)
		}
	})
	b.Children(func() {
		col := pal.Accent
		if active {
			col = ui.Hex("#17120c")
		}
		ui.Text(c.Key(key+"-text"), "★ "+name).Font(pal.DisplayFont).FontSize(11).
			FontWeight(600).TextColor(col).SingleLine()
	})
	return b
}

func (a *app) savePresetButton(c *ui.Context, key string, pal effectPalette) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(22).Padding(3, 9).Radius(4).
		FocusRing(false).Label("保存为预设").Role(ui.RoleButton)
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Stroke(r, pal.Accent.Alpha(0.55), 4, 1)
		if b.Hovered() {
			p.Fill(r, pal.Accent.Alpha(0.12), 4)
		}
	})
	b.Children(func() {
		ui.Text(c.Key(key+"-text"), "＋ 保存为预设").Font(pal.DisplayFont).FontSize(10.5).
			FontWeight(600).TextColor(pal.Accent).SingleLine()
	})
	return b
}

func purgePresetGestures(s *stripState, id uint64) {
	for _, prefix := range []string{stripNodeIDFor(stripChannelStrip, id), stripNodeIDFor(stripDigitalEQ, id)} {
		for key := range s.drags {
			if key == prefix || strings.HasPrefix(key, prefix+"-") {
				delete(s.drags, key)
			}
		}
	}
}

func (n *stripNode) applyUserStripPreset(p effects.Params) {
	p = p.Sanitize(0)
	n.Params = channelStripFromEffects(p)
	n.Bypass = false
}

func (n *stripNode) applyUserEQPreset(p effects.EQParams, id string) {
	p = p.Sanitize(0)
	n.EQ = eqPanelFromEffects(p)
	n.EQ.Preset = "user:" + id
	n.Bypass = false
}
