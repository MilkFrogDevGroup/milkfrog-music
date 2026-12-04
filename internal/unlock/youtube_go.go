package unlock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"milkfrog-music/internal/youtube"
)

// The built-in engine searches YouTube and fetches its AAC track in-process:
// no yt-dlp, no JavaScript runtime, no FFmpeg. It is an experiment behind a
// setting, and ranks a search exactly as the tool does.

// Seams for the tests: the real engine talks to YouTube. Resolving and
// transferring are separate so "downloading" can be said before the bytes move.
var (
	searchYouTube   = youtube.Search
	prepareYouTube  = youtube.Prepare
	transferYouTube = func(ctx context.Context, s *youtube.Source, path string) (*youtube.Track, error) {
		return s.Transfer(ctx, path)
	}
)

type ytGo struct {
	dir      string
	checkM4A func(string) error
	trace    func(string, ...any)
	progress func(YouTubeStage)
}

func (y ytGo) name() string { return youtubeSource }

func (y ytGo) log(format string, args ...any) {
	if y.trace != nil {
		y.trace(format, args...)
	}
}

func (y ytGo) report(stage YouTubeStage) {
	if y.progress != nil {
		y.progress(stage)
	}
}

func (y ytGo) search(ctx context.Context, q Query) ([]candidate, error) {
	queries := youtubeQueries(q)
	if len(queries) == 0 {
		return nil, ErrNotFound
	}
	y.report(YouTubeSearching)
	var failure error
	for _, query := range queries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		started := time.Now()
		y.log("engine=go stage=search-start query=%s language=%s", query.kind, query.language)
		queryCtx, cancel := context.WithTimeout(ctx, youtubeQueryTimeout)
		results, err := searchYouTube(queryCtx, query.keyword)
		if err == nil {
			err = queryCtx.Err()
		}
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			failure = err
		}
		found := youtubeCandidates(q, ytEntries(results), query, y.log)
		y.log("engine=go stage=search-result query=%s raw=%d accepted=%d elapsed_ms=%d error_type=%T", query.kind, len(results), len(found), time.Since(started).Milliseconds(), err)
		if len(found) != 0 {
			return found, nil
		}
	}
	if failure != nil {
		return nil, failure
	}
	return nil, ErrYouTubeNoMatch
}

// ytEntries puts a search result in the shape the tool's ranking reads.
func ytEntries(results []youtube.Result) []ytEntry {
	entries := make([]ytEntry, 0, len(results))
	for _, r := range results {
		id := r.ID
		if id == "" {
			continue
		}
		entries = append(entries, ytEntry{
			ID:         id,
			Title:      r.Title,
			Duration:   float64(r.Seconds),
			Uploader:   r.Channel,
			Channel:    r.Channel,
			WebpageURL: "https://www.youtube.com/watch?v=" + id,
		})
	}
	return entries
}

func (y ytGo) stream(ctx context.Context, c candidate, lossless bool) (_ *Stream, err error) {
	id := youtubeID(c.id)
	if id == "" {
		return nil, ErrNotFound
	}
	dir := y.dir
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	output := filepath.Join(dir, fmt.Sprintf("ytgo-%d-%d.m4a", time.Now().UnixNano(), ytSeq.Add(1)))
	started := time.Now()
	y.report(YouTubeResolving)
	defer func() {
		y.log("engine=go stage=download-result elapsed_ms=%d success=%t error_type=%T", time.Since(started).Milliseconds(), err == nil, err)
		if err != nil {
			os.Remove(output)
		}
	}()
	source, err := prepareYouTube(ctx, id)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, youtube.ErrNoAAC) {
			return nil, ErrNoAAC
		}
		y.log("engine=go stage=player-fallback error_type=%T", err)
		return nil, fmt.Errorf("unlock: built-in YouTube: %w", err)
	}
	y.report(YouTubeDownloading)
	track, err := transferYouTube(ctx, source, output)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		y.log("engine=go stage=transfer-failed error_type=%T", err)
		return nil, fmt.Errorf("unlock: built-in YouTube: %w", err)
	}
	info, statErr := os.Stat(output)
	if statErr != nil || info.Size() < 100<<10 {
		return nil, ErrNotFound
	}
	if y.checkM4A != nil {
		if checkErr := y.checkM4A(output); checkErr != nil {
			return nil, checkErr
		}
	}
	y.log("engine=go stage=download-done itag=%d status=%d bytes=%d", track.Itag, track.Status, info.Size())
	return &Stream{
		Path:   output,
		Type:   "m4a",
		Size:   info.Size(),
		Level:  "higher",
		Source: youtubeSource,
	}, nil
}

// youtubeID takes the video id out of a watch URL, or keeps a bare id.
func youtubeID(raw string) string {
	if i := strings.Index(raw, "v="); i >= 0 {
		id := raw[i+2:]
		if at := strings.IndexByte(id, '&'); at >= 0 {
			id = id[:at]
		}
		return id
	}
	if strings.Contains(raw, "://") {
		return ""
	}
	return raw
}

var _ source = ytGo{}
