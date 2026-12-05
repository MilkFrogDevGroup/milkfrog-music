// A style is how a skin draws the parts of a view it does not leave to the
// platform. It reads the tokens and the app's few primitives; it never
// fetches, plays or navigates.
package skin

import "github.com/egoist/mygo/ui"

// Platform is the layout a style draws for.
type Platform int

const (
	Desktop Platform = iota
	Phone
)

// Icon names the glyphs a style may draw. The app owns the artwork.
type Icon int

const (
	IconPlay Icon = iota
	IconPause
	IconNote
	IconHeadset
)

// Env is what a style draws with: where it draws, in whose colours, and the
// few things only the app can do.
type Env struct {
	*ui.Context
	Tokens   Tokens
	Platform Platform
	// Icon returns the app's artwork for a glyph.
	Icon func(Icon) *ui.SVG
	// PlayIcon draws the turn from play to pause inside b, sized to size.
	PlayIcon func(c *ui.Context, b ui.Element, playing bool, size float32)
	// Cover fills its parent with cov's artwork, its corners rounded.
	Cover func(c *ui.Context, cov Cover, radius ...float32)
}

// Section is a run of a page, named above what it holds.
type Section struct {
	Title string
	Size  float32 // the name's type, as the platform measures it
}

// PlayButton is the control that starts and stops the music, leaving its
// click and its accessibility label to the app.
type PlayButton struct {
	Box     float32 // the room it takes, hover and press included
	Icon    float32 // the glyph inside it
	Playing bool
	Color   ui.Color // the glyph where the skin draws it in the text's colour
}

// Cover is artwork a style draws, with the size the app should ask for.
type Cover struct {
	URL string
	PX  int
}

// Card is a playlist or a podcast: its cover, the control that plays it,
// and its name under the cover.
type Card struct {
	Name      string
	Sub       string
	Cover     Cover
	PlayCount string // how often it was played, empty when unknown
	Play      func() // the cover's play button; nil hides it
}

// ChartLine is one song of a chart's preview.
type ChartLine struct {
	First, Second string
}

// Chart is a chart's card: a cover beside its top songs.
type Chart struct {
	Name  string
	Freq  string
	Cover Cover
	Lines []ChartLine
}

// Style is a skin's drawing of a view's parts. A nil part falls back to the
// classic one, so a skin overrides only what it changes.
type Style struct {
	Section      func(*Env, Section) ui.Element
	PlayButton   func(*Env, PlayButton) ui.Element
	PlaylistCard func(*Env, Card) ui.Element
	ChartCard    func(*Env, Chart) ui.Element
}

// Merge fills the parts over leaves nil from base.
func Merge(base, over Style) Style {
	if over.Section != nil {
		base.Section = over.Section
	}
	if over.PlayButton != nil {
		base.PlayButton = over.PlayButton
	}
	if over.PlaylistCard != nil {
		base.PlaylistCard = over.PlaylistCard
	}
	if over.ChartCard != nil {
		base.ChartCard = over.ChartCard
	}
	return base
}
