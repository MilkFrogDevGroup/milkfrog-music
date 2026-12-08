package player

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

// Every manual transport keeps the selected occurrence even if its source fails.
func TestManualLoadFailureKeepsTarget(t *testing.T) {
	for _, kind := range []struct {
		name string
		err  error
	}{
		{"network", &url.Error{Op: "Get", URL: "https://private.test/?token=secret", Err: io.ErrUnexpectedEOF}},
		{"unavailable", netease.ErrUnavailable}, {"not-found", unlock.ErrNotFound},
	} {
		for _, action := range []string{"next", "previous", "select", "playlist"} {
			t.Run(kind.name+"/"+action, func(t *testing.T) {
				p, posts, _ := preloadFixture(t)
				p.Normalize = func() bool { return false }
				p.repeat = RepeatOne
				wait := stubFetch(t)
				defer wait()
				original := songURL
				defer func() { songURL = original }()
				entered, release := make(chan struct{}), make(chan struct{})
				var requests atomic.Int32
				songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
					if requests.Add(1) == 1 {
						close(entered)
						<-release
					}
					return nil, kind.err
				}
				switch action {
				case "next":
					p.Next()
				case "previous":
					p.history = []queueHistoryEntry{{ID: 99, Track: netease.Track{ID: 9}}}
					p.Prev()
				case "select":
					p.Jump(2)
				case "playlist":
					p.PlayQueue([]netease.Track{{ID: 7}, {ID: 8}}, 0)
				}
				<-entered
				target, entry := p.track.ID, p.queueIDs[0]
				order := append([]uint64(nil), p.queueIDs...)
				history := len(p.history)
				close(release)
				for p.loading {
					next(t, posts)
				}
				if p.track.ID != target || p.queueIDs[0] != entry || !reflect.DeepEqual(p.queueIDs, order) || len(p.history) != history {
					t.Fatalf("failed selection jumped: target=%d actual=%d queue=%v", target, p.track.ID, p.queueIDs)
				}
				wantRequests := int32(3)
				if kind.name != "network" {
					// A permanent answer needs one lookup; only the transient
					// case retries the same source.
					wantRequests = 1
				}
				if p.playing || p.err == "" || requests.Load() != wantRequests {
					t.Fatalf("failure state playing=%t err=%q requests=%d want=%d", p.playing, p.err, requests.Load(), wantRequests)
				}
			})
		}
	}
}

// An automatic transition must not treat an API/network error as an unavailable song.
func TestAutomaticTransientLoadHoldsTarget(t *testing.T) {
	p, posts, _ := preloadFixture(t)
	p.Normalize = func() bool { return false }
	p.repeat = RepeatOne
	wait := stubFetch(t)
	defer wait()
	original := songURL
	defer func() { songURL = original }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, fmt.Errorf("netease: song url: code 405")
	}
	p.loadWith(0, 0, true, 0, false)
	for p.loading {
		next(t, posts)
	}
	requireQueue(t, p, 1, 2, 3)
	if len(p.history) != 0 || p.playing || p.err == "" {
		t.Fatal("transient failure advanced or kept playing")
	}
}

// Skipping unavailable entries uses the remaining queue length, not a shrinking half-budget.
func TestAutomaticUnavailableReachesLastEntry(t *testing.T) {
	p, posts, requests := preloadFixture(t)
	p.Normalize = func() bool { return false }
	p.repeat = RepeatOne
	originalURL, cover, lyrics := songURL, fetchCover, fetchLyrics
	called := make(chan struct{}, 6)
	fetchCover = func(string) ([]byte, error) { called <- struct{}{}; return nil, errors.New("none") }
	fetchLyrics = func(int64) (string, string, string, error) {
		called <- struct{}{}
		return "", "", "", errors.New("none")
	}
	defer func() { songURL, fetchCover, fetchLyrics = originalURL, cover, lyrics }()
	songURL = func(ctx context.Context, id int64, level string) (*sourcepkg.StreamInfo, error) {
		if id < 3 {
			return nil, netease.ErrUnavailable
		}
		return originalURL(ctx, id, level)
	}
	p.loadWith(0, 0, false, 0, false)
	for p.loading {
		next(t, posts)
	}
	for range 6 {
		<-called
	}
	if p.track.ID != 3 || p.err != "" || len(p.history) != 2 || requests.Load() != 1 {
		t.Fatalf("did not reach playable tail: track=%v history=%d err=%s", p.track, len(p.history), p.err)
	}
}

