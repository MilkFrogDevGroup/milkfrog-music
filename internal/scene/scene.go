// Package scene describes what a page shows: its words, its pictures, and
// what pressing its parts does. A scene holds no views, no state and no
// network; a skin draws it.
package scene

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Page names a page an action can open.
type Page string

const (
	PageHome     Page = "home"
	PageDaily    Page = "daily"
	PageCharts   Page = "charts"
	PagePlaylist Page = "playlist"
	PageSearch   Page = "search"
	PageFM       Page = "fm"
	PageArtist   Page = "artist"
	PageAlbum    Page = "album"
	PageUser     Page = "user"
	PagePodcast  Page = "podcast"
	PagePodcasts Page = "podcasts"
	PageRecent   Page = "recent"
	PageBili     Page = "bilibili-favorites"
	PageLocal    Page = "local"
	PageMine     Page = "mine"
	PageSettings Page = "settings"
	PageRadio    Page = "radio"
)

// Target is the page an action opens, and what that page shows.
type Target struct {
	Page  Page
	ID    int64
	Query string
	// Index is where in a list the action starts: the episode of a podcast.
	Index int
	// Program says ID names an episode of a podcast, not a song.
	Program bool
	// Song is the song a playlist action works on: the one to add, or take
	// out of the playlist Target.ID names.
	Song int64
}

// ScrubberBands is how many bands the smoke of a playhead reads.
const ScrubberBands = 24

// Progress is how far what plays has come: where the playhead is, how much
// of it has downloaded, and what the smoke over it follows. Levels is live,
// read as the skin draws, so the smoke moves between scenes.
type Progress struct {
	Position, Duration time.Duration
	Downloaded         float64
	HasDownloaded      bool
	Playing, Loading   bool
	Smoke              bool
	Levels             func() ([ScrubberBands]float32, bool)
}

// Kind is what an action asks for.
type Kind uint8

const (
	// Open goes to Target's page.
	Open Kind = iota
	// Play starts Target's playlist.
	Play
	// Retry loads again what a page failed to.
	Retry
	// Subscribe adds a podcast to the listener's subscriptions, or takes it
	// out.
	Subscribe
	// PlayProgram plays a podcast's episodes from Target's Index.
	PlayProgram
	// PickTab switches the search Target's query to the tab at Target's
	// Index, the kinds of search in their order.
	PickTab
	// PickArtistTab switches Target's artist page to the tab at Target's
	// Index: their songs, their newest, their albums, their events.
	PickArtistTab
	// PlayTrack starts the songs of Target's search at Target's Index.
	PlayTrack
	// PlayAt starts the songs Target's page lists at Target's Index.
	PlayAt
	// PlayList starts the songs Target's page lists, with shuffling off.
	PlayList
	// ShuffleList starts them with shuffling on.
	ShuffleList
	// SavePlaylist saves Target's playlist, or takes the save back.
	SavePlaylist
	// HeartRadio starts the heart radio on Target's playlist, or leaves it.
	HeartRadio
	// RenamePlaylist and DeletePlaylist open what changes Target's playlist.
	RenamePlaylist
	DeletePlaylist
	// TogglePlay starts or pauses what plays.
	TogglePlay
	// Previous and Next move through the queue.
	Previous
	Next
	// CycleRepeat turns the repeat mode: off, all, one.
	CycleRepeat
	// ToggleShuffle turns shuffling on or off.
	ToggleShuffle
	// OpenNowPlaying shows Now Playing over the window.
	OpenNowPlaying
	// OpenComments and OpenQueue show Now Playing on their pane.
	OpenComments
	OpenQueue
	// ShowPane shows the pane of Now Playing at Target's Index.
	ShowPane
	// CloseNowPlaying hides Now Playing, leaving the screen it covered.
	CloseNowPlaying
	// ToggleFullscreen turns the whole screen on or off.
	ToggleFullscreen
	// OpenEffects opens the full-screen effects chain over Now Playing.
	OpenEffects
	// QueueJump starts the entry of the queue being played.
	QueueJump
	// QueueRemove takes the entry out of the queue.
	QueueRemove
	// QueueMove moves the entry to Target's Index.
	QueueMove
	// Seek goes to At in what plays.
	Seek
	// Back goes to the page before, on a phone's stack.
	Back
	// PhoneHome returns to the phone's home, clearing its stack.
	PhoneHome
	// OpenMiniQueue shows the queue over the mini player.
	OpenMiniQueue
	// OpenSourceSheet opens the phone's source chooser over the page.
	OpenSourceSheet
	// ShowCover and ShowLyrics turn a phone's Now Playing to that page.
	ShowCover
	ShowLyrics
	// ToggleLike likes a song or an episode, or takes the like back.
	ToggleLike
	// ToggleFollow follows Target's artist, or unfollows them.
	ToggleFollow
	// CopyText puts Target's Query on the clipboard.
	CopyText
	// PlayNext puts Target's song after the one playing.
	PlayNext
	// NewPlaylist makes a playlist, then puts Target's Song in it.
	NewPlaylist
	// AddToPlaylist puts Target's Song in the playlist Target.ID names, and
	// RemoveFromPlaylist takes it out.
	AddToPlaylist
	RemoveFromPlaylist
	// SetVolume sets the player's volume to Value, and ToggleMute turns
	// its sound off, or back on where it was.
	SetVolume
	ToggleMute
	// SetSetting changes the setting Target's query names to Value, and
	// PressSetting presses the button it names.
	SetSetting
	PressSetting
	// SetSkin switches to the skin Target's query names.
	SetSkin
	// MoveSetting moves the setting Target's query names from Target's ID
	// to Value.
	MoveSetting
	// ExitRadio leaves the radio playing, playing on the song.
	ExitRadio
	// PickFM switches the personal FM to the mode at Target's Index.
	PickFM
	// StartFM starts the personal FM in the mode chosen.
	StartFM
	// TrashFM skips the song playing on the personal FM, which plays it no
	// more.
	TrashFM
	DownloadSong
	DownloadPrivate
	BrowsePrivate
	DeleteAudio
	ForgetAudio
	PickDirectory
	SelectSongs
	ToggleLyricTranslation
	ToggleLyricRomanization
)

