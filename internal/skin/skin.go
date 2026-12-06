// Package skin owns how the app looks: the tokens of one look, and the skins
// that swap them. A skin is data a view reads; it never draws, fetches or
// plays.
package skin

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// Tokens is one look, resolved: every colour the app asks for, with nothing
// derived at the call site.
type Tokens struct {
	Dark    bool
	BG      ui.Color // the content's background
	Sidebar ui.Color // under the sidebar where no material shows
	// Sheet is the surface a drawer rises on over a dark page: its own
	// surface, one step above the page it covers.
	Sheet     ui.Color
	Text      ui.Color
	Muted     ui.Color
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
}

// Apply paints every colour of t from the tokens.
func (p Tokens) Apply(t *ui.Theme) {
	t.Background, t.Surface, t.Text, t.TextMuted = p.BG, p.Sidebar, p.Text, p.Muted
	t.SurfaceHover, t.SurfacePressed, t.Border = p.Hover, p.Press, p.Hairline
	t.Accent, t.AccentText = p.Accent, p.OnAccent
	t.AccentHover, t.AccentPressed, t.InactiveAccent = p.Accent, p.Accent, p.Accent
	t.Focus, t.Selection = p.Muted, p.Accent.Alpha(.3)
	t.Danger, t.Warning, t.Success = p.Danger, p.Warning, p.Success
	t.Inverse, t.InverseText = p.Inverse, p.InverseText
	t.Scrollbar, t.ScrollbarWidth = p.Scrollbar, p.ScrollbarWidth
	t.Radius, t.Spacing = p.Radius, p.Spacing
	t.FocusRingWidth, t.FocusRingOffset = p.FocusRingWidth, p.FocusRingOffset
}

// Tint sets only the accent of t, the colour the app adds to the platform's
// own surfaces.
func (p Tokens) Tint(t *ui.Theme) {
	t.Accent, t.AccentText = p.Accent, p.OnAccent
	t.AccentHover, t.AccentPressed, t.InactiveAccent = p.Accent, p.Accent, p.Accent
	t.Selection = p.Accent.Alpha(.3)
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
	// Artwork is the skin's own figure where a page has nothing to show, such
	// as a search with no results. A nil Artwork uses the app's own mark.
	Artwork *ui.Bitmap
	// Style is what the skin draws itself. Its nil parts are the classic
	// style's, so a skin overrides only the controls it changes.
	Style Style
	// Pages is how the skin composes whole pages. Its nil pages are the
	// classic ones.
	Pages Pages
	// Shell is the frame the pages sit in: the window's own measures and
	// colours. A zero field keeps the default's.
	Shell Shell
	Light Tokens
	Dark  Tokens
}

// PaintsSurfaces reports whether the skin paints its own surfaces rather
// than keeping the platform's material. A skin that does keeps its own
// colours where the platform's translucent ones would show through.
func (s Skin) PaintsSurfaces() bool { return !s.KeepsMaterial }

// Tokens returns the skin's colours for an appearance.
func (s Skin) Tokens(t *ui.Theme) Tokens {
	if t == nil || t.Dark {
		return s.Dark
	}
	return s.Light
}

var (
	skins []Skin
	byID  = map[string]Skin{}
)

// Register adds s to the skins the settings page offers. Skins register as
// their packages load, so this is for an init: a view reads All instead.
func Register(s Skin) {
	if s.ID == "" {
		panic("skin: empty id")
	}
	if _, taken := byID[s.ID]; taken {
		panic(fmt.Sprintf("skin: %q registered twice", s.ID))
	}
	byID[s.ID] = s
	skins = append(skins, s)
}

// Lookup returns the skin with id, and Native for the values an older
// settings file holds ("system", and nothing at all) and for an id no skin
// registered, which is what a skin since removed reads as.
func Lookup(id string) Skin {
	if s, ok := byID[id]; ok {
		return s
	}
	return byID[Native]
}

// All returns every skin registered, native first.
func All() []Skin {
	return append([]Skin(nil), skins...)
}
