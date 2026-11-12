package player

import (
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/analysis"
	"netease-music-mygo/internal/netease"
)

// heard is an analysis of a song of 120 beats a minute, four bars to a
// phrase, that fills out at introEnd and thins away at outroStart.
func heard(id int64, introEnd, outroStart float64) analysis.Analysis {
	a := analysis.Analysis{
		ID: id, BPM: 120, Period: 0.5, Confidence: 0.8,
		Duration: 200, IntroEnd: introEnd, OutroStart: outroStart,
	}
	for i := range 60 {
		a.Downbeats = append(a.Downbeats, float64(i)*2)
		a.Phrases = append(a.Phrases, float64(i)*8)
	}
	return a
}

// mixPlayer is a player of two songs, both heard, playing the first.
func mixPlayer(t *testing.T) *Player {
	t.Helper()
	p := &Player{post: func(fn func()) { fn() }, at: 0, playing: true}
	p.AutoMix = func() bool { return true }
	p.Analyses = analysis.NewStore(t.TempDir())
	p.Cue([]netease.Track{
		{ID: 1, Name: "one", Duration: 200000},
		{ID: 2, Name: "two", Duration: 200000},
	})
	for _, a := range []analysis.Analysis{heard(1, 0, 150), heard(2, 20, 190)} {
		if err := p.Analyses.Put(a); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// A mix begins on a phrase, before the song playing thins away, and brings
// the next one in before its own full energy.
func TestPlanMix(t *testing.T) {
	p := mixPlayer(t)
	plan, why := p.planMix()
	if why != "" {
		t.Fatalf("no mix: %s", why)
	}
	if plan.at != 1 {
		t.Errorf("mixing into %d", plan.at)
	}
	// Eight bars of 120: sixteen seconds, from the phrase at the outro.
	if plan.dur != 16*time.Second {
		t.Errorf("crossing over %v", plan.dur)
	}
	if plan.when != 144*time.Second {
		t.Errorf("begins at %v, not on the phrase at the outro", plan.when)
	}
	// The next fills out at 20s: it comes in from the start, four bars
	// before that.
	if plan.from != 0 {
		t.Errorf("the next comes in at %v", plan.from)
	}
}

// A mix is planned only when both songs were heard, they are not episodes,
// and it is asked for.
func TestNoMixWithout(t *testing.T) {
	p := mixPlayer(t)
	p.AutoMix = func() bool { return false }
	if _, why := p.planMix(); why == "" {
		t.Error("a mix was planned with the setting off")
	}

	p = mixPlayer(t)
	p.queue[1].ProgramID = 99
	if _, why := p.planMix(); why == "" {
		t.Error("a mix into an episode was planned")
	}

	p = mixPlayer(t)
	p.Analyses = analysis.NewStore(t.TempDir())
	if _, why := p.planMix(); why == "" {
		t.Error("a mix was planned from songs never heard")
	}

	p = mixPlayer(t)
	p.queue[0].Duration = 60000
	p.track = &p.queue[0]
	if _, why := p.planMix(); why == "" {
		t.Error("a mix was planned before the song even began")
	}
}

// Two songs crossing keep the same power where they meet: neither dips.
func TestCrossEqualPower(t *testing.T) {
	now := time.Now()
	mid := now.Add(500 * time.Millisecond)
	in := fader{power: true, from: 0, to: 1, start: now, dur: time.Second}
	out := fader{power: true, from: 1, to: 0, start: now, dur: time.Second}
	li, lo := in.level(mid), out.level(mid)
	if math.Abs(li-0.7071) > 0.01 || math.Abs(lo-0.7071) > 0.01 {
		t.Errorf("at the meeting point %v and %v, want 0.707 each", lo, li)
	}
	if math.Abs(li*li+lo*lo-1) > 0.01 {
		t.Errorf("together %v, want 1", li*li+lo*lo)
	}
}

// A mix takes over what plays: the next song becomes the current one, from
// where it came in, while the song leaving plays out.
func TestMixTakesOver(t *testing.T) {
	posts := make(chan func(), 32)
	p := &Player{post: func(fn func()) { posts <- fn }, at: 0, playing: true, volume: 0.8, gain: 1}
	p.Cue([]netease.Track{
		{ID: 1, Name: "one", Duration: 200000},
		{ID: 2, Name: "two", Duration: 200000},
	})
	old := audio.NewPlayer(silence{})
	old.SetVolume(0)
	old.Play()
	p.out = old

	in := audio.NewPlayer(silence{})
	in.SetVolume(0)
	p.next = &incoming{id: 2, at: 1, info: &netease.Stream{}, out: in}

	// What the network and the lyrics would say, were they asked.
	waited := stubFetch(t)
	defer waited()

	p.plan = &mixPlan{at: 1, when: 0, dur: 4 * time.Second, from: 0}
	if began, why := p.mixNow(); !began {
		t.Fatalf("the mix did not begin: %s", why)
	}
	if p.leaving != old {
		t.Error("the song leaving was not left playing out")
	}
	// Run what the load posts, as the main thread would.
	deadline := time.After(5 * time.Second)
	for p.track == nil || p.track.ID != 2 || p.loading {
		select {
		case fn := <-posts:
			fn()
		case <-deadline:
			t.Fatalf("the mix never loaded: track %v, loading %v", p.track, p.loading)
		}
	}
	if p.out != in {
		t.Error("the song coming in does not play")
	}
	if p.at != 1 {
		t.Errorf("at %d, want 1", p.at)
	}
	if p.ready != nil || p.next != nil {
		t.Error("the song prepared for the mix was not taken")
	}
	if p.mixIn != 0 {
		t.Error("the fade in of the song coming in was not taken")
	}
}

// A mix into a song that is not in the cache yet is prepared by fetching
// it: the song after this one often is not there, and the mix then found
// nothing to come in and never happened.
func TestPrepareFetches(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	ref := decodeAll(t, b)
	ms := int64(len(ref)/2) * 1000 / 44100
	served := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served++
		w.Write(b)
	}))
	defer srv.Close()
	oldURL := songURL
	defer func() { songURL = oldURL }()
	songURL = func(int64, string) (*netease.Stream, error) {
		return &netease.Stream{URL: srv.URL, Size: int64(len(b)), Level: "exhigh", Type: "mp3"}, nil
	}
	posts := make(chan func(), 32)
	p := &Player{post: func(fn func()) { posts <- fn }, at: 0, playing: true}
	p.Cache = NewCache(t.TempDir(), 1<<30)
	t.Cleanup(p.dropPreparation)
	p.Quality = func() string { return "exhigh" }
	p.Cue([]netease.Track{{ID: 1, Duration: ms}, {ID: 2, Duration: ms}})

	plan := mixPlan{at: 1, when: time.Minute, dur: 4 * time.Second}
	p.plan = &plan
	p.prepare(plan, false)
	deadline := time.After(5 * time.Second)
	for p.next == nil {
		select {
		case fn := <-posts:
			fn()
		case <-deadline:
			t.Fatal("the next song was never prepared")
		}
	}
	if p.next.id != 2 || p.next.out == nil {
		t.Errorf("prepared %v", p.next)
	}
	if served != 1 {
		t.Errorf("fetched %d times, want once", served)
	}
	p.disarmMix()
}

