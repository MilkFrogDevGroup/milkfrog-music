package player

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"milkfrog-music/internal/analysis"
	"milkfrog-music/internal/effects"
	"milkfrog-music/internal/loudness"
	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	neteasesource "milkfrog-music/internal/source/netease"
	"milkfrog-music/internal/unlock"
)

// songURL is the active source's lookup and findStream the supplemental
// fallback. Tests replace songURL with a fixture.
var neteaseStreamSource = neteasesource.New()

var (
	songURL     = neteaseStreamURL
	findStream  = unlock.FindContext
	fetchCover  = netease.Fetch
	fetchLyrics = netease.Lyrics
)

// neteaseStreamURL is the NetEase primary lookup. It follows the track's
// source, not the active catalogue source, so switching to local must not
// stop NetEase results from playing.
func neteaseStreamURL(ctx context.Context, id int64, level string) (*sourcepkg.StreamInfo, error) {
	req := sourcepkg.StreamRequest{
		Track:                sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: strconv.FormatInt(id, 10)},
		Quality:              qualityForLevel(level),
		AllowQualityFallback: true,
	}
	if src, err := sourcepkg.DefaultRegistry().Lookup(ctx, sourcepkg.SourceNetEase); err == nil {
		return src.GetStreamURL(ctx, req)
	}
	return neteaseStreamSource.GetStreamURL(ctx, req)
}

type RepeatMode int

const (
	RepeatOff RepeatMode = iota
	RepeatAll
	RepeatOne
)

// Player plays a queue of tracks. Its methods run on the main thread;
// loading happens on goroutines, whose results post brings back there.
type Player struct {
	post func(func())
	// Quality returns the stream level to load, as the settings say.
	Quality func() string
	// Normalize reports whether to even out the loudness of tracks, as
	// the settings say.
	Normalize func() bool
	// AutoMix reports whether to mix one song into the next at a bar
	// line, as the settings say.
	AutoMix func() bool
	// Unlock reports whether songs NetEase locks may play from another
	// platform, as the settings say.
	Unlock func() bool
	// YouTube reports whether to search YouTube when the other platforms
	// have no song, as the settings say.
	YouTube func() bool
	// SourceOrder stores the fallback priority independently of the browsing source.
	SourceOrder        func() string
	PlaybackCredential func(sourcepkg.SourceID) bool
	PlaybackEnabled    func(sourcepkg.SourceID) bool
	// youtubeDown counts the songs in a row whose YouTube lookup never
	// reached the network, so an unreachable YouTube stops being asked.
	youtubeDown atomic.Int32
	// Cache keeps the songs played, if set.
	Cache *Cache
	// streamMu guards the in-memory stream resolution cache, which dedups
	// concurrent lookups of the same source, track and quality.
	streamMu sync.Mutex
	streams  *streamMemo
	// Analyses keeps what was heard of songs, if set: the tempo, the bars
	// and the key a mix between them is planned from.
	Analyses *analysis.Store
	// Loudness keeps complete, content-addressed BS.1770 measurements.
	Loudness         *loudness.Store
	prepared         *nextPreparation
	loadCancel       context.CancelFunc
	gainStarted      bool
	normalizing      bool // frozen along with gain before this song can sound
	calibrationTimer calibrationTimer
	// ResolveLyrics selects an ordered lyric provider without touching audio playback.
	ResolveLyrics func(context.Context, netease.Track) (lyricsource.Result, error)
	lyricCancel   context.CancelFunc
	lyricRequest  uint64
	// Changed, if set, hears that what plays, where it is or whether it
	// plays changed.
	Changed func()
	// MediaChanged publishes metadata and transport changes, including buffering.
	MediaChanged func()
	// FirstPlayed runs off the main thread, only after a play reaches the mixer.
	FirstPlayed func(netease.Track, time.Time)
	// QueueChanged hears that a new queue started, and whether it is a local
	// one. It runs where the queue was set, before anything loads.
	QueueChanged func(local bool)
	firstMix     *audio.FirstMix
	finished     bool
	// report accumulates the time one play is actually audible, and sends
	// the optional 50% playback report once.
	report playbackReport
	// LocalAudio opens a read-only, non-owning handle and returns its verified PCM length.
	LocalTrack func(int64) (netease.Track, bool)
	LocalAudio func(context.Context, int64) (*os.File, int64, error)
	localOnly  bool

	queue         []netease.Track // current track first, followed by upcoming tracks
	queueIDs      []uint64        // stable identity for each occurrence, including duplicates
	queueRevision uint64          // invalidates queued UI actions after structural edits
	order         []int           // identity mapping for compatibility; always [0..len(queue))
	at            int             // always zero while a track is queued; -1 when empty
	nextQueueID   uint64
	source        []netease.Track // source playlist, retained to recognize selections from it
	sourceIDs     []uint64
	round         []uint64 // fixed order for RepeatAll; shuffled only when the queue is rebuilt
	roundAt       int      // current position in round
	history       []queueHistoryEntry
	transitionDir int // -1 for history navigation, +1 for forward navigation
	shuffle       bool
	repeat        RepeatMode
	volume        float64

	// A radio goes on with the tracks its feed gives, as the queue nears
	// its end, for as long as nothing else is played.
	radio       string
	feed        func(got func([]netease.Track))
	radioGen    int  // counts radios, to drop what an old one gives
	feeding     bool // the feed is asked
	awaiting    bool // at the queue's end, for what the feed gives
	awaitManual bool // preserve a manual skip across asynchronous radio refill

	track         *netease.Track
	out           *audio.Player
	stream        stream
	info          *netease.Stream         // what the current track streams
	stemMix       atomic.Pointer[StemMix] // the stems to play, if they are this song's
	stemsPlaying  atomic.Bool             // what plays now came from the stems
	fxChain       atomic.Pointer[effects.Chain]
	fxStage       atomic.Pointer[fxStage]
	headphone     atomic.Bool // crossfeed/ITD after a wide downmix
	spectrum      atomic.Pointer[spectrumCollector]
	fade          fader
	gain          float64         // the current track's normalizing gain
	loadingSource *preparedSource // phase notifications come only from the foreground load
	loading       bool
	playing       bool // what the listener wants: false while paused
	err           string
	gen           int  // counts loads, to drop the results of stale ones
	retried       bool // the song broke once, and was carried on from there

	// hearing is the song playing being heard, and hearingNext the one
	// after it: both on the main thread, as the queue is. fetching is the
	// song being fetched for hearingNext, used in mix diagnostics. The
	// shared preparation slot owns download deduplication.
	hearing     bool
	hearingNext bool
	fetching    int64

	// plan is the mix into the next song waited for, and next that song
	// opened and waiting for it; ready is handed to loadSkipping as the
	// mix begins.
	plan       *mixPlan
	next       *incoming
	ready      *incoming
	preparing  bool
	preparedAt time.Time     // when the next song began to be opened
	prepareID  int           // counts opens, to drop the one given up on
	mixTries   int           // how often the next song was opened for the plan
	mixWaited  time.Time     // when waiting for the next song to be here began
	mixSaid    time.Time     // when that was last said
	mixSwap    time.Duration // how long the low end of the song leaving takes to go
	split      *split        // the song playing, in its two bands
	st         *stretch      // and its tempo, as a mix stretches it
	mixAlive   bool          // whether the watcher of the plan is running
	mixStop    chan struct{}
	mixFade    time.Duration // how long the song leaving fades, as a mix begins
	mixGain    float64       // the gain it fades from
	mixIn      time.Duration // how long the song coming in fades in
	mixTrim    float64       // the level it comes in at, against its own
	// leaving is the song a mix left behind, still playing out, and
	// leaveGain the gain of its own song, which the volume turns down.
	leaving   *audio.Player
	leaveFade *fader
	leaveGain float64

	lyricSource  string
	lyrics       []lyrics.Line
	lyricsLoaded bool

	// pending holds a seek asked for while the track loads.
	pending time.Duration
	// A seek playing fades out, then lands, then fades in: meanwhile the
	// position is where it goes.
	seeking bool
	seekTo  time.Duration
	seekGen int
	// timelineJump counts visible discontinuities without cancelling audio tasks.
	timelineJump int
	// The seek itself waits for the bytes, off the thread that draws, and
	// one at a time: seeks asked for meanwhile leave the last one's target,
	// so that the jump that lands last is the one asked for last.
	seekMu   sync.Mutex
	seekJob  *seekJob
	seekBusy bool
}