// PhoneNowPlaying is what a phone's Now Playing shows beyond the song itself:
// which of its two pages is in front.
type PhoneNowPlaying struct {
	ShowLyrics bool
}

// Action is something the reader does to the scene.
type Action struct {
	Kind   Kind
	Target Target
	// Entry is the queue entry an action works on, and Revision the queue
	// as it was when the action was built: an action on a queue that has
	// since changed is dropped.
	Entry    uint64
	Revision uint64
	// At is where an action seeks to, for Seek.
	At time.Duration
	// Value is how loud an action sets the volume, for SetVolume.
	Value float64
}

// Valid reports whether a is set: the zero Action asks for nothing.
func (a Action) Valid() bool { return a.Target.Page != "" || a.Kind != Open }

// Command is an action the app may take a while over, or fail at: the
// action itself, whether the app is still doing it, and what went wrong
// when it did.
type Command struct {
	Action  Action
	Pending bool
	Error   string
}

// Valid reports whether c asks for anything.
func (c Command) Valid() bool { return c.Action.Valid() }

// Receipt is what came of an action: whether it is still going, what went
// wrong, and what would undo it once done.
type Receipt struct {
	Action  Action
	Pending bool
	Error   string
	Undo    *Action
}

// Like is a heart on a song or an episode: whether the listener likes it,
// whether they may change that here, and what a press asks for.
type Like struct {
	On      bool
	Enabled bool
	Toggle  Command
}

// Valid reports whether l is a heart with something to ask for.
func (l Like) Valid() bool { return l.Toggle.Valid() }

// Repeat is how the player goes on after a song: no further, through the
// queue, or the same song again.
type Repeat uint8

const (
	RepeatOff Repeat = iota
	RepeatAll
	RepeatOne
)

