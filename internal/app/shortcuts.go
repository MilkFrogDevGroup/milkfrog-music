package app

import (
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// shortcutSetting is one global shortcut: which action it runs, the keys
// bound to it, and whether the listener turned it on. A listener who never
// turned one on has no system keys taken.
type shortcutSetting struct {
	Action  string `json:"action"`
	Keys    string `json:"keys"`
	Enabled bool   `json:"enabled"`
}

// shortcutAction is one action a global shortcut can run.
type shortcutAction struct {
	ID    string
	Label string
	Desc  string
	// Keys is the accelerator offered until the listener records another.
	Keys string
	Run  func(*app)
}

var shortcutActions = []shortcutAction{
	{ID: "play-pause", Label: "播放 / 暂停", Desc: "在后台播放或暂停当前歌曲。", Keys: "CmdOrCtrl+Alt+Space", Run: func(a *app) { a.pl.TogglePlay() }},
	{ID: "prev", Label: "上一首", Desc: "切到队列里的上一首。", Keys: "CmdOrCtrl+Alt+Left", Run: func(a *app) { a.pl.Prev() }},
	{ID: "next", Label: "下一首", Desc: "切到队列里的下一首。", Keys: "CmdOrCtrl+Alt+Right", Run: func(a *app) { a.pl.Next() }},
	{ID: "like", Label: "喜欢当前歌曲", Desc: "喜欢或取消喜欢正在播放的歌曲。", Keys: "CmdOrCtrl+Alt+L", Run: func(a *app) { a.likeCurrent() }},
	{ID: "mute", Label: "静音", Desc: "静音或恢复原来的音量。", Keys: "CmdOrCtrl+Alt+M", Run: func(a *app) { a.shortcutToggleMute() }},
	{ID: "volume-up", Label: "音量加", Desc: "把音量调大一点。", Keys: "CmdOrCtrl+Alt+Up", Run: func(a *app) { a.shortcutVolumeUp() }},
	{ID: "volume-down", Label: "音量减", Desc: "把音量调小一点。", Keys: "CmdOrCtrl+Alt+Down", Run: func(a *app) { a.shortcutVolumeDown() }},
}

func defaultShortcuts() []shortcutSetting {
	out := make([]shortcutSetting, 0, len(shortcutActions))
	for _, act := range shortcutActions {
		out = append(out, shortcutSetting{Action: act.ID, Keys: act.Keys})
	}
	return out
}

func shortcutActionByID(id string) (shortcutAction, bool) {
	for _, act := range shortcutActions {
		if act.ID == id {
			return act, true
		}
	}
	return shortcutAction{}, false
}

// normalizeShortcuts keeps the known actions once, fills in the ones missing
// from the file with their disabled defaults, and keeps the list in a stable
// order.
func normalizeShortcuts(in []shortcutSetting) []shortcutSetting {
	byID := map[string]shortcutSetting{}
	for _, x := range in {
		if _, ok := shortcutActionByID(x.Action); ok {
			if _, dup := byID[x.Action]; !dup {
				byID[x.Action] = x
			}
		}
	}
	out := make([]shortcutSetting, 0, len(shortcutActions))
	for _, act := range shortcutActions {
		item, ok := byID[act.ID]
		if !ok {
			item = shortcutSetting{Action: act.ID, Keys: act.Keys}
		}
		item.Keys = strings.TrimSpace(item.Keys)
		if item.Keys == "" {
			item.Keys = act.Keys
		}
		out = append(out, item)
	}
	return out
}

// Replaceable in headless tests, where no app is running to take a system
// key: the app must not register one without the platform.
var (
	registerGlobalShortcut   = func(acc string, opts mygo.GlobalShortcutOptions, fn func()) error { return mygo.GlobalShortcut.RegisterWith(acc, opts, fn) }
	unregisterGlobalShortcut = func(acc string) { mygo.GlobalShortcut.Unregister(acc) }
)

// shortcutItem is the stored setting for action, or nil when unknown.
func (a *app) shortcutItem(action string) *shortcutSetting {
	for i := range a.settings.Shortcuts {
		if a.settings.Shortcuts[i].Action == action {
			return &a.settings.Shortcuts[i]
		}
	}
	return nil
}

// applyShortcuts brings the system registrations in line with the
// settings: what was on and changed goes back first, then every enabled
// action is registered again, with a reason kept for each one that could
// not be.
func (a *app) applyShortcuts() {
	if phone {
		return
	}
	a.clearShortcuts()
	a.shortcutErrs = map[string]string{}
	seen := map[string]string{}
	for _, item := range a.settings.Shortcuts {
		act, ok := shortcutActionByID(item.Action)
		if !ok || !item.Enabled {
			continue
		}
		chord, ok := parseShortcut(item.Keys)
		if !ok {
			a.shortcutErrs[item.Action] = "按键无效，请重新录制"
			continue
		}
		acc := chord.accelerator()
		if other, dup := seen[acc]; dup {
			if o, ok := shortcutActionByID(other); ok {
				a.shortcutErrs[item.Action] = "与「" + o.Label + "」的快捷键冲突"
			} else {
				a.shortcutErrs[item.Action] = "与其他快捷键重复"
			}
			continue
		}
		seen[acc] = item.Action
		action := item.Action
		err := registerGlobalShortcut(acc, mygo.GlobalShortcutOptions{
			Description: act.Label,
			OnKeys:      func(keys string) { a.shortcutKeysBound(action, keys) },
		}, func() { a.runShortcut(action) })
		if err != nil {
			a.shortcutErrs[action] = shortcutRegisterError(err)
			continue
		}
		a.shortcutRegs[action] = acc
	}
	a.invalidateSettings()
}

// clearShortcuts releases every system shortcut this app holds.
func (a *app) clearShortcuts() {
	for _, acc := range a.shortcutRegs {
		unregisterGlobalShortcut(acc)
	}
	a.shortcutRegs = map[string]string{}
}

func shortcutRegisterError(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "already registered") {
		return "快捷键已被占用，换一个组合键试试"
	}
	return "注册失败：" + msg
}

