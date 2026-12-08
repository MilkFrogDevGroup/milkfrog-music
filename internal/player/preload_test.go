package player

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"milkfrog-music/internal/analysis"
	"milkfrog-music/internal/loudness"
	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

// preloadFixture supplies deterministic local audio without playback, while
// counting actual fetches independently of the cache and the decoder leases.
func preloadFixture(t *testing.T) (*Player, chan func(), *atomic.Int32) {
	t.Helper()
	data, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	original := songURL
	songURL = func(ctx context.Context, id int64, level string) (*sourcepkg.StreamInfo, error) {
		return infoFromLegacy(&netease.Stream{URL: srv.URL, Size: int64(len(data)), Level: level, Type: "mp3"}), nil
	}
	t.Cleanup(func() { songURL = original })
	posts := make(chan func(), 128)
	p := &Player{post: func(fn func()) { posts <- fn }, gain: 1, gainStarted: true, Normalize: func() bool { return true }}
	p.Cue([]netease.Track{{ID: 1, Duration: 5000}, {ID: 2, Duration: 5000}, {ID: 3, Duration: 5000}})
	p.Cache = NewCache(t.TempDir(), 0)
	p.Loudness = loudness.NewStore(t.TempDir())
	active, err := openStream(downloaded(data), 5000)
	if err != nil {
		t.Fatal(err)
	}
	p.stream = active
	t.Cleanup(func() {
		if p.loadCancel != nil {
			p.loadCancel()
		}
		p.disarmMix()
		if slot := p.prepared; slot != nil {
			p.dropPreparation()
			<-slot.source.ready
			<-slot.source.measured
		}
		if p.out != nil {
			p.out.Close()
		}
		active.Close()
	})
	return p, posts, &requests
}

// A normal selection consumes the exact prepared download, including its
// completed gain; selecting cached calibration must not start a grace timer.
func TestOrdinaryLoadConsumesPreparation(t *testing.T) {
	p, posts, requests := preloadFixture(t)
	wait := stubFetch(t)
	p.repeat = RepeatOff
	p.queue = p.queue[:2]
	p.order = p.order[:2]
	p.RefreshPreparation()
	source := p.prepared.source
	<-source.measured
	if source.measureErr != nil {
		t.Fatal(source.measureErr)
	}
	root, _ := source.root.source()
	p.calibrationTimer = func(time.Duration) (<-chan time.Time, func()) {
		t.Error("ready calibration waited")
		return nil, func() {}
	}
	// Pause the load to avoid relying on the output device's real-time clock.
	p.loadWith(1, 0, false, 0, true)
	for p.loading {
		next(t, posts)
	}
	wait()
	if p.stream == nil {
		t.Fatal(p.err)
	}
	actual, _ := p.stream.source()
	if actual != root || requests.Load() != 1 {
		t.Fatalf("reused=%v fetches=%d", actual == root, requests.Load())
	}
	if p.gain != source.result.Gain() {
		t.Fatal("did not freeze prepared gain")
	}
	// The next slot may now be starting; cancel and await it before restoring
	// the package-level fetch function or checking resources in cleanup.
	if p.prepared != nil {
		s := p.prepared.source
		p.dropPreparation()
		<-s.ready
		<-s.measured
	}
}

// Loudness, beat analysis and mix preparation share one download even when
// their independent decoder leases overlap and the slot is later canceled.
func TestMixAndAnalysisSharePreparation(t *testing.T) {
	p, posts, requests := preloadFixture(t)
	p.Analyses = analysis.NewStore(t.TempDir())
	p.RefreshPreparation()
	src := p.prepared.source
	plan := mixPlan{at: 1, when: time.Minute, dur: 4 * time.Second}
	p.plan = &plan
	p.prepare(plan, false)
	for p.next == nil {
		next(t, posts)
	}
	<-src.measured
	if src.measureErr != nil {
		t.Fatal(src.measureErr)
	}
	if requests.Load() != 1 {
		t.Fatalf("duplicate fetches: %d", requests.Load())
	}
	root, _ := src.root.source()
	incoming, _ := p.next.stream.source()
	if root != incoming {
		t.Fatal("mix did not borrow slot")
	}
	p.hearNext()
	for p.hearingNext {
		next(t, posts)
	}
	if requests.Load() != 1 {
		t.Fatal("beat analysis downloaded separately")
	}
	_, playing, err := src.lease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer playing.Close()
	p.dropPreparation()
	p.disarmMix()
	buf := make([]float32, 4096)
	if n, e := playing.Read(buf); n == 0 || e != nil {
		t.Fatalf("canceling slot closed audible lease: %d %v", n, e)
	}
}

