package player

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"milkfrog-music/internal/loudness"
	"milkfrog-music/internal/netease"
)

func calibrationSource() (*preparedSource, context.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	return &preparedSource{measured: make(chan struct{}), measureCancel: cancel}, ctx
}
func clockForCalibration(t *testing.T, started chan<- struct{}, tick <-chan time.Time) calibrationTimer {
	return func(d time.Duration) (<-chan time.Time, func()) {
		if d != 3*time.Second {
			t.Errorf("budget %v", d)
		}
		close(started)
		return tick, func() {}
	}
}

// Manual uncached selections get a bounded three-second chance, while all
// automatic transitions after the first load choose a gain without waiting.
func TestCalibrationBudgets(t *testing.T) {
	p := &Player{}
	if p.loadBudget(false) != 3*time.Second {
		t.Fatal("first load has no grace period")
	}
	if p.loadBudget(false) != 0 {
		t.Fatal("automatic load waited")
	}
	for range 3 {
		if p.loadBudget(true) != 3*time.Second {
			t.Fatal("manual load lost grace period")
		}
	}
	if p.loadBudget(false) != 0 {
		t.Fatal("manual selection reset first-load exemption")
	}
}

// A fake clock expires calibration without sleeping, cancels only that job,
// and a result arriving afterwards cannot change the chosen fallback gain.
func TestCalibrationTimeoutAndLateResult(t *testing.T) {
	src, canceled := calibrationSource()
	meta := &netease.Stream{Gain: -5, Peak: .7}
	started := make(chan struct{})
	tick := make(chan time.Time)
	gains := make(chan float64, 1)
	go func() {
		gains <- freezeGain(context.Background(), src, meta, true, 3*time.Second, clockForCalibration(t, started, tick))
	}()
	<-started
	tick <- time.Time{}
	gain := <-gains
	if gain != normGain(meta) {
		t.Fatalf("gain %v", gain)
	}
	if canceled.Err() == nil {
		t.Fatal("timed out analyzer not canceled")
	}
	src.result = loudness.Result{Integrated: -25, TruePeak: -10}
	close(src.measured)
	if gain != normGain(meta) {
		t.Fatal("late result changed chosen gain")
	}
}

// A completed calibration wins immediately, without allocating even a timer;
// missing results and canceled loads preserve the metadata fallback.
func TestCalibrationSelection(t *testing.T) {
	for _, manual := range []bool{false, true} {
		src, _ := calibrationSource()
		src.result = loudness.Result{Integrated: -20, TruePeak: -10}
		close(src.measured)
		budget := time.Duration(0)
		if manual {
			budget = 3 * time.Second
		}
		timer := func(time.Duration) (<-chan time.Time, func()) {
			t.Fatal("waited for cached calibration")
			return nil, nil
		}
		got := freezeGain(context.Background(), src, &netease.Stream{Gain: 6}, true, budget, timer)
		if math.Abs(got-math.Pow(10, 4.0/20)) > .00001 {
			t.Fatalf("local gain %v, +4dB preamp must not stack", got)
		}
	}
	src, canceled := calibrationSource()
	got := freezeGain(context.Background(), src, nil, true, 0, func(time.Duration) (<-chan time.Time, func()) {
		t.Fatal("automatic transition waited")
		return nil, nil
	})
	if got != 1 || canceled.Err() == nil {
		t.Fatal("automatic fallback did not cancel analyzer")
	}
	src, _ = calibrationSource()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := make(chan struct{})
	tick := make(chan time.Time)
	if got = freezeGain(ctx, src, nil, true, 3*time.Second, clockForCalibration(t, started, tick)); got != 1 {
		t.Fatal("canceled selection gained")
	}
}

// A user setting change affects the next song, but manual volume, seek, pause
// and resume continue using the fixed normalization of the current programme.
func TestNormalizationIsFrozen(t *testing.T) {
	ch, p := posted()
	defer p.out.Close()
	normalized := true
	p.Normalize = func() bool { return normalized }
	p.normalizing, p.gain = true, .5
	p.SetVolume(.8)
	before := p.effectiveGain()
	normalized = false
	p.PlaybackSettingsChanged()
	p.SetVolume(.8)
	if p.effectiveGain() != before {
		t.Fatal("setting changed current gain")
	}
	p.TogglePlay()
	next(t, ch)
	p.TogglePlay()
	p.Seek(time.Minute)
	next(t, ch)
	if p.effectiveGain() != before {
		t.Fatal("transport changed fixed gain")
	}
	p.repeat = RepeatOne
	p.ended()
	if p.effectiveGain() != before {
		t.Fatal("loop recalibrated")
	}
	p.SetVolume(.4)
	if math.Abs(p.effectiveGain()-before/4) > .00001 {
		t.Fatal("manual volume lost frozen normalization")
	}
}

