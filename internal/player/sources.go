package player

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

var sourceNames = unlock.SourceNames

// sourceURLFunc is the NetEase primary lookup seam. In production it is the
// real adapter; tests replace it with a fixture.
type sourceURLFunc func(context.Context, int64, string) (*sourcepkg.StreamInfo, error)

// sourceLookup is the provider-rotation state a worker keeps from the moment
// it was created. In particular, a preparation must not pick up another
// test's replacement after it has been scheduled.
type sourceLookup struct {
	localFailed   bool
	failedPrivate []sourcepkg.SourceID
	url           sourceURLFunc
	fallback      func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error)
	names         func(unlock.Options) []string
	order         func() string
	credential    func(sourcepkg.SourceID) bool
	enabled       func(sourcepkg.SourceID) bool
	request       sourcepkg.StreamRequest
}

// youtubeDownLimit is how many songs in a row may fail to reach YouTube
// before the session stops asking it at all.
const youtubeDownLimit = 2

func snapshotSourceLookup(p *Player) sourceLookup {
	return sourceLookup{url: songURL, fallback: findStream, names: sourceNames, order: p.SourceOrder, credential: p.PlaybackCredential, enabled: p.PlaybackEnabled}
}

func (lookup sourceLookup) allowed(id sourcepkg.SourceID) bool {
	return lookup.enabled == nil || lookup.enabled(id)
}

// resolveSource keeps the provider rotation available to diagnostics and
// tests. Playback itself goes through the StreamResolver seam.
func (p *Player) resolveSource(ctx context.Context, t netease.Track, level string, enabled, youtube bool, op uint64) (*netease.Stream, error) {
	info, _, err := snapshotSourceLookup(p).resolveWithSource(ctx, p, t.ID, queryFromLegacyTrack(t),
		level, enabled && t.ProgramID == 0, youtube, op, nil)
	if err != nil {
		return nil, err
	}
	return legacyStream(resolvedStream{Info: *info}), nil
}

// resolve keeps the old provider-rotation signature for its tests and the
// diagnostics path. Playback consumes the StreamInfo seam in stream_resolver.go.
func (lookup sourceLookup) resolve(ctx context.Context, p *Player, t netease.Track, level string, enabled, youtube bool, op uint64, report func(string)) (*netease.Stream, error) {
	info, _, err := lookup.resolveWithSource(ctx, p, t.ID, queryFromLegacyTrack(t),
		level, enabled && t.ProgramID == 0, youtube, op, report)
	if err != nil {
		return nil, err
	}
	return legacyStream(resolvedStream{Info: *info}), nil
}

// queryFromLegacyTrack is only for the legacy diagnostic entry; playback
// converts the legacy track through the NetEase adapter first.
func queryFromLegacyTrack(t netease.Track) unlock.Query {
	artists := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		artists[i] = a.Name
	}
	return unlock.Query{Name: t.Name, Artists: artists, Duration: t.Length()}
}

