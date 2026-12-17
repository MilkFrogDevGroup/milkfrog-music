package player

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

// A completed YouTube miss used to rerun the same queries; only this playback attempt should skip them.
// A completed YouTube miss does not count as an outage: the next playback
// asks it again, and a transient YouTube failure is retried in the same one.
func TestSourceRotationYouTubeMissAndTransient(t *testing.T) {
	for _, tc := range []struct {
		name string
		miss error
		want []string
	}{
		{"completed", unlock.ErrYouTubeNoMatch, []string{"netease", "kuwo", "youtube"}},
		{"timeout", context.DeadlineExceeded, []string{"netease", "kuwo", "youtube", "netease", "kuwo", "youtube"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			attempts := 0
			lookup := sourceLookup{
				names: func(unlock.Options) []string { return []string{unlock.SourceKuwo, unlock.SourceYouTube} },
				url: func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
					calls = append(calls, "netease")
					return nil, netease.ErrUnavailable
				},
				fallback: func(_ context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
					calls = append(calls, opts.Source)
					if opts.Source == unlock.SourceKuwo {
						return nil, unlock.ErrNotFound
					}
					attempts++
					if attempts == 1 {
						return nil, tc.miss
					}
					return &unlock.Stream{URL: "youtube-audio"}, nil
				},
			}
			p, ctx := &Player{}, context.Background()
			info, err := lookup.resolve(ctx, p, netease.Track{ID: 1}, "higher", true, true, 0, nil)
			if !reflect.DeepEqual(calls, tc.want) {
				t.Fatalf("provider calls=%v, want %v", calls, tc.want)
			}
			if tc.miss == unlock.ErrYouTubeNoMatch {
				if info != nil || !errors.Is(err, unlock.ErrNotFound) {
					t.Fatalf("first play returned %+v, %v", info, err)
				}
				info, err = lookup.resolve(ctx, p, netease.Track{ID: 1}, "higher", true, true, 0, nil)
			}
			if err != nil || info == nil || info.URL != "youtube-audio" {
				t.Fatalf("YouTube did not recover: %+v, %v", info, err)
			}
		})
	}
}

func stubSourceOrder(t *testing.T) {
	t.Helper()
	oldURL, oldFind, oldNames := songURL, findStream, sourceNames
	t.Cleanup(func() { songURL, findStream, sourceNames = oldURL, oldFind, oldNames })
	sourceNames = func(opts unlock.Options) []string {
		if opts.YouTube {
			return []string{unlock.SourceKuwo, unlock.SourceYouTube}
		}
		return []string{unlock.SourceKuwo}
	}
}

// The production resolver asks the supplemental source with the unified
// Track's title, artists and duration, not NetEase's private fields.
func TestSourceResolverFallbackUsesUnifiedTrack(t *testing.T) {
	stubSourceOrder(t)
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, netease.ErrUnavailable
	}
	var got unlock.Query
	findStream = func(_ context.Context, q unlock.Query, _ string, _ unlock.Options) (*unlock.Stream, error) {
		got = q
		return &unlock.Stream{URL: "audio", Type: "mp3", Level: "exhigh"}, nil
	}
	track := netease.Track{ID: 42, Name: "Song", Artists: []netease.Artist{{Name: "Artist"}}, Duration: 10000}
	p := &Player{}
	resolver := newStreamResolver(p, track, "exhigh", true, true, snapshotSourceLookup(p), nil, 1)
	info, err := resolver.GetStreamURL(context.Background(), streamRequest(track, "exhigh"))
	if err != nil || info == nil || info.Source != sourcepkg.SourceID(unlock.SourceKuwo) {
		t.Fatalf("info=%+v err=%v", info, err)
	}
	if got.Name != "Song" || !reflect.DeepEqual(got.Artists, []string{"Artist"}) || got.Duration != 10*time.Second {
		t.Fatalf("fallback query=%+v", got)
	}
}

