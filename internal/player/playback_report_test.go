package player

import (
	"context"
	"errors"
	"testing"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

type fakePlaybackReporter struct {
	reports  chan sourcepkg.PlaybackReport
	entered  chan struct{}
	release  <-chan struct{}
	finished chan struct{}
	err      error
}

func (f *fakePlaybackReporter) ReportPlayback(_ context.Context, report sourcepkg.PlaybackReport) error {
	if f.entered != nil {
		f.entered <- struct{}{}
	}
	if f.release != nil {
		<-f.release
	}
	if f.reports != nil {
		f.reports <- report
	}
	if f.finished != nil {
		close(f.finished)
	}
	return f.err
}

type fakeReportSource struct {
	sourcepkg.MusicSource
	features sourcepkg.CapabilitySet
	reporter sourcepkg.PlaybackReporter
}

func (s fakeReportSource) Capabilities() sourcepkg.Capabilities {
	return sourcepkg.Capabilities{Features: s.features}
}

func (s fakeReportSource) Reporter() sourcepkg.PlaybackReporter { return s.reporter }

func stubPlaybackReport(t *testing.T, features sourcepkg.CapabilitySet, reporter sourcepkg.PlaybackReporter) {
	t.Helper()
	old := playbackReportLookup
	playbackReportLookup = func(context.Context, sourcepkg.SourceID) sourcepkg.MusicSource {
		return fakeReportSource{features: features, reporter: reporter}
	}
	t.Cleanup(func() { playbackReportLookup = old })
}

// newReportPlayer starts one play with a fake clock.
func newReportPlayer(t *testing.T, track netease.Track) (*Player, func() time.Time, func(time.Time)) {
	t.Helper()
	p := New(func(func()) {})
	p.Cue([]netease.Track{track})
	now := time.Unix(1_700_000_000, 0)
	p.report.now = func() time.Time { return now }
	p.newPlay(track)
	t.Cleanup(func() { p.report.reset(netease.Track{}) })
	return p, func() time.Time { return now }, func(at time.Time) { now = at }
}

func waitReport(t *testing.T, reports <-chan sourcepkg.PlaybackReport) sourcepkg.PlaybackReport {
	t.Helper()
	select {
	case report := <-reports:
		return report
	case <-time.After(2 * time.Second):
		t.Fatal("playback report never arrived")
		return sourcepkg.PlaybackReport{}
	}
}

func noReport(t *testing.T, reports <-chan sourcepkg.PlaybackReport) {
	t.Helper()
	select {
	case report := <-reports:
		t.Fatalf("unexpected report: %+v", report)
	default:
	}
}

// A play reports once when it reaches half the track, not before.
func TestPlaybackReportAtHalfDuration(t *testing.T) {
	reports := make(chan sourcepkg.PlaybackReport, 4)
	stubPlaybackReport(t, sourcepkg.CapPlaybackReport, &fakePlaybackReporter{reports: reports})
	track := netease.Track{ID: 42, Duration: 200_000}
	p, now, setNow := newReportPlayer(t, track)
	base := now()
	p.report.observe(base, true)
	setNow(base.Add(98 * time.Second))
	p.report.observe(now(), true)
	noReport(t, reports)

	setNow(base.Add(100 * time.Second))
	p.report.observe(now(), true)
	report := waitReport(t, reports)
	if report.Track.ID != "42" || report.Played != 100*time.Second {
		t.Fatalf("report=%+v, want track 42 played 100s", report)
	}

	// Pausing, seeking or playing on does not report the same play again.
	setNow(base.Add(150 * time.Second))
	p.report.observe(now(), true)
	noReport(t, reports)
}

// Paused time is not listening time, even when the pause is longer than the
// track.
func TestPlaybackReportExcludesPausedTime(t *testing.T) {
	reports := make(chan sourcepkg.PlaybackReport, 4)
	stubPlaybackReport(t, sourcepkg.CapPlaybackReport, &fakePlaybackReporter{reports: reports})
	track := netease.Track{ID: 42, Duration: 200_000}
	p, now, setNow := newReportPlayer(t, track)
	base := now()
	p.report.observe(base, true)
	setNow(base.Add(10 * time.Second))
	p.report.observe(now(), true)
	// Pause exactly here, then let a long time pass while nothing is heard.
	p.report.observe(now(), false)
	setNow(base.Add(900 * time.Second))
	p.report.observe(now(), false)
	noReport(t, reports)

	setNow(base.Add(900 * time.Second))
	p.report.observe(now(), true)
	setNow(base.Add(990 * time.Second))
	p.report.observe(now(), true)
	report := waitReport(t, reports)
	if report.Played != 100*time.Second {
		t.Fatalf("played=%v, want 100s", report.Played)
	}
}

// Switching tracks never resends the old play; replaying the same song from
// its start is a new play that may report again.
func TestPlaybackReportPerPlay(t *testing.T) {
	reports := make(chan sourcepkg.PlaybackReport, 4)
	stubPlaybackReport(t, sourcepkg.CapPlaybackReport, &fakePlaybackReporter{reports: reports})
	track := netease.Track{ID: 42, Duration: 200_000}
	p, now, setNow := newReportPlayer(t, track)
	base := now()
	p.report.observe(base, true)
	setNow(base.Add(100 * time.Second))
	p.report.observe(now(), true)
	waitReport(t, reports)

	p.newPlay(netease.Track{ID: 43, Duration: 200_000})
	base = base.Add(200 * time.Second)
	setNow(base)
	p.report.observe(now(), true)
	setNow(base.Add(10 * time.Second))
	p.report.observe(now(), true)
	noReport(t, reports)

	p.newPlay(track)
	base = base.Add(20 * time.Second)
	setNow(base)
	p.report.observe(now(), true)
	setNow(base.Add(100 * time.Second))
	p.report.observe(now(), true)
	if report := waitReport(t, reports); report.Track.ID != "42" {
		t.Fatalf("new play reported %+v", report)
	}
}

// A track with no known duration, a local file and a podcast episode are
// never guessed at.
func TestPlaybackReportSkipsUnknownTrackKinds(t *testing.T) {
	for _, tc := range []struct {
		name  string
		track netease.Track
	}{
		{"unknown duration", netease.Track{ID: 42}},
		{"local file", netease.Track{ID: -5, Duration: 200_000}},
		{"podcast episode", netease.Track{ID: 42, ProgramID: 9, Duration: 200_000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reports := make(chan sourcepkg.PlaybackReport, 1)
			stubPlaybackReport(t, sourcepkg.CapPlaybackReport, &fakePlaybackReporter{reports: reports})
			p, now, setNow := newReportPlayer(t, tc.track)
			base := now()
			p.report.observe(base, true)
			setNow(base.Add(10 * time.Minute))
			p.report.observe(now(), true)
			noReport(t, reports)
		})
	}
}

// The capability bit and a non-nil optional service are both required.
func TestPlaybackReportCapabilityGate(t *testing.T) {
	reporter := &fakePlaybackReporter{}
	if got := optionalPlaybackReporter(fakeReportSource{reporter: reporter}); got != nil {
		t.Fatal("reported without CapPlaybackReport")
	}
	if got := optionalPlaybackReporter(fakeReportSource{features: sourcepkg.CapPlaybackReport}); got != nil {
		t.Fatal("reported with a nil optional service")
	}
	if got := optionalPlaybackReporter(fakeReportSource{features: sourcepkg.CapPlaybackReport, reporter: reporter}); got == nil {
		t.Fatal("declared capability was ignored")
	}
}

// A reporter that blocks or fails must not pause, fail or hold up playback.
func TestPlaybackReportFailureDoesNotAffectPlayback(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	finished := make(chan struct{})
	stubPlaybackReport(t, sourcepkg.CapPlaybackReport, &fakePlaybackReporter{
		entered: entered, release: release, finished: finished, err: errors.New("offline"),
	})
	track := netease.Track{ID: 42, Duration: 200_000}
	p, now, setNow := newReportPlayer(t, track)
	p.playing = true
	base := now()
	p.report.observe(base, true)
	setNow(base.Add(100 * time.Second))
	done := make(chan struct{})
	go func() {
		p.report.observe(now(), true)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("reporting blocked the player")
	}
	if !p.playing || p.err != "" {
		t.Fatalf("playback changed: playing=%v err=%q", p.playing, p.err)
	}
	<-entered
	close(release)
	<-finished
	if !p.playing || p.err != "" {
		t.Fatalf("reporter failure changed playback: playing=%v err=%q", p.playing, p.err)
	}
}