type queueHistoryEntry struct {
	ID    uint64        `json:"id"`
	Track netease.Track `json:"track"`
}

// seekJob is a jump asked for, kept until the bytes for it are there.
type seekJob struct {
	t      time.Duration
	gen    int
	out    *audio.Player
	paused bool
}

func New(post func(func())) *Player {
	p := &Player{post: post, at: -1, volume: 0.8, gain: 1}
	// Music, mixed far enough ahead to play on while macOS keeps the app
	// waiting, as it does while its appearance changes.
	audio.SetLatency(audio.LatencyPlayback)
	// The media keys, and the controls of Control Center.
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		switch cmd {
		case mygo.MediaPlay, mygo.MediaPause:
			if (cmd == mygo.MediaPlay) != p.playing {
				p.TogglePlay()
			}
		case mygo.MediaNext:
			p.Next()
		case mygo.MediaPrevious:
			p.Prev()
		case mygo.MediaSeek:
			p.Seek(pos)
		}
		p.post(func() {})
	})
	return p
}

// sync shows the system, and Changed, where playback is.
func (p *Player) sync() {
	p.observePlaybackReport(p.report.clock())
	if p.MediaChanged != nil {
		defer p.MediaChanged()
	}
	if p.Changed != nil {
		defer p.Changed()
	}
	if p.track == nil {
		mygo.NowPlaying.Clear()
		return
	}
	state := mygo.PlaybackPaused
	if p.playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.SetPlayback(state, p.Position())
}

// announce shows the system the track, and its cover once loaded.
func (p *Player) announce(t *netease.Track, artwork []byte) {
	if p.MediaChanged != nil {
		defer p.MediaChanged()
	}
	state := mygo.PlaybackPaused
	if p.playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:    t.Name,
		Artist:   t.ArtistNames(),
		Album:    t.Album.Name,
		Artwork:  artwork,
		Duration: p.Duration(),
		Position: p.Position(),
		State:    state,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	})
}

// broke carries on from where a song's bytes stopped short: once, from the
// position reached, and then it says so, rather than going on to the next
// song as if the song had ended.
func (p *Player) broke(err error) {
	playbackLog("playback-interrupted gen=%d retried=%t %s", p.gen, p.retried, safePlaybackError(err))
	from := p.Position()
	if d := p.Duration(); d > 0 {
		from = min(from, max(0, d-time.Second))
	}
	if !p.retried && from >= 0 {
		p.loadPlay(p.at, 0, p.playing, from, false, true)
		// Loading starts afresh, and takes this with it.
		p.retried = true
		return
	}
	p.err = "网络断了，这首歌没能播完"
	if p.localOnly {
		p.err = localPlaybackError
	}
	p.playing = false
	p.sync()
}

func (p *Player) ended() {
	p.queueTrace("ended", 0, 0)
	p.report.finish(p.report.clock(), true)
	if p.repeat == RepeatOne {
		p.timelineJump++
		if p.out != nil {
			p.repeatPlay()
			p.out.Seek(0)
			p.out.Play()
			p.observePlaybackReport(p.report.clock())
		}
		return
	}
	if len(p.queue) <= 1 && p.feed != nil {
		p.awaitFeed(false)
		return
	}
	if len(p.queue) <= 1 && p.repeat == RepeatOff {
		p.finished = true
		p.playing = false
		p.clearSpectrum()
		p.sync()
		return
	}
	p.advanceToNext(false)
}

// PlayQueue replaces the queue and starts at the selected row. The selected
// entry becomes the first item; prior rows are retained only for a RepeatAll round.
func (p *Player) PlayQueue(tracks []netease.Track, start int) {
	p.playQueue(tracks, start, false)
}

// PlayLocalQueue replaces the queue and never opens online audio for it.
func (p *Player) PlayLocalQueue(tracks []netease.Track, start int) {
	p.playQueue(tracks, start, true)
}

func (p *Player) LocalOnly() bool { return p.localOnly }

func (p *Player) playQueue(tracks []netease.Track, start int, localOnly bool) {
	if len(tracks) == 0 {
		return
	}
	p.endRadio()
	p.dropPreparation()
	p.localOnly = localOnly
	if p.QueueChanged != nil {
		p.QueueChanged(localOnly)
	}
	start = min(max(start, 0), len(tracks)-1)
	p.queueRevision++
	p.source = slices.Clone(tracks)
	p.sourceIDs = make([]uint64, len(tracks))
	for i := range p.sourceIDs {
		p.sourceIDs[i] = p.newQueueID()
	}
	p.round = slices.Clone(p.sourceIDs)
	if p.shuffle {
		rand.Shuffle(len(p.round), func(i, j int) { p.round[i], p.round[j] = p.round[j], p.round[i] })
		if at := slices.Index(p.round, p.sourceIDs[start]); at > 0 {
			p.round[0], p.round[at] = p.round[at], p.round[0]
		}
	} else if start > 0 {
		p.round = append(slices.Clone(p.sourceIDs[start:]), p.sourceIDs[:start]...)
	}
	p.roundAt = 0
	p.queue, p.queueIDs = nil, nil
	for _, id := range p.round {
		if p.shuffle || slices.Index(p.sourceIDs, id) >= start {
			// In normal mode, selection starts at the chosen track and proceeds
			// to the end. In shuffle mode, round already begins with it.
			p.appendQueueEntry(id)
		}
	}
	p.history = nil
	p.identityOrder()
	p.loadWith(0, 0, true, 0, true)
}