// Player is the bar along the foot of the window: what plays, how far it
// has come, and the controls around it. With no track it says so and keeps
// its controls empty.
type Player struct {
	HasTrack bool
	Title    string
	Artists  []Link
	Album    Link
	Picture  Picture
	Like     Like
	Playing  bool
	Loading  bool
	Position string
	Duration string
	// Remaining is how much of the song is left, counting down.
	Remaining string
	// Picked is what the app says over the artists just after a song is
	// picked up; Error what went wrong loading it.
	Picked string
	Error  string
	// Under is set while a page scrolls under the bar, which then frosts
	// its edge.
	Under          bool
	Shuffle        bool
	Repeat         Repeat
	CommentsActive bool
	Open           Action // the cover and what plays
	Comments       Action
	Queue          Action
	Menu           Menu
	Progress       Progress
	Volume         float64
	Muted          bool
}

// Phone is the frame a phone's page sits in: the bar along its top, the
// content under it, and the mini player over its foot. The content itself
// stays the app's, drawn into the frame.
type Phone struct {
	Page     Page
	Home     bool // the page greets instead of naming itself
	Greet    string
	Title    string
	Back     bool // a back arrow, popping the stack
	ToHome   bool // a home arrow, clearing the stack
	Search   bool
	Settings bool
	Caption  string // a word at the end of the bar
	HideMini bool   // the keyboard covers where the player would sit
	Mini     PhoneMini
}

// PhoneMini is the player over a phone's foot: what plays, and the controls
// that open it, its queue, and start or stop it.
type PhoneMini struct {
	HasTrack bool
	Title    string
	Sub      string
	Picture  Picture
	Playing  bool
}

// PhoneShelfKind is which of the listener's shelves a phone's home shows.
type PhoneShelfKind uint8

const (
	PhoneShelfMine PhoneShelfKind = iota
	PhoneShelfSaved
	PhoneShelfRecommend
)

// PhoneShelf is one run of playlists on a phone's home: the shelf's place in
// the listener's library, its cards, and the page its name opens.
type PhoneShelf struct {
	Kind  PhoneShelfKind
	Cards []Card
	Open  Action
}

// PhoneStart is a phone's home: the day's songs, the shelves of playlists the
// listener made, saved and was offered, and a retry when the bands failed.
type PhoneStart struct {
	Daily   Card
	Shelves []PhoneShelf
	Error   string
	Retry   Action
	// Account asks for who is signed in, when nobody is.
	Account bool
}

// Picture is artwork, with the width the app should fetch it at.
type Picture struct {
	URL string
	PX  int
}

// Card is a playlist or a podcast: its cover, its name, a line under it,
// and how often it was played.
type Card struct {
	Key     int64
	Title   string
	Sub     string
	Picture Picture
	Count   string // how often it was played, empty when unknown
	Open    Action // pressing the card
	Play    Action // the play button on its cover
}

// Line is a song of a chart's preview: where it sits, and what it is.
type Line struct {
	First, Second string
}

// Chart is a chart's card: a cover beside its top songs.
type Chart struct {
	Key     int64
	Title   string
	Sub     string
	Picture Picture
	Lines   []Line
	Open    Action
}

// Block is one band of a page: a name, then cards or charts.
type Block struct {
	Open   Action
	Title  string
	Cards  []Card
	Charts []Chart
}

// Home is the page that greets, then shows what to play. With no blocks it
// is either loading, when Loading is set, or has nothing to show but a
// retry.
type Home struct {
	Library *LibraryStart
	Hello   string
	Date    string
	// Loading stands a skeleton in for the blocks that are still coming.
	Loading bool
	Error   string
	Retry   Action
	// Daily is the day's songs leading the page.
	Daily  bool
	Blocks []Block
}

type LibraryStart struct {
	Links []Card
	Mix   []Track
}

// Charts is the charts page: the top of the charts, then the rest of them,
// which a page lists under its own heading.
type Charts struct {
	Loading  bool
	Error    string
	Retry    Action
	Official []Chart
	Rest     []Card
}

// Podcasts is the page of podcasts: what the listener subscribes to, what
// NetEase picks, and the most popular, in bands. With no bands it is either
// loading, when Loading is set, or has nothing to show but a retry.
type Podcasts struct {
	Loading bool
	Error   string
	Retry   Action
	Blocks  []Block
}