func fixtureSource(t *testing.T, normalize bool, store *loudness.Store) *preparedSource {
	t.Helper()
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	src := newPreparedSource(nil, 5000, normalize, store, func(context.Context, func(string)) (*netease.Stream, stream, error) {
		s, err := openStream(downloaded(b), 5000)
		return &netease.Stream{}, s, err
	})
	t.Cleanup(src.abandon)
	return src
}

// Complete MP3 decoding is required before caching; partial frames and read
// errors cannot be mistaken for the tolerant playback decoder's normal EOF.
func TestCompleteLoudnessMeasurement(t *testing.T) {
	src := fixtureSource(t, true, loudness.NewStore(t.TempDir()))
	<-src.measured
	if src.measureErr != nil {
		t.Fatal(src.measureErr)
	}
	if !src.result.Valid() {
		t.Fatal("invalid result")
	}
	b, _ := os.ReadFile("testdata/seek.mp3")
	for _, cut := range []int{1, 100} {
		dl := downloaded(b[:len(b)-cut])
		if _, err := mp3Frames(context.Background(), dl); err == nil {
			t.Fatal("accepted a truncated last frame")
		}
		dl.Close()
	}
	dl := downloaded(b)
	dl.size++
	if _, err := dl.digest(context.Background()); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("accepted incomplete transfer: %v", err)
	}
	dl.Close()
}

// Playback, mix and background analysis use independent decoders of the same
// root; canceling an analysis/slot must never close the audible stream.
func TestSharedSourceOwnership(t *testing.T) {
	src := fixtureSource(t, false, nil)
	ctx := context.Background()
	_, playing, err := src.lease(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, incoming, err := src.lease(ctx)
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := src.completedLease(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dl, _ := playing.source()
	same, _ := incoming.source()
	third, _ := analysis.source()
	if dl != same || dl != third {
		t.Fatal("download not shared")
	}
	src.measureCancel()
	_ = analysis.Close()
	_ = incoming.Close()
	buf := make([]float32, 4096)
	if n, err := playing.Read(buf); n == 0 || err != nil {
		t.Fatalf("analysis canceled playback: %d %v", n, err)
	}
	_ = playing.Close()
}

// Waiting for another download is cancelable without closing or modifying it.
func TestAnalysisWaitDoesNotCancelDownload(t *testing.T) {
	dl := downloaded([]byte{1, 2, 3})
	dl.done = false
	defer dl.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- dl.complete(ctx) }()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	dl.mu.Lock()
	stopped := dl.done || dl.closed
	dl.mu.Unlock()
	if stopped {
		t.Fatal("canceled shared download")
	}
}

// A prepared target cannot fetch before the current download completes, but a
// manual skip promotes that same slot instead of opening a second download.
func TestPreloadGateAndPromotion(t *testing.T) {
	gate := downloaded([]byte{1})
	gate.done = false
	defer gate.Close()
	var opens atomic.Int32
	opened := make(chan struct{})
	src := newPreparedSource(gate, 0, false, nil, func(context.Context, func(string)) (*netease.Stream, stream, error) {
		opens.Add(1)
		close(opened)
		return nil, nil, errors.New("test source")
	})
	defer src.abandon()
	// The unfulfilled gate is deterministic: there is no legal open path yet.
	if opens.Load() != 0 {
		t.Fatal("preload competed with current buffering")
	}
	src.promote()
	src.promote()
	<-opened
	<-src.ready
	if opens.Load() != 1 {
		t.Fatal("promotion downloaded twice")
	}
}

// A calibration completing before the fake deadline is used for this start,
// and its timer is stopped rather than left able to affect later playback.
func TestCalibrationCompletesDuringManualGrace(t *testing.T) {
	src, _ := calibrationSource()
	started := make(chan struct{})
	tick := make(chan time.Time)
	stopped := make(chan struct{})
	done := make(chan float64, 1)
	go func() {
		done <- freezeGain(context.Background(), src, nil, true, 3*time.Second,
			func(d time.Duration) (<-chan time.Time, func()) {
				if d != 3*time.Second {
					t.Errorf("budget %v", d)
				}
				close(started)
				return tick, func() { close(stopped) }
			})
	}()
	<-started
	src.result = loudness.Result{Integrated: -21, TruePeak: -10}
	close(src.measured)
	if gain := <-done; gain != src.result.Gain() {
		t.Fatalf("gain %v", gain)
	}
	<-stopped
}

// A complete transport containing only a preview, or an incomplete FLAC
// frame, must not qualify as whole-song calibration.
func TestLoudnessRejectsFragmentsAndTruncatedFLAC(t *testing.T) {
	for _, ext := range []string{"mp3", "flac"} {
		b, err := os.ReadFile("testdata/seek." + ext)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name     string
			data     []byte
			duration int64
			valid    bool
		}{
			{"whole", b, 5000, true},
			{"preview", b, 180000, false},
			{"truncated", b[:len(b)-100], 5000, false},
		} {
			t.Run(ext+"/"+tc.name, func(t *testing.T) {
				src := newPreparedSource(nil, tc.duration, true, nil, func(context.Context, func(string)) (*netease.Stream, stream, error) {
					s, e := openStream(downloaded(tc.data), tc.duration)
					return &netease.Stream{}, s, e
				})
				defer src.abandon()
				<-src.measured
				if (src.measureErr == nil) != tc.valid {
					t.Fatalf("valid=%v error=%v", tc.valid, src.measureErr)
				}
			})
		}
	}
}