// PlayRadio plays tracks in their order, then goes on with those feed
// gives as the queue nears its end, until something else is played. The
// radio's name says which it is. feed calls got on the main thread.
func (p *Player) PlayRadio(name string, tracks []netease.Track, feed func(got func([]netease.Track))) {
	if len(tracks) == 0 {
		return
	}
	shuffle := p.shuffle
	p.shuffle = false
	p.PlayQueue(tracks, 0)
	p.shuffle = shuffle
	p.AttachRadio(name, feed)
}

// RadioFrom makes the track playing the first of a radio's queue, which
// goes on with tracks, then with those feed gives: without starting it
// over.
func (p *Player) RadioFrom(name string, tracks []netease.Track, feed func(got func([]netease.Track))) {
	p.dropPreparation()
	p.disarmMix()
	if p.track == nil {
		return
	}
	p.queueRevision++
	p.queue, p.queueIDs = nil, nil
	p.source, p.sourceIDs, p.round, p.history = nil, nil, nil, nil
	p.appendQueueTrack(*p.track)
	p.appendTracks(tracks)
	p.identityOrder()
	p.AttachRadio(name, feed)
}

// AttachRadio makes the queue the radio name's, which feed goes on with,
// as after restoring a session that played it.
func (p *Player) AttachRadio(name string, feed func(got func([]netease.Track))) {
	p.endRadio()
	p.radio, p.feed = name, feed
	p.refill()
}

// EndRadio stops the radio playing: the song playing plays on, but the
// songs the radio queued after it go, and it adds no more.
func (p *Player) EndRadio() {
	defer p.RefreshPreparation()
	if p.radio == "" && p.feed == nil {
		return
	}
	p.disarmMix()
	awaiting := p.awaiting
	p.endRadio()
	if len(p.queue) > 1 {
		p.queueRevision++
		p.queue, p.queueIDs = p.queue[:1], p.queueIDs[:1]
		p.source, p.sourceIDs, p.round = slices.Clone(p.queue), slices.Clone(p.queueIDs), slices.Clone(p.queueIDs)
		p.roundAt = 0
		p.identityOrder()
		p.history = nil
	}
	if awaiting {
		// At its end, waiting for more: nothing plays on.
		p.playing = false
		p.sync()
	}
}

func (p *Player) endRadio() {
	p.radioGen++
	p.radio, p.feed, p.feeding, p.awaiting, p.awaitManual = "", nil, false, false, false
}

// Radio returns the name of the radio playing, or "".
func (p *Player) Radio() string { return p.radio }

// refill asks the radio for more once the queue is near its end.
func (p *Player) refill() {
	if p.feed == nil || p.feeding || len(p.queue) > 2 {
		return
	}
	p.feeding = true
	gen := p.radioGen
	p.feed(func(more []netease.Track) {
		if gen != p.radioGen {
			return
		}
		p.feeding = false
		p.appendTracks(more)
		switch {
		case !p.awaiting:
		case len(p.queue) > 1:
			manual := p.awaitManual
			p.awaiting, p.awaitManual = false, false
			p.advanceToNext(manual)
		default:
			// The radio has nothing more: it stops at its end.
			p.awaiting, p.playing, p.awaitManual = false, false, false
			p.err = "电台暂时没有更多歌曲"
			p.sync()
		}
	})
}

// awaitFeed waits at the end of a radio's queue for what its feed gives.
func (p *Player) awaitFeed(manual bool) {
	p.awaitManual = manual || p.awaiting && p.awaitManual
	p.awaiting = true
	p.refill()
}

// appendTracks adds new radio results in feed order, without duplicating tracks.
func (p *Player) appendTracks(tracks []netease.Track) {
	for _, t := range tracks {
		found := false
		for _, existing := range p.source {
			if sameTrack(existing, t) {
				found = true
				break
			}
		}
		if !found {
			p.appendQueueTrack(t)
		}
	}
	p.identityOrder()
	p.RefreshPreparation()
}

func (p *Player) appendQueueTrack(t netease.Track) uint64 {
	id := p.newQueueID()
	p.queue = append(p.queue, t)
	p.queueIDs = append(p.queueIDs, id)
	p.source = append(p.source, t)
	p.sourceIDs = append(p.sourceIDs, id)
	p.round = append(p.round, id)
	return id
}

func (p *Player) appendQueueEntry(id uint64) {
	if i := p.sourceIDIndex(id); i >= 0 {
		p.queue = append(p.queue, p.source[i])
		p.queueIDs = append(p.queueIDs, id)
	}
}

func (p *Player) rebuildForMode() {
	if len(p.queue) == 0 {
		p.history = nil
		return
	}
	current := p.queueIDs[0]
	p.history = nil
	p.queue, p.queueIDs = nil, nil
	p.appendQueueEntry(current)
	for _, id := range p.round {
		if id != current {
			p.appendQueueEntry(id)
		}
	}
	// A mode change starts a new round from the visible current-first order.
	// Keeping the old round here can make its prefix reappear ahead of the
	// current track and can duplicate IDs when the queue suffix is synchronized.
	p.round = slices.Clone(p.queueIDs)
	p.roundAt = 0
	p.identityOrder()
	p.queueRevision++
}

func (p *Player) restoreRound() {
	p.queue, p.queueIDs = nil, nil
	for _, id := range p.round {
		p.appendQueueEntry(id)
	}
	p.roundAt = 0
	p.identityOrder()
}

func (p *Player) advanceToNext(manual bool) {
	p.queueTrace("advance-next", 0, 0)
	if len(p.queue) == 0 {
		return
	}
	if len(p.queue) == 1 {
		if p.feed != nil {
			if manual {
				p.stop()
			}
			p.awaitFeed(manual)
			return
		}
		if p.repeat == RepeatAll {
			p.rememberCurrent()
			p.restoreRound()
			p.queueRevision++
			p.loadWith(0, 0, true, 0, manual)
			return
		}
		if manual {
			p.stop()
			p.firstMix = nil
			p.playing = false
			p.sync()
		}
		return
	}
	p.rememberCurrent()
	p.dropQueueHead()
	p.transitionDir = 1
	p.queueRevision++
	p.loadWith(0, 0, true, 0, manual)
}

// shuffleOrder shuffles the round while keeping its first entry fixed.
func (p *Player) shuffleOrder(first uint64) {
	if len(p.round) < 2 {
		return
	}
	start := slices.Index(p.round, first)
	if start < 0 {
		start = 0
	}
	p.round[0], p.round[start] = p.round[start], p.round[0]
	rand.Shuffle(len(p.round)-1, func(i, j int) {
		i++
		j++
		p.round[i], p.round[j] = p.round[j], p.round[i]
	})
}

func (p *Player) ToggleShuffle() { p.SetMode(!p.shuffle, p.repeat) }

func (p *Player) CycleRepeat() { p.SetMode(p.shuffle, (p.repeat+1)%3) }