// resolveWithSource tries the native provider first and applies the listener's fallback
// order to permanent misses or unavailable credentials. Transient errors retain their retry policy.
func (lookup sourceLookup) resolveWithSource(ctx context.Context, p *Player, id int64, query unlock.Query, level string, enabled, youtube bool, op uint64, report func(string)) (*sourcepkg.StreamInfo, sourcepkg.SourceID, error) {
	opts := unlock.Options{Dir: p.Cache.Dir(), YouTube: youtube, Progress: report}
	if lookup.order != nil {
		opts.Order = lookup.order()
	}
	if unlock.DesktopDirectAudio {
		opts.CheckM4A = checkDesktopM4A
	}
	if report != nil {
		opts.YouTubeProgress = func(stage unlock.YouTubeStage) {
			switch stage {
			case unlock.YouTubeSearching:
				report("正在搜索 YouTube 音源…")
			case unlock.YouTubeResolving:
				report("正在解析 YouTube 音轨…")
			case unlock.YouTubeDownloading:
				report("正在缓冲 YouTube 音轨…")
			}
		}
	}
	var fallbacks []string
	youtubeSkipped := false
	primaryID := lookup.request.Track.Source
	if primaryID == "" {
		primaryID = sourcepkg.SourceNetEase
	}
	hasCredential := func(name string) bool {
		return !slices.Contains(lookup.failedPrivate, sourcepkg.SourceID(name)) && (lookup.credential == nil || lookup.credential(sourcepkg.SourceID(name)))
	}
	if !sourcepkg.Linked(primaryID) {
		enabled = false
	}
	primaryReady := lookup.allowed(primaryID) && hasCredential(string(primaryID))
	skippedCredential := !primaryReady
	if enabled {
		names := lookup.names(opts)
		if lookup.credential != nil {
			names = PlaybackOrder(opts.Order, primaryID)[1:]
		}
		for _, name := range names {
			if !lookup.allowed(sourcepkg.SourceID(name)) || name == unlock.SourceYouTube && !youtube {
				continue
			}
			// A network that cannot reach YouTube is asked no further, and
			// its absence never proves that no source has the song.
			if name == unlock.SourceYouTube && p.youtubeDown.Load() >= youtubeDownLimit {
				sourceLog("source op=%d track=%d provider=youtube skipped=recent-network-failures", op, id)
				youtubeSkipped = true
				continue
			}
			fallbacks = append(fallbacks, name)
		}
	}

	try := func(name string) (*sourcepkg.StreamInfo, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		started := time.Now()
		if !lookup.allowed(sourcepkg.SourceID(name)) {
			sourceLog("source op=%d track=%d provider=%s skipped=disabled", op, id, name)
			return nil, &sourcepkg.SourceError{Source: primaryID, Code: sourcepkg.CodeUnauthorized, Err: errors.New("音源未启用")}
		}
		sourceLog("source op=%d track=%d stage=provider-start provider=%s", op, id, name)
		var info *sourcepkg.StreamInfo
		var err error
		if name == string(primaryID) && !primaryReady {
			sourceLog("source op=%d track=%d provider=%s skipped=missing-credential", op, id, name)
			return nil, &sourcepkg.SourceError{Source: primaryID, Code: sourcepkg.CodeUnauthorized, Err: errors.New("播放源尚未登录")}
		}
		if report != nil {
			switch sourcepkg.SourceID(name) {
			case sourcepkg.SourceNetEase:
				report("正在查找网易云音源…")
			case sourcepkg.SourceQQMusic:
				report("正在查找 QQ 音乐音源…")
			case sourcepkg.SourceLocal:
				report("正在查找本地音乐…")
			default:
				if sourcepkg.SourceID(name).Private() {
					report("正在查找私人音乐库…")
				}
			}
		}
		if name == "netease" && primaryID == sourcepkg.SourceNetEase {
			info, err = lookup.url(ctx, id, level)
		} else if name == "local" && lookup.localFailed {
			err = unlock.ErrNotFound
		} else if name == string(primaryID) {
			info, err = resolveFromSource(ctx, lookup.request)
		} else if name != unlock.SourceKuwo && name != unlock.SourceYouTube && name != unlock.SourceBilibili {
			info, err = matchedPlayback(ctx, op, name, query, lookup.request)
		} else {
			if name == unlock.SourceKuwo && report != nil {
				report("正在查找酷我音源…")
			}
			opts.Source = name
			if queueDebug || sourceEvents.Load() != nil {
				opts.Trace = func(format string, args ...any) {
					sourceLog("source op=%d track=%d provider=%s "+format, append([]any{op, id, name}, args...)...)
				}
			}
			var st *unlock.Stream
			st, err = lookup.fallback(ctx, query, level, opts)
			if st != nil {
				info = streamInfoFromUnlock(st, level, name)
			}
		}
		if ctx.Err() != nil {
			if info != nil && info.LocalPath != "" && info.Source != sourcepkg.SourceLocal {
				os.Remove(info.LocalPath)
			}
			err = ctx.Err()
		} else if err == nil && (info == nil || info.URL == "" && info.LocalPath == "") {
			err = errors.New("empty source response")
		}
		sourceLog("source op=%d track=%d stage=provider-result provider=%s elapsed_ms=%d %s", op, id, name, time.Since(started).Milliseconds(), safePlaybackError(streamAttemptError(name, err)))
		if err == nil {
			if name == unlock.SourceYouTube {
				p.youtubeDown.Store(0)
			}
			return info, nil
		}
		if info != nil && info.LocalPath != "" && info.Source != sourcepkg.SourceLocal {
			os.Remove(info.LocalPath)
		}
		return nil, err
	}

	var primary, last, noAAC, transient error
	var primaryPermanent, downSkipped bool
	attempts := 0
	backoffs := 0
	allFallbacksAnswered := len(fallbacks) > 0
	const maxRounds = 3
	for round := 1; round <= maxRounds; round++ {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		transient, downSkipped = nil, youtubeSkipped
		allFallbacksAnswered = len(fallbacks) > 0 && !youtubeSkipped
		attempts++
		info, err := try(string(primaryID))
		if err == nil {
			return info, primaryID, nil
		}
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		primary = err
		if skipPlaybackAuth(err) {
			skippedCredential = true
		}
		classified := streamResolveError(primaryID, err)
		verdict := sourcepkg.ClassifyStreamError(classified)
		primaryPermanent = verdict.Permanent
		if !primaryID.Private() && !verdict.ChangeSource && !skipPlaybackAuth(classified) {
			// A failed connection, timeout or rate limit must not send the
			// listener through the queue: retry this source, never a provider.
			last = err
			if verdict.Retry {
				transient = err
				// A rate limit waits with exponential backoff, and those
				// attempts do not spend the ordinary three-round retry.
				limited, waited, waitErr := waitRateLimit(ctx, classified, &backoffs)
				if waitErr != nil {
					return nil, "", waitErr
				}
				if limited {
					if !waited {
						break
					}
					round--
					continue
				}
				// A provider's own internal error can persist for one song.
				// Spend its retry budget, then try the other enabled providers
				// without treating that transient failure as a permanent miss.
				var upstream *sourcepkg.SourceError
				if round < maxRounds || !errors.As(err, &upstream) || upstream.Code != sourcepkg.CodeInternal || errors.Is(err, context.DeadlineExceeded) {
					continue
				}
			} else {
				break
			}
		}
		if len(fallbacks) == 0 {
			allFallbacksAnswered = false
			break
		}
		retryRound := false
		stop := false
		for _, name := range fallbacks {
			if !hasCredential(name) {
				// The optional video provider must not turn an ordinary miss into
				// a login error for listeners who never enabled or linked it.
				if name == unlock.SourceBilibili {
					continue
				}
				sourceLog("source op=%d track=%d provider=%s skipped=missing-credential", op, id, name)
				skippedCredential = true
				continue
			}
			if name == unlock.SourceYouTube && p.youtubeDown.Load() >= youtubeDownLimit {
				allFallbacksAnswered, downSkipped = false, true
				continue
			}
			info, err := try(name)
			if err == nil {
				return info, streamSourceID(name), nil
			}
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			last = err
			if name == unlock.SourceYouTube && errors.Is(err, unlock.ErrNoAAC) {
				noAAC = err
			}
			provider := streamSourceID(name)
			classified := streamResolveError(provider, err)
			miss := sourcepkg.ClassifyStreamError(classified)
			if miss.ChangeSource {
				allFallbacksAnswered = allFallbacksAnswered && miss.Permanent
			}
			if skipPlaybackAuth(classified) {
				skippedCredential = true
				continue
			}
			if provider.Private() || provider == sourcepkg.SourceBilibili {
				allFallbacksAnswered = allFallbacksAnswered && miss.Permanent
				continue
			}
			if !miss.ChangeSource {
				// A transient fallback failure must not starve later sources.
				// Only a rate limit requires waiting before continuing.
				if miss.Retry {
					transient, retryRound = err, true
					if name == unlock.SourceYouTube {
						p.youtubeDown.Add(1)
					}
					limited, waited, waitErr := waitRateLimit(ctx, classified, &backoffs)
					if waitErr != nil {
						return nil, "", waitErr
					}
					if !limited {
						continue
					}
					if !waited {
						// The backoff budget is spent: do not turn the
						// next round into an immediate retry.
						retryRound, stop = false, true
					} else {
						round--
					}
					break
				}
				return nil, "", err
			}
		}
		if stop {
			break
		}
		if retryRound {
			continue
		}
		break
	}

	if transient != nil {
		if primaryPermanent {
			return nil, "", transient
		}
		return nil, "", &netease.SongURLRetryError{Attempts: attempts, Err: primary}
	}
	if downSkipped {
		return nil, "", &sourcepkg.SourceError{
			Source: sourcepkg.SourceYouTube, Op: "GetStreamURL",
			Code: sourcepkg.CodeTemporary, Retryable: true,
			Err: errors.New("player: a source is temporarily unreachable"),
		}
	}
	if skippedCredential {
		return nil, "", &sourcepkg.SourceError{Source: primaryID, Code: sourcepkg.CodeUnauthorized, Err: errors.New("没有可用的音源，请检查账号登录及音源设置")}
	}
	if primaryPermanent {
		if len(fallbacks) == 0 || allFallbacksAnswered {
			if noAAC != nil && !errors.Is(last, unlock.ErrNoAAC) {
				last = fmt.Errorf("%w: %w", last, noAAC)
			}
			return nil, "", exhaustedError(primary, last, allFallbacksAnswered)
		}
		// A fallback that did not give a permanent answer, such as one that
		// does not support streaming, is not proof that the song is gone.
		if last != nil {
			primary = last
		}
	}
	return nil, "", &netease.SongURLRetryError{Attempts: attempts, Err: primary}
}