// stubFetch has the cover and the lyrics come from nowhere, and puts the
// real ones back once both were asked: a load asks for them on goroutines
// of its own, and swapping them back under one of those would race with
// it. wait waits for them, and is to be called when a song was loaded.
func stubFetch(t *testing.T) (wait func()) {
	t.Helper()
	cover, lyrics := fetchCover, fetchLyrics
	var asked atomic.Int32
	done := make(chan struct{})
	ask := func() {
		if asked.Add(1) == 2 {
			close(done)
		}
	}
	fetchCover = func(string) ([]byte, error) { ask(); return nil, errors.New("none") }
	fetchLyrics = func(int64) (string, string, string, error) { ask(); return "", "", "", errors.New("none") }
	t.Cleanup(func() { fetchCover, fetchLyrics = cover, lyrics })
	return func() { <-done }
}

// mixingAt is a player mixing into its second song, at the position given.
func mixingAt(t *testing.T, at time.Duration) (*Player, *audio.Player) {
	t.Helper()
	posts := make(chan func(), 64)
	p := &Player{post: func(fn func()) { posts <- fn }, at: 0, playing: true, volume: 0.8, gain: 1}
	p.Cue([]netease.Track{
		{ID: 1, Name: "one", Duration: 200000},
		{ID: 2, Name: "two", Duration: 200000},
	})
	old := audio.NewPlayer(silence{})
	old.SetVolume(0)
	old.Play()
	p.out = old
	in := audio.NewPlayer(silence{})
	in.SetVolume(0)
	p.next = &incoming{id: 2, at: 1, info: &netease.Stream{}, out: in}
	p.plan = &mixPlan{at: 1, when: 144 * time.Second, dur: 16 * time.Second}
	// Pinned where the song plays, rather than at the wall clock's.
	p.seeking, p.seekTo = true, at
	return p, old
}