// SetMode applies a combined playback mode with one queue rebuild.
func (p *Player) SetMode(shuffle bool, repeat RepeatMode) {
	if p.shuffle == shuffle && p.repeat == repeat {
		return
	}
	defer p.RefreshPreparation()
	defer p.disarmMix()
	defer p.rebuildForMode()
	changed := p.shuffle != shuffle
	p.shuffle, p.repeat = shuffle, repeat
	if !changed {
		return
	}
	if len(p.queue) == 0 {
		p.history = nil
		return
	}
	current := p.queueIDs[0]
	if p.shuffle {
		p.shuffleOrder(current)
	} else {
		p.round = slices.Clone(p.sourceIDs)
		if at := slices.Index(p.round, current); at > 0 {
			p.round = append(slices.Clone(p.round[at:]), p.round[:at]...)
		}
	}
}

// Current returns the track playing or loading, or nil.
func (p *Player) Current() *netease.Track { return p.track }

// Queue returns the tracks queued, in the order they were given.
func (p *Player) Queue() []netease.Track { return p.queue }

// Playing reports what the listener wants: false while paused.
func (p *Player) Playing() bool { return p.playing }

// Loading reports whether the current track is still loading or waiting for
// the Android output device to recover.
func (p *Player) Loading() bool { return p.loading || p.awaiting || p.RecoveringOutput() }

// RecoveringOutput reports a device failure, not a failed stream or source.
func (p *Player) RecoveringOutput() bool {
	return runtime.GOOS == "android" && p.playing && p.out != nil && audio.Err() != nil
}

// LoadingStatus describes the foreground load, including a promoted preload.
func (p *Player) LoadingStatus() string {
	if p.RecoveringOutput() {
		return "正在恢复音频输出…"
	}
	if p.loading && p.loadingSource != nil {
		if status := p.loadingSource.currentStatus(); status != "" {
			return status
		}
	}
	return "正在缓冲…"
}

func (p *Player) watchLoadingSource(src *preparedSource) {
	if p.loadingSource != nil {
		p.loadingSource.watchStatus(nil)
	}
	p.loadingSource = src
	if src != nil {
		src.watchStatus(func() {
			// post schedules a redraw. LoadingStatus reads the current
			// foreground source, never a status captured by an old job.
			p.post(func() {})
		})
	}
}

// Ready reports whether the current track has loaded, to play.
func (p *Player) Ready() bool { return p.out != nil }

// Err returns why the current track did not play, or "".
func (p *Player) Err() string { return p.err }

// Stream returns what the current track streams, once loaded, or nil.
func (p *Player) Stream() *netease.Stream { return p.info }

func (p *Player) Shuffle() bool      { return p.shuffle }
func (p *Player) Repeat() RepeatMode { return p.repeat }

// Lyrics returns the current track's lyrics, and whether they have loaded.
func (p *Player) Lyrics() ([]lyrics.Line, bool) { return p.lyrics, p.lyricsLoaded }

// LyricsSource is committed atomically with Lyrics, including after fallback.
func (p *Player) LyricsSource() string { return p.lyricSource }

// TimelineVersion changes on a load or explicit jump, even within the same song.
// Views use it to discard effects tied to the old audio position.
func (p *Player) TimelineVersion() (load, seek int) { return p.gen, p.timelineJump }

// Downloaded returns the share of the current track downloaded so far, or
// false before it has started to.
func (p *Player) Downloaded() (float64, bool) {
	if p.stream == nil {
		return 0, false
	}
	dl, _ := p.stream.source()
	if dl == nil {
		// The stems are files here already, and so is the song.
		return 1, true
	}
	return dl.Progress(), true
}

// Audio is the current track's sound decoded apart from what plays, as
// OpenAudio opens it: interleaved at the source's real channel count and
// rate, read as it downloads.
type Audio interface {
	SampleRate() int
	Channels() int
	Read(dst []float32) (int, error)
	// SetPosition goes to a frame, of SampleRate a second.
	SetPosition(frame int64) error
	Close() error
}

// OpenAudio opens the current track's sound again, for decoding apart
// from what plays, as for transcribing an episode. It reads the same
// download, waiting for what has not come in, and fails once the track
// changes. It works on any goroutine once opened; close it when done.
func (p *Player) OpenAudio() (Audio, error) {
	if p.stream == nil || p.track == nil {
		return nil, errors.New("player: nothing loaded")
	}
	dl, _ := p.stream.source()
	if dl == nil {
		return nil, errors.New("player: nothing loaded")
	}
	return openShared(dl, p.track.Duration)
}

// PlayOrder returns visible queue indices; the current track is always row zero.
func (p *Player) PlayOrder() ([]int, int) { return p.order, p.at }

func (p *Player) Next() {
	p.queueTrace("next-request", 0, 0)
	p.advanceToNext(true)
}

// Prev restores the last departed entry and makes the current entry the next one.
func (p *Player) Prev() {
	p.queueTrace("previous-request", 0, 0)
	if len(p.queue) == 0 {
		return
	}
	if len(p.history) == 0 {
		p.loadWith(0, 0, true, 0, true)
		return
	}
	previous := p.history[len(p.history)-1]
	p.history = p.history[:len(p.history)-1]
	current, currentID := p.queue[0], p.queueIDs[0]
	p.queue = slices.Delete(p.queue, 0, 1)
	p.queueIDs = slices.Delete(p.queueIDs, 0, 1)
	p.queue = slices.Insert(p.queue, 0, previous.Track, current)
	p.queueIDs = slices.Insert(p.queueIDs, 0, previous.ID, currentID)
	p.identityOrder()
	p.syncRoundSuffix()
	p.transitionDir = -1
	p.queueRevision++
	p.disarmMix()
	p.loadWith(0, 0, true, 0, true)
}

// TransitionDirection returns the most recent navigation direction for cover motion.
func (p *Player) TransitionDirection() int { return p.transitionDir }

// TogglePlay pauses, fading out, or plays, fading in.
func (p *Player) TogglePlay() {
	if p.out == nil {
		switch {
		case p.loading:
			// It plays once loaded, or not.
			p.playing = !p.playing
			p.sync()
		case len(p.order) > 0:
			p.loadPlay(max(p.at, 0), 0, true, p.pending, true, p.firstMix != nil)
		}
		return
	}
	out := p.out
	if p.playing {
		p.playing = false
		// A mix waits for a song that plays: it goes, and the song it was
		// crossing into plays on alone.
		p.disarmMix()
		p.endLeave()
		p.fade.fade(0, fadeOut, func() {
			p.post(func() {
				if p.out == out && !p.playing {
					out.Pause()
					p.sync()
				}
			})
		})
		p.sync()
		return
	}
	p.playing = true
	p.armMix()
	if !p.seeking && !out.Playing() {
		if p.finished {
			p.repeatPlay()
			p.timelineJump++
			out.Seek(0)
		}
		out.Play()
	}
	p.fade.fade(1, fadeIn, nil)
	p.sync()
}

// seekGap is how long a seek waits for what plays to fade out, which the
// audio player does over 5 ms, as it pauses: within the next buffer or
// two it sends the system.
const seekGap = 30 * time.Millisecond