// A canceled A result cannot replace B or reset the mix state B now owns.
func TestRapidSelectionDiscardsOldLoad(t *testing.T) {
	p, posts, _ := preloadFixture(t)
	p.Normalize = func() bool { return false }
	p.repeat = RepeatOne
	original, cover := songURL, fetchCover
	covers := make(chan struct{}, 2)
	fetchCover = func(string) ([]byte, error) { covers <- struct{}{}; return nil, errors.New("none") }
	defer func() { songURL, fetchCover = original, cover }()
	// Keep lyric posts behind the cancellation barrier, so the first post is audio.
	p.ResolveLyrics = func(ctx context.Context, _ netease.Track) (lyricsource.Result, error) {
		<-ctx.Done()
		return lyricsource.Result{}, ctx.Err()
	}
	defer func() {
		if p.lyricCancel != nil {
			p.lyricCancel()
		}
	}()
	entered, release := make(chan struct{}), make(chan struct{})
	songURL = func(ctx context.Context, id int64, level string) (*sourcepkg.StreamInfo, error) {
		if id == 1 {
			close(entered)
			<-release
			return nil, errors.New("old failure")
		}
		return original(ctx, id, level)
	}
	p.loadWith(0, 0, false, 0, true)
	<-entered
	p.loadCancel()
	canceled := <-posts
	p.Jump(2)
	target := p.queueIDs[0]
	p.mixIn, p.mixTrim = 2*time.Second, 0.7
	canceled()
	if p.queueIDs[0] != target || p.mixIn != 2*time.Second || p.mixTrim != 0.7 || !p.loading {
		t.Fatal("old completion altered new selection")
	}
	close(release)
	for p.loading {
		next(t, posts)
	}
	<-covers
	<-covers
	if p.track.ID != 3 || p.err != "" {
		t.Fatalf("B did not win: %v %s", p.track, p.err)
	}
}

// A failed preload is discarded, so selecting the same song actually retries it.
func TestManualSelectionReopensFailedPreload(t *testing.T) {
	p, posts, requests := preloadFixture(t)
	p.Normalize = func() bool { return false }
	p.repeat = RepeatOne
	wait := stubFetch(t)
	defer wait()
	key := p.preparationKey(p.queue[1])
	failed := newPreparedSource(nil, 5000, false, nil, func(context.Context, func(string)) (*netease.Stream, stream, error) {
		return nil, nil, errors.New("preload failed")
	})
	<-failed.ready
	p.prepared = &nextPreparation{key, failed}
	p.Next()
	for p.loading {
		next(t, posts)
	}
	if p.track.ID != 2 || p.err != "" || requests.Load() != 1 {
		t.Fatal("selection reused failed preload")
	}
}

// A queued tick from an old watcher cannot act on a new plan in the same generation.
func TestMixWatcherRejectsReplacedToken(t *testing.T) {
	p := mixPlayer(t)
	old, current := make(chan struct{}), make(chan struct{})
	p.mixStop = current
	p.plan = &mixPlan{at: 1}
	if !p.mixWatchTick(old, p.gen) {
		t.Fatal("accepted replaced watcher")
	}
	close(current)
	if !p.mixWatchTick(current, p.gen) {
		t.Fatal("accepted closed watcher")
	}
	if !p.mixWatchTick(old, p.gen-1) {
		t.Fatal("accepted old generation")
	}
}

