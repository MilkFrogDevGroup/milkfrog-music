package player

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"time"

	"github.com/egoist/mygo/audio"

	"milkfrog-music/internal/analysis"
	"milkfrog-music/internal/netease"
)

// A mix crosses one song into the next, as a DJ would: it begins on a
// phrase of the song playing, where its outro begins, and brings the next
// one in from a phrase before its own full energy, so that the two cross
// without either dipping and the new song arrives as the old one leaves.
//
// Both songs must have been heard, and the next one opened before the
// moment comes. Without either, the songs play one after the other, as
// they did before.
//
// While the two cross, the rest of the player keeps its own rules: seeking
// or playing another song cuts the crossing and lets the song left behind
// go, pausing does the same and pauses the one that came in, and a song
// repeating itself is never crossed into.

const (
	// mixConfidence is how much of what changes in both songs must fall on
	// their beats for a mix between them to be planned at all: songs that
	// were heard to have a beat fall at 0.15 and above, ones without fall
	// under 0.1.
	mixConfidence = 0.12
	// mixSure is where a mix is long: a shakier grid gets a short one.
	mixSure = 0.25
	// mixBars is how many bars the songs cross over, and mixShortBars when
	// a grid is less sure.
	mixBars      = 8.0
	mixShortBars = 4.0
	// mixTightBars is for songs whose beats do not line up: crossing them
	// briefly beats crossing them for half a minute.
	mixTightBars = 2.0
	// mixLate is how far past its moment a mix may still begin, as after
	// the main thread was busy.
	mixLate = 2 * time.Second
	// mixTempo is how far apart two songs' beats may be for one to be
	// stretched to the other: beyond it, the song is heard dragged.
	mixTempo = 0.08
	// mixSlide is how long the song leaving takes to come to the other's
	// tempo: a jump is heard as a stumble, a slide as a hand on a fader.
	mixSlide = 300 * time.Millisecond
	// mixGap is how far apart two keys may sit on the circle of fifths and
	// still cross over the whole of a long mix: a fourth is where chords
	// start to argue.
	mixGap = 4
	// mixForce is how long a song coming in to be heard holds the opening
	// of it for the mix: a mix into it beats fetching it twice, and either
	// beats no mix at all.
	mixForce = 10 * time.Second
	// mixIntro is the longest intro a mix skips. What is skipped is an
	// intro, and an intro is short: a song whose energy takes longer than
	// this to fill out is entered at its top instead, since the end of
	// what it was measured to be is most of the way through the song.
	mixIntro = 30 * time.Second
	// mixTrimDB is how far the song coming in is brought to meet the one
	// leaving: beyond a few decibels the measure is more likely to be
	// wrong than the songs are far apart, and a song lifted far would have
	// its peaks clip.
	mixTrimDB = 6.0
)

// With NM_MIX set, what a mix does is logged: why one was not planned, and
// when one begins. It says nothing otherwise. A crossing reads
//
//	heard 3312623223: 168 bpm, sure 0.49, 28 phrases, intro 41.5s, outro 2m40s
//	planned into 3312623224 at 2m3s over 11.6s, it comes in at 0s
//	crossing into 3312623224 at 2m3s over 11.6s, it comes in at 8.13s, 130ms after the phrase
//
// and when it does not, one of these says why: this song was not heard
// yet, the next song was not heard yet, the beats are too unsure to mix
// on, the phrase to begin on has passed, no room left to cross over, the
// queue has no song after this one now, the keys are <n> apart: crossing
// over <d> rather than <d>, <id> fills out <d> in, most of the way
// through: coming in from its top, <id> is not ready, opening it again,
// waiting to cross into <id>: still opening or still being heard, or
// could not open <id> for the mix.
var mixDebug = os.Getenv("NM_MIX") != ""

func mixLog(format string, args ...any) {
	playbackLog("mix: "+format, args...)
	if mixDebug {
		log.Printf("mix: "+format, args...)
	}
}

