package player

import (
	"context"
	"errors"
	"os"
	"time"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/unlock"
)

var sourceNames = unlock.SourceNames

// A worker keeps the lookups it was created with. In particular, a preparation
// must not pick up another test's replacement after it has been scheduled.
type sourceLookup struct {
	url      func(context.Context, int64, string) (*netease.Stream, error)
	fallback func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error)
	names    func(unlock.Options) []string
}

func snapshotSourceLookup() sourceLookup {
	return sourceLookup{songURL, findStream, sourceNames}
}

// resolveSource rotates providers, rather than exhausting NetEase retries before
// looking elsewhere. A round is one lookup per enabled, available provider.
func (p *Player) resolveSource(ctx context.Context, t netease.Track, level string, enabled, youtube bool, op uint64) (*netease.Stream, error) {
	return snapshotSourceLookup().resolve(ctx, p, t, level, enabled, youtube, op, nil)
}

func (lookup sourceLookup) resolve(ctx context.Context, p *Player, t netease.Track, level string, enabled, youtube bool, op uint64, report func(string)) (*netease.Stream, error) {
	opts := unlock.Options{Dir: p.Cache.Dir(), YouTube: youtube,
		YouTubeGo: p.YouTubeGo != nil && p.YouTubeGo()}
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
				report("正在下载 YouTube 音轨…")
			}
		}
	}
	names := []string{"netease"}
	if enabled && t.ProgramID == 0 {
		names = append(names, lookup.names(opts)...)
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
			if name == unlock.SourceYouTube && youtubeExhausted {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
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
				return nil, ctx.Err()
			}
			if err == nil {
				if name == "netease" {
					info.URLAttempts = round
				}
				return info, nil
			}
			if info != nil && info.Path != "" {
				os.Remove(info.Path)
			}
			if name == "netease" {
				primary = err
			} else if errors.Is(err, unlock.ErrNoAAC) {
				// Worth naming: the song exists, only its YouTube audio is Opus.
				primary = err
			} else if name == unlock.SourceYouTube && errors.Is(err, unlock.ErrYouTubeNoMatch) {
				youtubeExhausted = true
			}
			if !errors.Is(err, netease.ErrUnavailable) && !errors.Is(err, unlock.ErrNotFound) {
				failure = err
			}
		}
	}
	// A network failure is not proof that a song is unavailable: preserve it
	// rather than triggering the queue's automatic unavailable-song skip.
	if errors.Is(primary, unlock.ErrNoAAC) {
		return nil, primary
	}
	if failure != nil {
		primary = failure
	} else if errors.Is(primary, netease.ErrUnavailable) && len(names) > 1 {
		return nil, unlock.ErrNotFound
	}
	return nil, &netease.SongURLRetryError{Attempts: 3, Err: primary}
}