// A rate limit retries NetEase, never another provider, and never skips.
func TestSourceRotationRateLimitRetriesPrimary(t *testing.T) {
	stubSourceOrder(t)
	delays := stubRateLimitSleep(t)
	var calls []string
	songURL = func(_ context.Context, id int64, level string) (*sourcepkg.StreamInfo, error) {
		if id != 42 || level != "exhigh" {
			t.Fatal("changed target")
		}
		calls = append(calls, "netease")
		return nil, &netease.SongURLStatusError{Code: -460}
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		t.Fatal("a rate limit must not change source")
		return nil, nil
	}
	p := &Player{}
	info, err := p.resolveSource(context.Background(), netease.Track{ID: 42, Name: "Song", Artists: []netease.Artist{{Name: "Artist"}}, Duration: 10000}, "exhigh", true, true, 1)
	if want := []string{"netease", "netease", "netease", "netease"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls=%v, want %v", calls, want)
	}
	if want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}; !reflect.DeepEqual(*delays, want) {
		t.Fatalf("backoffs=%v, want %v", *delays, want)
	}
	var status *netease.SongURLStatusError
	var retry *netease.SongURLRetryError
	if info != nil || !errors.As(err, &status) || status.Code != -460 || !errors.As(err, &retry) || retry.Attempts != 4 || errors.Is(err, unlock.ErrNotFound) {
		t.Fatalf("info=%v err=%T", info, err)
	}
	if v := sourcepkg.ClassifyStreamError(err); v.Skip || v.ChangeSource || !v.Retry {
		t.Fatalf("rate limit verdict %+v", v)
	}
}

// A permanent unavailability asks each provider once and stops at the first success.
func TestSourceRotationPermanentUsesFallback(t *testing.T) {
	stubSourceOrder(t)
	var calls []string
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		calls = append(calls, "netease")
		return nil, netease.ErrUnavailable
	}
	findStream = func(_ context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
		calls = append(calls, opts.Source)
		if opts.Source == unlock.SourceKuwo {
			return nil, unlock.ErrNotFound
		}
		return &unlock.Stream{URL: "audio", Type: "mp3", Level: "exhigh"}, nil
	}
	p := &Player{}
	info, err := p.resolveSource(context.Background(), netease.Track{ID: 42, Name: "Song", Artists: []netease.Artist{{Name: "Artist"}}, Duration: 10000}, "exhigh", true, true, 1)
	want := []string{"netease", "kuwo", "youtube"}
	if !reflect.DeepEqual(calls, want) || err != nil || info == nil || info.URL != "audio" {
		t.Fatalf("calls=%v info=%v err=%T", calls, info, err)
	}
}

// A terminal verdict from a source adapter keeps its skip signal across the
// resolver boundary instead of collapsing back into plain CodeUnavailable.
func TestTerminalVerdictSurvivesResolver(t *testing.T) {
	stubSourceOrder(t)
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, &sourcepkg.SourceError{
			Source: sourcepkg.SourceNetEase, Op: "GetStreamURL",
			Code: sourcepkg.CodeUnavailable, UnavailableKind: sourcepkg.UnavailableNoCopyright,
			Err: netease.ErrNoCopyright,
		}
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		return nil, unlock.ErrNotFound
	}
	p := &Player{}
	track := netease.Track{ID: 1}
	resolver := newStreamResolver(p, track, "exhigh", true, true, snapshotSourceLookup(p), nil, 1)
	_, err := resolver.GetStreamURL(context.Background(), streamRequest(track, "exhigh"))
	if !errors.Is(err, sourcepkg.ErrNoPlayableSource) || !sourcepkg.ClassifyStreamError(err).Skip {
		t.Fatalf("terminal verdict lost: %v", err)
	}
	if !errors.Is(err, netease.ErrUnavailable) || !errors.Is(err, netease.ErrNoCopyright) {
		t.Fatalf("reason lost: %v", err)
	}
}