// A mixPlan is where a mix begins: the song coming in, where in the song
// playing it begins and how long the two cross, and where the next one
// comes in.
type mixPlan struct {
	at   int // the next song's index in the play order
	when time.Duration
	dur  time.Duration
	from time.Duration
	// swap is how long the low end of the song leaving takes to go: a bar,
	// so that its kick leaves on the beat the other's arrives on.
	swap time.Duration
	// stretch is how much longer the song leaving plays, to beat with the
	// one arriving: 0 when the two are already at one tempo.
	stretch float64
}

// incoming is the song after this one, opened and waiting where a mix into
// it begins.
type incoming struct {
	entryID uint64 // stable occurrence, including repeated copies of one song
	key     preparationKey
	id      int64
	at      int
	info    *netease.Stream
	stream  stream
	split   *split
	st      *stretch
	fx      *fxStage
	out     *audio.Player
	from    time.Duration
}

// armMix plans the mix into the next song and waits for its moment. It
// runs on the main thread, and plans nothing unless a mix is asked for,
// both songs were heard, and this one plays.
func (p *Player) armMix() {
	if !p.playing {
		p.disarmMix()
		return
	}
	plan, why := p.planMix()
	if why != "" {
		mixLog("%s", why)
		p.disarmMix()
		return
	}
	if p.plan != nil && *p.plan == plan && p.mixAlive {
		// The one already waited for: the song coming in may have come
		// in since, and be opened now.
		mixLog("plan kept into %d at %v, %v in", p.queue[p.order[plan.at]].ID, plan.when, p.Position().Round(time.Second))
		if p.next == nil {
			p.prepare(plan, false)
		}
		return
	}
	p.disarmMix()
	p.plan = &plan
	p.mixTries, p.mixWaited, p.mixSaid = 0, time.Time{}, time.Time{}
	mixLog("planned into %d at %v over %v, it comes in at %v",
		p.queue[p.order[plan.at]].ID, plan.when, plan.dur, plan.from)
	p.prepare(plan, false)
	stop := make(chan struct{})
	p.mixStop, p.mixAlive = stop, true
	go p.watchMix(stop, p.gen)
}

// disarmMix stops waiting for a mix and lets the song opened for it go.
func (p *Player) disarmMix() {
	p.prepareID++
	p.preparing = false
	if p.mixStop != nil {
		close(p.mixStop)
		p.mixStop = nil
	}
	p.plan = nil
	p.mixAlive = false
	if in := p.next; in != nil {
		p.next = nil
		if in.out != nil {
			in.out.Close()
		} else if in.stream != nil {
			in.stream.Close()
		}
	}
}

