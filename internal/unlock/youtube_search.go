package unlock

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The provider still owns the 60-second budget, including downloads. A slow
// query must not consume all of it before simpler searches can be tried.
const youtubeQueryTimeout = 10 * time.Second

// ErrYouTubeNoMatch means every search finished, but no result matched. It is
// safe to skip repeating this search for the current playback attempt only.
var ErrYouTubeNoMatch = fmt.Errorf("unlock: no matching YouTube result: %w", ErrNotFound)

type youtubeQuery struct{ keyword, kind, language string }

// ytEntry is one search result, as the engine reports it: everything the
// ranking below reads about a video.
type ytEntry struct {
	ID          string
	Title       string
	Duration    float64
	Uploader    string
	Channel     string
	Description string
	Language    string
	WebpageURL  string
	URL         string
}

// searchLoop walks the queries a song is searched by, one budget each, and
// stops at the first that produces candidates. Everything but the lookup is
// shared, so a test can watch the real progression.
func searchLoop(ctx context.Context, q Query, lookup func(context.Context, string, string) ([]ytEntry, error), logf func(string, ...any)) ([]candidate, error) {
	queries := youtubeQueries(q)
	if len(queries) == 0 {
		return nil, ErrNotFound
	}
	var failure error
	for _, query := range queries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		started := time.Now()
		logf("stage=search-start query=%s language=%s", query.kind, query.language)
		queryCtx, cancel := context.WithTimeout(ctx, youtubeQueryTimeout)
		entries, err := lookup(queryCtx, query.keyword, query.language)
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
		found := youtubeCandidates(q, entries, query, logf)
		logf("stage=search-result query=%s raw=%d accepted=%d elapsed_ms=%d error_type=%T", query.kind, len(entries), len(found), time.Since(started).Milliseconds(), err)
		if len(found) != 0 {
			return found, nil
		}
	}
	if failure != nil {
		return nil, failure
	}
	return nil, ErrYouTubeNoMatch
}

// youtubeCandidates keeps the results whose title, channel and length fit the
// song, scored for the closest first. Both the tool and the built-in engine
// rank a search the same way.
func youtubeCandidates(q Query, entries []ytEntry, query youtubeQuery, logf func(string, ...any)) []candidate {
	var found []candidate
	seen := make(map[string]bool)
	for i, e := range entries {
		url := e.WebpageURL
		if url == "" {
			url = e.URL
		}
		if url == "" && e.ID != "" {
			url = "https://www.youtube.com/watch?v=" + e.ID
		}
		if url == "" || seen[url] {
			continue
		}
		seen[url] = true
		score, reason := matchYouTube(q, e, query.kind == "title")
		logf("stage=search-candidate query=%s candidate=%d reason=%s", query.kind, i+1, reason)
		if reason != "accepted" {
			continue
		}
		found = append(found, candidate{
			id:       url,
			name:     e.Title,
			artist:   strings.TrimSpace(e.Uploader + " " + e.Channel),
			duration: time.Duration(e.Duration * float64(time.Second)),
			score:    score,
		})
	}
	return found
}

// Do not strip live/remix labels when simplifying a query. Only a trailing
// contributor list is moved out of the song name; matching still checks it as
// artist metadata and checks version markers against the original title.
var youtubeFeaturingBlock = regexp.MustCompile(`(?i)[(（\[【]\s*(?:feat\.?|ft\.?|featuring)\s+[^)）\]】]*[)）\]】]`)

var youtubeFeaturing = regexp.MustCompile(`(?i)[\s(（\[【]+(?:feat\.?|ft\.?|featuring)\s+`)

func youtubeCoreTitle(s string) string {
	s = strings.TrimSpace(norm.NFKC.String(s))
	s = youtubeFeaturingBlock.ReplaceAllString(s, " ")
	if at := youtubeFeaturing.FindStringIndex(s); at != nil {
		s = s[:at[0]]
	}
	return strings.TrimSpace(s)
}

func youtubeQueries(q Query) []youtubeQuery {
	language := ""
	for _, r := range q.Name + strings.Join(q.Artists, " ") {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			language = "ja"
		case unicode.In(r, unicode.Hangul):
			if language != "ja" {
				language = "ko"
			}
		case unicode.In(r, unicode.Han):
			if language == "" {
				language = "zh-CN"
			}
		}
	}
	core := youtubeCoreTitle(q.Name)
	primary := core
	if len(q.Artists) > 0 {
		primary += " " + q.Artists[0]
	}
	var queries []youtubeQuery
	seen := make(map[string]bool)
	for _, v := range []youtubeQuery{{q.keyword(), "full", language}, {primary, "primary", language}, {core, "title", language}} {
		v.keyword = strings.Join(strings.Fields(v.keyword), " ")
		key := strings.ToUpper(v.keyword)
		if key != "" && !seen[key] {
			seen[key] = true
			queries = append(queries, v)
		}
	}
	return queries
}