// Seek moves to t. Playing, it pauses and plays again around the jump,
// which the audio player fades over a few milliseconds, rather than
// cutting from one sound to the other with a click.
func (p *Player) Seek(t time.Duration) {
	p.timelineJump++
	p.clearSpectrum()
	if p.out == nil {
		p.pending = t
		return
	}
	// A song a mix left behind goes: the listener has moved away from where
	// the two crossed, and its outro is not theirs to hear now.
	p.endLeave()
	out := p.out
	// Paused, it jumps at once; but a seek on its way paused it only for
	// the jump, and this one takes its place, playing on from there.
	paused := !out.Playing() && !p.seeking
	p.seekGen++
	gen := p.seekGen
	p.seeking, p.seekTo = true, t
	if !paused {
		out.Pause()
	}
	p.seekMu.Lock()
	busy := p.seekBusy
	p.seekJob, p.seekBusy = &seekJob{t: t, gen: gen, out: out, paused: paused}, true
	p.seekMu.Unlock()
	if !busy {
		go p.seeks()
	}
	p.sync()
}

// seeks lands the jumps asked for, one at a time, as the bytes for them
// come: a stream still coming in holds a jump for as long as the download
// takes, and not the thread that draws.
func (p *Player) seeks() {
	for {
		p.seekMu.Lock()
		job := p.seekJob
		p.seekJob = nil
		if job == nil {
			p.seekBusy = false
			p.seekMu.Unlock()
			return
		}
		p.seekMu.Unlock()
		if !job.paused {
			time.Sleep(seekGap)
		}
		job.out.Seek(job.t)
		p.post(func() {
			// Asked again meanwhile: that jump has the song from here on.
			if job.gen != p.seekGen || p.out != job.out {
				return
			}
			p.seeking = false
			// Play may have been pressed after a seek started while paused.
			if p.playing || (!job.paused && !p.fade.silent()) {
				job.out.Play()
			}
			p.sync()
			p.armMix()
		})
	}
}

func (p *Player) SetVolume(v float64) {
	p.volume = v
	p.applyGain()
}

// applyGain sets the volume of what plays: the listener's, which the ear
// hears in powers, and the track's gain, if normalizing.
func (p *Player) applyGain() {
	p.fade.setGain(p.effectiveGain())
	if p.leaving != nil && p.leaveFade != nil {
		// The song leaving a mix plays at the gain of its own song, but
		// the listener's volume is theirs to change while it goes.
		p.leaveFade.setGain(p.volume * p.volume * p.leaveGain)
	}
}

// effectiveGain is the gain the song playing plays at: the listener's
// volume, heard in powers, and the song's own, if normalizing.
func (p *Player) effectiveGain() float64 { return p.volume * p.volume * p.playedGain() }

// playedGain is the gain frozen before this song started, independent of
// setting changes that apply only to the next song.
func (p *Player) playedGain() float64 {
	if p.normalizing {
		return p.gain
	}
	return 1
}

// gainFor is the gain a song would play at over its own, as normalizing
// would bring it.
func (p *Player) gainFor(st *netease.Stream) float64 {
	if p.Normalize != nil && p.Normalize() {
		return normGain(st)
	}
	return 1
}

// normPreamp lifts normalized tracks, which NetEase brings to the quiet
// loudness of ReplayGain, nearer to how loud music plays elsewhere.
const normPreamp = 4

// normGain is the gain that brings a track as loud as others, as NetEase
// measured it, but never so loud that its peaks would clip.
func normGain(st *netease.Stream) float64 {
	if st == nil || st.Gain == 0 && st.Peak == 0 {
		return 1
	}
	g := math.Pow(10, (st.Gain+normPreamp)/20)
	if st.Peak > 0 {
		g = min(g, 1/st.Peak)
	}
	return g
}

func (p *Player) Position() time.Duration {
	switch {
	case p.out == nil:
		return p.pending
	case p.seeking:
		return p.seekTo
	}
	return p.out.Position()
}

func (p *Player) Duration() time.Duration {
	if d := p.localDuration(); d > 0 {
		return d
	}
	if p.track == nil {
		return 0
	}
	return p.track.Length()
}

// Levels returns the spectrum of what plays now.
func (p *Player) Levels() ([Bands]float32, bool) {
	if p.stream == nil || p.out == nil || !p.playing {
		return [Bands]float32{}, false
	}
	_, spec := p.stream.source()
	if spec == nil {
		return [Bands]float32{}, false
	}
	frame := int64(p.Position().Seconds() * float64(p.stream.SampleRate()))
	return spec.at(frame)
}

func (p *Player) stop() {
	p.report.observe(p.report.clock(), false)
	p.watchLoadingSource(nil)
	if p.lyricCancel != nil {
		p.lyricCancel()
		p.lyricCancel = nil
		p.lyricRequest++
	}
	// A song left behind by an earlier mix goes now, if it still plays.
	p.endLeave()
	if out := p.out; out != nil {
		if p.mixFade > 0 {
			// A mix: the song leaving plays on under the one coming in,
			// fading out as equal in power as it fades in, and its low
			// end goes first, over a bar, so that its kick and bass line
			// are out of the way of the ones arriving. Its gain is read
			// here, before this one's: the listener's volume turns the
			// song leaving down as it goes.
			p.leaveGain = p.playedGain()
			p.fadeOutSong(out, p.mixGain, p.mixFade)
			if p.split != nil {
				p.split.cut(p.mixSwap)
			}
		} else {
			// Paused first, it fades out over a few milliseconds, rather
			// than stopping with a click.
			out.Pause()
			time.AfterFunc(100*time.Millisecond, out.Close)
		}
	}
	p.mixFade = 0
	p.out, p.stream, p.info, p.split, p.st = nil, nil, nil, nil, nil
	if f := p.fxStage.Load(); f != nil {
		f.collecting.Store(false)
	}
	p.fxStage.Store(nil)
	p.clearSpectrum()
	p.seeking = false
	p.fade.attach(nil, 1)
}