// Disabled fallbacks, unavailable tools and paid radio programs never invoke an inapplicable source.
func TestSourceRotationSkipsDisabled(t *testing.T) {
	for _, mode := range []string{"unlock-off", "youtube-off", "tools-missing", "radio"} {
		t.Run(mode, func(t *testing.T) {
			stubSourceOrder(t)
			if mode == "tools-missing" {
				sourceNames = func(unlock.Options) []string { return []string{unlock.SourceKuwo} }
			}
			var calls []string
			songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
				calls = append(calls, "netease")
				return nil, netease.ErrUnavailable
			}
			findStream = func(_ context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
				calls = append(calls, opts.Source)
				return nil, unlock.ErrNotFound
			}
			tr := netease.Track{ID: 1}
			if mode == "radio" {
				tr.ProgramID = 9
			}
			p := &Player{}
			_, err := p.resolveSource(context.Background(), tr, "exhigh", mode != "unlock-off", mode != "youtube-off", 1)
			want := []string{"netease"}
			if mode == "youtube-off" || mode == "tools-missing" {
				want = []string{"netease", "kuwo"}
			}
			wantErr := netease.ErrUnavailable
			if mode == "youtube-off" || mode == "tools-missing" {
				wantErr = unlock.ErrNotFound
			}
			if !reflect.DeepEqual(calls, want) || !errors.Is(err, wantErr) {
				t.Fatalf("calls=%v err=%T", calls, err)
			}
		})
	}
}

// Canceling any provider stops rotation immediately, and late files are discarded instead of reaching playback.
func TestSourceRotationCancellation(t *testing.T) {
	for _, target := range []string{"netease", "kuwo", "youtube"} {
		t.Run(target, func(t *testing.T) {
			stubSourceOrder(t)
			path := filepath.Join(t.TempDir(), "late.mp3")
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				entered := make(chan struct{})
				var calls []string
				visit := func(name string) bool {
					calls = append(calls, name)
					if name != target {
						return false
					}
					close(entered)
					<-ctx.Done()
					if err := os.WriteFile(path, []byte("late"), 0600); err != nil {
						t.Error(err)
					}
					return true
				}
				songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
					if visit("netease") {
						return infoFromLegacy(&netease.Stream{Path: path}), nil
					}
					return nil, netease.ErrUnavailable
				}
				findStream = func(_ context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
					if visit(opts.Source) {
						return &unlock.Stream{Path: path}, nil
					}
					return nil, unlock.ErrNotFound
				}
				done := make(chan error, 1)
				go func() {
					_, err := (&Player{}).resolveSource(ctx, netease.Track{ID: 1}, "exhigh", true, true, 1)
					done <- err
				}()
				<-entered
				cancel()
				if err := <-done; !errors.Is(err, context.Canceled) {
					t.Fatalf("err=%T", err)
				}
				if calls[len(calls)-1] != target || len(calls) > 3 {
					t.Fatalf("continued after cancellation: %v", calls)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("late source file leaked")
				}
			})
		})
	}
}

// A permanent primary failure yields to Kuwo, whose budget is not the primary's two seconds.
func TestSourceRotationIndependentBudget(t *testing.T) {
	stubSourceOrder(t)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
			return nil, netease.ErrUnavailable
		}
		var calls []string
		findStream = func(parent context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
			calls = append(calls, opts.Source)
			if parent != ctx {
				t.Fatal("provider did not inherit playback context")
			}
			time.Sleep(3 * time.Second)
			return &unlock.Stream{URL: "audio"}, parent.Err()
		}
		start := time.Now()
		info, err := (&Player{}).resolveSource(ctx, netease.Track{ID: 1}, "exhigh", true, true, 1)
		if err != nil || info == nil || time.Since(start) != 3*time.Second || !reflect.DeepEqual(calls, []string{"kuwo"}) {
			t.Fatalf("calls=%v elapsed=%v err=%T", calls, time.Since(start), err)
		}
	})
}

// A malformed successful response retries the same source and never fans out.
func TestSourceRotationRejectsEmptySuccess(t *testing.T) {
	stubSourceOrder(t)
	calls := 0
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		calls++
		return nil, nil
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		t.Fatal("an empty response must not change source")
		return nil, nil
	}
	info, err := (&Player{}).resolveSource(context.Background(), netease.Track{ID: 1}, "exhigh", true, true, 1)
	if err == nil || info != nil || calls != 3 {
		t.Fatalf("calls=%d info=%v err=%T", calls, info, err)
	}
	if v := sourcepkg.ClassifyStreamError(err); v.Skip || v.ChangeSource {
		t.Fatalf("empty response verdict %+v", v)
	}
}