// shortcutKeysBound hears what a desktop (Wayland) bound to a shortcut:
// empty when the listener declined it, other keys when they picked others.
func (a *app) shortcutKeysBound(action, keys string) {
	if a.shortcutErrs == nil {
		a.shortcutErrs = map[string]string{}
	}
	if keys == "" {
		a.shortcutErrs[action] = "桌面没有绑定这个快捷键，请在系统设置里允许"
	} else {
		delete(a.shortcutErrs, action)
	}
	a.invalidateSettings()
}

func (a *app) runShortcut(action string) {
	act, ok := shortcutActionByID(action)
	if !ok {
		return
	}
	act.Run(a)
}

// setShortcutEnabled turns one action's global shortcut on or off and
// re-registers what changed.
func (a *app) setShortcutEnabled(action string, on bool) {
	item := a.shortcutItem(action)
	if item == nil {
		return
	}
	item.Enabled = on
	a.settings.save()
	a.applyShortcuts()
}

// resetShortcut puts one action back on its default keys.
func (a *app) resetShortcut(action string) {
	act, ok := shortcutActionByID(action)
	if !ok {
		return
	}
	item := a.shortcutItem(action)
	if item == nil {
		return
	}
	item.Keys = act.Keys
	a.settings.save()
	a.applyShortcuts()
}

// setShortcutKeys saves the chord recorded for one action and registers it
// when the action is on. It reports why it could not be registered, empty
// when it could or when the action is off.
func (a *app) setShortcutKeys(action, keys string) string {
	item := a.shortcutItem(action)
	if item == nil {
		return "未知的快捷键"
	}
	chord, ok := parseShortcut(keys)
	if !ok {
		return "这个按键组合不能用，换一个试试"
	}
	acc := chord.accelerator()
	for _, other := range a.settings.Shortcuts {
		if other.Action == action || !other.Enabled {
			continue
		}
		ochord, ok := parseShortcut(other.Keys)
		if !ok || ochord.accelerator() != acc {
			continue
		}
		label := other.Action
		if o, ok := shortcutActionByID(other.Action); ok {
			label = o.Label
		}
		return "这个快捷键已经用在「" + label + "」上了，换一个吧"
	}
	item.Keys = acc
	a.settings.save()
	a.applyShortcuts()
	return a.shortcutErrs[action]
}

