package skin

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
)

// Page is the frame a page is drawn in: the room the window's chrome takes
// above and below it, the room along its sides, and the marks that report
// where its content starts and ends as it scrolls.
type Page struct {
	Scroll *ui.ScrollState
	// List is where a page of rows keeps its scroll, and TrackScroll the
	// page scroll a phone's list of rows follows.
	List        *ui.ListState
	TrackScroll *ui.ScrollState
	// Top and Bottom are the room under the bars at the window's edges.
	Top, Bottom float32
	// Pad is the room along the page's sides, and Inset the room a page
	// of rows keeps beyond a list that pads its rows instead. Side is the
	// room the sidebar takes beside it.
	Pad, Inset, Side float32
	// Heading, Section and SectionTop are the type of the page's name and
	// of the names over its bands, and the room over a band's name.
	Heading, Section, SectionTop float32
	// Compact reports whether the bar along the window's top already names
	// a page, so a phone leaves the name out of its heading.
	Compact func(title string) bool
	// MarkStart and MarkEnd report where the page's content starts and
	// ends: once it has moved up it is under the bar at the top.
	MarkStart, MarkEnd func(*ui.Context)
}

// Pages is a skin's composition of the pages it draws. A nil page falls
// back to the classic one, so a skin overrides only the pages it changes.
type Pages struct {
	Home     func(*Env, scene.Home) ui.Element
	Charts   func(*Env, scene.Charts) ui.Element
	Podcasts func(*Env, scene.Podcasts) ui.Element
	Podcast  func(*Env, scene.Podcast) ui.Element
	User     func(*Env, scene.User) ui.Element
	Results  func(*Env, scene.Results) ui.Element
	Mine     func(*Env, scene.Mine) ui.Element
	Settings func(*Env, scene.Settings) ui.Element
	// Phone is how the skin lays out a phone: its bar, the page under it,
	// and the player over its foot.
	Phone func(*Env, PhonePage) ui.Element
	// PhoneHome is the home a phone opens on, under that frame.
	PhoneHome func(*Env, scene.PhoneStart) ui.Element
	// PhoneNowPlaying is the phone's Now Playing: its bar, the cover or
	// lyrics under it, and the background behind both.
	PhoneNowPlaying func(*Env, PhoneNow) ui.Element
	// PhoneCover is the cover page of a phone's Now Playing, under that bar.
	PhoneCover func(*Env, PhoneCover) ui.Element
	// PhoneLyrics is the lyrics page of a phone's Now Playing: the song it
	// belongs to, the lyrics, and what plays them.
	PhoneLyrics func(*Env, PhoneLyrics) ui.Element
}

// PhoneNow is a phone's Now Playing as a skin lays it out. Background draws
// the glow and shade the pages sit on; Pages draws the cover and lyrics that
// move between each other.
type PhoneNow struct {
	Scene scene.PhoneNowPlaying
	// Moving is whether the glow may drift: the view is open, playing and
	// settled, with no sheet or tab slide over it.
	Moving bool
	// Background draws what the pages sit on, told whether the lyrics page
	// is in front and whether the glow may move.
	Background func(*ui.Context, bool, bool)
	Pages      func(*ui.Context)
}

// PhoneCover is the cover page of a phone's Now Playing. The app owns the
// artwork and the controls that change its state; the skin lays them out
// over the song.
type PhoneCover struct {
	Title      string
	Artists    []Link
	Album      string
	AlbumLink  Link
	Position   string
	Duration   string
	Playing    bool
	Moving     bool
	Artwork    func(*ui.Context, float32, float32) ui.Element
	Add        func(*ui.Context) ui.Element
	Menu       func(*ui.Menu)
	Progress   func(*ui.Context, bool)
	Mode       func(*ui.Context) ui.Element
	Icons      PhoneCoverIcons
	ShowLyrics scene.Action
	TogglePlay scene.Action
	Previous   scene.Action
	Next       scene.Action
	Queue      scene.Action
}

// PhoneCoverIcons are the glyphs on the cover page's controls. The app owns
// the artwork; a skin that does not change them leaves them nil.
type PhoneCoverIcons struct {
	Play, Pause, Prev, Next *ui.SVG
}

// PhoneLyrics is the lyrics page of a phone's Now Playing. The lyrics
// themselves keep the app's scroll, follow and word sweep, so the skin draws
// the song above them and the controls below, around that body.
type PhoneLyrics struct {
	Title       string
	Artists     []Link
	Playing     bool
	Moving      bool
	Artwork     func(*ui.Context, float32, float32) ui.Element
	Like        func(*ui.Context) ui.Element
	Lyrics      func(*ui.Context)
	Progress    func(*ui.Context, bool)
	Mode        func(*ui.Context) ui.Element
	Translation func(*ui.Context) ui.Element
	Icons       PhoneCoverIcons
	TogglePlay  scene.Action
	Previous    scene.Action
	Next        scene.Action
}

// PhonePage is a phone page as a skin lays it out: the frame's words and the
// page's body, which the app still draws until the page moves too.
type PhonePage struct {
	Scene scene.Phone
	Body  func(*ui.Context) ui.Element
}

// MergePages fills the pages over leaves nil from base.
func MergePages(base, over Pages) Pages {
	if over.Home != nil {
		base.Home = over.Home
	}
	if over.Charts != nil {
		base.Charts = over.Charts
	}
	if over.Podcasts != nil {
		base.Podcasts = over.Podcasts
	}
	if over.Podcast != nil {
		base.Podcast = over.Podcast
	}
	if over.User != nil {
		base.User = over.User
	}
	if over.Results != nil {
		base.Results = over.Results
	}
	if over.Mine != nil {
		base.Mine = over.Mine
	}
	if over.Settings != nil {
		base.Settings = over.Settings
	}
	if over.Phone != nil {
		base.Phone = over.Phone
	}
	if over.PhoneHome != nil {
		base.PhoneHome = over.PhoneHome
	}
	if over.PhoneNowPlaying != nil {
		base.PhoneNowPlaying = over.PhoneNowPlaying
	}
	if over.PhoneCover != nil {
		base.PhoneCover = over.PhoneCover
	}
	if over.PhoneLyrics != nil {
		base.PhoneLyrics = over.PhoneLyrics
	}
	return base
}

// Columns returns how many cards of at least min DIPs fit across the page.
func (e *Env) Columns(min float32) int {
	w, _ := e.Context.Size()
	inner := w - e.Page.Side - 2*e.Page.Pad
	return max(2, int((inner+20)/(min+20)))
}