// Target identity includes order, repeat, quality and replacement-source
// settings; an old slot is canceled instead of contaminating its successor.
func TestPreparationInvalidation(t *testing.T) {
	p, _, _ := preloadFixture(t)
	quality := "exhigh"
	unlocked, youtube := false, false
	p.Quality = func() string { return quality }
	p.Unlock = func() bool { return unlocked }
	p.YouTube = func() bool { return youtube }
	refresh := func() *preparedSource {
		p.RefreshPreparation()
		if p.prepared == nil {
			t.Fatal("no next slot")
		}
		s := p.prepared.source
		<-s.measured
		return s
	}
	old := refresh()
	mutations := []struct {
		name   string
		change func()
	}{
		{"actual shuffled successor", func() { p.order = []int{0, 2, 1} }},
		{"quality", func() { quality = "lossless" }},
		{"replacement source", func() { unlocked = true }},
		{"youtube", func() { youtube = true }},
		{"new identity with same id", func() { p.queue[2].Name = "different source identity" }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			tc.change()
			current := refresh()
			if current == old || old.background.Err() == nil {
				t.Fatal("stale preparation retained")
			}
			old = current
		})
	}
	p.repeat = RepeatOne
	p.RefreshPreparation()
	if p.prepared != nil || old.background.Err() == nil {
		t.Fatal("repeat-one kept a next-song job")
	}
	p.repeat = RepeatOff
	p.at = 2
	p.RefreshPreparation()
	if p.prepared != nil {
		t.Fatal("repeat-off tail prefetched wraparound")
	}
	p.repeat = RepeatAll
	old = refresh()
	if p.prepared.key.id != p.queue[p.order[0]].ID {
		t.Fatal("repeat-all did not wrap actual order")
	}
	// Shuffle's public action must also replace a successor invalidated by it.
	p.ToggleShuffle()
	if p.prepared != nil {
		<-p.prepared.source.measured
	}
	if p.prepared != nil {
		want, ok := p.following()
		if !ok || p.prepared.key != p.preparationKey(want) {
			t.Fatal("shuffle reused wrong successor")
		}
	}
}

// A superseded manual load cannot install either its decoder or a late gain,
// even if both selections use the same track ID in different queues.
func TestSupersededLoadCannotInstallLateCalibration(t *testing.T) {
	p, posts, _ := preloadFixture(t)
	// No automatic next slot, making the two selected load decisions explicit.
	p.repeat = RepeatOne
	cover, lyrics := fetchCover, fetchLyrics
	var fetches sync.WaitGroup
	fetches.Add(4)
	fetchCover = func(string) ([]byte, error) { defer fetches.Done(); return nil, io.EOF }
	fetchLyrics = func(int64) (string, string, string, error) { defer fetches.Done(); return "", "", "", io.EOF }
	t.Cleanup(func() { fetchCover, fetchLyrics = cover, lyrics })
	first := fixtureSource(t, false, nil)
	<-first.measured
	first.measured = make(chan struct{})
	p.prepared = &nextPreparation{p.preparationKey(p.queue[1]), first}
	first.retain() // fixture cleanup owns a reference independently of the load
	started := make(chan struct{})
	p.calibrationTimer = clockForCalibration(t, started, make(chan time.Time))
	p.loadWith(1, 0, false, 0, true)
	<-started
	second := fixtureSource(t, false, nil)
	<-second.measured
	second.result = loudness.Result{Integrated: -22, TruePeak: -12}
	second.measureErr = nil
	p.queue = []netease.Track{{ID: 2, Name: "new queue", Duration: 5000}}
	p.order = []int{0}
	p.prepared = &nextPreparation{p.preparationKey(p.queue[0]), second}
	second.retain()
	p.calibrationTimer = func(time.Duration) (<-chan time.Time, func()) {
		t.Error("completed new selection waited")
		return nil, func() {}
	}
	p.loadWith(0, 0, false, 0, true)
	// Both loads post a lyrics callback then an audio callback. Drain all four,
	// including the stale load, before restoring the asynchronous stubs.
	for range 4 {
		next(t, posts)
	}
	fetches.Wait()
	if p.loading || p.track.Name != "new queue" || p.gain != second.result.Gain() {
		t.Fatalf("stale load won: loading=%v track=%+v gain=%v want=%v err=%s", p.loading, p.track, p.gain, second.result.Gain(), p.err)
	}
	first.result = loudness.Result{Integrated: -40, TruePeak: -20}
	close(first.measured)
	if p.gain != second.result.Gain() {
		t.Fatal("late calibration changed current gain")
	}
	// The old load's decoder was disposed rather than becoming the current one.
	if streamOwner(p.stream) != second {
		t.Fatal("old stream replaced selected source")
	}
	if p.out != nil {
		p.out.Close()
		p.out = nil
	}
}