// shortcutToggleMute silences the player or brings back the volume it had.
func (a *app) shortcutToggleMute() {
	if a.volume > 0 {
		a.mutedFrom, a.volume = a.volume, 0
	} else {
		a.volume = max(a.mutedFrom, 0.5)
	}
	a.pl.SetVolume(a.volume)
}

func (a *app) shortcutVolumeUp() {
	if a.volume == 0 {
		a.volume = max(a.mutedFrom, 0.05)
	} else {
		a.volume = min(1, a.volume+0.05)
	}
	a.pl.SetVolume(a.volume)
}

func (a *app) shortcutVolumeDown() {
	if a.volume > 0 {
		a.mutedFrom = max(a.mutedFrom, a.volume)
		a.volume = max(0, a.volume-0.05)
		a.pl.SetVolume(a.volume)
	}
}

// shortcutRecorder is the dialog asking for the keys of one action.
type shortcutRecorder struct {
	open    bool
	action  string
	message string
}

func (a *app) openShortcutRecorder(action string) {
	if _, ok := shortcutActionByID(action); !ok {
		return
	}
	a.shortcutRec = &shortcutRecorder{open: true, action: action}
	a.invalidateSettings()
}

// shortcutDialog draws the box asking for keys and hears what the listener
// presses while it is open.
func (a *app) shortcutDialog(c *ui.Context) {
	d := a.shortcutRec
	if d == nil {
		return
	}
	if !d.open {
		a.shortcutRec = nil
		return
	}
	act, _ := shortcutActionByID(d.action)
	p := a.palette(c)
	w, _ := c.Size()
	a.styleOf().Dialog(a.env(c), skin.Dialog{
		Key: "shortcut-record", Open: &d.open, Label: "录制快捷键", Width: min(380, w-36), Radius: 20, Gap: 12,
		Padding: skin.Edges{Top: 22, Right: 22, Bottom: 18, Left: 22},
		Content: func(c *ui.Context) {
			ui.Text(c, "录制快捷键").FontSize(18).FontWeight(700)
			ui.Text(c, act.Label+": 按下新的组合键").FontSize(13).TextColor(p.Muted)
			box := ui.Box(c.Key("shortcut-capture")).FillWidth().Height(64).Radius(12).
				Background(p.Hover).Border(1, p.Hairline).AlignItems(ui.Center).Justify(ui.Center).
				Focusable().FocusRing(false).AutoFocus().
				HandleInput(func(ev ui.InputEvent) bool { return a.shortcutKeyEvent(d, ev) })
			box.Children(func() {
				ui.Text(c, "按下快捷键…").FontSize(15).FontWeight(600)
			})
			if d.message != "" {
				ui.Text(c, d.message).FontSize(12.5).TextColor(p.Muted)
			}
			ui.Text(c, "至少带 Ctrl、Alt 或 ⌘ 之一，Escape 取消。").FontSize(12).TextColor(p.Faint)
			ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
				if pillButton(c.Key("shortcut-cancel"), nil, "取消", p.Hover.Over(p.BG), p.Text).Clicked() {
					d.open = false
					a.shortcutRec = nil
					a.invalidateSettings()
				}
			})
		},
	})
}

// shortcutKeyEvent takes a key press while recording: a chord with a
// modifier (or a function key alone) becomes the action's keys, Escape
// leaves the dialog, and a bare key is refused with a hint.
func (a *app) shortcutKeyEvent(d *shortcutRecorder, ev ui.InputEvent) bool {
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	if ev.Repeat {
		return true
	}
	if ev.Key == ui.KeyEscape || ev.Key == ui.KeyUnknown {
		return false
	}
	name := shortcutKeyName(ev.Key)
	if name == "" {
		d.message = "这个按键还不支持，换一个试试"
		a.invalidateSettings()
		return true
	}
	chord := shortcutChordFromUI(ev.Mods, name)
	if !chord.hasStrongModifier() && !chord.isFunctionKey() {
		d.message = "快捷键至少要带 Ctrl、Alt 或 ⌘ 之一"
		a.invalidateSettings()
		return true
	}
	if msg := a.setShortcutKeys(d.action, chord.accelerator()); msg != "" {
		d.message = msg
		a.invalidateSettings()
		return true
	}
	d.open = false
	a.shortcutRec = nil
	a.invalidateSettings()
	return true
}

