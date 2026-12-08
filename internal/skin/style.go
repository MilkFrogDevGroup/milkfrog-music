// A style is how a skin draws the parts of a view it does not leave to the
// platform. It reads the tokens and the app's few primitives; it never
// fetches, plays or navigates.
package skin

import (
	"time"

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
	IconMore
	IconPlus
	IconCheck
	IconDaily
	IconRadio
	IconCharts
	IconSettings
	IconForward
	IconPrev
	IconNext
	IconShuffle
	IconRepeat
	IconRepeatOne
	IconDown
	IconComment
	IconQueue
	IconExpand
	IconCollapse
	IconTrash
	IconGrip
	IconBack
	IconHeart
	IconHeartFill
	IconVolume
	IconVolumeLow
	IconMute
	IconX
	IconThumb
	IconDownload
)

// Env is what a style draws with: where it draws, in whose colours, and the
// few things only the app can do.
type Env struct {
	*ui.Context
	Tokens   Tokens
	Type     TypeScale
	Shape    Shape
	Motion   Motion
	Platform Platform
	// Traits are what the platform gives the window, as the app found them.
	Traits PlatformTraits
	// Abilities is the skin's capabilities after falling back to what this
	// platform can draw.
	Abilities Abilities
	// PaintsSurfaces reports whether the skin paints its own surfaces, so a
	// popover takes the skin's colors rather than the platform's.
	PaintsSurfaces bool
	// Style is the skin's drawing of the view's parts, merged over the
	// classic one.
	Style Style
	// Page is the frame the page is drawn in.
	Page Page
	// Shell is the frame the window draws around it.
	Shell Shell
	// Icon returns the app's artwork for a glyph.
	Icon func(Icon) *ui.SVG
	// SourceMark draws a music source's artwork at size, in the current text
	// colour for a monochrome source. The app owns the artwork.
	SourceMark func(c *ui.Context, id, name string, size float32) ui.Element
	// PlayIcon draws the turn from play to pause inside b, sized to size.
	PlayIcon func(c *ui.Context, b ui.Element, playing bool, size float32)
	// Cover fills its parent with cov's artwork, its corners rounded.
	Cover func(c *ui.Context, cov Cover, radius ...float32)
	// Backdrop prepares box to fade in url's artwork as a blurred backdrop,
	// and reports how much of it has loaded. BackdropArt draws it once the
	// skin has drawn what sits under it.
	Backdrop    func(c *ui.Context, box ui.Element, url string) float32
	BackdropArt func(c *ui.Context, url string, radius, in float32)
	// Thumb draws cov as a square of size beside a row's words, with the
	// placeholder the app shows while it loads.
	Thumb func(c *ui.Context, cov Cover, size, radius float32) ui.Element
	// Do runs what the scene asks for, and reports what came of it.
	Do func(scene.Action) scene.Receipt
	// Bars draws the bars that dance in the row of the track playing.
	Bars func(*ui.Context)
	// DailyCard and DailyArt draw the parts of a daily the app still owns,
	// the card on the home page and the date over the day's first cover.
	// Skeleton draws a page still coming; SkeletonCards stands in for a grid
	// of cards that is still coming, under a header already drawn.
	DailyCard     func(*ui.Context)
	DailyArt      func(*ui.Context, time.Time, float32)
	Skeleton      func(*ui.Context)
	SkeletonCards func(*ui.Context)
	// Foot draws the end of a page that loads more as it comes into view.
	Foot func(*ui.Context)
	// Account draws who is signed in, under the listener's own page; nil
	// leaves it out.
	Account func(*ui.Context)
	// NowPlayingAccent is the colour of Now Playing's accent; the rest of
	// its parts hold state only the app has, and are drawn here.
	NowPlayingAccent   ui.Color
	NowPlayingBackdrop func(*ui.Context)
	NowPlayingCover    func(*ui.Context, float32)
	NowPlayingPane     func(*ui.Context)
	// NowPlayingPaneTop is how far down the pane starts, level with the
	// cover, which the app remembers from one frame to the next.
	NowPlayingPaneTop        func(b ui.Rect, coverTop float32) float32
	NowPlayingCount          func(*ui.Context, int, string, ui.Color)
	NowPlayingRadio          func(*ui.Context)
	NowPlayingWindowControls func(*ui.Context, ui.Color)
	// QueueView is the scroll and rows of the queue pane, kept from one
	// frame to the next.
	QueueView *QueueState
	// LyricsView is where the lyrics pane keeps its scroll and the glide to
	// the line sung, kept from one frame to the next.
	LyricsView *LyricsState
	// WallView is the wall as the pointer and the trackpad moved it, kept
	// from one frame to the next. WallBackdrop paints the backdrop again
	// over a band of the wall, faded by alpha.
	WallView     *WallState
	WallBackdrop func(p *ui.Painter, full, band ui.Rect, alpha func(float32) float32)
	// WallCover draws the artwork of the song over the wall, as the app has
	// it, at size.
	WallCover func(*ui.Context, float32) ui.Element
	// PhoneMiniCover draws the mini player's disc, as the app has it.
	PhoneMiniCover func(*ui.Context, Cover) ui.Element
}

