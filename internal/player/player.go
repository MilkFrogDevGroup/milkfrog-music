package player

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/analysis"
	"netease-music-mygo/internal/loudness"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/unlock"
)

// songURL and findStream are netease.SongURL and unlock.Find, which tests
// replace with fakes.
var (
	songURL     = netease.SongURL
	findStream  = unlock.Find
	fetchCover  = netease.Fetch
	fetchLyrics = netease.Lyrics
)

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
	// YouTube reports whether to search YouTube with yt-dlp, as the
	// settings say.
	YouTube func() bool
	// Cache keeps the songs played, if set.
	Cache *Cache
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
	ResolveLyrics func(context.Context, netease.Track) ([]lyrics.Line, error)
	lyricCancel   context.CancelFunc
	lyricRequest  uint64
	// Changed, if set, hears that what plays, where it is or whether it
	// plays changed.
	Changed func()

	queue         []netease.Track
	queueRevision uint64 // invalidates queued UI actions after structural edits
	order         []int  // the queue's indices in play order: shuffled or not
	at            int    // where in order the current track is, -1 for none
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

	track   *netease.Track
	out     *audio.Player
	stream  stream
	info    *netease.Stream // what the current track streams
	fade    fader
	gain    float64 // the current track's normalizing gain
	loading bool
	playing bool // what the listener wants: false while paused
	err     string
	gen     int  // counts loads, to drop the results of stale ones
	retried bool // the song broke once, and was carried on from there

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
	state := mygo.PlaybackPaused
	if p.playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:    t.Name,
		Artist:   t.ArtistNames(),
		Album:    t.Album.Name,
		Artwork:  artwork,
		Duration: t.Length(),
		Position: p.Position(),
		State:    state,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	})
}

// broke carries on from where a song's bytes stopped short: once, from the
// position reached, and then it says so, rather than going on to the next
// song as if the song had ended.
func (p *Player) broke(err error) {
	from := p.Position()
	if p.track != nil && p.track.Length() > 0 {
		from = min(from, p.track.Length()-time.Second)
	}
	if !p.retried && from >= 0 {
		p.loadSkipping(p.at, 0, p.playing, from)
		// Loading starts afresh, and takes this with it.
		p.retried = true
		return
	}
	p.err = "网络断了，这首歌没能播完"
	p.playing = false
	p.sync()
}

func (p *Player) ended() {
	if p.repeat == RepeatOne {
		p.timelineJump++
		p.out.Seek(0)
		p.out.Play()
		return
	}
	if p.at+1 >= len(p.order) && p.feed != nil {
		p.awaitFeed(false)
		return
	}
	if p.at+1 >= len(p.order) && p.repeat == RepeatOff {
		p.playing = false
		p.sync()
		return
	}
	p.advance(false)
}

