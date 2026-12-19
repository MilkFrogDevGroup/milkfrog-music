package lyricsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
)

const (
	Local   = "local"
	NetEase = "netease"
	QQMusic = "qqmusic"
	budget  = 10 * time.Second
)

type Metadata struct {
	ID       int64
	Title    string
	Artists  []string
	Album    string
	Duration time.Duration
}
type Result struct {
	Source   string
	SourceID string
	Lines    []lyrics.Line
	Verbatim bool
}
type Provider interface {
	Name() string
	Lookup(context.Context, Metadata) (Result, error)
}
type Resolver struct {
	Providers map[string]Provider
	mu        sync.Mutex
	cache     map[string]Result
}

func New() *Resolver {
	return &Resolver{Providers: map[string]Provider{NetEase: NetEaseProvider{}, QQMusic: QQProvider{}}, cache: map[string]Result{}}
}
func (r *Resolver) Resolve(ctx context.Context, m Metadata, sources []string) (Result, error) {
	if len(sources) == 0 {
		return Result{}, errors.New("no lyric source enabled")
	}
	var partial Result
	for _, name := range sources {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		p := r.Providers[name]
		if p == nil {
			continue
		}
		key := cacheKey(name, m)
		r.mu.Lock()
		cached, ok := r.cache[key]
		r.mu.Unlock()
		got := Result{}
		var err error
		if ok {
			logf("cache source=%s", name)
			got = cached
		} else {
			sourceBudget := budget
			if name == QQMusic {
				sourceBudget = qqTotalBudget
			}
			c, cancel := context.WithTimeout(ctx, sourceBudget)
			got, err = p.Lookup(c, m)
			// QQ may have a usable original from an earlier round when its
			// overall retry envelope expires. Parent cancellation still wins below.
			if name == QQMusic && errors.Is(err, context.DeadlineExceeded) && c.Err() == context.DeadlineExceeded && usableLines(got.Lines) {
				err = nil
			}
			cancel()
		}
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if err == nil && usableLines(got.Lines) {
			got.Source = name
			// A missing QQ translation may be a temporary endpoint failure, not
			// an authoritative absence. Do not pin that partial result all session.
			if !ok && (name != QQMusic || hasTranslation(got.Lines)) {
				r.mu.Lock()
				if len(r.cache) >= 128 {
					for k := range r.cache {
						delete(r.cache, k)
						break
					}
				}
				if r.cache == nil {
					r.cache = make(map[string]Result)
				}
				r.cache[key] = got
				r.mu.Unlock()
			}
			// QQ can provide synchronized original lyrics while its separate
			// translation payload is missing or unparsable. Give lower-priority
			// sources a chance to supply a translated, same-source lyric result;
			// if none can, retain the higher-priority QQ original/QRC timeline.
			if name == QQMusic && !hasTranslation(got.Lines) {
				if partial.Lines == nil {
					partial = got
				}
				logf("fallback source=%s reason=translation-unavailable", name)
				continue
			}
			if partial.Lines != nil && !hasTranslation(got.Lines) {
				continue
			}
			logf("selected source=%s lines=%d verbatim=%v", name, len(got.Lines), got.Verbatim)
			return got, nil
		}
		reason := "unavailable"
		if errors.Is(err, context.DeadlineExceeded) {
			reason = "timeout"
		}
		logf("fallback source=%s reason=%s", name, reason)
	}
	if partial.Lines != nil {
		logf("selected source=%s lines=%d verbatim=%v fallback=translation-unavailable", partial.Source, len(partial.Lines), partial.Verbatim)
		return partial, nil
	}
	return Result{}, errors.New("no synchronized lyrics")
}

func hasTranslation(lines []lyrics.Line) bool {
	for _, line := range lines {
		if strings.TrimSpace(line.Translation) != "" {
			return true
		}
	}
	return false
}

// Keys retain the full identity: punctuation and artist boundaries must not alias versions.
func cacheKey(source string, m Metadata) string {
	b, _ := json.Marshal(struct {
		Source string
		Track  Metadata
	}{source, m})
	return string(b)
}

func usableLines(lines []lyrics.Line) bool {
	usable := false
	var last time.Duration
	for _, l := range lines {
		if l.At < 0 || l.At > maxLyricTime || l.At < last || l.End < l.At || l.End > maxLyricTime {
			return false
		}
		last = l.At
		if strings.TrimSpace(l.Text) != "" {
			usable = true
		}
		for _, w := range l.Words {
			if w.Start < l.At || w.End < w.Start || w.End > maxLyricTime {
				return false
			}
		}
	}
	return usable
}
func logf(f string, a ...any) {
	if os.Getenv("NM_LYRICS") == "1" {
		log.Printf("lyrics: "+f, a...)
	}
}

type NetEaseProvider struct{}

