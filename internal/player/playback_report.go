package player

import (
	"context"
	"log"
	"strconv"
	"sync"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

// playbackReportTimeout bounds the best-effort report without tying it to
// the playback that triggered it.
const playbackReportTimeout = 10 * time.Second

// playbackReportLookup is the one seam tests replace to see reporting
// without a network or a populated registry.
var playbackReportLookup = func(ctx context.Context, id sourcepkg.SourceID) sourcepkg.MusicSource {
	if id != "" {
		if src, err := sourcepkg.DefaultRegistry().Lookup(ctx, id); err == nil && src != nil {
			return src
		}
	}
	if id == sourcepkg.SourceNetEase {
		return neteaseStreamSource
	}
	return nil
}

// playbackReport accumulates the time one play has actually produced sound,
// independent of where in the track it is. Pauses, loading and seeks do not
// add to it. One report is sent when half the track's duration is heard.
//
// The player's thread calls reset and observe. The timer calls fire from
// another goroutine, so every field is guarded by mu.
type playbackReport struct {
	mu         sync.Mutex
	now        func() time.Time
	gen        uint64
	timer      *time.Timer
	ref        sourcepkg.Ref
	source     sourcepkg.SourceID
	duration   time.Duration
	started    time.Time
	played     time.Duration
	last       time.Time
	active     bool
	reported   bool
	reportable bool
}

func (r *playbackReport) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// reset starts a new playback identity. The same track played again is a new
// play and may report again; a retry of the same broken load keeps its state.
func (r *playbackReport) reset(t netease.Track) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gen++
	r.stopTimerLocked()
	r.duration = t.Length()
	r.reportable = t.ID > 0 && t.ProgramID == 0 && r.duration > 0
	r.ref = sourcepkg.Ref{}
	r.source = ""
	if r.reportable {
		r.ref = sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: strconv.FormatInt(t.ID, 10)}
		r.source = sourcepkg.SourceNetEase
	}
	r.started = time.Time{}
	r.played = 0
	r.last = time.Time{}
	r.active = false
	r.reported = false
}

func (r *playbackReport) stopTimerLocked() {
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
}

// observe accounts the time since the last call as audible or not, and
// sends the report once the threshold is reached.
func (r *playbackReport) observe(now time.Time, audible bool) {
	r.mu.Lock()
	if !r.reportable {
		r.mu.Unlock()
		return
	}
	r.advanceLocked(now, audible)
	report := r.takeReportLocked(false)
	if report != nil {
		r.stopTimerLocked()
		r.mu.Unlock()
		sendPlaybackReport(*report)
		return
	}
	r.armLocked()
	r.mu.Unlock()
}

// finish is called when the track ends. It reports a play that reached the
// threshold before the timer could, with Completed set.
func (r *playbackReport) finish(now time.Time, completed bool) {
	r.mu.Lock()
	if !r.reportable {
		r.mu.Unlock()
		return
	}
	r.advanceLocked(now, false)
	report := r.takeReportLocked(completed)
	r.stopTimerLocked()
	r.mu.Unlock()
	if report != nil {
		sendPlaybackReport(*report)
	}
}

func (r *playbackReport) advanceLocked(now time.Time, audible bool) {
	if audible {
		if !r.active {
			r.active = true
			if r.started.IsZero() {
				r.started = now
			}
			r.last = now
			return
		}
		if now.After(r.last) {
			r.played += now.Sub(r.last)
			r.last = now
		}
		return
	}
	if r.active && now.After(r.last) {
		r.played += now.Sub(r.last)
	}
	r.active = false
	r.last = now
}

func (r *playbackReport) takeReportLocked(completed bool) *sourcepkg.PlaybackReport {
	if r.reported || r.duration <= 0 || r.played*2 < r.duration {
		return nil
	}
	r.reported = true
	return &sourcepkg.PlaybackReport{
		Track:     r.ref,
		Source:    r.source,
		StartedAt: r.started,
		Played:    r.played,
		Completed: completed,
	}
}

func (r *playbackReport) armLocked() {
	r.stopTimerLocked()
	if !r.reportable || r.reported || !r.active {
		return
	}
	remaining := r.duration/2 - r.played
	if remaining <= 0 {
		return
	}
	gen := r.gen
	r.timer = time.AfterFunc(remaining, func() { r.fire(gen) })
}

func (r *playbackReport) fire(gen uint64) {
	r.mu.Lock()
	if gen != r.gen || !r.reportable || r.reported {
		r.mu.Unlock()
		return
	}
	r.timer = nil
	now := r.clock()
	r.advanceLocked(now, r.active)
	report := r.takeReportLocked(false)
	if report == nil {
		r.armLocked()
	}
	r.mu.Unlock()
	if report != nil {
		sendPlaybackReport(*report)
	}
}

// observePlaybackReport updates the report state from what the player is
// doing now. It runs on the player's thread.
func (p *Player) observePlaybackReport(now time.Time) {
	p.report.observe(now, p.playbackAudible())
}

func (p *Player) playbackAudible() bool {
	return p.track != nil && p.playing && !p.seeking && p.out != nil && p.out.Playing()
}

// sendPlaybackReport is deliberately detached from playback: a slow or
// failing source must never pause, fail or reorder what the listener hears.
func sendPlaybackReport(report sourcepkg.PlaybackReport) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), playbackReportTimeout)
		defer cancel()
		src := playbackReportLookup(ctx, report.Track.Source)
		reporter := optionalPlaybackReporter(src)
		if reporter == nil {
			return
		}
		if err := reporter.ReportPlayback(ctx, report); err != nil {
			log.Printf("playback report track=%s: %v", report.Track.ID, err)
		}
	}()
}

// optionalPlaybackReporter is the capability gate: a source that does not
// declare CapPlaybackReport, or has no reporter, is skipped silently.
func optionalPlaybackReporter(src sourcepkg.MusicSource) sourcepkg.PlaybackReporter {
	if src == nil || src.Capabilities().Features&sourcepkg.CapPlaybackReport == 0 {
		return nil
	}
	return src.Reporter()
}
