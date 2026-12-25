// Package skinfile reads skins from the TOML files in the user's skins
// directory. A file names its colours; everything else a view needs — the
// roles, hover and press layers, focus ring, inverse colours — is derived
// here and by skin.Tokens.Resolve, with legibility floors on the colours that
// carry text.
package skinfile

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/pelletier/go-toml/v2"

	"milkfrog-music/internal/skin"
)

// Ext is the suffix of a skin file. A skin's id is the rest of its name.
const Ext = ".toml"

// minOpacity is the faintest a surface may be drawn: below it the window is
// no longer readable whatever colour sits on it.
const minOpacity = 0.2

// File is one skin file as written: a [light] table and a [dark] table of
// the same keys, one per appearance. Both are required.
//
//	[light]
//	background = "#f5f2e8"
//	foreground = "#2e3036"
//	accent = "#4c7a5c"
//	[dark]
//	background = "#1f2229"
//	foreground = "#e6e1d3"
//	accent = "#9cc7a6"
//
// Mode and Colors are kept only so a file written in the older single-palette
// form gets told what to change instead of an unknown-key error.
type File struct {
	Name   string   `toml:"name"`
	Hint   string   `toml:"hint"`
	Mode   string   `toml:"mode"`
	Colors *Palette `toml:"colors"`
	Light  *Palette `toml:"light"`
	Dark   *Palette `toml:"dark"`
	Window Window   `toml:"window"`
}

// Palette is the core colours a skin names. Only background, foreground and
// accent are required.
type Palette struct {
	Background string `toml:"background"`
	Sidebar    string `toml:"sidebar"`
	Sheet      string `toml:"sheet"`
	Foreground string `toml:"foreground"`
	Muted      string `toml:"muted"`
	Accent     string `toml:"accent"`
	OnAccent   string `toml:"on-accent"`
	Danger     string `toml:"danger"`
	Warning    string `toml:"warning"`
	Success    string `toml:"success"`
}

// Window is how much the window lets through and how it blurs what is
// behind it. Both opacities run from 0.2 to 1 and default to 1, opaque. Blur
// is a bool (true = the platform's own material) or one of the material
// names window, sidebar, under-window, glass, acrylic, mica, auto or none.
type Window struct {
	BackgroundOpacity *float64 `toml:"background-opacity"`
	SidebarOpacity    *float64 `toml:"sidebar-opacity"`
	Blur              any      `toml:"blur"`
}

// blurMaterial normalises the blur key into a skin.WindowBlur value: an
// empty string for none, "auto", or a material name MyGo knows.
func (w Window) blurMaterial() (string, error) {
	switch v := w.Blur.(type) {
	case nil:
		return "", nil
	case bool:
		if v {
			return skin.WindowBlurAuto, nil
		}
		return "", nil
	case string:
		m := strings.ToLower(strings.TrimSpace(v))
		switch m {
		case "", "none":
			return "", nil
		case skin.WindowBlurAuto, "window", "sidebar", "under-window", "glass", "acrylic", "mica":
			return m, nil
		}
		return "", fmt.Errorf("blur 是 %q：可写 true / false，或 window、sidebar、under-window、glass、acrylic、mica、auto、none", v)
	default:
		return "", fmt.Errorf("blur 是 %v：应为 true / false，或 window、sidebar、under-window、glass、acrylic、mica、auto、none 之一", w.Blur)
	}
}

// LoadDir reads every *.toml file in dir, sorted by name. A file that cannot
// be read or fails validation is reported in problems and does not stop the
// others. A missing directory is not a problem: it only means no external
// skin exists yet.
func LoadDir(dir string) (skins []skin.Skin, problems []error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, []error{err}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || !strings.EqualFold(filepath.Ext(name), Ext) {
			continue
		}
		path := filepath.Join(dir, name)
		info, err := os.Stat(path) // follows a symlink to the real file
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if info.IsDir() {
			continue
		}
		s, err := LoadFile(path)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		skins = append(skins, s)
	}
	return skins, problems
}

// LoadDirs reads every *.toml file in each directory, in the order the
// directories are given and sorted by name within each one. The first
// directory offering an id wins; the same id from a later directory is
// skipped and reported. Directories that repeat, or are empty, are ignored.
func LoadDirs(dirs []string) (skins []skin.Skin, problems []error) {
	seenDirs := map[string]bool{}
	seenIDs := map[string]string{}
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		dir = filepath.Clean(dir)
		if seenDirs[dir] {
			continue
		}
		seenDirs[dir] = true
		list, errs := LoadDir(dir)
		for _, err := range errs {
			problems = append(problems, fmt.Errorf("%s: %w", dir, err))
		}
		for _, s := range list {
			if first, taken := seenIDs[s.ID]; taken {
				problems = append(problems, fmt.Errorf("%s: 皮肤 id %q 已被 %s 提供，已忽略", filepath.Join(dir, s.ID+Ext), s.ID, first))
				continue
			}
			seenIDs[s.ID] = filepath.Join(dir, s.ID+Ext)
			skins = append(skins, s)
		}
	}
	return skins, problems
}