// A mix the main thread was too busy to begin on its moment is begun late,
// as long as the song lasts it: giving up left the plan waiting for a
// moment that had gone, and the songs played one after another.
func TestMixBeginsLate(t *testing.T) {
	for _, tc := range []struct {
		name string
		at   time.Duration
		want bool
	}{
		{"six seconds late, with room to cross", 150 * time.Second, true},
		{"too late for the song to last it", 190 * time.Second, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, old := mixingAt(t, tc.at)
			waited := stubFetch(t)
			began, why := p.mixNow()
			if began {
				waited()
			}
			if began != tc.want {
				t.Fatalf("the mix began %v (%s), want %v", began, why, tc.want)
			}
			if tc.want && p.leaving != old {
				t.Error("the song leaving was not left playing out")
			}
		})
	}
}

// A mix planned after the phrase at the outro has gone begins on the next
// phrase, rather than not at all: the song was seeked into, or the next
// one was heard after it began.
func TestPlanMixLatePhrase(t *testing.T) {
	p := mixPlayer(t)
	p.Hold(160 * time.Second)
	plan, why := p.planMix()
	if why != "" {
		t.Fatalf("no mix: %s", why)
	}
	// Phrases every eight seconds: the first after the one at the outro.
	if plan.when != 168*time.Second {
		t.Errorf("begins at %v, want the phrase at 2m48s", plan.when)
	}
}

// A mix whose song is not ready yet is waited for, not dropped: the
// moment passing while it was still coming in left the plan waiting for a
// moment that had gone, and the songs played one after another.
func TestMixWaitsForUnready(t *testing.T) {
	p := mixPlayer(t)
	plan, why := p.planMix()
	if why != "" {
		t.Fatalf("no mix: %s", why)
	}
	p.plan = &plan
	p.out = audio.NewPlayer(silence{})
	// Past the phrase at the outro, with nothing opened for the mix.
	p.seeking, p.seekTo = true, 150*time.Second
	for range 5 {
		if p.mixTick() {
			t.Fatal("the mix gave up waiting")
		}
	}
	if p.plan == nil {
		t.Error("the plan was let go")
	}
}

// A song whose energy fills out most of the way through is entered at its
// top, while a short intro is still skipped: the end of what was measured
// to be its intro was a minute and a half into the next song, and the mix
// began there, so the listener never heard its top and was left with the
// last stretch of it.
func TestPlanMixEntersAtTheTop(t *testing.T) {
	for _, tc := range []struct {
		name  string
		intro float64
		want  time.Duration
	}{
		{"an intro of four bars, skipped", 24, 8 * time.Second},
		{"an intro of two minutes, not an intro", 130, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := mixPlayer(t)
			if err := p.Analyses.Put(heard(2, tc.intro, 190)); err != nil {
				t.Fatal(err)
			}
			plan, why := p.planMix()
			if why != "" {
				t.Fatalf("no mix: %s", why)
			}
			if plan.from != tc.want {
				t.Errorf("the next comes in at %v, want %v", plan.from, tc.want)
			}
		})
	}
}