// Independent decoder ownership can outlive a removed queue without the root
// being closed; the root closes only after the final audible lease is gone.
func TestRemovedSlotKeepsActiveLease(t *testing.T) {
	data, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	src := newPreparedSource(nil, 5000, false, nil, func(context.Context, func(string)) (*netease.Stream, stream, error) {
		s, err := openStream(downloaded(data), 5000)
		return &netease.Stream{}, s, err
	})
	_, playing, err := src.lease(context.Background())
	if err != nil {
		src.abandon()
		t.Fatal(err)
	}
	defer playing.Close()
	<-src.measured
	src.abandon()
	dl, _ := playing.source()
	buf := make([]float32, 2048)
	if n, e := playing.Read(buf); n == 0 || e != nil {
		t.Fatalf("abandon canceled lease: %d %v", n, e)
	}
	dl.mu.Lock()
	closed := dl.closed
	dl.mu.Unlock()
	if closed {
		t.Fatal("download closed with an active lease")
	}
	playing.Close()
	dl.mu.Lock()
	closed = dl.closed
	dl.mu.Unlock()
	if !closed {
		t.Fatal("last lease leaked root download")
	}
}

// The gain selected for a mix is applied before its muted output is played.
func TestPreparedOutputStartsWithFrozenGain(t *testing.T) {
	// The selection and transfer path is identical to a real incoming mix, but
	// remains paused so no assertion depends on the audio device's clock.
	p, posts, _ := preloadFixture(t)
	wait := stubFetch(t)
	p.repeat = RepeatOne
	src := fixtureSource(t, true, nil)
	<-src.measured
	_, s, err := src.lease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := audio.NewPlayer(s)
	out.SetVolume(0)
	p.ready = &incoming{entryID: p.queueIDs[1], id: 2, key: p.preparationKey(p.queue[1]), info: &netease.Stream{}, stream: s, out: out}
	p.loadWith(1, 0, false, 0, false)
	for p.loading {
		next(t, posts)
	}
	wait()
	if p.out != out || p.gain != src.result.Gain() {
		t.Fatal("prepared output did not use fixed calibration")
	}
}

// The public manual transports keep the three-second grace even after the
// first song, whereas calibration-ready selections take the immediate path.
func TestManualTransportCalibrationGrace(t *testing.T) {
	for _, tc := range []struct {
		name        string
		row         int
		target      int64
		selectTrack func(*Player)
	}{
		{"next", 1, 2, func(p *Player) { p.Next() }},
		{"previous", 0, 1, func(p *Player) { p.Prev() }},
		{"click song", 2, 3, func(p *Player) { p.Jump(2) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, posts, _ := preloadFixture(t)
			p.repeat = RepeatOne
			wait := stubFetch(t)
			src := fixtureSource(t, false, nil)
			<-src.measured
			src.measured = make(chan struct{})
			src.retain() // fixture and transferred load have separate ownership
			p.prepared = &nextPreparation{p.preparationKey(p.queue[tc.row]), src}
			started := make(chan struct{})
			tick := make(chan time.Time)
			p.calibrationTimer = clockForCalibration(t, started, tick)
			tc.selectTrack(p)
			<-started
			if !p.loading || p.out != nil {
				t.Fatal("manual load became audible before gain decision")
			}
			tick <- time.Time{}
			for p.loading {
				next(t, posts)
			}
			wait()
			if p.at != 0 || p.track.ID != tc.target || p.gain != 1 {
				t.Fatalf("selection=%d track=%d gain=%v", p.at, p.track.ID, p.gain)
			}
			src.result = loudness.Result{Integrated: -40, TruePeak: -20}
			close(src.measured)
			if p.gain != 1 {
				t.Fatal("late calibration changed manually started song")
			}
		})
	}
}

