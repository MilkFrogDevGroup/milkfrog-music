// Package unlock finds a song NetEase won't stream on another platform,
// as UnblockNeteaseMusic does: it searches the platform by title and
// artist, keeps the closest match, and asks it where the song streams.
package unlock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

// ErrNotFound says no other platform has a stream of the song.
var ErrNotFound = errors.New("unlock: no other platform has this song")

// Query is the song to look for.
type Query struct {
	Name     string
	Album    string
	Artists  []string
	Duration time.Duration
}

// Stream is where another platform streams the song, and what it is.
type Stream struct {
	URL string
	// Path is where a source fetched the song to a file, rather than
	// found a URL: the player opens it, and removes it when done.
	Path   string
	Type   string // mp3, flac or m4a
	Size   int64  // in bytes, 0 if the platform didn't say
	Level  string // the stream level it stands for
	Source string // kuwo, or youtube
	// Bitrate is what the platform says the song is, in bits a second.
	Bitrate int
}

// YouTubeStage describes real tool work, separately from diagnostic logs.
type YouTubeStage uint8

const (
	YouTubeSearching YouTubeStage = iota + 1
	YouTubeResolving
	YouTubeDownloading
)

// Options say where a source may write, and which sources to search.
type Options struct {
	// Dir is where a source may write a song it fetches: the song
	// cache's folder, which the player keeps it in.
	Dir string
	// YouTube searches YouTube when the other platforms have no song.
	YouTube bool
	// Order names the fallback tried first: SourceYouTube, or SourceKuwo for
	// an empty value. The other one follows.
	Order string
	// Source selects one provider for the player's round-robin scheduler.
	// Empty preserves the legacy Kuwo-then-YouTube lookup.
	Source string
	// Trace receives only structured diagnostics, never URLs or raw tool errors.
	Trace           func(string, ...any)
	YouTubeProgress func(YouTubeStage)
	Progress        func(string)
	// CheckM4A lets the desktop player reject a download its decoder cannot
	// read, before the player selects it.
	CheckM4A func(path string) error
}

const (
	SourceYouTube = "youtube"
	SourceKuwo    = "kuwo"
)

// sourceOrder lists both fallbacks, starting with the one opts.Order names.
func sourceOrder(first string) []string {
	order := strings.Split(first, ",")
	for _, id := range order {
		if id == SourceKuwo {
			break
		}
		if id == SourceYouTube {
			return []string{SourceYouTube, SourceKuwo}
		}
	}
	return []string{SourceKuwo, SourceYouTube}
}

// SourceNames lists usable fallbacks in playback order, without starting I/O.
func SourceNames(opts Options) []string {
	names := make([]string, 0, 2)
	for _, name := range sourceOrder(opts.Order) {
		if name == SourceYouTube && !opts.YouTube {
			continue
		}
		names = append(names, name)
	}
	return names
}

// ErrNoAAC says the video has audio, but not in the one format the player can
// decode: Opus in WebM, which only a remux or a decoder it lacks would play.
var ErrNoAAC = fmt.Errorf("unlock: the video has no AAC track: %w", ErrNotFound)

// DesktopDirectAudio reports whether the player has its Go AAC decoder.
const DesktopDirectAudio = runtime.GOOS == "windows" || runtime.GOOS == "darwin" || runtime.GOOS == "linux"

// candidate is a song a platform offers for a query.
type candidate struct {
	id       string
	name     string
	artist   string
	duration time.Duration
	score    float64
}

type source interface {
	name() string
	search(ctx context.Context, q Query) ([]candidate, error)
	stream(ctx context.Context, c candidate, lossless bool) (*Stream, error)
}

// Find searches the other platforms for q, and returns the closest stream
// there is: flac where level is lossless and the platform has it, else
// a lossy audio track. It returns ErrNotFound if none has the song.
func Find(q Query, level string, opts Options) (*Stream, error) {
	return FindContext(context.Background(), q, level, opts)
}

// FindContext shares cancellation with playback, but gives each provider its
// own budget. In particular, NetEase's two-second deadline never reaches the
// YouTube search and download.
func FindContext(ctx context.Context, q Query, level string, opts Options) (*Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var names []string
	switch opts.Source {
	case SourceBilibili:
		return findBilibili(ctx, q, opts)
	case "":
		names = SourceNames(opts)
	case SourceYouTube:
		// The switch keeps its say even when a caller names the provider.
		if !opts.YouTube {
			return nil, ErrNotFound
		}
		names = []string{opts.Source}
	case SourceKuwo:
		names = []string{opts.Source}
	default:
		return nil, ErrNotFound
	}
	timeout := 8 * time.Second
	sources := make([]source, 0, len(names))
	for _, name := range names {
		switch name {
		case SourceKuwo:
			sources = append(sources, kuwo{})
		case SourceYouTube:
			sources = append(sources, ytGo{
				dir: opts.Dir, checkM4A: opts.CheckM4A,
				trace: opts.Trace, progress: opts.YouTubeProgress,
			})
			// YouTube resolves a player, signs a URL and pulls a whole AAC
			// track, which the platforms' eight seconds never survive.
			timeout = 60 * time.Second
		}
	}
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return find(lookupCtx, q, level, sources)
}