// startLyrics runs the selected source chain for this track and drops stale results.
func (p *Player) startLyrics(t netease.Track, gen int) {
	if p.lyricCancel != nil {
		p.lyricCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.lyricCancel = cancel
	p.lyricRequest++
	req := p.lyricRequest
	track := p.track
	resolve := p.ResolveLyrics
	if p.localOnly && t.Ref.Source.Private() {
		resolve = nil
	}
	go func() {
		var result lyricsource.Result
		var err error
		if resolve != nil {
			result, err = resolve(ctx, t)
		} else if t.CatalogID() > 0 {
			var lrc, trans, yrc string
			lrc, trans, yrc, err = fetchLyrics(t.CatalogID())
			if err == nil {
				result = lyricsource.Result{Source: lyricsource.NetEase, Lines: lyrics.Build(lrc, trans, yrc)}
			}
		}
		p.post(func() {
			defer cancel()
			if gen == p.gen && req == p.lyricRequest && p.track == track && ctx.Err() == nil {
				if err != nil {
					result = lyricsource.Result{}
				}
				p.lyrics, p.lyricSource = result.Lines, result.Source
				p.lyricsLoaded = true
				p.lyricCancel = nil
			}
		})
	}()
}

// RefreshLyrics re-runs provider selection for the current track without reloading audio.
func (p *Player) RefreshLyrics() {
	if p.track == nil {
		if p.lyricCancel != nil {
			p.lyricCancel()
			p.lyricCancel = nil
		}
		p.lyricRequest++
		p.lyrics, p.lyricSource = nil, ""
		p.lyricsLoaded = true
		return
	}
	p.startLyrics(*p.track, p.gen)
}

func (p *Player) load(at int) {
	p.loadWith(at, 0, true, 0, true)
}

// loadSkipping loads the track at order[at], to play or not, from from,
// skipping those that cannot play: skipped of them so far.
func (p *Player) loadSkipping(at, skipped int, play bool, from time.Duration) {
	p.loadWith(at, skipped, play, from, false)
}

func (p *Player) loadWith(at, skipped int, play bool, from time.Duration, manual bool) {
	p.loadPlay(at, skipped, play, from, manual, false)
}

func (p *Player) loadPlay(at, skipped int, play bool, from time.Duration, manual, continuing bool) {
	if at < 0 || at >= len(p.order) || p.order[at] < 0 || p.order[at] >= len(p.queue) || p.order[at] >= len(p.queueIDs) {
		p.queueTrace("load-rejected-invalid-index", 0, 0)
		return
	}
	ctx := p.gainContext()
	budget := p.loadBudget(manual)
	t := p.queue[p.order[at]]
	if t.ID < 0 && p.LocalTrack != nil {
		if latest, ok := p.LocalTrack(t.ID); ok {
			t = latest
			p.queue[p.order[at]] = latest
		}
	}
	entryID := p.queueIDs[p.order[at]]
	started := time.Now()
	p.queueTrace("load-start", entryID, t.ID)
	key := p.preparationKey(t)
	normalized := key.normalize
	timer := p.calibrationTimer
	// A mix into this one comes ready, opened before its moment came.
	prep := p.ready
	p.ready = nil
	p.disarmMix()
	if prep != nil && (prep.entryID != entryID || prep.id != t.ID || streamOwner(prep.stream) != nil && prep.key != key) {
		// Not the song this one turned out to be.
		prep.out.Close()
		prep = nil
	}
	// The stems are the whole song: they play instead of its stream, and a
	// mix prepared for it is no use.
	useStems := false
	if mix := p.stemMix.Load(); mix != nil && mix.TrackID == t.ID {
		useStems = true
		if prep != nil {
			prep.out.Close()
			prep = nil
		}
	}
	if prep == nil {
		p.mixIn, p.mixTrim = 0, 1
	}
	if p.prepared != nil && p.prepared.key == key && p.prepared.source.failed() {
		p.queueTrace("failed-preload-reopen", entryID, t.ID)
		p.dropPreparation()
	}
	var src *preparedSource
	if p.prepared != nil && p.prepared.key == key {
		src = p.prepared.source
		p.prepared = nil // ownership moves to this load, not a second download
	} else if prep != nil {
		src = streamOwner(prep.stream)
		if src != nil {
			src.retain()
		}
	} else {
		src = p.prepareSource(t, key, nil)
	}
	p.dropPreparation()
	if src != nil {
		src.promote()
	}
	p.stop()
	p.stemsPlaying.Store(false)
	p.gen++
	gen := p.gen
	p.at = at
	p.track = &t
	if !continuing {
		p.newPlay(t)
	}
	p.loading, p.playing, p.err = true, play, ""
	if runtime.GOOS == "android" {
		p.watchLoadingSource(src)
	}
	p.retried = false
	p.awaiting, p.awaitManual = false, false
	p.lyrics, p.lyricsLoaded, p.lyricSource = nil, false, ""
	p.pending = from
	p.announce(&t, nil)
	p.refill()

	if !key.localOnly || t.ID < 0 {
		go func() {
			cover, err := fetchCover(netease.Sized(t.Album.PicURL, 600))
			if err == nil {
				p.post(func() {
					if gen == p.gen {
						p.announce(&t, cover)
					}
				})
			}
		}()
	}
	// A local queue keeps its audio off the network, not its words: a
	// downloaded file's lyrics are still the source's to give.
	p.startLyrics(t, gen)
	go func() {
		if src != nil {
			defer src.release()
			defer src.measureCancel()
		}
		var info *netease.Stream
		var s stream
		var err error
		if prep != nil {
			info, s = prep.info, prep.stream
		} else {
			info, s, err = src.lease(ctx)
		}
		gain := 1.0
		if err == nil {
			gain = freezeGain(ctx, src, info, normalized, budget, timer)
			loudLog("frozen track=%d normalized=%v gain=%.5f", t.ID, normalized, gain)
		}
		if err == nil {
			err = ctx.Err()
		}
		stems := false
		if err == nil && useStems {
			if mix := p.stemMix.Load(); mix != nil {
				if st, serr := openStems(mix); serr == nil {
					s.Close()
					s = st
					stems = true
				} else {
					loudLog("could not open the stems of %d: %v", t.ID, serr)
				}
			}
		}
		p.post(func() {
			if gen != p.gen || p.queueIDIndex(entryID) < 0 || at == 0 && (len(p.queueIDs) == 0 || p.queueIDs[0] != entryID) {
				p.queueTrace("load-result-stale", entryID, t.ID)
				// This result owns only its decoder, never the new generation's mix.
				if prep != nil && prep.out != nil {
					prep.out.Close()
				} else if s != nil {
					s.Close()
				}
				return
			}
			p.loading = false
			p.watchLoadingSource(nil)
			if err != nil {
				p.queueTrace("load-failed-"+playbackErrorKind(err), entryID, t.ID)
				sourceLog("load-outcome gen=%d entry=%d track=%d title=%q origin=%s local_only=%t manual=%t elapsed_ms=%d %s", gen, entryID, t.ID, t.Name, trackRef(t).Source, key.localOnly, manual, time.Since(started).Milliseconds(), safePlaybackError(err))
				if prep != nil && prep.out != nil {
					prep.out.Close()
				} else if s != nil {
					s.Close()
				}
				p.mixIn, p.pending = 0, 0
				p.err = "这首歌加载失败，请重试"
				switch {
				case key.localOnly:
					p.err = localPlaybackError
				case isSongURLTemporary(err):
					p.err = "音源请求暂时失败，已重试，请稍后重试"
				case errors.Is(err, unlock.ErrNoAAC):
					p.err = "这首歌没有可用的 AAC 音源，暂时无法播放"
				case errors.Is(err, unlock.ErrNotFound):
					p.err = "这首歌暂时找不到可播放的音源"
				case errors.Is(err, netease.ErrUnavailable):
					if t.ProgramID != 0 {
						p.err = "这期节目需要购买才能收听"
					} else {
						p.err = "这首歌需要 VIP 才能播放"
					}
				}
				// A manual selection must never silently play a different song. Only the
				// single source verdict may skip: network, API and decoder failures are not
				// evidence that a song is unavailable.
				verdict := sourcepkg.ClassifyStreamError(err)
				if !key.localOnly && !manual && !p.retried && verdict.Skip && len(p.queue) > 1 {
					p.queueTrace("load-failure-skip", entryID, t.ID)
					p.rememberCurrent()
					p.dropQueueHead()
					p.queueRevision++
					p.loadWith(0, skipped+1, p.playing, 0, manual)
				} else {
					p.queueTrace("load-failure-hold-target", entryID, t.ID)
					p.playing = false
					p.sync()
				}
				return
			}
			playbackLog("load-outcome gen=%d entry=%d track=%d manual=%t elapsed_ms=%d result=ready", gen, entryID, t.ID, manual, time.Since(started).Milliseconds())
			p.stream, p.info = s, info
			p.stemsPlaying.Store(stems)
			p.queueTrace("load-ready", entryID, t.ID)
			p.gain, p.normalizing = gain, normalized
			if prep != nil && prep.out != nil {
				p.out, p.split, p.st = prep.out, prep.split, prep.st
				if prep.fx != nil {
					prep.fx.collecting.Store(true)
					p.fxStage.Store(prep.fx)
				}
			} else {
				p.st = newStretch(p.newFXStageForPlayer(s, true))
				p.split = newSplit(p.st)
				p.out = audio.NewPlayer(p.split)
			}
			// From its middle, as a session picked up again or a mix,
			// it fades in.
			level := 1.0
			if p.pending > 0 || p.mixIn > 0 {
				level = 0
			}
			p.fade.attach(p.out, level)
			p.applyGain()
			out := p.out
			out.WatchFirstMix(p.firstMix)
			out.OnEnd(func() {
				p.post(func() {
					if gen != p.gen || p.out != out {
						playbackLog("end-discarded gen=%d entry=%d track=%d", gen, entryID, t.ID)
						return
					}
					// The bytes stopping short is not the song ending: the
					// decoder reads both alike, and only this tells them.
					if err := s.Err(); err != nil {
						p.broke(err)
						return
					}
					playbackLog("audio-end gen=%d entry=%d track=%d position_ms=%d duration_ms=%d", gen, entryID, t.ID, p.Position().Milliseconds(), t.Duration)
					p.ended()
				})
			})
			if p.pending > 0 && prep == nil {
				p.out.Seek(p.pending)
			}
			p.pending = 0
			if p.playing {
				p.out.Play()
				if p.mixIn > 0 {
					p.fade.cross(1, p.mixTrim, p.mixIn, nil)
					p.mixIn, p.mixTrim = 0, 1
				} else {
					p.fade.fade(1, fadeIn, nil)
				}
			}
			p.sync()
			p.RefreshPreparation()
			p.HearAhead()
			p.armMix()
		})
	}()
}

// open opens track t's audio at level: kept in the cache, or else
// streamed into it, and kept once it has all come in.
func (p *Player) open(t netease.Track, level string) (*netease.Stream, stream, error) {
	return p.openOptions(t, level, p.Unlock != nil && p.Unlock(), p.YouTube != nil && p.YouTube())
}
func (p *Player) openOptions(t netease.Track, level string, unlockEnabled, youtube bool) (*netease.Stream, stream, error) {
	return p.openOptionsContext(context.Background(), t, level, unlockEnabled, youtube)
}
func (p *Player) openOptionsContext(ctx context.Context, t netease.Track, level string, unlockEnabled, youtube bool) (*netease.Stream, stream, error) {
	return p.openSourceContext(ctx, t, level, unlockEnabled, youtube, snapshotSourceLookup(p), nil)
}

func (p *Player) openSourceContext(ctx context.Context, t netease.Track, level string, unlockEnabled, youtube bool, lookup sourceLookup, report func(string)) (*netease.Stream, stream, error) {
	return p.openSourceContextRetry(ctx, t, level, unlockEnabled, youtube, lookup, report, true)
}

// openSourceContextRetry is the single playback entry into the stream
// boundary: cache, then resolver, then download/decode. A stale signed URL
// (HTTP 401/403/404/410) forgets the memoized resolution and tries once more,
// so link expiry becomes a source lookup rather than a dead song.
func (p *Player) openSourceContextRetry(ctx context.Context, t netease.Track, level string, unlockEnabled, youtube bool, lookup sourceLookup, report func(string), retryStale bool) (*netease.Stream, stream, error) {
	op := playbackOperation.Add(1)
	started := time.Now()
	stage := func(name string, err error) {
		sourceLog("source op=%d track=%d stage=%s elapsed_ms=%d %s", op, t.ID, name, time.Since(started).Milliseconds(), safePlaybackError(err))
	}
	ref := trackRef(t)
	sourceLog("source op=%d track=%d origin=%s quality=%s fallback_enabled=%t youtube_enabled=%t", op, t.ID, ref.Source, level, unlockEnabled, youtube)
	quality := qualityForLevel(level)
	// A kept YouTube track is only a fallback when both switches allow one:
	// turning unlocking off must not keep playing what it downloaded before.
	var dl *download
	var info *netease.Stream
	var ok bool
	var key streamMemoKey
	var meta cacheMeta
	var preferred sourcepkg.SourceID
	if lookup.credential != nil {
		preferred = ref.Source
	}
	// Private quality and authorization are instance-specific. Resolve them before selecting a cache entry.
	if lookup.allowed(ref.Source) && !ref.Source.Private() && ref.Source != sourcepkg.SourceBilibili && len(lookup.failedPrivate) == 0 {
		dl, info, ok = p.Cache.lookupProvider(ref, quality, unlockEnabled && youtube, preferred)
	}
	if ok {
		stage("cache-hit", nil)
	} else {
		stage("cache-miss", nil)
		order := ""
		if lookup.order != nil {
			order = lookup.order()
		}
		for _, failed := range lookup.failedPrivate {
			order += "|skip:" + string(failed)
		}
		key = p.streamMemoKey(t, level, unlockEnabled, youtube, order)
		resolver := newStreamResolver(p, t, level, unlockEnabled, youtube, lookup, report, op)
		resolved, err := p.resolveStream(ctx, key, resolver, streamRequest(t, level))
		stage("source-resolve", err)
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			if errors.Is(err, netease.ErrUnavailable) || errors.Is(err, unlock.ErrNotFound) {
				return nil, nil, err
			}
			return nil, nil, &playbackStageError{"source-url", err}
		}
		if resolved.Info.Source == sourcepkg.SourceLocal {
			id, e := strconv.ParseInt(strings.TrimPrefix(resolved.Info.Track.ID, "file:"), 10, 64)
			if e != nil {
				return nil, nil, e
			}
			return p.openForPlayback(ctx, netease.Track{ID: id, Duration: t.Duration}, preparationKey{localOnly: true}, lookup, report)
		}
		info = legacyStream(resolved)
		if info == nil || info.URL == "" && info.Path == "" {
			return nil, nil, &playbackStageError{"source-url", errors.New("empty stream response")}
		}
		meta = cacheMetaOf(ref, resolved)
		// Reuse the actual available level, which may be below the requested one.
		if info.Path == "" && info.Level != "" {
			actual := qualityForStreamLevel(info.Level, resolved.Info.Quality)
			if kept, cached, ok := p.Cache.lookupProvider(ref, actual, false, resolved.Info.Source); ok {
				if resolved.Info.Source.Private() && (info.Type != cached.Type || info.Level != cached.Level) {
					kept.Close()
				} else {
					dl = kept
					stage("actual-level-cache-hit", nil)
				}
			}
		}
		if dl == nil {
			if info.Path != "" {
				dl, err = p.Cache.openLocalRef(t.ID, info, meta, info.Path)
				stage("local-open", err)
				if err != nil {
					os.Remove(info.Path)
					return nil, nil, &playbackStageError{"local-open", err}
				}
			} else if info.Type == "m4a" {
				stage("download-start", nil)
				dl, err = p.Cache.fetchM4A(ctx, t.ID, info, meta, report)
				if err != nil {
					stage("download-m4a", err)
					if retryStale && staleStreamError(err) {
						p.forgetStream(key)
						return p.openSourceContextRetry(ctx, t, level, unlockEnabled, youtube, lookup, report, false)
					}
					if info.Provider.Private() {
						return p.privateMediaFailed(ctx, t, level, unlockEnabled, youtube, lookup, report, info, err)
					}
					return nil, nil, &playbackStageError{"download-m4a", err}
				}
			} else {
				stage("download-start", nil)
				if report != nil {
					report("正在缓冲音轨…")
				}
				dl = p.Cache.downloadRef(t.ID, info, meta)
				sourceLog("source op=%d track=%d download_op=%d", op, t.ID, dl.traceOp)
			}
		}
	}
	if report != nil && (ok || info.Path != "" || info.URL == "") {
		report("正在解码音轨…")
	}
	s, err := openStream(dl, t.Duration)
	if err != nil {
		// A decoder often returns EOF for an HTTP failure. Preserve the download's
		// actual error, rather than misdiagnosing the HTTP response as bad MP3.
		dl.mu.Lock()
		if dl.err != nil {
			err = dl.err
		}
		got, expected := dl.n, dl.size
		dl.mu.Unlock()
		stage("decode-open", err)
		sourceLog("source op=%d track=%d stage=decode-input bytes=%d expected=%d", op, t.ID, got, expected)
		dl.Close()
		if retryStale && !ok && staleStreamError(err) {
			p.forgetStream(key)
			stage("source-url-stale", err)
			return p.openSourceContextRetry(ctx, t, level, unlockEnabled, youtube, lookup, report, false)
		}
		if info.Provider.Private() {
			return p.privateMediaFailed(ctx, t, level, unlockEnabled, youtube, lookup, report, info, err)
		}
		return nil, nil, &playbackStageError{"decode-open", err}
	}
	if info.Provider.Private() {
		privateQuality(info, s)
	}
	p.Cache.keepM4ARef(t.ID, info, meta, dl)
	stage("decoder-ready", nil)
	sourceLog("source op=%d track=%d rate=%d channels=%d frames=%d", op, t.ID, s.SampleRate(), s.Channels(), s.Len())
	return info, s, nil
}