// Replacing a queue must discard its old slot even when the selected song
// has the same ID, and repeated replacements cannot install older decoders.
func TestQueueReplacementDropsPreparation(t *testing.T) {
	p, posts, requests := preloadFixture(t)
	p.RefreshPreparation()
	old := p.prepared.source
	<-old.measured
	p.repeat = RepeatOne
	for _, name := range []string{"replacement one", "replacement two"} {
		wait := stubFetch(t)
		previousOut := p.out
		p.PlayQueue([]netease.Track{{ID: 2, Name: name, Duration: 5000}}, 0)
		if old.background.Err() == nil {
			t.Fatal("old queue preparation not canceled")
		}
		for p.loading {
			next(t, posts)
		}
		wait()
		if previousOut != nil {
			previousOut.Close()
		}
		if p.track.Name != name || streamOwner(p.stream) == old || p.gain == 0 {
			t.Fatal("reused an older queue source")
		}
	}
	if requests.Load() != 3 {
		t.Fatalf("expected initial slot plus two new queue sources, got %d", requests.Load())
	}
}

// A manual skip waiting for a radio refill retains its calibration grace;
// an automatic end using the same asynchronous feed never gains that delay.
func TestRadioRefillPreservesManualCalibration(t *testing.T) {
	for _, manual := range []bool{false, true} {
		t.Run(map[bool]string{false: "automatic", true: "manual"}[manual], func(t *testing.T) {
			p, posts, _ := preloadFixture(t)
			wait := stubFetch(t)
			p.queue = p.queue[:1]
			p.queueIDs = p.queueIDs[:1]
			p.source = p.source[:1]
			p.sourceIDs = p.sourceIDs[:1]
			p.round = p.round[:1]
			p.identityOrder()
			data, err := os.ReadFile("testdata/seek.mp3")
			if err != nil {
				t.Fatal(err)
			}
			release := make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", fmt.Sprint(len(data)))
				_, _ = w.Write(data[:len(data)/2])
				w.(http.Flusher).Flush()
				<-release
				_, _ = w.Write(data[len(data)/2:])
			}))
			defer srv.Close()
			defer unblock()
			original := songURL
			songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
				return infoFromLegacy(&netease.Stream{URL: srv.URL, Size: int64(len(data)), Type: "mp3", Level: "exhigh"}), nil
			}
			defer func() { songURL = original }()
			var feed func([]netease.Track)
			p.feed = func(got func([]netease.Track)) { feed = got }
			if manual {
				p.Next()
			} else {
				p.ended()
			}
			if !p.awaiting || feed == nil {
				t.Fatal("radio did not wait for refill")
			}
			started := make(chan struct{})
			tick := make(chan time.Time)
			p.calibrationTimer = func(d time.Duration) (<-chan time.Time, func()) {
				if !manual {
					t.Error("automatic radio load waited")
				}
				return clockForCalibration(t, started, tick)(d)
			}
			feed([]netease.Track{{ID: 2, Duration: 5000}})
			if manual {
				<-started
				tick <- time.Time{}
			}
			for p.loading {
				next(t, posts)
			}
			unblock()
			wait()
			if p.track.ID != 2 || p.gain != 1 {
				t.Fatalf("radio selection: %v gain=%v", p.track, p.gain)
			}
		})
	}
}

// Enabling YouTube on Android prepares the next song even without normalization or mixing.
func TestAndroidYouTubePreparesWithoutAudioEffects(t *testing.T) {
	p, _, requests := preloadFixture(t)
	p.Normalize = nil
	p.Unlock = func() bool { return true }
	p.YouTube = func() bool { return true }
	p.refreshPreparation(true)
	if p.prepared == nil || p.prepared.key.id != 2 {
		t.Fatal("next song was not prepared")
	}
	src := p.prepared.source
	<-src.ready
	if src.err != nil || requests.Load() != 1 {
		t.Fatalf("preparation got %v, audio fetches=%d", src.err, requests.Load())
	}
}
