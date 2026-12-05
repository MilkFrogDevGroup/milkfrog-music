// A style is how a skin draws the parts of a view it does not leave to the
// platform. It reads the tokens and the app's few primitives; it never
// fetches, plays or navigates.
package skin

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
)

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
	IconSearch
)

// Env is what a style draws with: where it draws, in whose colours, and the
// few things only the app can do.
type Env struct {
	*ui.Context
	Tokens   Tokens
	Platform Platform
	// Style is the skin's drawing of the view's parts, merged over the
	// classic one.
	Style Style
	// Page is the frame the page is drawn in.
	Page Page
	// Icon returns the app's artwork for a glyph.
	Icon func(Icon) *ui.SVG
	// PlayIcon draws the turn from play to pause inside b, sized to size.
	PlayIcon func(c *ui.Context, b ui.Element, playing bool, size float32)
	// Cover fills its parent with cov's artwork, its corners rounded.
	Cover func(c *ui.Context, cov Cover, radius ...float32)
	// Thumb draws cov as a square of size beside a row's words, with the
	// placeholder the app shows while it loads.
	Thumb func(c *ui.Context, cov Cover, size, radius float32) ui.Element
	// Do runs what the scene asks for.
	Do func(scene.Action)
	// Bars draws the bars that dance in the row of the track playing.
	Bars func(*ui.Context)
	// Like draws the heart that likes a track, in the row's own colours.
	// Its nil leaves the cell empty.
	Like func(*ui.Context) ui.Element
	// DailyCard and Skeleton draw the parts of a page the app still owns,
	// until their own page moves with them.
	DailyCard func(*ui.Context)
	Skeleton  func(*ui.Context)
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

// Brand names the app at the top of the sidebar. A skin without one shows
// no brand row, as the platform itself does.
type Brand struct {
	Name string
	Art  *ui.Bitmap // the app's icon
}

// Search is the field atop the sidebar. Input builds what the field holds,
// around anchor, which its suggestions attach to.
type Search struct {
	Focused bool
	Input   func(c *ui.Context, anchor ui.Element) ui.Element
}

// Nav is one destination in the sidebar, its click left to the app.
type Nav struct {
	Icon     *ui.SVG
	Label    string
	Selected bool
}

// Link is a name that opens a page: an artist, an album, or the podcast an
// episode came from. A zero ID has no page, and the name is plain text.
type Link struct {
	Name string
	Page scene.Page
	ID   int64
}

// Track is a song as a list row shows it: its number, its cover, its name,
// who wrote it, and the state the row takes.
type Track struct {
	Number   int
	Title    string
	Alias    string // the first alias, after the title
	Artists  []Link
	Album    Link
	Cover    Cover
	Covers   bool // whether the row shows the cover
	Length   string
	Playing  bool
	Playable bool // VIP songs a guest cannot start
	Liked    bool
	Reason   string // why NetEase offered it, when it says
	Wide     bool   // room for the album column
}

// Heading is a page's name, with the line above it that says what it holds.
type Heading struct {
	Title, Sub string
	Size       float32
	// Compact is a phone heading whose name the bar above already says: it
	// keeps the line under it and drops the name.
	Compact bool
}

// Style is a skin's drawing of a view's parts. A nil part falls back to the
// classic one, so a skin overrides only what it changes.
type Style struct {
	Brand        func(*Env, Brand) ui.Element
	SearchField  func(*Env, Search) ui.Element
	NavItem      func(*Env, Nav) ui.Element
	Heading      func(*Env, Heading) ui.Element
	Section      func(*Env, Section) ui.Element
	PlayButton   func(*Env, PlayButton) ui.Element
	PlaylistCard func(*Env, Card) ui.Element
	ChartCard    func(*Env, Chart) ui.Element
	TrackRow     func(*Env, Track) ui.Element
}

// Merge fills the parts over leaves nil from base.
func Merge(base, over Style) Style {
	if over.Brand != nil {
		base.Brand = over.Brand
	}
	if over.SearchField != nil {
		base.SearchField = over.SearchField
	}
	if over.NavItem != nil {
		base.NavItem = over.NavItem
	}
	if over.Heading != nil {
		base.Heading = over.Heading
	}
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
	if over.TrackRow != nil {
		base.TrackRow = over.TrackRow
	}
	return base
}