// staleStreamError reports a direct-URL response that a fresh resolution may
// fix: expired or revoked signed links, or a stream that is gone.
func staleStreamError(err error) bool {
	var httpErr *playbackHTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.code {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone:
			return true
		}
	}
	var response *netease.HTTPStatusError
	if errors.As(err, &response) {
		switch response.Status {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone:
			return true
		}
	}
	return false
}

// Session is where playback was left, to pick up again.
type Session struct {
	Queue     []netease.Track     `json:"queue"`
	Order     []int               `json:"order"`
	At        int                 `json:"at"`
	QueueIDs  []uint64            `json:"queue_ids,omitempty"`
	Source    []netease.Track     `json:"source,omitempty"`
	SourceIDs []uint64            `json:"source_ids,omitempty"`
	Round     []uint64            `json:"round,omitempty"`
	RoundAt   int                 `json:"round_at,omitempty"`
	History   []queueHistoryEntry `json:"history,omitempty"`
	Shuffle   bool                `json:"shuffle"`
	Repeat    RepeatMode          `json:"repeat"`
	Position  int64               `json:"position"` // milliseconds
	Radio     string              `json:"radio,omitempty"`
	LocalOnly bool                `json:"local_only,omitempty"`
}

// Session returns where playback is, or false with nothing queued.
func (p *Player) Session() (Session, bool) {
	if p.track == nil || p.at < 0 {
		return Session{}, false
	}
	return Session{
		Queue: slices.Clone(p.queue), Order: slices.Clone(p.order), At: p.at,
		QueueIDs: slices.Clone(p.queueIDs), Source: slices.Clone(p.source),
		SourceIDs: slices.Clone(p.sourceIDs), Round: slices.Clone(p.round),
		RoundAt: p.roundAt, History: slices.Clone(p.history),
		Shuffle: p.shuffle, Repeat: p.repeat,
		Position: p.Position().Milliseconds(), Radio: p.radio, LocalOnly: p.localOnly,
	}, true
}