// A mix seen a fraction of a beat after its moment starts the song coming
// in that much further into itself, so that its beats fall with the ones
// already playing: begun on the phrase as planned, it came in a fifth of a
// second behind them, and two kicks that far apart are heard as a stumble.
func TestMixKeepsTheBeat(t *testing.T) {
	for _, tc := range []struct {
		name string
		late time.Duration
		want time.Duration
	}{
		{"a tick late", 130 * time.Millisecond, 8*time.Second + 130*time.Millisecond},
		{"three bars late, which is the same beat", 6 * time.Second, 8 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := mixingAt(t, 144*time.Second+tc.late)
			p.Analyses = analysis.NewStore(t.TempDir())
			// Four bars of half a second: a bar every two seconds.
			if err := p.Analyses.Put(heard(2, 20, 190)); err != nil {
				t.Fatal(err)
			}
			p.plan = &mixPlan{at: 1, when: 144 * time.Second, dur: 16 * time.Second, from: 8 * time.Second}
			waited := stubFetch(t)
			defer waited()
			if began, why := p.mixNow(); !began {
				t.Fatalf("the mix did not begin: %s", why)
			}
			if p.pending != tc.want {
				t.Errorf("the next comes in at %v, want %v", p.pending, tc.want)
			}
		})
	}
}