// WallState is the wall as the pointer and the trackpad move it.
type WallState struct {
	Off   ui.Point // where Draggable rests it
	Pan   ui.Point // where the trackpad moved it, besides
	Shown ui.Point // where Draggable showed it in the last frame
	// Track is the song the wall last brought into view, 0 until it shows.
	Track int64
}

// QueueState is where the queue pane keeps its scroll and the rows it
// measures while an entry is dragged. Revisions of the queue start it over;
// a row already showing stays where it is.
type QueueState struct {
	List      ui.ListState
	Anchors   map[uint64]*ui.Handle
	Revision  uint64
	At        int // the row scrolled to, -1 while the pane is hidden
	HasLast   bool
	LastEntry uint64
}

// Reset forgets the row scrolled to, for when the pane is hidden.
func (s *QueueState) Reset() { s.At = -1 }

// Anchor returns the handle of entry's row, making it on first use.
func (s *QueueState) Anchor(entry uint64) *ui.Handle {
	if s.Anchors == nil {
		s.Anchors = make(map[uint64]*ui.Handle)
	}
	h := s.Anchors[entry]
	if h == nil {
		h = &ui.Handle{}
		s.Anchors[entry] = h
	}
	return h
}

// Sync brings the queue as it now is, scrolling to the entry playing and
// staying put when a reorder leaves the same song playing.
func (s *QueueState) Sync(revision uint64, current int, currentEntry uint64) {
	if s.Anchors == nil || s.Revision != revision {
		sameSong := s.HasLast && s.LastEntry == currentEntry
		s.Revision = revision
		s.Anchors = make(map[uint64]*ui.Handle)
		if sameSong && s.At >= 0 {
			s.At = current
		}
	}
	s.HasLast, s.LastEntry = true, currentEntry
	if current >= 0 && current != s.At {
		if s.At < 0 {
			s.List.ScrollTo(current, ui.Start)
		} else {
			s.List.ScrollIntoView(current)
		}
		s.At = current
	}
}

// Scrubber is a progress bar: how tall it is, the colours of its track, its
// played part and its smoke, and how far what plays has come.
type Scrubber struct {
	Key      string
	Height   float32
	Track    ui.Color
	Fill     ui.Color
	Smoke    ui.Color
	Progress scene.Progress
}

// Volume is the player's loudness as a control draws it: how loud, whether
// it is silent, and the colours of its track and its filled part.
type Volume struct {
	Key         string
	Value       float64
	Muted       bool
	Width       float32
	Color       ui.Color
	Track       ui.Color
	Vertical    bool
	AccessLabel string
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
	Like     Like
	Reason   string // why NetEase offered it, when it says
	Wide     bool   // room for the album column
}

// Like is a heart a style draws: whether it is filled, whether the listener
// may change it, and the command a press sends. A zero Color uses the muted
// text colour and a zero OnColor the accent.
type Like struct {
	On      bool
	Enabled bool
	Toggle  scene.Command
	Size    float32
	Color   ui.Color
	OnColor ui.Color
}

// Valid reports whether l has something to ask for.
func (l Like) Valid() bool { return l.Toggle.Valid() }

// UserHeader is the head of a user's page: their photo over the name on a
// phone, beside it on the desktop.
type UserHeader struct {
	Kind  string
	Title string
	Cover Cover
	Meta  string
	Desc  string
}

// PodcastHeader is the head of a podcast's page: its cover beside what it
// is, or over it on a phone, and the buttons that play it and subscribe.
type PodcastHeader struct {
	Kind       string
	Title      string
	Cover      Cover
	Host       Link
	Meta       string
	Desc       string
	Subscribed bool
	Play       scene.Action
	Subscribe  scene.Command
}

// Program is an episode in its podcast's list: its cover, its name, when it
// aired, and how long it runs, which a click plays.
type Program struct {
	ID       int64
	Title    string
	Date     string
	Length   string
	Cover    Cover
	Playing  bool
	Playable bool
	Like     Like
	Play     scene.Action
}