// LoadFile reads one skin from path. Its id is the file name without the
// extension.
func LoadFile(path string) (skin.Skin, error) {
	name := filepath.Base(path)
	id := strings.TrimSuffix(name, filepath.Ext(name))
	if id == "" {
		return skin.Skin{}, fmt.Errorf("%s: 文件名不能作为皮肤 id", name)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return skin.Skin{}, fmt.Errorf("%s: %w", name, err)
	}
	s, err := Parse(id, data)
	if err != nil {
		return skin.Skin{}, fmt.Errorf("%s: %w", name, err)
	}
	return s, nil
}

// Parse reads skin data without touching the disk. The caller names the skin
// with id, the file name without its extension.
func Parse(id string, data []byte) (skin.Skin, error) {
	f, err := decode(data)
	if err != nil {
		return skin.Skin{}, err
	}
	s, err := Build(id, f)
	if err != nil {
		return skin.Skin{}, err
	}
	return s, nil
}

// Name returns the display name written in skin data. An app that receives
// skin code without a file name uses it to choose an id before Parse.
func Name(data []byte) (string, error) {
	f, err := decode(data)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(f.Name), nil
}

func decode(data []byte) (File, error) {
	var f File
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return File{}, errors.New(tomlMessage(err))
	}
	return f, nil
}

// tomlMessage words the decoder's errors in the file's own keys: a key the
// schema does not know is named, and a syntax error says on which line.
func tomlMessage(err error) string {
	var strict *toml.StrictMissingError
	if errors.As(err, &strict) {
		var keys []string
		for i := range strict.Errors {
			if k := strict.Errors[i].Key(); len(k) > 0 {
				keys = append(keys, strings.Join(k, "."))
			}
		}
		if len(keys) > 0 {
			return "不认识的键：" + strings.Join(keys, "、")
		}
	}
	var de *toml.DecodeError
	if errors.As(err, &de) {
		msg := strings.TrimPrefix(de.Error(), "toml: ")
		if k := de.Key(); len(k) > 0 {
			msg = strings.Join(k, ".") + "：" + msg
		}
		if row, _ := de.Position(); row > 0 {
			msg = fmt.Sprintf("第 %d 行：%s", row, msg)
		}
		return msg
	}
	return err.Error()
}

// Build turns one file into a skin. The returned error says what the file
// got wrong in terms of the keys it wrote.
func Build(id string, f File) (skin.Skin, error) {
	if skin.IsBuiltin(id) {
		return skin.Skin{}, fmt.Errorf("皮肤 id %q 与内置皮肤重名，请给文件换个名字", id)
	}
	bgOpacity, sidebarOpacity, err := f.Window.opacities()
	if err != nil {
		return skin.Skin{}, err
	}
	blur, err := f.Window.blurMaterial()
	if err != nil {
		return skin.Skin{}, err
	}

	var light, dark skin.Tokens
	switch {
	case f.Colors != nil:
		// A single palette keeps the appearance it was written for, wherever
		// the system appearance happens to be when it is shown.
		if f.Light != nil || f.Dark != nil {
			return skin.Skin{}, errors.New("不能同时写 [colors] 和 [light]/[dark]：单套色板用 [colors] 加 mode，双套色板去掉 [colors] 和 mode")
		}
		var isDark bool
		switch strings.ToLower(strings.TrimSpace(f.Mode)) {
		case "light":
			isDark = false
		case "dark":
			isDark = true
		case "":
			return skin.Skin{}, errors.New("[colors] 单套色板要写 mode = \"light\" 或 \"dark\"，说明这套颜色是浅色还是深色")
		default:
			return skin.Skin{}, fmt.Errorf("mode = %q 不认识：只能是 \"light\" 或 \"dark\"", f.Mode)
		}
		tok, err := buildTokens(*f.Colors, isDark)
		if err != nil {
			return skin.Skin{}, prefixed("colors", err)
		}
		light, dark = tok, tok
	case f.Light != nil || f.Dark != nil:
		if strings.TrimSpace(f.Mode) != "" {
			return skin.Skin{}, errors.New("两套色由系统外观选择，不要再写 mode")
		}
		if f.Light == nil {
			return skin.Skin{}, errors.New("缺少 [light] 色板：写双套色板时必须同时写 [light] 和 [dark]；只写一套可以用 [colors] 加 mode")
		}
		if f.Dark == nil {
			return skin.Skin{}, errors.New("缺少 [dark] 色板：写双套色板时必须同时写 [light] 和 [dark]；只写一套可以用 [colors] 加 mode")
		}
		light, err = buildTokens(*f.Light, false)
		if err != nil {
			return skin.Skin{}, prefixed("light", err)
		}
		dark, err = buildTokens(*f.Dark, true)
		if err != nil {
			return skin.Skin{}, prefixed("dark", err)
		}
	default:
		return skin.Skin{}, errors.New("缺少色板：写 [light] 和 [dark] 两套色板，或者写 [colors] 加 mode 一套色板")
	}
	light = light.WithOpacity(float32(bgOpacity), float32(sidebarOpacity))
	dark = dark.WithOpacity(float32(bgOpacity), float32(sidebarOpacity))

	name := strings.TrimSpace(f.Name)
	if name == "" {
		name = id
	}
	hint := strings.TrimSpace(f.Hint)
	if hint == "" {
		hint = "来自 " + id + Ext
	}
	return skin.Skin{
		ID:         id,
		Name:       name,
		Hint:       hint,
		WindowBlur: blur,
		Light:      light,
		Dark:       dark,
	}, nil
}