// Two songs' beats are brought together by stretching the one leaving, by
// as much as their tempos differ, folded to the nearer and only a little:
// a song dragged further is heard as a song dragged.
func TestStretchFor(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b float64 // periods, of the song leaving and the one arriving
		want float64
	}{
		{"the same tempo", 0.5, 0.5, 0},
		{"a little slower", 0.5, 0.525, 1.05},
		{"a little faster", 0.5, 0.475, 0.95},
		{"half the tempo", 0.5, 1.0, 0},
		{"too far to bring together", 0.5, 0.6, 0},
	} {
		got := stretchFor(analysis.Analysis{Period: tc.a}, analysis.Analysis{Period: tc.b})
		if math.Abs(got-tc.want) > 0.001 {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A mix brings the song leaving to the beat of the one arriving, and then
// crosses over as many bars as it would at one tempo, rather than cutting
// the crossing short for a difference it has taken out.
func TestPlanMixStretches(t *testing.T) {
	p := mixPlayer(t)
	next := heard(2, 20, 190)
	next.Period, next.BPM = 0.525, 60/0.525
	if err := p.Analyses.Put(next); err != nil {
		t.Fatal(err)
	}
	plan, why := p.planMix()
	if why != "" {
		t.Fatalf("no mix: %s", why)
	}
	if math.Abs(plan.stretch-1.05) > 0.001 {
		t.Errorf("stretched by %v, want 1.05", plan.stretch)
	}
	if plan.dur != 16*time.Second {
		t.Errorf("crossing over %v, want the eight bars it would at one tempo", plan.dur)
	}
}

// Beats too far apart to be brought together are left to cross as they
// are, over fewer bars.
func TestPlanMixNoStretch(t *testing.T) {
	p := mixPlayer(t)
	next := heard(2, 20, 190)
	next.Period, next.BPM = 0.6, 100
	if err := p.Analyses.Put(next); err != nil {
		t.Fatal(err)
	}
	plan, why := p.planMix()
	if why != "" {
		t.Fatalf("no mix: %s", why)
	}
	if plan.stretch != 0 {
		t.Errorf("stretched by %v, want none", plan.stretch)
	}
	if plan.dur >= 16*time.Second {
		t.Errorf("crossing over %v, want fewer bars", plan.dur)
	}
}

// A plan into a song that is no longer the one after this is not acted on,
// and says so, so that it is planned again for the song that is: a queue
// that moved under the plan left the mix waiting for a song that would
// never play, and the songs went on one after another.
func TestMixNextChanged(t *testing.T) {
	p := mixPlayer(t)
	p.plan = &mixPlan{at: 1, when: 100 * time.Second, dur: 8 * time.Second}
	p.next = &incoming{id: 2, at: 1}
	p.Cue([]netease.Track{
		{ID: 1, Name: "one", Duration: 200000},
		{ID: 3, Name: "three", Duration: 200000},
	})
	began, why := p.mixNow()
	if began {
		t.Fatal("the mix began into a song that is no longer next")
	}
	if why != "changed" {
		t.Errorf("said %q, want the next song having changed", why)
	}
}

// A song coming in to be heard holds the opening of it for the mix, but
// not for long: the mix into it beats fetching it twice, and either beats
// no mix at all.
func TestMixOpensWhileHeard(t *testing.T) {
	p := mixPlayer(t)
	plan, why := p.planMix()
	if why != "" {
		t.Fatalf("no mix: %s", why)
	}
	p.plan = &plan
	p.out = audio.NewPlayer(silence{})
	p.fetching = 2 // the next song, being heard, and slow about it
	p.mixTick()
	if p.mixTries != 0 {
		t.Error("opened it while it was being heard")
	}
	// Waited for too long: opened all the same.
	p.mixWaited = time.Now().Add(-mixForce - time.Second)
	p.mixTick()
	if p.mixTries == 0 {
		t.Error("never opened it")
	}
}

// A plan whose watcher has stopped is planned again, rather than kept for
// a watcher that is not there: the mix would then wait for a moment that
// nobody looks at, and the songs would play one after another.
func TestMixRearms(t *testing.T) {
	p := mixPlayer(t)
	plan, why := p.planMix()
	if why != "" {
		t.Fatalf("no mix: %s", why)
	}
	defer p.disarmMix()
	p.plan, p.mixAlive = &plan, false
	p.armMix()
	if !p.mixAlive || p.plan == nil {
		t.Fatal("the mix was kept for a watcher that is not running")
	}
}

// Seeking during a cross lets the song left behind go: the listener has
// moved away from where the two crossed, and the old song played on under
// the new one until its own outro ended.
func TestSeekEndsLeave(t *testing.T) {
	p := &Player{post: func(fn func()) { fn() }}
	old := audio.NewPlayer(silence{})
	old.Play()
	// Paused, it jumps at once, so that the seek is done when this returns.
	p.out = audio.NewPlayer(silence{})
	p.leaving = old
	f := &fader{}
	f.attach(old, 1)
	p.leaveFade = f
	p.Seek(10 * time.Second)
	if p.leaving != nil {
		t.Error("the song left behind by the mix plays on")
	}
}

// Songs in keys that rub against each other cross over fewer bars, and
// songs in keys beside each other cross over as long as their beats allow:
// the beats are held either way, but chords a fourth apart argue for as
// long as the two overlap.
func TestPlanMixKeys(t *testing.T) {
	plan := func(t *testing.T, first, second int) mixPlan {
		t.Helper()
		p := mixPlayer(t)
		for _, k := range []struct {
			id      int64
			camelot int
		}{{1, first}, {2, second}} {
			a, ok := p.Analyses.Get(k.id)
			if !ok {
				t.Fatalf("song %d was not heard", k.id)
			}
			a.Camelot, a.Mode, a.Keyness = k.camelot, "minor", 0.8
			if err := p.Analyses.Put(a); err != nil {
				t.Fatal(err)
			}
		}
		pl, why := p.planMix()
		if why != "" {
			t.Fatalf("no mix: %s", why)
		}
		return pl
	}
	// The same key, a neighbour, two along, and three along the wheel all
	// cross over the eight bars of 120 that the beats allow.
	for _, c := range []struct{ first, second int }{{8, 8}, {8, 9}, {8, 10}, {8, 5}} {
		if pl := plan(t, c.first, c.second); pl.dur != 16*time.Second {
			t.Errorf("keys %d and %d cross over %v, want eight bars", c.first, c.second, pl.dur)
		}
	}
	// A fourth apart, or more: half as long, and the low end is swapped
	// inside the crossing rather than over the whole of it.
	pl := plan(t, 8, 12)
	if pl.dur != 8*time.Second {
		t.Errorf("keys a fourth apart cross over %v, want four bars", pl.dur)
	}
	if pl.swap >= pl.dur {
		t.Errorf("the low end takes %v of a %v crossing", pl.swap, pl.dur)
	}
}

// The level a song comes in at is the difference between what both were
// heard to be, less the gain each already plays at, and no more than a few
// decibels either way: a song lifted further would have its peaks clip.
func TestMixTrim(t *testing.T) {
	at := func(loudness float64) analysis.Analysis { return analysis.Analysis{Loudness: loudness} }
	for _, c := range []struct {
		name         string
		a, b         analysis.Analysis
		gainA, gainB float64
		want         float64
	}{
		{"the same loudness", at(-12), at(-12), 1, 1, 1},
		{"three under", at(-12), at(-15), 1, 1, 1.4125},
		{"three over", at(-12), at(-9), 1, 1, 0.7079},
		{"ten under, and no more than six", at(-12), at(-22), 1, 1, 1.9953},
		{"level already brought by normalizing", at(-12), at(-18), 1, 2, 1},
		{"the song leaving plays six up", at(-12), at(-12), 2, 1, 1.9953},
		{"never heard", at(0), at(-12), 1, 1, 1},
		{"no sound at all", at(-12), at(math.Inf(-1)), 1, 1, 1},
	} {
		if got := mixTrim(c.a, c.b, c.gainA, c.gainB); math.Abs(got-c.want) > 0.01 {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A mix brings the song coming in to the loudness of the one leaving, so
// that the two are heard at one level where they cross: a song six
// decibels under came in weak, and the crossing sagged.
func TestMixMeetsAtOneLoudness(t *testing.T) {
	p, _ := mixingAt(t, 144*time.Second)
	p.Analyses = analysis.NewStore(t.TempDir())
	p.track = &p.queue[0]
	first, second := heard(1, 0, 150), heard(2, 20, 190)
	first.Loudness, second.Loudness = -12, -18
	for _, a := range []analysis.Analysis{first, second} {
		if err := p.Analyses.Put(a); err != nil {
			t.Fatal(err)
		}
	}
	waited := stubFetch(t)
	if began, why := p.mixNow(); !began {
		t.Fatalf("the mix did not begin: %s", why)
	}
	waited()
	if math.Abs(p.mixTrim-1.9953) > 0.01 {
		t.Errorf("the song coming in plays at %v of its own, want twice it", p.mixTrim)
	}
}

// The level a song comes in at eases back to its own over the crossing: the
// two are heard at one loudness where they meet, and the song arriving is
// at its own by the time it takes over.
func TestFaderTrim(t *testing.T) {
	now := time.Now()
	f := fader{trim: 2, from: 0, to: 1, start: now, dur: time.Second, power: true}
	for _, c := range []struct {
		at   time.Duration
		want float64
	}{
		{0, 2},
		{500 * time.Millisecond, 1.5},
		{time.Second, 1},
		{2 * time.Second, 1},
	} {
		if got := f.trimAt(now.Add(c.at)); math.Abs(got-c.want) > 0.01 {
			t.Errorf("at %v the track plays at %v of its own, want %v", c.at, got, c.want)
		}
	}
	out := audio.NewPlayer(silence{})
	f = fader{trim: 2, from: 1, to: 1, start: now, dur: time.Minute, out: out, gain: 1}
	f.apply(now)
	if got := out.Volume(); math.Abs(got-2) > 0.01 {
		t.Errorf("the player is set to %v, want twice the level", got)
	}
}

// The song leaving a mix turns down with the volume while it goes: the
// listener's volume is theirs to change, and the old song played on at the
// one it began at, under the new one.
func TestLeaveFollowsVolume(t *testing.T) {
	p := &Player{post: func(fn func()) { fn() }, volume: 0.8, gain: 1}
	old := audio.NewPlayer(silence{})
	old.SetVolume(0)
	old.Play()
	p.out = old
	p.mixFade, p.mixGain = 4*time.Second, 0.64
	p.stop()
	if p.leaving != old {
		t.Fatal("the song leaving a mix does not play out")
	}
	if got := old.Volume(); math.Abs(got-0.64) > 0.02 {
		t.Errorf("it plays at %v, want the gain it faded from", got)
	}
	p.volume = 0.4
	p.applyGain()
	if got := old.Volume(); math.Abs(got-0.16) > 0.02 {
		t.Errorf("it plays at %v after the volume was turned down, want 0.16", got)
	}
}

// A load for a mix that never began leaves nothing for the song after it:
// the fade in it brought stayed, and the next song came in under a trim
// that was meant for another.
func TestSupersededLoadForgetsTheMix(t *testing.T) {
	posts := make(chan func(), 32)
	p := &Player{post: func(fn func()) { posts <- fn }, at: 0, playing: true, volume: 0.8, gain: 1}
	p.Cue([]netease.Track{
		{ID: 1, Name: "one", Duration: 200000},
		{ID: 2, Name: "two", Duration: 200000},
	})
	p.out = audio.NewPlayer(silence{})
	p.next = &incoming{id: 2, at: 1, info: &netease.Stream{}, out: audio.NewPlayer(silence{})}
	waited := stubFetch(t)
	defer waited()

	p.plan = &mixPlan{at: 1, when: 0, dur: 4 * time.Second, from: 0}
	if began, why := p.mixNow(); !began {
		t.Fatalf("the mix did not begin: %s", why)
	}
	// The song it came in at is dropped before its load lands, and nothing
	// plays, so that only the load can have set what is asked about here.
	p.gen++
	p.playing = false
	p.mixIn, p.mixTrim = 4*time.Second, 0.5

	drain := time.After(5 * time.Second)
	for range 4 { // the lyrics and the stream it posts, and room to spare
		select {
		case fn := <-posts:
			fn()
		case <-drain:
		}
		if p.mixIn == 0 {
			break
		}
	}
	if p.mixIn != 0 || p.mixTrim != 1 {
		t.Errorf("the mix left %v over a trim of %v for the song after", p.mixIn, p.mixTrim)
	}
}

// A crossfade cannot add approximate loudness trim over frozen local gains,
// even when normalization was toggled while the outgoing song was playing.
func TestMixPreservesFrozenNormalization(t *testing.T) {
	for _, tc := range []struct {
		name          string
		current, next bool
	}{
		{"both normalized", true, true},
		{"switched off", true, false},
		{"switched on", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := mixingAt(t, 144*time.Second)
			p.Analyses = analysis.NewStore(t.TempDir())
			p.normalizing, p.gain = tc.current, .5
			p.Normalize = func() bool { return tc.next }
			first, second := heard(1, 0, 150), heard(2, 20, 190)
			first.Loudness, second.Loudness = -12, -24
			for _, a := range []analysis.Analysis{first, second} {
				if err := p.Analyses.Put(a); err != nil {
					t.Fatal(err)
				}
			}
			waited := stubFetch(t)
			if began, why := p.mixNow(); !began {
				t.Fatalf("the mix did not begin: %s", why)
			}
			waited()
			if p.mixTrim != 1 {
				t.Errorf("approximate trim %v changed the frozen normalization", p.mixTrim)
			}
			want := 1.0
			if tc.current {
				want = .5
			}
			if p.leaveGain != want {
				t.Errorf("outgoing gain %v, want frozen gain %v", p.leaveGain, want)
			}
		})
	}
}