// A permanently unavailable primary still reaches another source's decoder.
func TestOpenPermanentFailureFallsBack(t *testing.T) {
	p, _, _ := preloadFixture(t)
	stubSourceOrder(t)
	playable := songURL
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, netease.ErrUnavailable
	}
	var calls []string
	findStream = func(ctx context.Context, _ unlock.Query, level string, opts unlock.Options) (*unlock.Stream, error) {
		calls = append(calls, opts.Source)
		if opts.Source == unlock.SourceKuwo {
			return nil, unlock.ErrNotFound
		}
		info, err := playable(ctx, 99, level)
		if err != nil {
			return nil, err
		}
		return &unlock.Stream{URL: info.URL, Type: legacyType(info.Format), Level: levelForQuality(info.Quality), Size: info.Size}, nil
	}
	_, s, err := p.openOptionsContext(context.Background(), netease.Track{ID: 99, Duration: 5000}, "exhigh", true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !reflect.DeepEqual(calls, []string{"kuwo", "youtube"}) {
		t.Fatalf("calls=%v", calls)
	}
	buf := make([]float32, 128)
	if n, err := s.Read(buf); n == 0 || err != nil {
		t.Fatalf("fallback audio unavailable: %d %v", n, err)
	}
}

// A rate-limited primary retries itself and never reaches a fallback decoder.
func TestOpenRateLimitDoesNotFallBack(t *testing.T) {
	p, _, _ := preloadFixture(t)
	stubSourceOrder(t)
	stubRateLimitSleep(t)
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, &netease.SongURLStatusError{Code: -460}
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		t.Fatal("a rate limit must not change source")
		return nil, nil
	}
	info, s, err := p.openOptionsContext(context.Background(), netease.Track{ID: 99, Duration: 5000}, "exhigh", true, true)
	if err == nil || info != nil || s != nil {
		t.Fatalf("info=%v stream=%v err=%v", info, s, err)
	}
	if !isSongURLTemporary(err) {
		t.Fatalf("rate limit lost: %v", err)
	}
	if v := sourcepkg.ClassifyStreamError(err); v.Skip || v.ChangeSource {
		t.Fatalf("rate limit verdict %+v", v)
	}
}

// Replacing an obsolete preparation cancels an in-flight fallback, not merely the NetEase request.
func TestAbandonedFallbackCancelsLookup(t *testing.T) {
	p, _, _ := preloadFixture(t)
	stubSourceOrder(t)
	p.Normalize = func() bool { return false }
	p.Unlock = func() bool { return true }
	p.YouTube = func() bool { return true }
	entered, stopped := make(chan struct{}), make(chan struct{})
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, netease.ErrUnavailable
	}
	findStream = func(ctx context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
		if opts.Source == unlock.SourceKuwo {
			return nil, unlock.ErrNotFound
		}
		if opts.Source != unlock.SourceYouTube {
			t.Error("wrong fallback after Kuwo")
		}
		close(entered)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	}
	tr := p.queue[1]
	src := p.prepareSource(tr, p.preparationKey(tr), nil)
	<-entered
	src.abandon()
	<-stopped
	<-src.ready
	if !errors.Is(src.err, context.Canceled) {
		t.Fatalf("err=%T", src.err)
	}
}

// A gated preparation retains its original lookups even when another task replaces the package test hooks.
func TestPreparationRetainsSourceLookup(t *testing.T) {
	stubSourceOrder(t)
	gate := downloaded([]byte{1})
	gate.done = false
	defer gate.Close()
	var calls int
	originalFailure := errors.New("original lookup")
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		calls++
		return nil, originalFailure
	}
	p := &Player{}
	track := netease.Track{ID: 1}
	src := p.prepareSource(track, p.preparationKey(track), gate)
	defer src.abandon()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		t.Error("preparation used a later lookup")
		return nil, errors.New("replacement lookup")
	}
	src.promote()
	<-src.ready
	<-src.measured
	if calls != 3 || !errors.Is(src.err, originalFailure) {
		t.Fatalf("calls=%d err=%v", calls, src.err)
	}
}

// skippable reports the errors the queue treats as an unavailable song.
func skippable(err error) bool {
	return errors.Is(err, netease.ErrUnavailable) || errors.Is(err, unlock.ErrNotFound)
}

