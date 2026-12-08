package player

import (
	"context"
	"errors"
	"os"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

var sourceNames = unlock.SourceNames

// sourceLookup is the legacy bridge's provider-rotation internals. A worker
// keeps the lookups it was created with; in particular, a preparation must not
// pick up another test's replacement after it has been scheduled.
type sourceLookup struct {
	url      func(context.Context, int64, string) (*netease.Stream, error)
	fallback func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error)
	names    func(unlock.Options) []string
	order    func() string
}

// youtubeDownLimit is how many songs in a row may fail to reach YouTube
// before the session stops asking it at all.
const youtubeDownLimit = 2

func snapshotSourceLookup(p *Player) sourceLookup {
	return sourceLookup{songURL, findStream, sourceNames, p.SourceOrder}
}

// resolveSource keeps the provider rotation available to diagnostics and
// tests. Playback itself goes through the StreamResolver seam.
func (p *Player) resolveSource(ctx context.Context, t netease.Track, level string, enabled, youtube bool, op uint64) (*netease.Stream, error) {
	return snapshotSourceLookup(p).resolve(ctx, p, t, level, enabled, youtube, op, nil)
}

// resolve keeps the old provider-rotation signature for its tests and the
// diagnostics path. Playback consumes the StreamInfo seam in stream_resolver.go.
func (lookup sourceLookup) resolve(ctx context.Context, p *Player, t netease.Track, level string, enabled, youtube bool, op uint64, report func(string)) (*netease.Stream, error) {
	info, _, err := lookup.resolveWithSource(ctx, p, t, level, enabled, youtube, op, report)
	return info, err
}

// resolveWithSource rotates providers, rather than exhausting NetEase retries
// before looking elsewhere. A round is one lookup per enabled, available
// provider. It also reports which provider actually served the stream so the
// boundary can fill StreamInfo.Source.
func (lookup sourceLookup) resolveWithSource(ctx context.Context, p *Player, t netease.Track, level string, enabled, youtube bool, op uint64, report func(string)) (*netease.Stream, sourcepkg.SourceID, error) {
	opts := unlock.Options{Dir: p.Cache.Dir(), YouTube: youtube}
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
	names := []string{"netease"}
	if enabled && t.ProgramID == 0 {
		for _, name := range lookup.names(opts) {
			// A network that cannot reach YouTube is asked no further.
			if name == unlock.SourceYouTube && p.youtubeDown.Load() >= youtubeDownLimit {
				continue
			}
			names = append(names, name)
		}
	}
	artists := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		artists[i] = a.Name
	}
	query := unlock.Query{Name: t.Name, Artists: artists, Duration: t.Length()}
	var primary, failure error
	youtubeExhausted := false
	for round := 1; round <= 3; round++ {
		for _, name := range names {
			if name == unlock.SourceYouTube && (youtubeExhausted || p.youtubeDown.Load() >= youtubeDownLimit) {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, "", err
			}
			started := time.Now()
			playbackLog("source op=%d track=%d stage=provider-start provider=%s round=%d", op, t.ID, name, round)
			var info *netease.Stream
			var err error
			if name == "netease" {
				if report != nil {
					report("正在查找网易云音源…")
				}
				info, err = lookup.url(ctx, t.ID, level)
			} else {
				if name == unlock.SourceKuwo && report != nil {
					report("正在查找酷我音源…")
				}
				opts.Source = name
				if queueDebug {
					opts.Trace = func(format string, args ...any) {
						playbackLog("source op=%d track=%d provider=%s round=%d "+format, append([]any{op, t.ID, name, round}, args...)...)
					}
				}
				var st *unlock.Stream
				st, err = lookup.fallback(ctx, query, level, opts)
				if st != nil {
					info = &netease.Stream{URL: st.URL, Path: st.Path, Size: st.Size, Type: st.Type, Level: st.Level}
				}
			}
			if ctx.Err() != nil {
				if info != nil && info.Path != "" {
					os.Remove(info.Path)
				}
				err = ctx.Err()
			} else if err == nil && (info == nil || info.URL == "" && info.Path == "") {
				err = errors.New("empty source response")
			}
			playbackLog("source op=%d track=%d stage=provider-result provider=%s round=%d elapsed_ms=%d %s", op, t.ID, name, round, time.Since(started).Milliseconds(), safePlaybackError(err))
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			if err == nil {
				if name == "netease" {
					info.URLAttempts = round
				}
				if name == unlock.SourceYouTube {
					p.youtubeDown.Store(0)
				}
				return info, streamSourceID(name), nil
			}
			if info != nil && info.Path != "" {
				os.Remove(info.Path)
			}
			switch {
			case name == "netease":
				primary = err
				if !errors.Is(err, netease.ErrUnavailable) {
					failure = err
				}
			case name == unlock.SourceYouTube:
				switch {
				case errors.Is(err, unlock.ErrNoAAC):
					// Worth naming: the song exists, only its YouTube audio is Opus.
					primary = err
				case errors.Is(err, unlock.ErrYouTubeNoMatch):
					youtubeExhausted = true
				case errors.Is(err, unlock.ErrNotFound):
					// It answered: nothing to play, try again next round.
				default:
					// The search or the download never reached YouTube. Count it,
					// so a network that cannot reach it stops being asked after a
					// few tries, and leave the song skippable meanwhile.
					p.youtubeDown.Add(1)
				}
			default:
				if !errors.Is(err, unlock.ErrNotFound) && !errors.Is(err, netease.ErrUnavailable) {
					failure = err
				}
			}
		}
	}
	// A network failure is not proof that a song is unavailable: preserve it
	// rather than triggering the queue's automatic unavailable-song skip.
	if errors.Is(primary, unlock.ErrNoAAC) {
		return nil, "", primary
	}
	if failure != nil {
		primary = failure
	} else if errors.Is(primary, netease.ErrUnavailable) && len(names) > 1 {
		return nil, "", unlock.ErrNotFound
	}
	return nil, "", &netease.SongURLRetryError{Attempts: 3, Err: primary}
}

// streamSourceID names the provider that actually served a stream.
func streamSourceID(name string) sourcepkg.SourceID {
	switch name {
	case "netease":
		return sourcepkg.SourceNetEase
	case unlock.SourceKuwo, unlock.SourceYouTube:
		return sourcepkg.SourceID(name)
	default:
		return sourcepkg.SourceID(name)
	}
}