func find(ctx context.Context, q Query, level string, sources []source) (*Stream, error) {
	if strings.TrimSpace(q.Name) == "" {
		return nil, ErrNotFound
	}
	lossless := level == "lossless" || level == "hires"
	var failure error
	miss := ErrNotFound
	for _, src := range sources {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		found, err := src.search(ctx, q)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			if errors.Is(err, ErrYouTubeNoMatch) {
				miss = ErrYouTubeNoMatch
			} else if !errors.Is(err, ErrNotFound) {
				failure = err
			}
			continue
		}
		if len(found) == 0 {
			continue
		}
		sort.SliceStable(found, func(i, j int) bool { return found[i].score > found[j].score })
		// The closest may be one the platform only previews, or that
		// turned out to be another song: the next may play.
		for _, c := range found[:min(3, len(found))] {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			st, err := src.stream(ctx, c, lossless)
			if ctx.Err() != nil {
				if st != nil && st.Path != "" {
					os.Remove(st.Path)
				}
				return nil, ctx.Err()
			}
			if err == nil && st != nil {
				st.Source = src.name()
				return st, nil
			}
			if errors.Is(err, ErrNoAAC) {
				miss = err
			}
			if err != nil && !errors.Is(err, ErrNotFound) {
				failure = err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if failure != nil {
		return nil, failure
	}
	return nil, miss
}

// keyword is what to search a platform by.
func (q Query) keyword() string {
	if len(q.Artists) == 0 {
		return q.Name
	}
	return q.Name + " " + strings.Join(q.Artists, " ")
}

// Match accompaniment labels before titleParts strips version suffixes.
var accompanimentVersion = regexp.MustCompile(`(?i)\b(?:instrumental|karaoke|off[[:space:]\p{Pd}_]*vocal)\b|伴奏|纯音乐|純音樂`)

var otherVersionMarkers = []string{"翻唱", "COVER", "DJ", "LIVE", "现场", "現場"}

// scoreCandidate says how well c answers q, from 0 to 1, or false if it
// is another song: a different version, or one by another artist.
func scoreCandidate(q Query, c candidate) (float64, bool) {
	if accompanimentVersion.MatchString(width.Narrow.String(c.name)) != accompanimentVersion.MatchString(width.Narrow.String(q.Name)) {
		return 0, false
	}
	if hasMarker(c.name, otherVersionMarkers) && !hasMarker(q.Name, otherVersionMarkers) {
		return 0, false
	}
	if !strings.EqualFold(recordingEdit(q.Name), recordingEdit(c.name)) {
		return 0, false
	}
	title := titleScore(q.Name, c.name)
	artist := artistScore(q.Artists, c.artist)
	duration, ok := durationScore(q.Duration, c.duration)
	// Script variants must identify the same title and performer with close timing.
	if (title < 1 || artist < 1) && q.Duration > 0 && c.duration > 0 && absDuration(q.Duration-c.duration) <= 5*time.Second &&
		sameCatalogueName(stripBrackets(q.Name), stripBrackets(c.name)) && sameCatalogueArtist(q.Artists, c.artist) {
		title, artist = 1, 1
	}
	if !ok || title < 0.7 || artist < 0.45 {
		return 0, false
	}
	// A title that only nearly matches needs the artists to, or it is
	// another song of the same name.
	if title < 0.9 && artist < 0.7 {
		return 0, false
	}
	return 0.6*title + 0.3*artist + 0.1*duration, true
}

func hasMarker(s string, markers []string) bool {
	s = strings.ToUpper(width.Narrow.String(s))
	for _, m := range markers {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

// titleScore says how alike two titles are, from 0 to 1: the best of their
// parts, as "晴天 - Live" has "晴天".
func titleScore(a, b string) float64 {
	best := 0.0
	for _, x := range titleParts(a) {
		for _, y := range titleParts(b) {
			best = max(best, dice(x, y))
		}
	}
	return best
}

// titleParts are the parts of a title that name the song, without the
// version in brackets or after a dash.
func titleParts(s string) []string {
	s = strings.ToUpper(width.Narrow.String(s))
	s = stripBrackets(s)
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return r == '-' || r == '–' || r == '—'
	}) {
		if p := letters(part); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		if p := letters(s); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// bracketPairs are the brackets a title may put its version in, and the
// ones that close them.
var bracketPairs = map[rune]rune{
	')': '(', ']': '[', '}': '{', '>': '<',
	'】': '【', '》': '《', '」': '「', '』': '『', '）': '（',
}

// stripBrackets drops what is in brackets, and the brackets: the ones
// innermost first, as a version may be in another.
func stripBrackets(s string) string {
	for {
		closeAt, closeRune := -1, rune(0)
		for i, r := range s {
			if _, ok := bracketPairs[r]; ok {
				closeAt, closeRune = i, r
				break
			}
		}
		if closeAt < 0 {
			break
		}
		open := bracketPairs[closeRune]
		openAt := strings.LastIndexFunc(s[:closeAt], func(r rune) bool { return r == open })
		if openAt < 0 {
			s = s[:closeAt] + " " + s[closeAt+utf8.RuneLen(closeRune):]
			continue
		}
		s = s[:openAt] + " " + s[closeAt+utf8.RuneLen(closeRune):]
	}
	// An opening bracket never closed takes the rest of the title with it.
	if i := strings.IndexFunc(s, func(r rune) bool {
		return strings.ContainsRune("([{<【《「『（", r)
	}); i >= 0 {
		s = s[:i]
	}
	return s
}

// letters keeps what names a song: its letters and digits.
func letters(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// dice is the Sørensen–Dice coefficient of two strings' pairs of
// characters: 1 for the same, 0 for nothing in common.
func dice(a, b string) float64 {
	if a == b {
		return 1
	}
	if a == "" || b == "" {
		return 0
	}
	ar, br := []rune(a), []rune(b)
	if len(ar) < 2 || len(br) < 2 {
		if strings.Contains(a, b) || strings.Contains(b, a) {
			return 1
		}
		return 0
	}
	pairs := make(map[string]int, len(ar))
	for i := 0; i+1 < len(ar); i++ {
		pairs[string(ar[i:i+2])]++
	}
	common := 0
	for i := 0; i+1 < len(br); i++ {
		if pairs[string(br[i:i+2])] > 0 {
			pairs[string(br[i:i+2])]--
			common++
		}
	}
	return 2 * float64(common) / float64(len(ar)+len(br)-2)
}

// artistScore says how well the artists of a candidate match q's, from 0
// to 1: a candidate with more of them, as a duet, still matches one.
func artistScore(want []string, got string) float64 {
	if len(want) == 0 {
		return 0.5
	}
	names := splitArtists(got)
	best := 0.0
	for _, w := range want {
		w = letters(strings.ToUpper(width.Narrow.String(w)))
		if w == "" {
			continue
		}
		for _, n := range names {
			n = letters(strings.ToUpper(width.Narrow.String(n)))
			if n == "" {
				continue
			}
			score := dice(w, n)
			if len([]rune(w)) >= 2 && strings.Contains(n, w) {
				score = 1
			}
			best = max(best, score)
		}
	}
	return best
}

func splitArtists(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return strings.ContainsRune("&、,，/;；|", r)
	})
}

// durationScore says how close two durations are, and false if they are
// too far apart to be the same version of a song.
func durationScore(q, c time.Duration) (float64, bool) {
	if q <= 0 || c <= 0 {
		return 0.5, true
	}
	diff := q - c
	if diff < 0 {
		diff = -diff
	}
	if diff > 20*time.Second {
		return 0, false
	}
	return 1 - float64(diff)/float64(max(q, c)), true
}

// RecordingSearchTerms finds the original title when one catalogue appends a translation.
// Selection still compares the full version, artist and duration after searching.
func RecordingSearchTerms(q Query) []string {
	base := strings.TrimSpace(stripBrackets(q.Name))
	if base == "" {
		base = q.Name
	}
	var terms []string
	if len(q.Artists) > 0 && strings.TrimSpace(q.Artists[0]) != "" {
		terms = append(terms, base+" "+q.Artists[0])
	}
	for _, name := range []string{base, q.Name} {
		if name != "" && !slices.Contains(terms, name) {
			terms = append(terms, name)
		}
	}
	return terms
}

var catalogueEdit = regexp.MustCompile(`(?i)\b(remix|live|acoustic|demo|tv[ -]?(?:size|edit)|the first take)\b|现场|現場`)

func recordingEdit(name string) string {
	return hanKey(catalogueEdit.FindString(width.Narrow.String(name)))
}

// RecordingMatch applies the same title, version, artist and duration checks to catalogue results.
func RecordingMatch(want, got Query) (float64, bool) {
	score, ok := scoreCandidate(want, candidate{name: got.Name, artist: strings.Join(got.Artists, " / "), duration: got.Duration})
	// QQ reports whole seconds. Prefer the matching release over a reissue
	// that happens to be a fraction of a second closer to the rounded time.
	if ok && want.Album != "" && got.Album != "" && want.Duration > 0 && got.Duration > 0 &&
		absDuration(want.Duration-got.Duration) <= time.Second && sameCatalogueName(want.Album, got.Album) {
		score = min(1, score+0.001)
	}
	return score, ok
}