func prefixed(where string, err error) error {
	return fmt.Errorf("[%s] %w", where, err)
}

func (w Window) opacities() (bg, sidebar float64, err error) {
	bg, sidebar = 1, 1
	if w.BackgroundOpacity != nil {
		bg = *w.BackgroundOpacity
		if bg < minOpacity || bg > 1 {
			return 0, 0, fmt.Errorf("background-opacity 是 %v：要在 0.2 到 1 之间", bg)
		}
	}
	if w.SidebarOpacity != nil {
		sidebar = *w.SidebarOpacity
		if sidebar < minOpacity || sidebar > 1 {
			return 0, 0, fmt.Errorf("sidebar-opacity 是 %v：要在 0.2 到 1 之间", sidebar)
		}
	} else {
		sidebar = bg
	}
	return bg, sidebar, nil
}

// The floors the contract tests hold every skin to, with a little room so
// rounding to 8-bit channels cannot land just under one.
const (
	textFloor   = 4.6
	mutedFloor  = 3.1
	focusFloor  = 3.1
	accentFloor = 3.5
	markFloor   = 3.1
)

// buildTokens turns the colours a file names into a complete palette. The
// colours that carry text are pushed toward black or white when the file's
// own choice would be hard to read on its surfaces.
func buildTokens(p Palette, dark bool) (skin.Tokens, error) {
	bg, err := parseColor("background", p.Background, true)
	if err != nil {
		return skin.Tokens{}, err
	}
	text, err := parseColor("foreground", p.Foreground, true)
	if err != nil {
		return skin.Tokens{}, err
	}
	accent, err := parseColor("accent", p.Accent, true)
	if err != nil {
		return skin.Tokens{}, err
	}
	sidebar, err := parseColor("sidebar", p.Sidebar, false)
	if err != nil {
		return skin.Tokens{}, err
	}
	if sidebar == ui.Transparent {
		sidebar = bg
	}
	sheet, err := parseColor("sheet", p.Sheet, false)
	if err != nil {
		return skin.Tokens{}, err
	}
	if sheet == ui.Transparent {
		sheet = sidebar
	}
	muted, err := parseColor("muted", p.Muted, false)
	if err != nil {
		return skin.Tokens{}, err
	}
	onAccent, err := parseColor("on-accent", p.OnAccent, false)
	if err != nil {
		return skin.Tokens{}, err
	}
	danger, err := parseColor("danger", p.Danger, false)
	if err != nil {
		return skin.Tokens{}, err
	}
	warning, err := parseColor("warning", p.Warning, false)
	if err != nil {
		return skin.Tokens{}, err
	}
	success, err := parseColor("success", p.Success, false)
	if err != nil {
		return skin.Tokens{}, err
	}

	surfaces := []ui.Color{bg, sidebar, sheet}
	toward := ui.RGB(0, 0, 0)
	if dark {
		toward = ui.RGB(255, 255, 255)
	}

	text = ensureContrast(text, toward, textFloor, surfaces...)
	if muted == ui.Transparent {
		muted = text.Mix(bg, 0.38)
	}
	muted = ensureContrast(muted, toward, mutedFloor, surfaces...)

	onAccent = pickOnAccent(onAccent, accent)
	selected := ensureContrast(accent, text, accentFloor, surfaces...)
	focus := ensureContrast(accent, text, focusFloor, surfaces...)

	if danger == ui.Transparent {
		danger = defaultDanger(dark)
	}
	if warning == ui.Transparent {
		warning = defaultWarning(dark)
	}
	if success == ui.Transparent {
		success = defaultSuccess(dark)
	}
	danger = ensureContrast(danger, toward, markFloor, surfaces...)
	warning = ensureContrast(warning, toward, markFloor, surfaces...)
	success = ensureContrast(success, toward, markFloor, surfaces...)

	inverse := text
	inverseText := bg
	scrim := ui.RGBA(0, 0, 0, 0.36)
	if dark {
		scrim = ui.RGBA(0, 0, 0, 0.6)
	}

	tok := skin.Tokens{
		Dark:            dark,
		BG:              bg,
		Sidebar:         sidebar,
		Sheet:           sheet,
		Text:            text,
		Muted:           muted,
		Accent:          accent,
		OnAccent:        onAccent,
		Selected:        selected,
		Focus:           focus,
		Danger:          danger,
		Warning:         warning,
		Success:         success,
		Inverse:         inverse,
		InverseText:     inverseText,
		Scrim:           scrim,
		Radius:          6,
		Spacing:         4,
		FocusRingWidth:  2,
		FocusRingOffset: 1,
		ScrollbarWidth:  6,
		HoverAlpha:      0.04,
		PressAlpha:      0.08,
	}
	if dark {
		tok.HoverAlpha = 0.06
		tok.PressAlpha = 0.10
	}
	return tok.Resolve(), nil
}