// shortcutChord is a parsed accelerator: its modifiers and its key as the
// accelerator grammar spells them.
type shortcutChord struct {
	super, ctrl, alt, shift bool
	key                     string
}

func (c shortcutChord) hasStrongModifier() bool { return c.super || c.ctrl || c.alt }

func (c shortcutChord) isFunctionKey() bool {
	if len(c.key) < 2 || c.key[0] != 'F' {
		return false
	}
	n, err := strconv.Atoi(c.key[1:])
	return err == nil && n >= 1 && n <= 24
}

// accelerator is the canonical spelling the system registry expects: Super,
// Ctrl, Alt and Shift in that order, then the key.
func (c shortcutChord) accelerator() string {
	parts := make([]string, 0, 5)
	if c.super {
		parts = append(parts, "Super")
	}
	if c.ctrl {
		parts = append(parts, "Ctrl")
	}
	if c.alt {
		parts = append(parts, "Alt")
	}
	if c.shift {
		parts = append(parts, "Shift")
	}
	key := c.key
	if len([]rune(key)) == 1 {
		key = strings.ToUpper(key)
	}
	parts = append(parts, key)
	return strings.Join(parts, "+")
}

// display is how the shortcut reads in the settings: the platform's symbols
// on macOS, and the accelerator elsewhere.
func (c shortcutChord) display() string {
	key := c.key
	switch key {
	case "Left":
		key = "←"
	case "Right":
		key = "→"
	case "Up":
		key = "↑"
	case "Down":
		key = "↓"
	default:
		if len([]rune(key)) == 1 {
			key = strings.ToUpper(key)
		}
	}
	if runtime.GOOS == "darwin" {
		var b strings.Builder
		if c.ctrl {
			b.WriteString("⌃")
		}
		if c.alt {
			b.WriteString("⌥")
		}
		if c.shift {
			b.WriteString("⇧")
		}
		if c.super {
			b.WriteString("⌘")
		}
		b.WriteString(key)
		return b.String()
	}
	parts := make([]string, 0, 5)
	if c.super {
		parts = append(parts, "Super")
	}
	if c.ctrl {
		parts = append(parts, "Ctrl")
	}
	if c.alt {
		parts = append(parts, "Alt")
	}
	if c.shift {
		parts = append(parts, "Shift")
	}
	parts = append(parts, key)
	return strings.Join(parts, "+")
}

func shortcutDisplay(keys string) string {
	if chord, ok := parseShortcut(keys); ok {
		return chord.display()
	}
	return keys
}

var shortcutNamedKeys = map[string]string{
	"plus":               "+",
	"space":              "Space",
	"tab":                "Tab",
	"capslock":           "CapsLock",
	"numlock":            "NumLock",
	"scrolllock":         "ScrollLock",
	"backspace":          "Backspace",
	"delete":             "Delete",
	"del":                "Delete",
	"insert":             "Insert",
	"ins":                "Insert",
	"return":             "Enter",
	"enter":              "Enter",
	"up":                 "Up",
	"down":               "Down",
	"left":               "Left",
	"right":              "Right",
	"home":               "Home",
	"end":                "End",
	"pageup":             "PageUp",
	"pagedown":           "PageDown",
	"escape":             "Escape",
	"esc":                "Escape",
	"volumeup":           "VolumeUp",
	"volumedown":         "VolumeDown",
	"volumemute":         "VolumeMute",
	"medianexttrack":     "MediaNextTrack",
	"mediaprevioustrack": "MediaPreviousTrack",
	"mediastop":          "MediaStop",
	"mediaplaypause":     "MediaPlayPause",
	"printscreen":        "PrintScreen",
	"numdec":             "NumDec",
	"numadd":             "NumAdd",
	"numsub":             "NumSub",
	"nummult":            "NumMult",
	"numdiv":             "NumDiv",
}