// planMix works out where the song playing leaves and the next one comes
// in, from what both were heard to be.
func (p *Player) planMix() (mixPlan, string) {
	if p.Analyses == nil || p.AutoMix == nil || !p.AutoMix() || p.track == nil {
		return mixPlan{}, "not asked for"
	}
	if p.repeat == RepeatOne || p.at < 0 || p.at+1 >= len(p.order) {
		return mixPlan{}, "no song after this one"
	}
	cur := *p.track
	next := p.queue[p.order[p.at+1]]
	// An episode is talked over, not mixed.
	if cur.ProgramID != 0 || next.ProgramID != 0 || next.ID == cur.ID {
		return mixPlan{}, "an episode"
	}
	a, ok := p.Analyses.Get(cur.ID)
	if !ok {
		return mixPlan{}, "this song was not heard yet"
	}
	b, ok := p.Analyses.Get(next.ID)
	if !ok {
		if p.fetching == next.ID {
			return mixPlan{}, "the next song is still being heard"
		}
		return mixPlan{}, "the next song was not heard yet"
	}
	sure := math.Min(a.Confidence, b.Confidence)
	if sure < mixConfidence || a.Period <= 0 {
		return mixPlan{}, "the beats are too unsure to mix on"
	}
	bars := mixBars
	if sure < mixSure {
		bars = mixShortBars
	}
	// The song leaving is brought to the beat of the one arriving, so that
	// their beats fall together for as long as they cross.
	rate := stretchFor(a, b)
	if rate == 0 {
		// Beats that cannot be brought together fight: cross them over
		// fewer bars.
		if ratio := tempoRatio(a.Period, b.Period); ratio > 1.05 {
			bars = math.Min(bars, mixShortBars)
			if ratio > 1.12 {
				bars = math.Min(bars, mixTightBars)
			}
		}
	}
	dur := time.Duration(bars * 4 * a.Period * float64(time.Second))
	if dur <= 0 {
		return mixPlan{}, "no beat to count bars in"
	}
	// A tempo heard as half or double what it is would cross over for half
	// a minute: keep it between a few seconds and twenty.
	for dur > 24*time.Second {
		dur /= 2
	}
	for dur < 6*time.Second {
		dur *= 2
	}
	// Keys that rub against each other are crossed over fewer bars: the
	// beats are held either way, but two sets of chords a fourth or more
	// apart would argue for as long as the songs overlap. Keys beside each
	// other, and the relative major or minor, cross over as long as their
	// beats allow.
	if gap := analysis.KeyGap(a, b); gap >= mixGap {
		if d := seconds(mixShortBars * 4 * a.Period); d < dur {
			mixLog("the keys are %d apart, %s into %s: crossing over %v rather than %v",
				gap, a.Key, b.Key, d, dur)
			dur = d
		}
	}
	// The song playing leaves where its outro begins, on a phrase, or
	// early enough that the crossing ends before the song does.
	start := math.Min(a.OutroStart, a.Duration-dur.Seconds())
	when, ok := a.PhraseAt(start)
	if !ok {
		return mixPlan{}, "no phrase to begin on"
	}
	at := seconds(when)
	if at <= p.Position() {
		// Heard too late for the phrase at the outro, as when the song was
		// seeked into or the next one came in after this began: the next
		// phrase is the one to begin on, if the song lasts it.
		if next, ok := a.PhraseAfter(p.Position().Seconds() + 0.1); ok {
			when, at = next, seconds(next)
		}
	}
	if at <= p.Position() {
		return mixPlan{}, fmt.Sprintf("the phrase to begin on has passed: %v in, phrase at %v, %v long",
			p.Position().Round(time.Second), at.Round(time.Second), seconds(a.Duration))
	}
	if at+dur > cur.Length() {
		return mixPlan{}, "not enough song left to cross over"
	}
	// The song coming in starts before its own full energy, on a phrase,
	// so that its energy arrives as the other leaves. What is skipped is
	// its intro, and only that: a song that fills out a minute in has no
	// intro to skip, and a mix into it began in the middle of the song,
	// or near its end, where the listener never heard its top and two
	// songs' bodies were heard at once.
	from := math.Max(0, b.IntroEnd-dur.Seconds())
	if b.IntroEnd > mixIntro.Seconds() {
		mixLog("%d fills out %v in, most of the way through: coming in from its top",
			b.ID, seconds(b.IntroEnd).Round(time.Second))
		from = 0
	}
	if f, ok := b.PhraseAt(from); ok {
		from = f
	} else {
		from = 0
	}
	if seconds(from)+dur > time.Duration(b.Duration*float64(time.Second)) {
		from = 0
	}
	// The low end goes over a bar of the song leaving, and no more than
	// half the crossing, so that even a short one swaps it once.
	swap := min(4*a.Period, dur.Seconds()/2)
	return mixPlan{
		at: p.at + 1, when: at, dur: dur, from: seconds(from),
		swap: seconds(max(swap, 0.8)), stretch: rate,
	}, ""
}

// mixEntry validates the immediate successor before any asynchronous mix work.
func (p *Player) mixEntry(plan mixPlan) (uint64, bool) {
	if p.at != 0 || plan.at != 1 || plan.at >= len(p.order) {
		return 0, false
	}
	row := p.order[plan.at]
	if row < 0 || row >= len(p.queue) || row >= len(p.queueIDs) {
		return 0, false
	}
	return p.queueIDs[row], true
}