// A YouTube outage counts toward the down limit but never makes the song
// skippable: a failed connection is not proof that no source has it.
func TestSourceOrderAndYouTubeOutage(t *testing.T) {
	var orders []string
	oldURL, oldFind := songURL, findStream
	defer func() { songURL, findStream = oldURL, oldFind }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, netease.ErrUnavailable
	}
	findStream = func(_ context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
		if opts.Source == unlock.SourceYouTube {
			orders = append(orders, opts.Order)
			return nil, errors.New("dial tcp 1.1.1.1:443: connect: no route to host")
		}
		return nil, unlock.ErrNotFound
	}
	p := &Player{SourceOrder: func() string { return "youtube" }}
	tr := netease.Track{ID: 42, Name: "Song", Artists: []netease.Artist{{Name: "Artist"}}, Duration: 10000}

	if _, err := p.resolveSource(context.Background(), tr, "exhigh", true, true, 1); skippable(err) || sourcepkg.ClassifyStreamError(err).Skip {
		t.Fatalf("a YouTube outage must not make the song skippable: %v", err)
	}
	if len(orders) != youtubeDownLimit || orders[0] != "youtube" {
		t.Fatalf("YouTube was asked %d times, orders %q", len(orders), orders)
	}

	// The second song finds YouTube down already and never calls it.
	orders = nil
	p.youtubeDown.Store(youtubeDownLimit)
	if _, err := p.resolveSource(context.Background(), tr, "exhigh", true, true, 2); skippable(err) || sourcepkg.ClassifyStreamError(err).Skip {
		t.Fatalf("with YouTube down: %v", err)
	}
	if len(orders) != 0 {
		t.Fatalf("YouTube was asked while down: %q", orders)
	}
}

// A missing account used to stop the whole chain; skip it and try the first configured, usable provider.
func TestPlaybackOrderSkipsMissingCredentials(t *testing.T) {
	track := netease.Track{ID: 9, Name: "Song"}
	lookup := sourceLookup{request: streamRequest(track, "exhigh"), credential: func(id sourcepkg.SourceID) bool { return id == sourcepkg.SourceKuwo || id == sourcepkg.SourceYouTube }, order: func() string { return "qqmusic,youtube,kuwo,local,netease" }, names: unlock.SourceNames, url: func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		t.Fatal("contacted signed-out NetEase")
		return nil, nil
	}, fallback: func(_ context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
		return &unlock.Stream{URL: opts.Source}, nil
	}}
	for _, yt := range []bool{true, false} {
		info, id, err := lookup.resolveWithSource(t.Context(), &Player{}, track.ID, queryFromLegacyTrack(track), "exhigh", true, yt, 0, nil)
		want := sourcepkg.SourceKuwo
		if yt {
			want = sourcepkg.SourceYouTube
		}
		if err != nil || info == nil || id != want || info.URL != string(want) {
			t.Fatalf("got %v, %s, %v", info, id, err)
		}
	}
}

// A QQ MID from the queue must be tried directly even when QQ is last in the fallback order.
func TestPlaybackOrderUsesOwnQQFirst(t *testing.T) {
	qq := &refTestSource{id: sourcepkg.SourceQQMusic, info: &sourcepkg.StreamInfo{URL: "test-audio", Source: sourcepkg.SourceQQMusic, Quality: sourcepkg.QualityHigh}}
	installRefTestRegistry(t, qq)
	track := netease.Track{ID: netease.QQTrackOffset + 17, Name: "Song", Ref: sourcepkg.Ref{Source: qq.id, ID: "track-mid"}}
	p := &Player{SourceOrder: func() string { return "youtube,kuwo,local,netease,qqmusic" }, PlaybackCredential: func(id sourcepkg.SourceID) bool {
		if id != qq.id {
			t.Fatalf("consulted %s before native QQ playback", id)
		}
		return true
	}}
	r := newStreamResolver(p, track, "exhigh", true, true, snapshotSourceLookup(p), nil, 0)
	info, err := r.GetStreamURL(t.Context(), streamRequest(track, "exhigh"))
	if err != nil || info == nil || qq.got.Track != track.Ref || qq.calls != 1 {
		t.Fatalf("got %v, %v, %v", info, qq.got, err)
	}
}