// Collection is a page's header: the artwork of a playlist, an album, an
// artist or the day's songs, what it is, and what can be done with it.
type Collection struct {
	Kind  string
	Title string
	Cover Cover
	// Art draws the artwork in place of Cover, sized by the style: the daily
	// card paints its date over the first cover of the day.
	Art func(c *ui.Context, size, radius float32)
	// Round crops the artwork to a circle, as an artist's portrait is.
	Round bool
	// Meta draws the line of credits under the title, in the style's colours
	// and type; nil leaves it out.
	Meta func(c *ui.Context)
	// Description is the blurb under the credits, cut to two lines.
	Description string
	// Actions draws the controls under the blurb in the style's row; nil
	// leaves the row out.
	Actions func(c *ui.Context)
	// Tail draws what sits under the header inside it, as an artist's tabs;
	// nil leaves it out.
	Tail func(c *ui.Context)
	// Bottom is the room under the header, before the list.
	Bottom float32
	// Compact draws the phone's smaller header: artwork beside the name,
	// the blurb under them both, and no controls of its own.
	Compact bool
	// Expanded shows the whole blurb, when the header can be told to.
	Expanded bool
	OnExpand func()
}

// TrackHeading is the line above a phone's list of songs: what it lists,
// how many, and what can be done with them.
type TrackHeading struct {
	Title string
	Count int
	Menu  func(*ui.Menu) // nil hides the menu
	Play  func()         // nil hides the play button
}

// Segmented is a control of equal segments, one of them chosen: the kinds a
// search may look for, or the parts of an artist's page.
type Segmented struct {
	Tabs   []string
	Active int
	// OnPick hears the segment the user chose, once they chose another.
	OnPick func(int)
}

// ArtistCard is an artist's round portrait over their name.
type ArtistCard struct {
	Name  string
	Cover Cover
}

// AlbumCard is an album's cover over its name and the year it came out.
type AlbumCard struct {
	Name  string
	Meta  string // its artists and year, as the page shows them
	Cover Cover
}

// UserRow is a listener in a list, with what they say of themselves.
type UserRow struct {
	Name      string
	Signature string
	Cover     Cover
}

// PodcastRow is a podcast in a list: its cover, its name, who makes it, and
// what it is about.
type PodcastRow struct {
	Name        string
	Meta        string // its DJ and how many episodes it has
	Description string
	Cover       Cover
}

// MineRow is a destination on the listener's own page: its glyph, its name,
// and a line under it.
type MineRow struct {
	Label string
	Sub   string
	Icon  Icon
}

// PlaylistRow is a playlist in a list: its cover, its name, and the line
// under it.
type PlaylistRow struct {
	Name  string
	Sub   string
	Cover Cover
}

// SettingsGroup is a card of settings rows under one name: a titled card in
// the window, a rounded run under a label on a phone. Rows draws the rows
// inside it.
type SettingsGroup struct {
	Title  string
	Mobile bool
	Rows   func(*ui.Context)
}

// SettingsRow is one setting: what it is, what it does, and the control that
// changes it, which Control draws at the row's end.
type SettingsRow struct {
	Label  string
	Desc   string
	Mobile bool
	// Control draws the control, inside the row; nil leaves it out.
	Control func(*ui.Context)
}

// SettingsLink is one place in the phone's settings: its name, what it holds
// now, and the arrow on to it.
type SettingsLink struct {
	Title string
	Value string
}

// Heading is a page's name, with the line above it that says what it holds.
type Heading struct {
	Title, Sub string
	Size       float32
	// Compact is a phone heading whose name the bar above already says: it
	// keeps the line under it and drops the name.
	Compact bool
}

// PhoneSheet is a drawer over Now Playing on a phone: its open state, the
// surface, and what it holds. The style draws the panel, its handle and its
// drag; the app says what rises in it.
type PhoneSheet struct {
	Key        string
	Open       *bool
	Label      string
	Detent     float32
	Background ui.Color
	Content    func(*ui.Context)
}

// Edges is the room inside a dialog's panel, in the order of ui.Element.Padding.
type Edges struct {
	Top, Right, Bottom, Left float32
}

// Dialog is a panel over the page: the app owns its open state and what it
// holds, the style owns its backdrop, surface, shadow and motion.
type Dialog struct {
	Key   string
	Open  *bool
	Label string
	Width float32
	// Radius and Gap default to the classic values when zero.
	Radius  float32
	Gap     float32
	Padding Edges
	// Center centers the panel's children, as a sign-in code's are.
	Center  bool
	Content func(*ui.Context)
}