// PodcastHeader is what a podcast's page says about it: what it is, who
// hosts it, and what can be done with it.
type PodcastHeader struct {
	Kind       string
	Title      string
	Picture    Picture
	Host       string
	HostID     int64
	Meta       string // how many episodes, and how many subscribers
	Desc       string
	Subscribed bool
	Play       Action
	Subscribe  Command
}

// Program is an episode in its podcast's list: when it aired, and how long
// it runs.
type Program struct {
	ID       int64
	Title    string
	Date     string
	Length   string
	Picture  Picture
	Playing  bool
	Playable bool
	Like     Like
	Play     Action
}

// Podcast is a podcast's page: what it is, and its episodes, newest first.
type Podcast struct {
	Header   PodcastHeader
	Loaded   bool // the first page of episodes has come
	Programs []Program
}

// UserHeader is who a user's page shows: their photo, their name, how many
// they follow and how many follow them, and what they say about themselves.
type UserHeader struct {
	Kind    string
	Title   string
	Picture Picture
	Meta    string
	Desc    string
}

// PodcastRow is a podcast in a list of subscriptions: its cover, its name,
// its host and how many episodes it has.
type PodcastRow struct {
	Key     int64
	Name    string
	Meta    string
	Desc    string
	Picture Picture
	Open    Action
}

// ArtistCard is an artist in a list of the listener's follows.
type ArtistCard struct {
	Key     int64
	Name    string
	Picture Picture
	Open    Action
}

// User is a user's page: who they are, and the playlists they made that
// anyone may see. On the listener's own page it also has the podcasts they
// subscribe to and the artists they follow.
type User struct {
	Header           UserHeader
	PlaylistsLoading bool
	Playlists        []Card
	PodcastsShown    bool
	Podcasts         []PodcastRow
	ArtistsShown     bool
	Artists          []ArtistCard
}

// AlbumCard is an album in a list: its cover, its name, and the artist and
// year under it.
type AlbumCard struct {
	Key     int64
	Name    string
	Meta    string
	Picture Picture
	Open    Action
}

// Album is an album's page: its cover, what it is, who made it, and the songs
// it holds. Play starts them from the first; each song's Play starts the list
// at that song.
type Album struct {
	Upload      Action
	Kind        string
	Title       string
	Picture     Picture
	Artists     []Link
	Meta        string // the date and the number of songs, after the artists
	Description string
	Songs       []Track
	Play        Action
}

// Daily is the day's songs: the first cover, when it was made, the songs
// themselves, and the two ways to start them.
type Daily struct {
	Title   string
	Now     time.Time
	Picture Picture
	Meta    string
	Songs   []Track
	Play    Action
	Shuffle Action
}

// Artist is an artist's page: their photo and what they are, the tabs of
// what they made, and the songs or albums the chosen tab lists.
type Artist struct {
	Kind        string
	Title       string
	Picture     Picture
	Round       bool
	Meta        string
	Description string
	Play        Action
	Shuffle     Action
	Follow      Action
	Followed    bool
	Tabs        []Tab
	Active      int
	TabTitle    string
	SongsShown  bool
	Songs       []Track
	// AlbumsShown says the tab lists albums; AlbumsLoading says they are
	// still coming and AlbumsEmpty that none came.
	AlbumsShown   bool
	AlbumsLoading bool
	Albums        []AlbumCard
	AlbumsEmpty   bool
	// Error is what the tab says when its songs could not load, and Retry
	// asks for them again.
	Error string
	Retry Action
}

// FM is the personal FM's page: the modes it plays in, the song it plays,
// or what to start, and the heart mode under it.
type FM struct {
	Title, Sub string
	Modes      []Tab
	Active     int
	Label      string
	Track      *FMTrack
	Starting   bool
	IdleTitle  string
	IdleSub    string
	Start      Action
	Heart      HeartCard
}

// FMTrack is the song the personal FM plays.
type FMTrack struct {
	ID      int64
	Title   string
	Artists []Link
	Album   Link
	Picture Picture
	Next    Picture
	NextID  int64
	HasNext bool
	Liked   Like
	Playing bool
	Loading bool
	Err     string
	Trash   Action
	Toggle  Action
	NextOne Action
}