// exhaustedError says every enabled source was tried and none can play the
// track. The fallback chain adds unlock.ErrNotFound so the existing UI keeps
// saying the song could not be found on another platform.
func exhaustedError(primary, last error, searched bool) error {
	err := fmt.Errorf("%w: %w", sourcepkg.ErrNoPlayableSource, primary)
	if last != nil && !errors.Is(err, last) {
		err = fmt.Errorf("%w: %w", err, last)
	}
	if searched {
		err = fmt.Errorf("%w: %w", err, unlock.ErrNotFound)
	}
	return err
}

// streamInfoFromUnlock presents a supplemental source in the stable model.
func streamInfoFromUnlock(st *unlock.Stream, requestedLevel, provider string) *sourcepkg.StreamInfo {
	quality := qualityForLevel(st.Level)
	if quality == sourcepkg.QualityUnknown {
		quality = qualityForLevel(requestedLevel)
	}
	delivery := sourcepkg.DeliveryURL
	if st.Path != "" {
		delivery = sourcepkg.DeliveryLocalFile
	}
	return &sourcepkg.StreamInfo{
		Source:    streamSourceID(provider),
		Delivery:  delivery,
		URL:       st.URL,
		LocalPath: st.Path,
		Format:    formatForType(st.Type),
		Quality:   quality,
		Bitrate:   st.Bitrate,
		Size:      st.Size,
		Seekable:  true,
	}
}

// streamSourceID names the provider that actually served a stream.
func streamSourceID(name string) sourcepkg.SourceID {
	switch name {
	case "netease":
		return sourcepkg.SourceNetEase
	case unlock.SourceKuwo:
		return sourcepkg.SourceKuwo
	case unlock.SourceYouTube:
		return sourcepkg.SourceYouTube
	default:
		return sourcepkg.SourceID(name)
	}
}

func skipPlaybackAuth(err error) bool {
	var se *sourcepkg.SourceError
	return errors.As(err, &se) && (se.Code == sourcepkg.CodeUnauthorized || se.Code == sourcepkg.CodeForbidden)
}

// Preserve the individual provider verdict even when the final chain error describes a different provider.
func streamAttemptError(name string, err error) error {
	if err == nil {
		return nil
	}
	return streamResolveError(sourcepkg.SourceID(name), err)
}