// prepare leases an independent decoder of the shared next-song slot and
// leaves it waiting at the mix's entry point. A stale result is discarded;
// closing that decoder cannot cancel playback or background calibration.
func (p *Player) prepare(plan mixPlan, force bool) {
	entryID, valid := p.mixEntry(plan)
	if p.Cache == nil || p.preparing || !valid {
		return
	}
	next := p.queue[p.order[plan.at]]
	// The preparation slot, not the ID of a concurrent analyzer, owns the fetch.
	src := p.sourceForMix(next)
	key := p.preparationKey(next)
	p.prepareID++
	id := p.prepareID
	p.preparing, p.preparedAt = true, time.Now()
	gen := p.gen
	go func() {
		ctx, cancel := context.WithTimeout(src.background, openFor)
		defer cancel()
		info, s, err := src.lease(ctx)
		src.release()
		if err != nil {
			mixLog("could not open %d for the mix", next.ID)
			playbackLog("mix-open-failed gen=%d entry=%d track=%d %s", gen, entryID, next.ID, safePlaybackError(err))
			p.post(func() {
				if id == p.prepareID {
					p.preparing = false
				}
			})
			return
		}
		fx := p.newFXStageForPlayer(s, false)
		st := newStretch(fx)
		sp := newSplit(st)
		out := audio.NewPlayer(sp)
		out.SetVolume(0)
		out.Seek(plan.from)
		p.post(func() {
			if id != p.prepareID {
				out.Close()
				return
			}
			p.preparing = false
			currentEntry, valid := p.mixEntry(plan)
			if !valid || currentEntry != entryID || gen != p.gen || p.plan == nil || *p.plan != plan || key != p.preparationKey(next) || p.prepared == nil || p.prepared.source != src {
				out.Close()
				return
			}
			if p.next != nil {
				p.next.out.Close()
			}
			p.next = &incoming{entryID: entryID, key: key, id: next.ID, at: plan.at, info: info, stream: s, split: sp, st: st, fx: fx, out: out, from: plan.from}
		})
	}()
}

// mixTickEvery is how often a mix looks at where the song is. The moment
// it begins is a phrase, and a fifth of a second either side of it is not
// heard, while a timer that wakes once, minutes later, has one chance to
// be right.
const mixTickEvery = 200 * time.Millisecond

// watchMix looks at where the song is, now and then, and begins the mix
// when its moment comes. It runs on a goroutine of its own, and asks the
// main thread to do the work: the queue, the plan and the song playing are
// the main thread's.
func (p *Player) watchMix(stop <-chan struct{}, gen int) {
	tick := time.NewTicker(mixTickEvery)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		done := make(chan bool, 1)
		p.post(func() { done <- p.mixWatchTick(stop, gen) })
		select {
		case <-stop:
			return
		case finished := <-done:
			if finished {
				return
			}
		}
	}
}

// A tick already posted before disarming must not drive the replacement plan.
func (p *Player) mixWatchTick(stop <-chan struct{}, gen int) bool {
	if gen != p.gen || stop == nil || stop != p.mixStop {
		return true
	}
	select {
	case <-stop:
		return true
	default:
	}
	return p.mixTick()
}

// mixTick does what the mix needs doing now: opens the next song, begins
// the crossing when its moment has come, or gives up on it. It runs on the
// main thread, and reports whether the mix is done with.
func (p *Player) mixTick() bool {
	plan := p.plan
	if plan == nil {
		return true
	}
	entryID, valid := p.mixEntry(*plan)
	if !valid {
		// The queue has no song after this one any more.
		mixLog("the queue has no song after this one now")
		return true
	}
	if p.out == nil || !p.playing {
		// Nothing playing, as while a song loads, or paused: the moment
		// is not now, and is looked at again.
		return false
	}
	next := p.queue[p.order[plan.at]]
	if p.next == nil || p.next.entryID != entryID || p.next.id != next.ID {
		p.mixOpen(*plan, next)
		return false
	}
	p.mixWaited = time.Time{}
	if p.Position() < plan.when {
		return false
	}
	began, why := p.mixNow()
	if began {
		return true
	}
	if why == "changed" {
		// The song after this one is not the one planned for: plan again
		// for the one there is now.
		p.armMix()
	} else {
		p.disarmMix()
	}
	return true
}