// Two occurrences of the same track cannot borrow one another's prepared mix output.
func TestMixRejectsWrongOccurrence(t *testing.T) {
	p := mixPlayer(t)
	p.queue = append(p.queue, p.queue[1])
	p.queueIDs = append(p.queueIDs, p.newQueueID())
	p.order = append(p.order, 2)
	p.plan = &mixPlan{at: 1, dur: time.Second}
	p.next = &incoming{id: 2, entryID: p.queueIDs[2], at: 1}
	if ok, why := p.mixNow(); ok || why != "changed" {
		t.Fatalf("wrong occurrence accepted: %t %s", ok, why)
	}
	p.prepare(mixPlan{at: -1}, false) // corrupt/stale indexes must not panic.
	p.prepare(mixPlan{at: 99}, false)
}

// Download HTTP failures survive decoder EOF and never print a signed URL or response body.
func TestPlaybackDiagnosticRetainsHTTPFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403); io.WriteString(w, "SECRET_BODY") }))
	defer srv.Close()
	original := songURL
	defer func() { songURL = original }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return infoFromLegacy(&netease.Stream{URL: srv.URL + "/?signature=SECRET_TOKEN", Type: "mp3"}), nil
	}
	p := &Player{}
	_, _, err := p.openOptions(netease.Track{ID: 1}, "exhigh", false, false)
	var status *playbackHTTPError
	if !errors.As(err, &status) || status.code != 403 {
		t.Fatalf("HTTP failure was lost: %T", err)
	}
	detail := safePlaybackError(err)
	if !strings.Contains(detail, "http_status=403") || !strings.Contains(detail, "stage=decode-open") || strings.Contains(detail, "SECRET") || strings.Contains(detail, srv.URL) {
		t.Fatal(detail)
	}
}

// Diagnostics expose safe status/type information rather than request/response contents.
func TestPlaybackDiagnosticRedaction(t *testing.T) {
	cases := []error{
		&url.Error{Op: "GET", URL: "https://SECRET_HOST/?signature=SECRET_TOKEN", Err: errors.New("Authorization SECRET_COOKIE")},
		fmt.Errorf("netease: /api/song/enhance/player/url/v1: 503 Service Unavailable: SECRET_BODY"),
		fmt.Errorf("netease: song url: code 405"),
	}
	for _, err := range cases {
		out := safePlaybackError(err)
		if strings.Contains(out, "SECRET") || strings.Contains(out, "https") {
			t.Fatal(out)
		}
	}
	if !strings.Contains(safePlaybackError(cases[1]), "api_code=503") || !strings.Contains(safePlaybackError(cases[2]), "api_code=405") {
		t.Fatal("missing safe status codes")
	}
}

// Rotation bounds disk use and preserves the previous diagnostic segment.
func TestPlaybackLogRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "debug.log")
	out := log.New(&playbackLogFile{path: path, limit: 64}, "", 0)
	for range 50 {
		out.Print(strings.Repeat("x", 20))
	}
	for _, name := range []string{path, path + ".1"} {
		st, err := os.Stat(name)
		if err != nil || st.Size() > 64 {
			t.Fatalf("unbounded log %v %v", st, err)
		}
	}
}

// Large playlists produce bounded snapshots while retaining current and target identities.
func TestQueueDiagnosticSnapshotBounded(t *testing.T) {
	p := &Player{}
	tracks := make([]netease.Track, 400)
	for i := range tracks {
		tracks[i].ID = int64(i + 1)
	}
	p.Cue(tracks)
	snapshot := p.queueSnapshot("test", p.queueIDs[399], 400)
	if len(snapshot) > 800 || !strings.Contains(snapshot, "count=400") || !strings.Contains(snapshot, "target=400/400") {
		t.Fatal("unbounded or missing queue snapshot")
	}
}