// PlayQueue replaces the queue with tracks and plays the one at start.
func (p *Player) PlayQueue(tracks []netease.Track, start int) {
	if len(tracks) == 0 {
		return
	}
	p.endRadio()
	p.dropPreparation()
	start = min(max(start, 0), len(tracks)-1)
	p.queueRevision++
	p.queue = append([]netease.Track(nil), tracks...)
	p.order = make([]int, len(p.queue))
	for i := range p.order {
		p.order[i] = i
	}
	if p.shuffle {
		p.shuffleOrder(start)
		p.load(0)
		return
	}
	p.load(start)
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
	p.queue, p.order, p.at = []netease.Track{*p.track}, []int{0}, 0
	p.appendTracks(tracks)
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
	if p.at >= 0 && p.at+1 < len(p.order) {
		kept := make([]netease.Track, p.at+1)
		for i, k := range p.order[:p.at+1] {
			kept[i] = p.queue[k]
		}
		p.queueRevision++
		p.queue, p.order = kept, make([]int, len(kept))
		for i := range p.order {
			p.order[i] = i
		}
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
	if p.feed == nil || p.feeding || p.at < len(p.order)-2 {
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
		case p.at+1 < len(p.order):
			manual := p.awaitManual
			p.awaiting, p.awaitManual = false, false
			p.loadWith(p.at+1, 0, true, 0, manual)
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

// appendTracks adds tracks to the end of the queue, but those in it.
func (p *Player) appendTracks(tracks []netease.Track) {
	before := len(p.queue)
	defer func() {
		if len(p.queue) != before {
			p.queueRevision++
		}
	}()
	defer p.RefreshPreparation()
	in := make(map[int64]bool, len(p.queue))
	for _, t := range p.queue {
		in[t.ID] = true
	}
	for _, t := range tracks {
		if !in[t.ID] {
			in[t.ID] = true
			p.order = append(p.order, len(p.queue))
			p.queue = append(p.queue, t)
		}
	}
}

// shuffleOrder shuffles the order, with first first.
func (p *Player) shuffleOrder(first int) {
	rand.Shuffle(len(p.order), func(i, j int) { p.order[i], p.order[j] = p.order[j], p.order[i] })
	for i, v := range p.order {
		if v == first {
			p.order[0], p.order[i] = p.order[i], p.order[0]
		}
	}
}

func (p *Player) ToggleShuffle() {
	defer p.RefreshPreparation()
	defer p.disarmMix()
	p.shuffle = !p.shuffle
	if len(p.order) == 0 {
		return
	}
	p.queueRevision++
	cur := p.order[max(p.at, 0)]
	if p.shuffle {
		p.shuffleOrder(cur)
		p.at = 0
	} else {
		for i := range p.order {
			p.order[i] = i
		}
		p.at = cur
	}
}

func (p *Player) CycleRepeat() {
	p.repeat = (p.repeat + 1) % 3
	p.disarmMix()
	p.RefreshPreparation()
}

// Current returns the track playing or loading, or nil.
func (p *Player) Current() *netease.Track { return p.track }

// Queue returns the tracks queued, in the order they were given.
func (p *Player) Queue() []netease.Track { return p.queue }

// Playing reports what the listener wants: false while paused.
func (p *Player) Playing() bool { return p.playing }

// Loading reports whether the current track is still loading.
func (p *Player) Loading() bool { return p.loading || p.awaiting }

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
	return dl.Progress(), true
}

// Audio is the current track's sound decoded apart from what plays, as
// OpenAudio opens it: interleaved stereo at its rate, read as it
// downloads.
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
	return openShared(dl, p.track.Duration)
}

// PlayOrder returns the queue's indices in play order, and where the
// current track is among them, -1 for none.
func (p *Player) PlayOrder() ([]int, int) { return p.order, p.at }

func (p *Player) Next() { p.advance(true) }

func (p *Player) advance(manual bool) {
	if len(p.order) == 0 {
		return
	}
	at := p.at + 1
	if at >= len(p.order) {
		if p.feed != nil {
			p.stop()
			p.awaitFeed(manual)
			return
		}
		at = 0
	}
	p.loadWith(at, 0, true, 0, manual)
}

// Prev plays the track before this one, however far this one has played:
// once a few seconds in, going back to its start only kept the listener
// pressing twice.
func (p *Player) Prev() {
	if len(p.order) == 0 {
		return
	}
	at := p.at - 1
	if at < 0 {
		at = len(p.order) - 1
	}
	p.load(at)
}

// Jump plays the queue's track i.
func (p *Player) Jump(i int) {
	for k, v := range p.order {
		if v == i {
			p.load(k)
			return
		}
	}
}

// TogglePlay pauses, fading out, or plays, fading in.
func (p *Player) TogglePlay() {
	if p.out == nil {
		switch {
		case p.loading:
			// It plays once loaded, or not.
			p.playing = !p.playing
			p.sync()
		case len(p.order) > 0:
			p.loadWith(max(p.at, 0), 0, true, p.pending, true)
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
		if out.Position() >= out.Duration()-time.Second {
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
			if !job.paused && (p.playing || !p.fade.silent()) {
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
	frame := int64(p.Position().Seconds() * float64(p.stream.SampleRate()))
	return spec.at(frame)
}

func (p *Player) stop() {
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
	go func() {
		var lines []lyrics.Line
		var err error
		if resolve != nil {
			lines, err = resolve(ctx, t)
		} else {
			var lrc, trans, yrc string
			lrc, trans, yrc, err = fetchLyrics(t.ID)
			if err == nil {
				lines = lyrics.Build(lrc, trans, yrc)
			}
		}
		p.post(func() {
			defer cancel()
			if gen == p.gen && req == p.lyricRequest && p.track == track && ctx.Err() == nil {
				if err != nil {
					lines = nil
				}
				p.lyrics = lines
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
		p.lyrics = nil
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
	ctx := p.gainContext()
	budget := p.loadBudget(manual)
	t := p.queue[p.order[at]]
	key := p.preparationKey(t)
	normalized := key.normalize
	timer := p.calibrationTimer
	// A mix into this one comes ready, opened before its moment came.
	prep := p.ready
	p.ready = nil
	p.disarmMix()
	if prep != nil && (prep.id != t.ID || streamOwner(prep.stream) != nil && prep.key != key) {
		// Not the song this one turned out to be.
		prep.out.Close()
		prep = nil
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
	p.gen++
	gen := p.gen
	p.at = at
	p.track = &t
	p.loading, p.playing, p.err = true, play, ""
	p.retried = false
	p.awaiting, p.awaitManual = false, false
	p.lyrics, p.lyricsLoaded = nil, false
	p.pending = from
	p.announce(&t, nil)
	p.refill()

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
		p.post(func() {
			if gen != p.gen {
				// What this one brought into the next song goes with it: a
				// mix that never began must not fade the song after in.
				p.mixIn, p.mixTrim = 0, 1
				if s != nil {
					s.Close()
				}
				return
			}
			p.loading = false
			if err != nil {
				p.mixIn, p.pending = 0, 0
				p.err = err.Error()
				switch {
				case errors.Is(err, unlock.ErrNotFound):
					p.err = "这首歌暂时找不到可播放的音源"
				case errors.Is(err, netease.ErrUnavailable):
					if t.ProgramID != 0 {
						p.err = "这期节目需要购买才能收听"
					} else {
						p.err = "这首歌需要 VIP 才能播放"
					}
				}
				// Skip what cannot play, unless nothing in the queue can.
				if skipped+1 < len(p.order) {
					next := p.at + 1
					if next >= len(p.order) {
						next = 0
					}
					p.loadWith(next, skipped+1, p.playing, 0, manual)
				} else {
					p.playing = false
					p.sync()
				}
				return
			}
			p.stream, p.info = s, info
			p.gain, p.normalizing = gain, normalized
			if prep != nil && prep.out != nil {
				p.out, p.split, p.st = prep.out, prep.split, prep.st
			} else {
				p.st = newStretch(s)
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
			p.out.OnEnd(func() {
				p.post(func() {
					if gen != p.gen {
						return
					}
					// The bytes stopping short is not the song ending: the
					// decoder reads both alike, and only this tells them.
					if err := s.Err(); err != nil {
						p.broke(err)
						return
					}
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
	dl, info, ok := p.Cache.lookup(t.ID, level)
	if !ok {
		var err error
		info, err = songURL(t.ID, level)
		if err != nil && errors.Is(err, netease.ErrUnavailable) && t.ProgramID == 0 && unlockEnabled {
			info, err = p.unlockedOptions(t, level, youtube)
		}
		if err != nil {
			return nil, nil, err
		}
		// The song has the level it has, which may be under the one asked
		// for: a copy kept of that is the same song, and fetching it again
		// would only keep the same file.
		if info.Path == "" && info.Level != "" {
			if kept, _, ok := p.Cache.lookup(t.ID, info.Level); ok {
				dl = kept
			}
		}
		if dl == nil {
			if info.Path != "" {
				dl, err = p.Cache.openLocal(t.ID, info, info.Path)
				if err != nil {
					os.Remove(info.Path)
					return nil, nil, err
				}
			} else {
				dl = p.Cache.download(t.ID, info)
			}
		}
	}
	s, err := openStream(dl, t.Duration)
	if err != nil {
		dl.Close()
		return nil, nil, err
	}
	return info, s, nil
}

// unlocked asks another platform where t streams, as NetEase won't.
func (p *Player) unlocked(t netease.Track, level string) (*netease.Stream, error) {
	return p.unlockedOptions(t, level, p.YouTube != nil && p.YouTube())
}
func (p *Player) unlockedOptions(t netease.Track, level string, youtube bool) (*netease.Stream, error) {
	artists := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		artists[i] = a.Name
	}
	opts := unlock.Options{Dir: p.Cache.Dir()}
	opts.YouTube = youtube
	st, err := findStream(unlock.Query{
		Name: t.Name, Artists: artists, Duration: t.Length(),
	}, level, opts)
	if err != nil {
		return nil, err
	}
	return &netease.Stream{URL: st.URL, Path: st.Path, Size: st.Size, Type: st.Type, Level: st.Level}, nil
}

// Session is where playback was left, to pick up again.
type Session struct {
	Queue    []netease.Track `json:"queue"`
	Order    []int           `json:"order"`
	At       int             `json:"at"`
	Shuffle  bool            `json:"shuffle"`
	Repeat   RepeatMode      `json:"repeat"`
	Position int64           `json:"position"` // milliseconds
	Radio    string          `json:"radio,omitempty"`
}

// Session returns where playback is, or false with nothing queued.
func (p *Player) Session() (Session, bool) {
	if p.track == nil || p.at < 0 {
		return Session{}, false
	}
	return Session{
		Queue:    p.queue,
		Order:    p.order,
		At:       p.at,
		Shuffle:  p.shuffle,
		Repeat:   p.repeat,
		Position: p.Position().Milliseconds(),
		Radio:    p.radio,
	}, true
}

// Restore picks up a session where it was left, paused, and loads its
// track to play at once when asked.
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
	p.queue, p.order = s.Queue, s.Order
	p.shuffle, p.repeat = s.Shuffle, s.Repeat%3
	p.loadSkipping(s.At, 0, false, time.Duration(s.Position)*time.Millisecond)
}