// HeartCard is the card under the FM that starts heart mode.
type HeartCard struct {
	On       bool
	Enabled  bool
	Starting bool
	Start    Action
	Exit     Action
}

// Playlist is a playlist page: its cover and credits, what can be done with
// it, and its songs.
type Playlist struct {
	Upload      Action
	Kind        string
	Title       string
	Picture     Picture
	Meta        string // the creator, the count and the plays
	Description string
	Songs       []Track
	Play        Action
	Shuffle     Action
	Savable     bool
	Saved       bool
	Save        Action
	// Heart says the playlist can start the heart radio; HeartOn says it is
	// playing, and HeartStarting says it is about to.
	Heart         bool
	HeartOn       bool
	HeartStarting bool
	HeartAction   Action
	// Editable says the playlist is the listener's own, who may rename or
	// delete it.
	Editable bool
	Rename   Action
	Delete   Action
}

// UserRow is a listener in a list of users found: their photo, their name,
// and what they say of themselves.
type UserRow struct {
	Key       int64
	Name      string
	Signature string
	Picture   Picture
	Open      Action
}

// Link is a name that opens a page: an artist, an album, or the podcast an
// episode came from.
type Link struct {
	Name string
	Page Page
	ID   int64
}

// Track is a song in a list: its number, its cover, its name, who wrote it,
// and the state its row takes. Play starts the list it is in from this song.
type Track struct {
	ID       int64
	Number   int
	Title    string
	Alias    string // the first alias, after the title
	Artists  []Link
	Album    Link
	Picture  Picture
	Covers   bool // whether the row shows the cover
	Length   string
	Playing  bool
	Playable bool // VIP songs a guest cannot start
	Like     Like
	Reason   string // why NetEase offered it, when it says
	Play     Action
	Menu     Menu // what can be done with it, when a right click asks
}

// Tab is one kind a search may look for, and what choosing it asks.
type Tab struct {
	Label string
	// Entry marks a tab-shaped entrance that opens something over the view
	// rather than showing a pane. Choosing it leaves the pane alone.
	Entry bool
	// Count and CountText are the number the tab shows beside its label,
	// and that number as it reads; a zero Count shows nothing.
	Count     int
	CountText string
	Open      Action
}

// NowPlaying is the view over the window of what plays: its cover and what
// the song is, the controls under it, and the panes beside it. Parts that
// hold state only the app has, such as the cover's flick and the lyrics,
// are drawn through Env.
type NowPlaying struct {
	Translation, Romanization SubtitleToggle
	// Top is the height of the strip along the top, where the view closes.
	Top        float32
	Fullscreen bool
	Title      string
	Artists    []Link
	Album      Link
	Like       Like
	// Source is where the lyrics came from, empty for an episode.
	Source    string
	Position  string
	Remaining string
	// Quality is the stream's badge, empty when it has none.
	Quality string
	Loading bool
	Playing bool
	Shuffle bool
	Repeat  Repeat
	// Tabs are what Now Playing can show, Active the index in Tabs of the
	// pane that shows.
	Tabs        []Tab
	Active      int
	EffectsOpen bool
	EffectsOn   bool
	Menu        Menu
	Progress    Progress
	Volume      float64
	Muted       bool
}

// SubtitleToggle describes a persistent choice and its availability on this track.
type SubtitleToggle struct {
	On, Available bool
	Toggle        Action
}

// Lyrics are the words of what plays, timed: the line at Active lights as
// it is sung, its words lighting one by one when the source times them.
type Lyrics struct {
	Track    int64
	Lines    []LyricLine
	Loaded   bool
	Position time.Duration
	Playing  bool
	Active   int
	// Size is the type of a line, Center whether the lines sit centered,
	// Height the room the pane has.
	Size   float32
	Center bool
	Height float32
	// Quiet is the hot comment shown through the quiet parts of the song,
	// if one shows now.
	Quiet *HotComment
}

// HotComment is one of a song's hot comments, shown while its words are
// quiet: what it says, who wrote it, and where a press on it goes.
type HotComment struct {
	ID     int64
	Text   string
	Author string
	Avatar string
	Likes  string
	Open   Action
}