// Natural download completion releases the preparation gate without manual
// promotion, and repeated completion signals still open only one source.
func TestPreloadGateCompletion(t *testing.T) {
	gate := downloaded([]byte{1})
	gate.done = false
	defer gate.Close()
	var opens atomic.Int32
	src := newPreparedSource(gate, 0, false, nil, func(context.Context, func(string)) (*netease.Stream, stream, error) {
		opens.Add(1)
		return nil, nil, errors.New("fixture")
	})
	defer src.abandon()
	gate.mu.Lock()
	gate.done = true
	gate.cond.Broadcast()
	gate.mu.Unlock()
	<-src.ready
	if opens.Load() != 1 {
		t.Fatal("did not release gate exactly once")
	}
}

// A cached result is reused only for the identical encoded content; changing
// even a legal tail tag requires a fresh measurement, despite identical PCM.
func TestMeasuredContentCacheIdentity(t *testing.T) {
	data, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	store := loudness.NewStore(t.TempDir())
	dl := downloaded(data)
	digest, err := dl.digest(context.Background())
	dl.Close()
	if err != nil {
		t.Fatal(err)
	}
	sentinel := loudness.Result{Integrated: -44, TruePeak: -30}
	if err = store.Put(digest, sentinel); err != nil {
		t.Fatal(err)
	}
	src := fixtureSource(t, true, store)
	<-src.measured
	if src.measureErr != nil || src.result != sentinel {
		t.Fatal("identical content did not reuse cache")
	}
	tag := make([]byte, 128)
	copy(tag, "TAG")
	tagged := append(append([]byte(nil), data...), tag...)
	other := newPreparedSource(nil, 5000, true, store, func(context.Context, func(string)) (*netease.Stream, stream, error) {
		s, err := openStream(downloaded(tagged), 5000)
		return &netease.Stream{}, s, err
	})
	defer other.abandon()
	<-other.measured
	if other.measureErr != nil || other.result == sentinel {
		t.Fatalf("different content reused result: %+v %v", other.result, other.measureErr)
	}
}

// Promoting a preload shows its current phase; stale or background progress cannot change the foreground phase.
func TestLoadingStatusFollowsForegroundSource(t *testing.T) {
	posts := 0
	p := &Player{loading: true, post: func(func()) { posts++ }}
	first, next := &preparedSource{}, &preparedSource{}
	p.watchLoadingSource(first)
	first.report("first search")
	next.report("next download")
	if got := p.LoadingStatus(); got != "first search" || posts != 1 {
		t.Fatalf("background changed foreground: %q, posts=%d", got, posts)
	}
	p.watchLoadingSource(next)
	first.report("late search")
	if got := p.LoadingStatus(); got != "next download" || posts != 1 {
		t.Fatalf("promotion lost the existing phase: %q, posts=%d", got, posts)
	}
	next.report("next decode")
	next.report("next decode")
	if got := p.LoadingStatus(); got != "next decode" || posts != 2 {
		t.Fatalf("foreground phase update: %q, posts=%d", got, posts)
	}
	p.watchLoadingSource(nil)
	next.report("late decode")
	if got := p.LoadingStatus(); got == "late decode" || posts != 2 {
		t.Fatalf("detached source changed foreground: %q, posts=%d", got, posts)
	}
}