// My Dearest exhausted three NetEase internal errors without ever reaching the enabled backups.
func TestSourceRotationInternalExhaustion(t *testing.T) {
	for _, outcome := range []string{"kuwo", "youtube", "miss"} {
		t.Run(outcome, func(t *testing.T) {
			var calls []string
			lookup := sourceLookup{
				names: func(unlock.Options) []string { return []string{"kuwo", "youtube"} },
				url: func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
					calls = append(calls, "netease")
					return nil, &sourcepkg.SourceError{Source: sourcepkg.SourceNetEase, Op: "GetStreamURL", Code: sourcepkg.CodeInternal, Err: errors.New("failed lookup")}
				},
				fallback: func(_ context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
					calls = append(calls, opts.Source)
					if opts.Source == outcome {
						return &unlock.Stream{URL: "audio"}, nil
					}
					if opts.Source == "kuwo" && outcome == "youtube" {
						return nil, context.DeadlineExceeded
					}
					return nil, unlock.ErrNotFound
				},
			}
			info, err := lookup.resolve(t.Context(), &Player{}, netease.Track{ID: 825343, Name: "My Dearest"}, "exhigh", true, true, 0, nil)
			want := []string{"netease", "netease", "netease", "kuwo"}
			if outcome != "kuwo" {
				want = append(want, "youtube")
			}
			if !reflect.DeepEqual(calls, want) {
				t.Fatal(calls)
			}
			if outcome == "miss" {
				if err == nil || sourcepkg.ClassifyStreamError(err).Skip {
					t.Fatalf("transient failure marked permanent: %v", err)
				}
			} else if err != nil || info == nil || info.URL != "audio" {
				t.Fatal(info, err)
			}
		})
	}
}

// A signed-in listener can fall back to Bilibili without enabling YouTube or switching catalogues.
func TestBiliFallbackWithoutYouTube(t *testing.T) {
	track := netease.Track{ID: 31, Name: "火葬", Artists: []netease.Artist{{Name: "yorushika"}}}
	lookup := sourceLookup{request: streamRequest(track, "exhigh"), credential: func(id sourcepkg.SourceID) bool { return id == sourcepkg.SourceBilibili }, order: func() string { return "bilibili,kuwo,youtube" }, names: unlock.SourceNames, fallback: func(_ context.Context, q unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
		if opts.Source != "bilibili" || q.Name != track.Name || len(q.Artists) != 1 || q.Artists[0] != "yorushika" {
			t.Fatal("wrong provider or recording", q)
		}
		return &unlock.Stream{Path: "audio.m4a", Type: "m4a", Level: "higher"}, nil
	}}
	info, id, err := lookup.resolveWithSource(t.Context(), &Player{}, track.ID, queryFromLegacyTrack(track), "exhigh", true, false, 0, nil)
	if err != nil || id != sourcepkg.SourceBilibili || info.Source != id || info.Format != sourcepkg.FormatM4A || info.LocalPath == "" {
		t.Fatal(info, id, err)
	}
}

// Disabled providers must be skipped even for queued native tracks and when legacy defaults would append them again.
func TestPlaybackOrderExcludesDisabledProviders(t *testing.T) {
	track := netease.Track{ID: 88, Name: "Song"}
	lookup := sourceLookup{request: streamRequest(track, "exhigh"), credential: func(sourcepkg.SourceID) bool { return true }, enabled: func(id sourcepkg.SourceID) bool { return id == sourcepkg.SourceYouTube }, order: func() string { return "kuwo,youtube" }, names: unlock.SourceNames,
		url: func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
			t.Fatal("disabled native source contacted")
			return nil, nil
		},
		fallback: func(_ context.Context, _ unlock.Query, _ string, opts unlock.Options) (*unlock.Stream, error) {
			if opts.Source != "youtube" {
				t.Fatalf("disabled fallback %s contacted", opts.Source)
			}
			return &unlock.Stream{URL: "audio"}, nil
		}}
	_, id, err := lookup.resolveWithSource(t.Context(), &Player{}, track.ID, queryFromLegacyTrack(track), "exhigh", true, true, 1, nil)
	if err != nil || id != sourcepkg.SourceYouTube {
		t.Fatalf("provider=%s err=%v", id, err)
	}
	r := sourceStreamSource{lookup: lookup}
	if _, err := r.GetStreamURL(t.Context(), sourcepkg.StreamRequest{Track: sourcepkg.Ref{Source: sourcepkg.SourceBilibili, ID: "favorite"}}); err == nil {
		t.Fatal("disabled favorite resolved")
	}
}