// Restore picks up a session where it was left, paused, and loads its current entry.
func (p *Player) Restore(s Session) {
	n := len(s.Queue)
	if n == 0 || len(s.Order) != n || s.At < 0 || s.At >= n {
		return
	}
	seen := make([]bool, n)
	for _, i := range s.Order {
		if i < 0 || i >= n || seen[i] {
			return
		}
		seen[i] = true
	}
	p.dropPreparation()
	p.queueRevision++
	p.shuffle, p.repeat, p.localOnly = s.Shuffle, s.Repeat%3, s.LocalOnly
	p.history = slices.Clone(s.History)
	if len(s.QueueIDs) == n && len(s.Source) > 0 && len(s.SourceIDs) == len(s.Source) && len(s.Round) > 0 {
		p.queue, p.queueIDs = slices.Clone(s.Queue), slices.Clone(s.QueueIDs)
		p.source, p.sourceIDs = slices.Clone(s.Source), slices.Clone(s.SourceIDs)
		p.round, p.roundAt = slices.Clone(s.Round), s.RoundAt
		for _, id := range append(slices.Clone(p.queueIDs), p.sourceIDs...) {
			p.nextQueueID = max(p.nextQueueID, id)
		}
		p.identityOrder()
		p.loadSkipping(0, 0, false, time.Duration(s.Position)*time.Millisecond)
		return
	}
	// Legacy sessions stored a full playlist, a shuffled order and a cursor.
	// Convert them to current-first playback order and start with empty history.
	p.source = slices.Clone(s.Queue)
	p.sourceIDs = make([]uint64, n)
	for i := range p.sourceIDs {
		p.sourceIDs[i] = p.newQueueID()
	}
	legacyRound := make([]uint64, n)
	for i, row := range s.Order {
		legacyRound[i] = p.sourceIDs[row]
	}
	p.round = slices.Clone(legacyRound)
	p.roundAt = s.At
	p.queue, p.queueIDs = nil, nil
	for _, row := range s.Order[s.At:] {
		p.queue = append(p.queue, s.Queue[row])
		p.queueIDs = append(p.queueIDs, p.sourceIDs[row])
	}
	p.history = nil
	p.identityOrder()
	p.loadSkipping(0, 0, false, time.Duration(s.Position)*time.Millisecond)
}