// Retrying a failed user selection can play that exact entry without adding history.
func TestFailedManualTargetCanRetry(t *testing.T) {
	for _, action := range []string{"play", "playlist-double-click"} {
		t.Run(action, func(t *testing.T) {
			p, posts, _ := preloadFixture(t)
			p.Normalize = func() bool { return false }
			p.repeat = RepeatOne
			original := songURL
			first := stubFetch(t)
			songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
				return nil, errors.New("temporary failure")
			}
			defer func() { songURL = original }()
			p.Jump(2)
			target, history := p.queueIDs[0], len(p.history)
			for p.loading {
				next(t, posts)
			}
			first()
			second := stubFetch(t)
			songURL = original
			if action == "play" {
				p.TogglePlay()
			} else {
				p.PlayQueueTrack(p.source, 2)
			}
			for p.loading {
				next(t, posts)
			}
			second()
			if p.queueIDs[0] != target || len(p.history) != history || p.track.ID != 3 || p.err != "" || p.out == nil {
				t.Fatal("retry did not preserve target")
			}
		})
	}
}

// Recovery after an interrupted download is not permission to skip the selected song.
func TestRecoveryFailureHoldsCurrentEntry(t *testing.T) {
	p, posts, _ := preloadFixture(t)
	p.Normalize = func() bool { return false }
	p.repeat = RepeatOne
	wait := stubFetch(t)
	defer wait()
	original := songURL
	defer func() { songURL = original }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, netease.ErrUnavailable
	}
	p.broke(io.ErrUnexpectedEOF)
	for p.loading {
		next(t, posts)
	}
	requireQueue(t, p, 1, 2, 3)
	if len(p.history) != 0 || p.playing || p.err == "" {
		t.Fatal("recovery unexpectedly skipped song")
	}
}

// A failed background slot is reused as a failure, not reopened by every analyzer.
func TestFailedBackgroundSourceDoesNotStorm(t *testing.T) {
	p, _, _ := preloadFixture(t)
	p.RefreshPreparation()
	if p.prepared == nil {
		t.Fatal("missing slot")
	}
	p.dropPreparation()
	failed := newPreparedSource(nil, 5000, false, nil, func(context.Context, func(string)) (*netease.Stream, stream, error) {
		return nil, nil, &netease.SongURLStatusError{Code: -460}
	})
	<-failed.ready
	p.prepared = &nextPreparation{p.preparationKey(p.queue[1]), failed}
	for range 8 {
		borrowed := p.sourceForMix(p.queue[1])
		if borrowed != failed {
			borrowed.release()
			t.Fatal("reopened failed background source")
		}
		borrowed.release()
	}
}

// Dropping the last owner of a preparation cancels an in-flight URL request.
func TestAbandonedSourceCancelsURLRequest(t *testing.T) {
	p, _, _ := preloadFixture(t)
	p.Normalize = func() bool { return false }
	original := songURL
	defer func() { songURL = original }()
	started, stopped := make(chan struct{}), make(chan struct{})
	songURL = func(ctx context.Context, _ int64, _ string) (*sourcepkg.StreamInfo, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	}
	target := p.queue[1]
	src := p.prepareSource(target, p.preparationKey(target), nil)
	<-started
	src.abandon()
	<-stopped
	<-src.ready
	if !errors.Is(src.err, context.Canceled) {
		t.Fatal("source request not canceled")
	}
}

// Negative request codes and retry counts are visible without logging response bodies.
func TestPlaybackDiagnosticSignedStatusAndAttempts(t *testing.T) {
	for _, err := range []error{
		fmt.Errorf("netease: song url: code -460"),
		&netease.SongURLRetryError{Attempts: 3, Err: &netease.SongURLStatusError{Code: -460}},
	} {
		detail := safePlaybackError(err)
		if !strings.Contains(detail, "api_code=-460") {
			t.Fatal(detail)
		}
	}
	detail := safePlaybackError(&netease.SongURLRetryError{Attempts: 3, Err: &netease.SongURLStatusError{Code: -460}})
	if !strings.Contains(detail, "attempts=3") {
		t.Fatal(detail)
	}
}