// parseColor reads one colour value. A required colour is reported when
// missing; an optional one left empty is ui.Transparent. Alpha in a colour
// is refused: the window's opacity keys are the one place transparency is
// decided, so a text or control colour cannot arrive half see-through.
func parseColor(key, value string, required bool) (ui.Color, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		if required {
			return ui.Transparent, fmt.Errorf("缺少 %s：三个必需色是 background、foreground、accent", key)
		}
		return ui.Transparent, nil
	}
	c, err := hex(value)
	if err != nil {
		return ui.Transparent, fmt.Errorf("%s = %q 不是合法颜色，要 #rrggbb", key, value)
	}
	if c.A != 255 {
		return ui.Transparent, fmt.Errorf("%s = %q 带了透明度：颜色请写 #rrggbb，透明度用 [window] 的 background-opacity / sidebar-opacity", key, value)
	}
	return c, nil
}

func hex(s string) (c ui.Color, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("invalid colour")
		}
	}()
	c = ui.Hex(s)
	return c, nil
}

func defaultDanger(dark bool) ui.Color {
	if dark {
		return ui.Hex("#ef4444")
	}
	return ui.Hex("#dc2626")
}

func defaultWarning(dark bool) ui.Color {
	if dark {
		return ui.Hex("#f59e0b")
	}
	return ui.Hex("#d97706")
}

func defaultSuccess(dark bool) ui.Color {
	if dark {
		return ui.Hex("#22c55e")
	}
	return ui.Hex("#16a34a")
}

// pickOnAccent keeps the colour the file chose for text on the accent, and
// otherwise takes whichever of white and black reads better there. Either
// way it is pushed until it clears the floor on the accent.
func pickOnAccent(given, accent ui.Color) ui.Color {
	white, black := ui.RGB(255, 255, 255), ui.RGB(0, 0, 0)
	best, toward := white, white
	if contrast(black, accent) > contrast(white, accent) {
		best, toward = black, black
	}
	if given == ui.Transparent {
		given = best
	}
	return ensureContrast(given, toward, mutedFloor, accent)
}

// ensureContrast returns fg when it already stands off every surface in bgs
// by min. Otherwise it mixes fg toward the preferred extreme, step by step,
// stopping at the first colour that clears the floor. When only the opposite
// extreme can clear it (a sidebar much darker than the page, say), that is
// tried too; failing both, the extreme that reads best across the surfaces
// wins.
func ensureContrast(fg, toward ui.Color, min float64, bgs ...ui.Color) ui.Color {
	meets := func(c ui.Color) bool {
		for _, bg := range bgs {
			if contrast(c, bg) < min {
				return false
			}
		}
		return true
	}
	if meets(fg) {
		return fg
	}
	white, black := ui.RGB(255, 255, 255), ui.RGB(0, 0, 0)
	other := black
	if toward == black {
		other = white
	}
	for _, extreme := range []ui.Color{toward, other} {
		for i := 1; i <= 20; i++ {
			c := fg.Mix(extreme, float32(i)/20)
			if meets(c) {
				return c
			}
		}
	}
	// Neither path clears every surface. Pick the extreme with the better
	// worst-case contrast so the result is at least readable somewhere.
	worst := func(c ui.Color) float64 {
		lo := contrast(c, bgs[0])
		for _, bg := range bgs[1:] {
			if r := contrast(c, bg); r < lo {
				lo = r
			}
		}
		return lo
	}
	if worst(white) >= worst(black) {
		return white
	}
	return black
}

func contrast(a, b ui.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c ui.Color) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow(s, 2.4)
	}
	const (
		r = 0.2126
		g = 0.7152
		b = 0.0722
	)
	return r*lin(c.R) + g*lin(c.G) + b*lin(c.B)
}
