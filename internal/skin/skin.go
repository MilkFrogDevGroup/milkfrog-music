// Package skin owns how the app looks: the tokens of one look, and the skins
// that swap them. A skin is data a view reads; it never draws, fetches or
// plays.
package skin

import (
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Roles is a design language's semantic palette, following the Material
// naming: a primary whose container is a quieter fill, on-* colours that read
// on each fill, and surface / outline / inverse roles for the page itself.
// The legacy fields on Tokens are aliases the classic style reads; Resolve
// keeps the two in step, so a skin may fill either side.
type Roles struct {
	Primary              ui.Color
	OnPrimary            ui.Color
	PrimaryContainer     ui.Color
	OnPrimaryContainer   ui.Color
	Secondary            ui.Color
	OnSecondary          ui.Color
	SecondaryContainer   ui.Color
	OnSecondaryContainer ui.Color
	Tertiary             ui.Color
	OnTertiary           ui.Color
	TertiaryContainer    ui.Color
	OnTertiaryContainer  ui.Color
	Error                ui.Color
	OnError              ui.Color
	ErrorContainer       ui.Color
	OnErrorContainer     ui.Color
	Surface              ui.Color
	OnSurface            ui.Color
	SurfaceVariant       ui.Color
	OnSurfaceVariant     ui.Color
	Outline              ui.Color
	OutlineVariant       ui.Color
	InverseSurface       ui.Color
	InverseOnSurface     ui.Color
	Scrim                ui.Color
	SurfaceTint          ui.Color
}

// Tokens is one look, resolved: every colour the app asks for, with nothing
// derived at the call site.
type Tokens struct {
	Dark    bool
	BG      ui.Color // the content's background
	Sidebar ui.Color // under the sidebar where no material shows
	// Sheet is the surface a drawer rises on over a dark page: its own
	// surface, one step above the page it covers.
	Sheet ui.Color
	Text  ui.Color
	Muted ui.Color
	// Focus colors the ring around the focused control; a transparent Focus
	// takes Muted.
	Focus     ui.Color
	Faint     ui.Color
	Hairline  ui.Color
	Hover     ui.Color
	Press     ui.Color
	Accent    ui.Color
	OnAccent  ui.Color
	CardShade ui.Color
	// Selected is text on an accent-tinted row: the accent itself where that
	// reads, another colour where a fill would not.
	Selected ui.Color

	// Danger, Warning and Success are the semantic colours: a failed save, a
	// warning, a success. A view uses these rather than a colour of its own.
	Danger  ui.Color
	Warning ui.Color
	Success ui.Color
	// Inverse is the surface of a tooltip or toast, the theme turned over;
	// InverseText is text on it.
	Inverse     ui.Color
	InverseText ui.Color
	// Scrim dims what a modal or a sheet covers.
	Scrim ui.Color
	// Scrollbar colors scroll bar thumbs.
	Scrollbar ui.Color

	// HoverAlpha and PressAlpha are the strength of a state layer over a
	// surface: a hover or a press tints the surface by this much, where Hover
	// and Press are already resolved colours for a filled control.
	HoverAlpha float32
	PressAlpha float32

	// Radius rounds controls; Spacing is the unit of room inside and between
	// widgets; FocusRingWidth and FocusRingOffset size the focus ring; and
	// ScrollbarWidth is how wide a scroll bar is.
	Radius          float32
	Spacing         float32
	FocusRingWidth  float32
	FocusRingOffset float32
	ScrollbarWidth  float32

	// Roles are the design language's semantic colours. A skin may leave
	// them zero and fill the legacy fields above, or fill these and let
	// Resolve fill the legacy fields; either way views read one palette.
	Roles Roles
	// Elevation is how much of Roles.SurfaceTint a raised surface takes at
	// each Material level: 0 is the page, 5 the highest sheet. Resolve
	// supplies the Material defaults when every entry is zero.
	Elevation [6]float32
}

// Resolve fills the two palettes from each other and derives the colours a
// skin leaves out, so a view reads a complete palette whether the skin writes
// the legacy fields or the roles.
func (p Tokens) Resolve() Tokens {
	r := p.Roles

	// A role and its legacy alias are the same colour: a set role wins, and
	// otherwise the legacy field fills it.
	pair := func(role, legacy *ui.Color) {
		switch {
		case *role != ui.Transparent:
			*legacy = *role
		case *legacy != ui.Transparent:
			*role = *legacy
		}
	}
	pair(&r.Primary, &p.Accent)
	pair(&r.OnPrimary, &p.OnAccent)
	pair(&r.Surface, &p.BG)
	pair(&r.OnSurface, &p.Text)
	pair(&r.SurfaceVariant, &p.Sidebar)
	pair(&r.OnSurfaceVariant, &p.Muted)
	pair(&r.Outline, &p.Hairline)
	pair(&r.Error, &p.Danger)
	pair(&r.InverseSurface, &p.Inverse)
	pair(&r.InverseOnSurface, &p.InverseText)
	pair(&r.Scrim, &p.Scrim)

	// The remaining roles have no legacy field of their own; a skin that
	// writes the old palette still gets a usable full set.
	if p.Focus == ui.Transparent {
		p.Focus = p.Muted
	}
	if p.Selected == ui.Transparent {
		p.Selected = p.Accent
	}
	if r.Secondary == ui.Transparent {
		r.Secondary = p.Selected
	}
	if r.OnSecondary == ui.Transparent {
		r.OnSecondary = p.InverseText
	}
	if r.Tertiary == ui.Transparent {
		r.Tertiary = p.Success
	}
	if r.OnTertiary == ui.Transparent {
		r.OnTertiary = p.InverseText
	}
	if r.PrimaryContainer == ui.Transparent {
		r.PrimaryContainer = p.Accent.Mix(p.BG, .88)
	}
	if r.OnPrimaryContainer == ui.Transparent {
		r.OnPrimaryContainer = p.Text
	}
	if r.SecondaryContainer == ui.Transparent {
		r.SecondaryContainer = r.Secondary.Mix(p.BG, .88)
	}
	if r.OnSecondaryContainer == ui.Transparent {
		r.OnSecondaryContainer = p.Text
	}
	if r.TertiaryContainer == ui.Transparent {
		r.TertiaryContainer = r.Tertiary.Mix(p.BG, .88)
	}
	if r.OnTertiaryContainer == ui.Transparent {
		r.OnTertiaryContainer = p.Text
	}
	if r.OnError == ui.Transparent {
		r.OnError = p.InverseText
	}
	if r.ErrorContainer == ui.Transparent {
		r.ErrorContainer = r.Error.Mix(p.BG, .88)
	}
	if r.OnErrorContainer == ui.Transparent {
		r.OnErrorContainer = r.Error
	}
	if r.SurfaceTint == ui.Transparent {
		r.SurfaceTint = r.Primary
	}

	// Derived legacy colours keep a skin that writes only roles from drawing
	// invisible hovers and borders.
	if p.Faint == ui.Transparent {
		p.Faint = p.Muted.Alpha(.72)
	}
	if p.Hairline == ui.Transparent {
		p.Hairline = p.Muted.Alpha(.18)
	}
	if r.Outline == ui.Transparent {
		r.Outline = p.Hairline
	}
	if r.OutlineVariant == ui.Transparent {
		r.OutlineVariant = p.Hairline.Alpha(.6)
	}
	if p.Hover == ui.Transparent {
		p.Hover = p.Text.Alpha(.04)
	}
	if p.Press == ui.Transparent {
		p.Press = p.Text.Alpha(.08)
	}
	if p.Sheet == ui.Transparent {
		p.Sheet = p.Sidebar
		if p.Sheet == ui.Transparent {
			p.Sheet = p.BG
		}
	}
	if p.Scrollbar == ui.Transparent {
		p.Scrollbar = p.Muted.Alpha(.32)
	}
	if p.CardShade == ui.Transparent {
		if p.Dark {
			p.CardShade = ui.RGBA(0, 0, 0, .45)
		} else {
			p.CardShade = ui.RGBA(0, 0, 0, .16)
		}
	}
	if p.HoverAlpha == 0 {
		p.HoverAlpha = .04
	}
	if p.PressAlpha == 0 {
		p.PressAlpha = .08
	}
	if p.Elevation == ([6]float32{}) {
		// Material 3's surface tint rises with elevation.
		p.Elevation = [6]float32{0, .05, .08, .11, .12, .14}
	}
	p.Roles = r
	return p
}

// SurfaceAt is the page colour raised to a Material elevation level, tinted
// by Roles.SurfaceTint. It returns the page itself at level 0 or below.
func (p Tokens) SurfaceAt(level int) ui.Color {
	p = p.Resolve()
	if level < 0 {
		level = 0
	}
	if level >= len(p.Elevation) {
		level = len(p.Elevation) - 1
	}
	if p.Elevation[level] <= 0 || p.Roles.SurfaceTint == ui.Transparent {
		return p.BG
	}
	return p.BG.Mix(p.Roles.SurfaceTint, p.Elevation[level])
}

// Apply paints every colour of t from the tokens.
func (p Tokens) Apply(t *ui.Theme) {
	p = p.Resolve()
	t.Background, t.Surface, t.Text, t.TextMuted = p.BG, p.Sidebar, p.Text, p.Muted
	t.SurfaceHover, t.SurfacePressed, t.Border = p.Hover, p.Press, p.Hairline
	t.Accent, t.AccentText = p.Accent, p.OnAccent
	t.AccentHover, t.AccentPressed, t.InactiveAccent = p.Accent, p.Accent, p.Accent
	t.Focus, t.Selection = p.Focus, p.Accent.Alpha(.3)
	t.Danger, t.Warning, t.Success = p.Danger, p.Warning, p.Success
	t.Inverse, t.InverseText = p.Inverse, p.InverseText
	t.Scrollbar, t.ScrollbarWidth = p.Scrollbar, p.ScrollbarWidth
	t.Radius, t.Spacing = p.Radius, p.Spacing
	t.FocusRingWidth, t.FocusRingOffset = p.FocusRingWidth, p.FocusRingOffset
}

// Tint sets only the accent of t, the colour the app adds to the platform's
// own surfaces.
func (p Tokens) Tint(t *ui.Theme) {
	p = p.Resolve()
	t.Accent, t.AccentText = p.Accent, p.OnAccent
	t.AccentHover, t.AccentPressed, t.InactiveAccent = p.Accent, p.Accent, p.Accent
	t.Selection = p.Accent.Alpha(.3)
}

// Material is how much of what lies under a surface shows through, from an
// opaque fill to a blurred backdrop.
type Material int

const (
	// Solid paints an opaque surface.
	Solid Material = iota
	// Translucent lets the window's own material show through.
	Translucent
	// Blurred softens what lies under the surface.
	Blurred
)

// Capabilities is what a skin can use, and the order it falls back in. A
// platform that cannot draw the first choice takes the next.
type Capabilities struct {
	// Material is the skin's surface treatments, strongest first. Empty
	// takes whatever the platform offers.
	Material []Material
	// DynamicColor means the skin follows the desktop's accent when it has
	// one, and keeps its own when it has none.
	DynamicColor bool
	// Fonts are the families the skin would like, in order; the first the
	// platform has wins. Empty keeps the platform's own family.
	Fonts []string
}

// PlatformCapabilities is what this window offers a skin: the strongest
// material it can draw, the desktop's accent, and the font families it has.
type PlatformCapabilities struct {
	Material Material
	Accent   ui.Color
	Fonts    []string
}

// Abilities is what a skin uses on this platform after its fallbacks: one
// material, an accent where the desktop has one, and a font family where the
// skin asked for one the platform has.
type Abilities struct {
	Material Material
	Accent   ui.Color
	Font     string
}

// Native is the id of the skin the app is without another.
const Native = "native"

// A Skin is one look the settings page offers. A platform picks the skin it
// shows, and an id no skin registered reads as Native.
type Skin struct {
	ID   string
	Name string // the settings row
	Hint string // the line under the name
	// KeepsMaterial leaves the platform's own surfaces and translucency in
	// place, setting only the accent. A phone, which has no material to
	// keep, and a skin that paints its own surfaces still get every token.
	KeepsMaterial bool
	// Icon is the preview's picture; a nil Icon draws the accent's own mark.
	Icon *ui.SVG
	// Icons replaces the app's artwork for the icons the skin names. A nil
	// map, or an icon missing from it, keeps the app's own.
	Icons map[Icon]*ui.SVG
	// Artwork is the skin's own figure where a page has nothing to show, such
	// as a search with no results. A nil Artwork uses the app's own mark.
	Artwork *ui.Bitmap
	// Style is what the skin draws itself. Its nil parts are the classic
	// style's, so a skin overrides only the controls it changes.
	Style Style
	// Pages is how the skin composes whole pages. Its nil pages are the
	// classic ones.
	Pages Pages
	// Type is the skin's type scale. A zero Type keeps the classic views'
	// own type; its Family also becomes the theme's default font.
	Type TypeScale
	// Shape is the corners the skin draws its surfaces with. A zero Shape
	// keeps each part's own.
	Shape Shape
	// Motion is how the skin moves its parts. A zero Motion keeps the
	// classic animations.
	Motion Motion
	// Shell is the frame the pages sit in: the window's own measures and
	// colours. A zero field keeps the default's.
	Shell Shell
	// Capabilities is what the skin can use and the fallbacks it declares.
	Capabilities Capabilities
	// WindowBlur is the system material behind the window: empty for none,
	// WindowBlurAuto for the platform's own pick, or a MyGo vibrancy name
	// such as "sidebar", "window", "under-window", "glass", "acrylic" or
	// "mica". A translucent skin needs it to blur the desktop it reveals;
	// the native skin keeps its sidebar material through it.
	WindowBlur string
	Light      Tokens
	Dark       Tokens
}

// WindowBlurAuto asks the platform for its own window material: the system's
// window blur on macOS, Acrylic on Windows 11, and none where there is no
// material to draw.
const WindowBlurAuto = "auto"

// PaintsSurfaces reports whether the skin paints its own surfaces rather
// than keeping the platform's material. A skin that does keeps its own
// colours where the platform's translucent ones would show through.
func (s Skin) PaintsSurfaces() bool { return !s.KeepsMaterial }

// Abilities resolves the skin's capabilities against what the platform has,
// taking the first material and font the platform can draw. A skin that
// declares nothing takes the platform's material, no accent and the
// platform's font.
func (s Skin) Abilities(p PlatformCapabilities) Abilities {
	a := Abilities{Material: p.Material}
	if len(s.Capabilities.Material) > 0 {
		a.Material = Solid
		for _, m := range s.Capabilities.Material {
			if m <= p.Material {
				a.Material = m
				break
			}
		}
	}
	if s.Capabilities.DynamicColor && p.Accent.A != 0 {
		a.Accent = p.Accent
	}
	for _, want := range s.Capabilities.Fonts {
		for _, have := range p.Fonts {
			if strings.EqualFold(want, have) {
				a.Font = want
				break
			}
		}
		if a.Font != "" {
			break
		}
	}
	return a
}

// Tokens returns the skin's colours for an appearance.
func (s Skin) Tokens(t *ui.Theme) Tokens {
	if t == nil || t.Dark {
		return s.Dark.Resolve()
	}
	return s.Light.Resolve()
}

var (
	skinsMu   sync.RWMutex
	builtins  []Skin
	externals []Skin
	byID      = map[string]Skin{}
)

// Register adds s to the skins the settings page offers. Skins register as
// their packages load, so this is for an init: a view reads All instead.
func Register(s Skin) {
	if s.ID == "" {
		panic("skin: empty id")
	}
	skinsMu.Lock()
	defer skinsMu.Unlock()
	if _, taken := byID[s.ID]; taken {
		panic(fmt.Sprintf("skin: %q registered twice", s.ID))
	}
	builtins = append(builtins, s)
	byID[s.ID] = s
}

// Lookup returns the skin with id, and Native for "system" and for an id no
// skin registered, which is what a skin since removed reads as. An empty id
// reads as Native too; the app picks its own default before asking.
func Lookup(id string) Skin {
	skinsMu.RLock()
	defer skinsMu.RUnlock()
	if s, ok := byID[id]; ok {
		return s
	}
	return byID[Native]
}

// All returns every skin registered, native first.
func All() []Skin {
	skinsMu.RLock()
	defer skinsMu.RUnlock()
	all := make([]Skin, 0, len(builtins)+len(externals))
	all = append(all, builtins...)
	all = append(all, externals...)
	return all
}

// ReplaceExternal swaps the skins read from the user's skin files. Built-in
// skins keep their place and win an id clash; a file skin with an id or name
// already taken is left out. It is safe to call while a view is being built:
// each reader sees either the old set or the new one.
func ReplaceExternal(list []Skin) {
	skinsMu.Lock()
	defer skinsMu.Unlock()
	for _, s := range externals {
		delete(byID, s.ID)
	}
	externals = nil
	for _, s := range list {
		if s.ID == "" {
			continue
		}
		if _, taken := byID[s.ID]; taken {
			continue
		}
		externals = append(externals, s)
		byID[s.ID] = s
	}
}

// IsExternal reports whether id belongs to a skin read from a file rather
// than one built into the app.
func IsExternal(id string) bool {
	skinsMu.RLock()
	defer skinsMu.RUnlock()
	for _, s := range externals {
		if s.ID == id {
			return true
		}
	}
	return false
}

// IsBuiltin reports whether id names a skin built into the app, which a file
// cannot replace.
func IsBuiltin(id string) bool {
	skinsMu.RLock()
	defer skinsMu.RUnlock()
	for _, s := range builtins {
		if s.ID == id {
			return true
		}
	}
	return false
}