// mixOpen opens the next song for the mix, and opens it again if it does
// not come in: a deck that is not ready by the moment of the mix is no
// deck at all. It runs on the main thread.
func (p *Player) mixOpen(plan mixPlan, next netease.Track) {
	now := time.Now()
	if p.mixWaited.IsZero() {
		p.mixWaited = now
	}
	if p.preparing && now.Sub(p.preparedAt) > openFor {
		// A song that never came in is not waited for for ever.
		mixLog("%d has been coming in for %v: letting it go", next.ID, openFor)
		p.prepareID++
		p.preparing = false
	}
	// A song coming in to be heard holds the opening of it, but not for
	// long: a mix into it beats fetching it twice, and either beats no mix
	// at all.
	force := now.Sub(p.mixWaited) > mixForce
	if !p.preparing && p.mixTries < 6 && (force || p.fetching != next.ID) {
		p.mixTries++
		mixLog("%d is not ready, opening it again", next.ID)
		p.prepare(plan, force)
	}
	if now.Sub(p.mixSaid) > 5*time.Second {
		p.mixSaid = now
		why := "not open yet"
		switch {
		case p.preparing:
			why = "still opening"
		case p.fetching == next.ID:
			why = "still being heard"
		}
		mixLog("waiting to cross into %d: %s, %v in", next.ID, why, p.Position().Round(time.Second))
	}
}

// mixNow begins the mix, if the moment has come and the next song is
// ready. It runs on the main thread, and says why it did not begin one: a
// mix the main thread was too busy to begin on its moment is begun late,
// as long as the song lasts the crossing.
func (p *Player) mixNow() (bool, string) {
	plan := p.plan
	if plan == nil {
		return false, "gone"
	}
	entryID, valid := p.mixEntry(*plan)
	if !valid {
		return false, "gone"
	}
	next := p.queue[p.order[plan.at]]
	if p.next == nil || p.next.entryID != entryID || p.next.id != next.ID || streamOwner(p.next.stream) != nil && p.next.key != p.preparationKey(next) {
		// The queue moved under the plan: what plays after this one is not
		// what was opened for the mix.
		mixLog("%d is the next song now, not the one opened", next.ID)
		return false, "changed"
	}
	late := p.Position() - plan.when
	if p.track == nil || p.Position()+plan.dur > p.track.Length() {
		mixLog("no room left to cross over %v late", late)
		return false, "no room"
	}
	if late > mixLate {
		mixLog("%v late, crossing over anyway", late)
	}
	p.startMix(*plan, late)
	return true, ""
}

// startMix crosses into the next song: the one playing fades out under the
// one coming in, which takes over as what plays.
func (p *Player) startMix(plan mixPlan, late time.Duration) {
	entryID, valid := p.mixEntry(plan)
	if !valid || p.next == nil || p.next.entryID != entryID {
		p.queueTrace("mix-rejected-stale-target", entryID, 0)
		p.disarmMix()
		return
	}
	in := p.next
	p.next, p.plan = nil, nil
	if p.mixStop != nil {
		close(p.mixStop)
		p.mixStop = nil
	}
	// The moment is seen up to a tick after it came, and a tick is a fifth
	// of a second: begun as it was found, the song coming in fell that far
	// behind the beats of the one playing, and two kicks a tenth of a
	// second apart are heard as a stumble. So it starts that much further
	// into itself, where its beats fall with the ones already playing. A
	// whole bar further in is the same beat, so only the rest of a bar is
	// taken: the song stays where it was planned to begin.
	b, heard := p.Analyses.Get(in.id)
	from := plan.from + late
	if heard && b.Period > 0 {
		if bar := seconds(4 * b.Period); bar > 0 {
			from = plan.from + late%bar
		}
	}
	if in.out != nil {
		in.out.Seek(from)
	}
	in.from = from
	mixLog("crossing into %d at %v over %v, it comes in at %v, %v after the phrase",
		in.id, plan.when, plan.dur, from, late.Round(time.Millisecond))
	// Two songs meet at one loudness: what each was heard to be, and the
	// gain each already plays at, together say how far apart they are.
	trim := 1.0
	// Local normalization is fixed before playback and peak-constrained. Do not
	// add the analysis cache's approximate loudness trim on top of that gain,
	// including when the setting changed while the outgoing song was playing.
	if !p.normalizing && (p.Normalize == nil || !p.Normalize()) && heard && p.track != nil {
		if a, ok := p.Analyses.Get(p.track.ID); ok {
			trim = mixTrim(a, b, p.playedGain(), p.gainFor(in.info))
		}
	}
	if trim != 1 {
		mixLog("%d comes in %+.1f dB to meet %d, and settles to its own as it takes over",
			in.id, 20*math.Log10(trim), p.track.ID)
	}
	// Handed to loadSkipping, which fades the song leaving under this one.
	p.ready = in
	if plan.stretch > 0 && p.st != nil {
		p.st.to(plan.stretch, mixSlide)
	}
	p.mixFade, p.mixGain = plan.dur, p.effectiveGain()
	p.mixSwap = plan.swap
	p.mixIn, p.mixTrim = plan.dur, trim
	// The queue is current-first: the incoming song must become its head
	// before loading, just as it does for an ordinary next transition. Keeping
	// the outgoing song at row zero makes the queue disagree with playback
	// after a mix and can make the next user action select the wrong entry.
	if len(p.queue) > 1 && plan.at > 0 && plan.at < len(p.queue) {
		p.rememberCurrent()
		p.dropQueueHead()
		p.queueRevision++
		p.queueTrace("mix-promote", p.queueIDs[0], p.queue[0].ID)
	}
	p.loadSkipping(0, 0, true, from)
}