// Word boundaries avoid treating an ordinary title such as ALIVE as a live
// recording. Each version kind must be present on both sides, not merely any
// one marker: a requested remix does not permit a live cover.
var youtubeVersions = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bcover(?:ed)?\b|翻唱|歌ってみた|弾いてみた|カバー`),
	regexp.MustCompile(`(?i)\blive\b|現場|现场|ライブ`),
	regexp.MustCompile(`(?i)\b(?:karaoke|instrumental|off[ -]?vocal)\b|伴奏|カラオケ|インスト`),
	regexp.MustCompile(`(?i)\bremix\b|混音|リミックス`),
	regexp.MustCompile(`(?i)\b(?:8d|slowed|reverb|mashup|sped[ -]?up|reverse)\b|逆再生|加速版|减速版`),
}

func scoreYouTube(q Query, e ytEntry) (float64, bool) {
	score, reason := matchYouTube(q, e, false)
	return score, reason == "accepted"
}

func matchYouTube(q Query, e ytEntry, titleOnly bool) (float64, string) {
	if math.IsNaN(e.Duration) || math.IsInf(e.Duration, 0) || e.Duration <= 0 || e.Duration > float64((24*time.Hour)/time.Second) {
		return 0, "invalid-duration"
	}
	topicCredits := youtubeTopicCredits(e)
	foldHan := youtubeCanFoldHan(q, e, topicCredits)
	version, wantVersion := e.Title+" "+e.Channel, q.Name
	if foldHan {
		version, wantVersion = youtubeHanKey(version), youtubeHanKey(wantVersion)
		if strings.Contains(version, "纯音乐") != strings.Contains(wantVersion, "纯音乐") {
			return 0, "version"
		}
	}
	for _, marker := range youtubeVersions {
		if marker.MatchString(version) != marker.MatchString(wantVersion) {
			return 0, "version"
		}
	}
	// The same contributor normalization is applied to the query and candidate.
	// Slash-separated artist prefixes and suffixes are layout, not song names.
	title := youtubeTitleScore(q, e.Title)
	credits := e.Title + " " + e.Uploader + " " + e.Channel
	artist := artistScore(q.Artists, credits)
	duration := time.Duration(e.Duration * float64(time.Second))
	dur, ok := durationScore(q.Duration, duration)
	if !ok {
		return 0, "duration"
	}
	score, reason := youtubeMatchScores(title, artist, dur, q.Duration, duration, len(q.Artists), titleOnly)
	if reason == "accepted" || !foldHan || len(q.Artists) == 0 || q.Duration <= 0 {
		return score, reason
	}

	// Script variants can rescue a match, but require the same title, close
	// timing, and artist credits independent of the title itself.
	if absDuration(q.Duration-duration) > 5*time.Second {
		return score, reason
	}
	folded := q
	folded.Name = youtubeHanKey(q.Name)
	folded.Artists = make([]string, len(q.Artists))
	for i, name := range q.Artists {
		folded.Artists[i] = youtubeHanKey(name)
	}
	foldedTitle := youtubeTitleScore(folded, youtubeHanKey(e.Title))
	foldedArtist := max(
		artistScore(folded.Artists, youtubeHanKey(e.Uploader+" "+e.Channel)),
		artistScore(folded.Artists, youtubeHanKey(topicCredits)),
	)
	if foldedTitle == 1 && foldedArtist >= 0.7 {
		return 0.6*foldedTitle + 0.3*foldedArtist + 0.1*dur, "accepted"
	}
	return score, reason
}

func youtubeMatchScores(title, artist, dur float64, expected, actual time.Duration, artists int, titleOnly bool) (float64, string) {
	if title < 0.7 {
		return 0, "title"
	}
	// A title-only search cannot trust a song name and duration alone. It must
	// independently identify the artist, even if the title is an exact match.
	if titleOnly && (artists == 0 || artist < 0.7 || title < 0.9 || expected <= 0) {
		return 0, "identity"
	}
	if title >= 0.95 && (expected <= 0 || absDuration(expected-actual) <= 5*time.Second) {
		return 0.6*title + 0.3*max(artist, 0.5) + 0.1*dur, "accepted"
	}
	if artist < 0.45 || (title < 0.9 && artist < 0.7) {
		return 0, "artist"
	}
	return 0.6*title + 0.3*artist + 0.1*dur, "accepted"
}

func youtubeTitleScore(q Query, candidate string) float64 {
	core := youtubeCoreTitle(q.Name)
	// Preserve the unstripped candidate too: an artist name may occur inside
	// the actual song title, so removing it must not destroy a valid match.
	split := strings.NewReplacer("/", " - ", "／", " - ")
	candidate = youtubeCoreTitle(candidate)
	return max(titleScore(core, split.Replace(candidate)), titleScore(core, split.Replace(withoutArtists(candidate, q.Artists))))
}

func withoutArtists(title string, artists []string) string {
	for _, artist := range artists {
		if artist = strings.TrimSpace(artist); artist != "" {
			title = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(artist)).ReplaceAllLiteralString(title, " ")
		}
	}
	return title
}