// parseShortcut reads an accelerator the way the system registry does,
// resolving CmdOrCtrl for this platform, so two spellings of the same chord
// compare equal.
func parseShortcut(s string) (shortcutChord, bool) {
	var c shortcutChord
	s = strings.TrimSpace(s)
	if s == "" {
		return c, false
	}
	var parts []string
	if strings.HasSuffix(s, "++") {
		parts = append(strings.Split(s[:len(s)-2], "+"), "+")
	} else if s == "+" {
		parts = []string{"+"}
	} else {
		parts = strings.Split(s, "+")
	}
	for i, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" {
			return c, false
		}
		last := i == len(parts)-1
		if m, ok := shortcutModifier(p); ok && !last {
			switch m {
			case "Super":
				c.super = true
			case "Ctrl":
				c.ctrl = true
			case "Alt":
				c.alt = true
			case "Shift":
				c.shift = true
			}
			continue
		}
		if !last {
			return c, false
		}
		key, ok := parseShortcutKey(p)
		if !ok {
			return c, false
		}
		c.key = key
	}
	return c, c.key != ""
}

func shortcutModifier(p string) (string, bool) {
	switch strings.ToLower(p) {
	case "command", "cmd", "super", "meta", "win":
		return "Super", true
	case "control", "ctrl":
		return "Ctrl", true
	case "commandorcontrol", "cmdorctrl":
		if runtime.GOOS == "darwin" {
			return "Super", true
		}
		return "Ctrl", true
	case "alt", "option", "altgr":
		return "Alt", true
	case "shift":
		return "Shift", true
	}
	return "", false
}

func parseShortcutKey(p string) (string, bool) {
	lower := strings.ToLower(p)
	if len([]rune(p)) == 1 {
		return lower, true
	}
	if k, ok := shortcutNamedKeys[lower]; ok {
		return k, true
	}
	if len(lower) >= 2 && lower[0] == 'f' {
		if _, err := strconv.Atoi(lower[1:]); err == nil {
			if n, err := strconv.Atoi(lower[1:]); err == nil && n >= 1 && n <= 24 && "f"+strconv.Itoa(n) == lower {
				return "F" + strconv.Itoa(n), true
			}
		}
	}
	if strings.HasPrefix(lower, "num") && len(lower) == 4 && lower[3] >= '0' && lower[3] <= '9' {
		return "Num" + lower[3:], true
	}
	return "", false
}

// shortcutChordFromUI turns the modifiers and key of a recording into an
// accelerator chord.
func shortcutChordFromUI(mods ui.Modifiers, key string) shortcutChord {
	c := shortcutChord{key: key}
	if mods&ui.Super != 0 {
		c.super = true
	}
	if mods&ui.Ctrl != 0 {
		c.ctrl = true
	}
	if mods&ui.Alt != 0 {
		c.alt = true
	}
	if mods&ui.Shift != 0 {
		c.shift = true
	}
	return c
}

// shortcutKeyName names a key as an accelerator spells it.
func shortcutKeyName(k ui.Key) string {
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return string(rune('a' + k - ui.KeyA))
	case k >= ui.Key0 && k <= ui.Key9:
		return string(rune('0' + k - ui.Key0))
	case k >= ui.KeyF1 && k <= ui.KeyF12:
		return "F" + strconv.Itoa(int(k-ui.KeyF1)+1)
	}
	switch k {
	case ui.KeyEnter:
		return "Enter"
	case ui.KeyEscape:
		return "Escape"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyTab:
		return "Tab"
	case ui.KeySpace:
		return "Space"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyInsert:
		return "Insert"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeyBackquote:
		return "`"
	}
	return ""
}

// shortcutErrorText names what went wrong for a row, or empty when nothing
// did.
func (a *app) shortcutErrorText(action string) string {
	return a.shortcutErrs[action]
}