func (NetEaseProvider) Name() string { return NetEase }
func (NetEaseProvider) Lookup(ctx context.Context, m Metadata) (Result, error) {
	if m.ID <= 0 {
		// A local file the scan never matched: its title and singer still
		// name a recording, whose lyrics are the ones it plays.
		id, err := matchNetEase(ctx, m)
		if err != nil {
			return Result{}, err
		}
		m.ID = id
	}
	tracks, err := netease.LyricTracksContext(ctx, m.ID)
	lrc, tr, yrc := tracks.LRC, tracks.Translation, tracks.YRC
	if err != nil && lrc == "" && yrc == "" {
		return Result{}, err
	}
	lines := lyrics.BuildWithRomanization(lrc, tr, yrc, tracks.Romanization)
	if !usableLines(lines) && yrc != "" {
		lines = lyrics.BuildWithRomanization(lrc, tr, "", tracks.Romanization)
	}
	if !usableLines(lines) {
		return Result{}, errors.New("no parseable netease lyrics")
	}
	verbatim := false
	for _, line := range lines {
		if line.Timed {
			verbatim = true
			break
		}
	}
	return Result{Source: NetEase, SourceID: fmt.Sprint(m.ID), Lines: lines, Verbatim: verbatim}, nil
}

// MatchRecording is stricter than the local lyric fallback: a write must
// identify one recording by the full artist set, title and running time.
func (NetEaseProvider) MatchRecording(ctx context.Context, m Metadata) (int64, error) {
	if !validRecordingMetadata(m) {
		return 0, errors.New("incomplete recording metadata")
	}
	tracks, err := netease.MatchCandidates(ctx, strings.TrimSpace(m.Title+" "+strings.Join(m.Artists, " ")))
	if err != nil {
		return 0, err
	}
	id, matchErr := uniqueNetEaseRecording(m, tracks)
	if !errors.Is(matchErr, errNoNetRecording) || ctx.Err() != nil {
		return id, matchErr
	}
	// Long lists of credits can defeat full-text search. A tie is final:
	// never break one by searching a second, potentially smaller result set.
	tracks, err = netease.MatchCandidates(ctx, strings.TrimSpace(m.Title))
	if err != nil {
		return 0, err
	}
	return uniqueNetEaseRecording(m, tracks)
}

var errNoNetRecording = errors.New("no matching netease recording")

func uniqueNetEaseRecording(m Metadata, tracks []netease.Track) (int64, error) {
	title, album := canonical(m.Title), canonical(m.Album)
	var best int64
	var bestDiff time.Duration
	var sameAlbum, tied bool
	for _, tr := range tracks {
		if tr.ID <= 0 || tr.ID >= netease.QQTrackOffset || tr.Duration <= 0 || tr.Duration > 86400000 || canonical(tr.Name) != title {
			continue
		}
		diff := absDuration(tr.Length() - m.Duration)
		if diff > 2*time.Second {
			continue
		}
		var artists []string
		for _, ar := range tr.Artists {
			artists = append(artists, ar.Name)
		}
		if !sameArtists(m.Artists, artists) {
			continue
		}
		same := album != "" && canonical(tr.Album.Name) == album
		switch {
		case best == 0 || same && !sameAlbum || same == sameAlbum && diff < bestDiff:
			best, bestDiff, sameAlbum, tied = tr.ID, diff, same, false
		case same == sameAlbum && diff == bestDiff && tr.ID != best:
			tied = true
		}
	}
	if best == 0 {
		return 0, errNoNetRecording
	}
	if tied {
		return 0, errors.New("no unique netease recording")
	}
	return best, nil
}

// matchNetEase names the recording a local file plays, for the lyrics of a
// file the scan never matched.
func matchNetEase(ctx context.Context, m Metadata) (int64, error) {
	if strings.TrimSpace(m.Title) == "" {
		return 0, errors.New("netease track id missing")
	}
	cands, err := netease.MatchCandidates(ctx, strings.TrimSpace(m.Title+" "+strings.Join(m.Artists, " ")))
	if err != nil {
		return 0, err
	}
	if id, ok := matchLocalTrack(m, cands); ok {
		return id, nil
	}
	return 0, errors.New("no netease match for local file")
}

// matchLocalTrack takes a candidate whose title is the file's, once its length
// rules it out neither: a cover and a live recording wear the same title, and
// their lyrics belong to another song. Of several that fit, it takes none.
func matchLocalTrack(m Metadata, cands []netease.Track) (int64, bool) {
	title := canonical(m.Title)
	if title == "" {
		return 0, false
	}
	var singers []string
	for _, a := range m.Artists {
		if k := canonical(a); k != "" {
			singers = append(singers, k)
		}
	}
	best, found, tied := -1, int64(0), false
	for _, c := range cands {
		if c.ID <= 0 || canonical(c.Name) != title {
			continue
		}
		// The singer scores over the length, which most recordings share.
		score := 0
		if slices.ContainsFunc(c.Artists, func(ar netease.Artist) bool { return slices.Contains(singers, canonical(ar.Name)) }) {
			score += 2
		}
		if m.Duration > 0 && c.Duration > 0 {
			if absDuration(time.Duration(c.Duration)*time.Millisecond-m.Duration) > 3*time.Second {
				continue
			}
			score++
		}
		switch {
		case score > best:
			best, found, tied = score, c.ID, false
		case score == best && c.ID != found:
			tied = true
		}
	}
	return found, found > 0 && !tied
}