// fadeOutSong lets a song go over d, from the gain it plays at, as equal in
// power to the one coming in as a crossfade is. It is the song leaving a
// mix, which endLeave cuts short.
func (p *Player) fadeOutSong(out *audio.Player, gain float64, d time.Duration) {
	f := &fader{}
	f.attach(out, 1)
	f.setGain(gain)
	p.leaving, p.leaveFade = out, f
	f.cross(0, 1, d, func() {
		out.Pause()
		out.Close()
		p.post(func() {
			if p.leaving == out {
				p.leaving = nil
			}
		})
	})
}

// endLeave cuts short the song leaving a mix, as pausing or playing
// something else does: it goes over a pause, rather than playing on.
func (p *Player) endLeave() {
	if p.leaving == nil {
		return
	}
	out := p.leaving
	p.leaving = nil
	p.leaveFade.fade(0, fadeOut, func() {
		out.Pause()
		out.Close()
	})
}

// mixTrim is the level the song coming in is brought to, so that it meets
// the one leaving at one loudness: what each was heard to be, and the gain
// each already plays at, together.
func mixTrim(a, b analysis.Analysis, gainA, gainB float64) float64 {
	if !measured(a.Loudness) || !measured(b.Loudness) || gainA <= 0 || gainB <= 0 {
		return 1
	}
	db := a.Loudness - b.Loudness + 20*math.Log10(gainA/gainB)
	return math.Pow(10, max(-mixTrimDB, min(mixTrimDB, db))/20)
}

// measured reports whether a loudness is one a song could have been heard
// at: a song never heard reads 0, and one with no sound at all reads -Inf.
func measured(l float64) bool { return l < 0 && !math.IsInf(l, -1) }

// tempoRatio is how far apart two beats are, always at least 1, with a
// song at twice the tempo of another counted as one at the same: a beat
// every other of theirs is a beat of both.
func tempoRatio(a, b float64) float64 {
	if a <= 0 || b <= 0 {
		return 1
	}
	r := a / b
	for r > 1.5 {
		r /= 2
	}
	for r < 0.75 {
		r *= 2
	}
	if r < 1 {
		r = 1 / r
	}
	return r
}

// stretchFor is how much longer the song leaving must play to beat with
// the one arriving, 0 when it need not be stretched at all.
func stretchFor(a, b analysis.Analysis) float64 {
	if a.Period <= 0 || b.Period <= 0 {
		return 0
	}
	r := b.Period / a.Period
	for r > 1.5 {
		r /= 2
	}
	for r < 0.75 {
		r *= 2
	}
	if d := math.Abs(r - 1); d < 0.002 || d > mixTempo {
		return 0
	}
	return r
}

// seconds reads a time in seconds as a duration.
func seconds(s float64) time.Duration {
	return time.Duration(s * float64(time.Second))
}