// LyricLine is a line of lyrics, its translation if it has one, and when it
// starts and ends.
type LyricLine struct {
	Text        string
	Translation string
	At          time.Duration
	End         time.Duration
	Words       []LyricWord
}

// Duration is how long the line is sung for.
func (l LyricLine) Duration() time.Duration {
	if l.End > l.At {
		return l.End - l.At
	}
	return 0
}

// Stage is the words of what plays over the whole of the window, and the
// bar under them: unsettled words, one line at a time. Style names how the
// line is set out, and Sparks whether a word throws sparks as it lands.
type Stage struct {
	Track    int64
	Lines    []LyricLine
	Loaded   bool
	Position time.Duration
	Active   int
	Size     float32
	Style    string
	Sparks   bool
	Player   Player
	// Light is the colour the stage lights its words, sparks and guides
	// with.
	Light ui.Color
	// Quiet is the hot comment shown through the quiet parts of the song,
	// if one shows now.
	Quiet *HotComment
}

// LyricWord is a word of a line that times it, from Start to End.
type LyricWord struct {
	Text       string
	Start, End time.Duration
}

// Queue is the list of what plays next, in order. Current is the row
// playing, or -1 when nothing is; CurrentID names that entry across the
// reorderings that change its row.
type Queue struct {
	Revision  uint64
	Rows      []QueueRow
	Current   int
	CurrentID uint64
}

// QueueRow is one entry of the queue: what it is and where it opens.
type QueueRow struct {
	Entry    uint64
	Title    string
	Artists  []Link
	Picture  Picture
	Length   string
	Playable bool
	Current  bool
	Menu     Menu
}

// Wall is the queue as a wall of its covers, under the song playing: where
// it starts, how far the frost over its top and the controls along its foot
// reach, and the size of the area it fills. Position and Active say which
// line of the lyrics is sung, for the song's lines to change with it.
type Wall struct {
	Queue    Queue
	Player   Player
	Top      float32
	Frost    float32
	Foot     float32
	Width    float32
	Height   float32
	Lines    []LyricLine
	Active   int
	Position time.Duration
	// Radio is the radio playing, if one is, over the song's name.
	Radio *Radio
}

// Radio is the radio a song plays from: its name, whether it is the heart
// radio, and what leaving it asks for.
type Radio struct {
	Name  string
	Heart bool
	Exit  Action
}

// Results is a page of search results: what was looked for, the kinds it may
// look for instead, and what it found of the kind showing. Loading stands a
// skeleton in for results still coming; Empty says the search found nothing.
// SongsShown says the songs are what is showing, even when there are none.
type Results struct {
	Title      string
	Sub        string
	Tabs       []Tab
	Active     int
	Loading    bool
	Empty      bool
	SongsShown bool
	Songs      []Track

	Artists   []ArtistCard
	Albums    []AlbumCard
	Playlists []Card
	Users     []UserRow
	Podcasts  []PodcastRow
}

// MineEntry is a destination at the top of the listener's own page.
type MineEntry struct {
	Label string
	Open  Action
}

// PlaylistRow is a playlist in a list of the listener's own: its cover, its
// name, and the line under it.
type PlaylistRow struct {
	Key     int64
	Name    string
	Sub     string
	Picture Picture
	Open    Action
}

// Mine is the listener's own music on a phone: their name, where they may
// go, and the playlists they made and saved.
type Mine struct {
	SignedIn bool
	Avatar   Picture
	Hello    string
	Entries  []MineEntry
	Created  []PlaylistRow
	Saved    []PlaylistRow
}

// SettingsLink is one place in the settings, as the phone lists it: what it
// is, what it holds now, and where it opens.
type SettingsLink struct {
	ID    int64
	Title string
	Value string
	Open  Action
}

// SettingsGroup is a run of settings under one name.
type SettingsGroup struct {
	Title string
	Links []SettingsLink
}

// Settings is the phone's settings: the places they may go, or the one open,
// whose rows are drawn by the skin from Body.
type Settings struct {
	Section int64
	// Back says the section was left, so the page slides the other way.
	Back   bool
	Groups []SettingsGroup
	// Body is the open section's rows.
	Body SettingsBody
}