// Popover is a panel attached to an anchor: the app owns its open state and
// what it holds, the style owns where it lands and how it looks.
type Popover struct {
	Key    string
	Open   *bool
	Anchor ui.Element
	Label  string
	// Width follows the anchor when zero.
	Width   float32
	Content func(*ui.Context)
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
	Like         func(*Env, Like) ui.Element
	// Menu fills a native menu with what a scene's menu holds, running the
	// action of the item chosen.
	Menu func(*Env, *ui.Menu, scene.Menu)
	// Scrubber draws a progress bar, and PlayerVolume and NowPlayingVolume
	// the bar's volume popover and Now Playing's volume slider.
	Scrubber         func(*Env, Scrubber) ui.Element
	PlayerVolume     func(*Env, Volume) ui.Element
	NowPlayingVolume func(*Env, Volume) ui.Element
	Collection       func(*Env, Collection) ui.Element
	TrackHeading     func(*Env, TrackHeading) ui.Element
	Segmented        func(*Env, Segmented) ui.Element
	ArtistCard       func(*Env, ArtistCard) ui.Element
	AlbumCard        func(*Env, AlbumCard) ui.Element
	UserRow          func(*Env, UserRow) ui.Element
	PodcastRow       func(*Env, PodcastRow) ui.Element
	PodcastHeader    func(*Env, PodcastHeader) ui.Element
	Program          func(*Env, Program) ui.Element
	UserHeader       func(*Env, UserHeader) ui.Element
	MineRow          func(*Env, MineRow) ui.Element
	PlaylistRow      func(*Env, PlaylistRow) ui.Element
	SettingsBody     func(*Env, scene.SettingsBody) ui.Element
	SettingsGroup    func(*Env, SettingsGroup) ui.Element
	SettingsRow      func(*Env, SettingsRow) ui.Element
	SettingsLink     func(*Env, SettingsLink) ui.Element
	PlayerBar        func(*Env, scene.Player) ui.Element
	NowPlaying       func(*Env, scene.NowPlaying) ui.Element
	Queue            func(*Env, scene.Queue) ui.Element
	Lyrics           func(*Env, scene.Lyrics) ui.Element
	Stage            func(*Env, scene.Stage) ui.Element
	Wall             func(*Env, scene.Wall) ui.Element
	Empty            func(*Env, string) ui.Element
	// Dialog and Popover draw over the window rather than in the flow, so
	// they return nothing; Toast draws the window's toasts in the skin's
	// look, and nil keeps the platform's.
	Dialog     func(*Env, Dialog)
	Popover    func(*Env, Popover)
	Toast      func(*Env)
	PhoneSheet func(*Env, PhoneSheet)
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
	if over.Like != nil {
		base.Like = over.Like
	}
	if over.Menu != nil {
		base.Menu = over.Menu
	}
	if over.Scrubber != nil {
		base.Scrubber = over.Scrubber
	}
	if over.PlayerVolume != nil {
		base.PlayerVolume = over.PlayerVolume
	}
	if over.NowPlayingVolume != nil {
		base.NowPlayingVolume = over.NowPlayingVolume
	}
	if over.Collection != nil {
		base.Collection = over.Collection
	}
	if over.TrackHeading != nil {
		base.TrackHeading = over.TrackHeading
	}
	if over.Segmented != nil {
		base.Segmented = over.Segmented
	}
	if over.ArtistCard != nil {
		base.ArtistCard = over.ArtistCard
	}
	if over.AlbumCard != nil {
		base.AlbumCard = over.AlbumCard
	}
	if over.UserRow != nil {
		base.UserRow = over.UserRow
	}
	if over.PodcastRow != nil {
		base.PodcastRow = over.PodcastRow
	}
	if over.PodcastHeader != nil {
		base.PodcastHeader = over.PodcastHeader
	}
	if over.Program != nil {
		base.Program = over.Program
	}
	if over.UserHeader != nil {
		base.UserHeader = over.UserHeader
	}
	if over.MineRow != nil {
		base.MineRow = over.MineRow
	}
	if over.PlaylistRow != nil {
		base.PlaylistRow = over.PlaylistRow
	}
	if over.SettingsBody != nil {
		base.SettingsBody = over.SettingsBody
	}
	if over.SettingsGroup != nil {
		base.SettingsGroup = over.SettingsGroup
	}
	if over.SettingsRow != nil {
		base.SettingsRow = over.SettingsRow
	}
	if over.SettingsLink != nil {
		base.SettingsLink = over.SettingsLink
	}
	if over.PlayerBar != nil {
		base.PlayerBar = over.PlayerBar
	}
	if over.NowPlaying != nil {
		base.NowPlaying = over.NowPlaying
	}
	if over.Queue != nil {
		base.Queue = over.Queue
	}
	if over.Lyrics != nil {
		base.Lyrics = over.Lyrics
	}
	if over.Stage != nil {
		base.Stage = over.Stage
	}
	if over.Wall != nil {
		base.Wall = over.Wall
	}
	if over.Empty != nil {
		base.Empty = over.Empty
	}
	if over.Dialog != nil {
		base.Dialog = over.Dialog
	}
	if over.Popover != nil {
		base.Popover = over.Popover
	}
	if over.Toast != nil {
		base.Toast = over.Toast
	}
	if over.PhoneSheet != nil {
		base.PhoneSheet = over.PhoneSheet
	}
	return base
}
