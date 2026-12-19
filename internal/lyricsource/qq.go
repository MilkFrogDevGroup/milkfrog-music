package lyricsource

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"milkfrog-music/internal/lyrics"
)

// QQMusic uses the public QQ Music web search and lyric-download protocols.
type QQProvider struct{ Client *http.Client }

func (QQProvider) Name() string { return QQMusic }

var qqHTTP = newQQHTTPClient()

func newQQHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// The QQ legacy endpoints can stall on a negotiated HTTP/2 connection,
	// while the same requests succeed over HTTPS with HTTP/1.1. Keep this
	// workaround confined to QQ; leave the app's other HTTP clients alone.
	transport.ForceAttemptHTTP2 = false
	transport.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	return &http.Client{Transport: transport, Timeout: budget}
}

type qqSinger struct {
	Title string `json:"title"`
	Name  string `json:"name"`
}

type qqSong struct {
	ID       json.RawMessage `json:"id"`
	Name     string          `json:"name"`
	Title    string          `json:"title"`
	Mid      string          `json:"mid"`
	Interval int             `json:"interval"`
	Version  *int            `json:"version"`
	Album    struct {
		Name string `json:"name"`
	} `json:"album"`
	Singer []qqSinger `json:"singer"`
}

const (
	qqAttemptBudget = 3 * time.Second
	qqRetrySpacing  = 250 * time.Millisecond
	qqRetries       = 3
	qqTotalBudget   = (qqRetries + 1) * qqAttemptBudget
)

var errQQTransient = errors.New("temporary qq response")

// Each source attempt includes search, matching, original lyrics and translation.
// A timed-out attempt cannot consume the budget reserved for the next attempt.
func (q QQProvider) Lookup(ctx context.Context, m Metadata) (Result, error) {
	var last error
	var partial Result
	// Reuse only this lookup's validated matches so a slow search does not
	// consume the lyric request window again after a download timeout.
	var candidates []qqCandidate
	routes := qqSearchRoutes()
	for attempt := 0; attempt <= qqRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return partial, err
			}
			return Result{}, err
		}
		started := time.Now()
		round, cancel := context.WithTimeout(ctx, qqAttemptBudget)
		got, err := q.lookup(round, m, routes, &candidates)
		timeout := round.Err()
		cancel()
		if usableLines(got.Lines) && (!usableLines(partial.Lines) || got.Verbatim && !partial.Verbatim || got.Verbatim == partial.Verbatim && hasTranslation(got.Lines)) {
			partial = got
		}
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return partial, ctx.Err()
			}
			return Result{}, ctx.Err()
		}
		if err == nil && (timeout == nil || hasTranslation(got.Lines)) {
			return got, nil
		}
		if timeout != nil {
			err = timeout
		}
		last = err
		if !qqRetryable(err) || attempt == qqRetries {
			break
		}
		logf("retry source=qqmusic next_attempt=%d/%d reason=timeout-or-transient", attempt+2, qqRetries+1)
		// Avoid immediately repeating a failed fast response, without adding
		// any wait after slow requests or timeouts.
		if wait := qqRetrySpacing - time.Since(started); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-ctx.Done():
			}
			timer.Stop()
		}
	}
	if usableLines(partial.Lines) {
		return partial, nil
	}
	return Result{}, last
}

func qqRetryable(err error) bool {
	var networkErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errQQTransient) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &networkErr) && (networkErr.Timeout() || networkErr.Temporary())
}

func searchQQCandidates(ctx context.Context, c *http.Client, m Metadata, routes []string) ([]qqCandidate, error) {
	query := strings.TrimSpace(m.Title + " " + strings.Join(m.Artists, " "))
	var cs []qqCandidate
	var searchErr error
	for i, route := range routes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		started := time.Now()
		var songs []qqSong
		var err error
		switch route {
		case "title":
			// Multi-artist queries often return nothing. Broaden discovery only;
			// matchQQCandidates still receives the original recording.
			locator := m
			locator.Artists = nil
			songs, err = qqSuggestedSongs(ctx, c, locator, false)
		case "suggest", "album":
			songs, err = qqSuggestedSongs(ctx, c, m, route == "album")
		case "catalog":
			songs, err = qqCatalogSearch(ctx, c, query)
		default:
			songs, err = qqSearch(ctx, c, query, route == "mobile")
		}
		if err != nil {
			// A later route returning no matches must not erase a temporary failure.
			searchErr = errors.Join(searchErr, err)
		}
		cs = matchQQCandidates(songs, m)
		if len(cs) > 0 {
			logf("match source=qqmusic route=%s candidates=%d", route, len(cs))
			break
		}
		logf("search fallback source=qqmusic route=%s reason=%s elapsed=%v", route, qqSearchFailure(err), time.Since(started).Round(time.Millisecond))
		if (route == "suggest" || route == "album" || route == "catalog") && err != nil && time.Since(started) >= qqAttemptBudget/2 {
			// The remaining routes can still run in this round. On a retry,
			// give them a fresh window before repeating the slow endpoint.
			defer func() { copy(routes[i:], routes[i+1:]); routes[len(routes)-1] = route }()
		}
	}
	if len(cs) == 0 {
		if searchErr != nil {
			return nil, searchErr
		}
		return nil, errors.New("qq matching rejected all candidates")
	}
	return cs, nil
}

func qqSearchRoutes() []string {
	// Each search may reorder slow routes for its own retries.
	return []string{"suggest", "album", "catalog", "mobile", "desktop"}
}

func validRecordingMetadata(m Metadata) bool {
	return canonical(m.Title) != "" && sameArtists(m.Artists, m.Artists) && m.Duration > 0 && m.Duration <= 24*time.Hour
}

// MatchRecording looks up the catalogue identifiers without requesting lyrics.
// Unlike lyric fallback, a playlist write must not pick between tied recordings.
func (q QQProvider) MatchRecording(ctx context.Context, m Metadata) (string, int64, error) {
	if !validRecordingMetadata(m) {
		return "", 0, errors.New("insufficient metadata for qq matching")
	}
	c := q.Client
	if c == nil {
		c = qqHTTP
	}
	cs, err := searchQQCandidates(ctx, c, m, []string{"suggest", "title", "album", "catalog", "mobile", "desktop"})
	if err != nil {
		return "", 0, err
	}
	best := cs[0]
	id := qqSongID(best.s.ID)
	if strings.TrimSpace(best.s.Mid) == "" || id == "" {
		return "", 0, errors.New("incomplete qq recording")
	}
	for _, other := range cs[1:] {
		if other.album != best.album || other.diff != best.diff {
			break
		}
		if other.s.Mid != best.s.Mid || qqSongID(other.s.ID) != id {
			return "", 0, errors.New("ambiguous qq recording")
		}
	}
	n, err := strconv.ParseInt(id, 10, 64)
	return best.s.Mid, n, err
}

func (q QQProvider) lookup(ctx context.Context, m Metadata, routes []string, candidates *[]qqCandidate) (Result, error) {
	if !validRecordingMetadata(m) {
		logf("match rejected source=qqmusic reason=missing-metadata")
		return Result{}, errors.New("insufficient metadata for qq matching")
	}
	c := q.Client
	if c == nil {
		c = qqHTTP
	}
	if len(*candidates) == 0 {
		cs, err := searchQQCandidates(ctx, c, m, routes)
		if err != nil {
			return Result{}, err
		}
		*candidates = cs
	}
	return qqCandidateLyrics(ctx, c, *candidates)
}

// QQTrackLyrics resolves the selected recording directly using its catalogue identifiers.
func QQTrackLyrics(ctx context.Context, id int64, mid string) (Result, error) {
	return qqCandidateLyrics(ctx, qqHTTP, []qqCandidate{{s: qqSong{ID: json.RawMessage(strconv.FormatInt(id, 10)), Mid: mid}}})
}
func qqCandidateLyrics(ctx context.Context, c *http.Client, cs []qqCandidate) (Result, error) {
	var lyricErr error
	for _, cnd := range cs[:min(3, len(cs))] {
		id := qqSongID(cnd.s.ID)
		if id == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		tracks, e := qqLyrics(ctx, c, id)
		logf("download source=qqmusic id=%s qrc_available=%v translation_payload=%v retryable=%v", id, e == nil, tracks.translation != "", qqRetryable(e))
		// A usable LRC fallback must not hide a temporary QRC failure from
		// the source-level retry loop. Keep it as a fallback while retrying.
		var retryErr error
		if qqRetryable(e) {
			retryErr = e
		}
		usedLRC := false
		var lines []lyrics.Line
		if e == nil {
			lines = parseQRC(tracks.original)
			if len(lines) == 0 {
				lines = lyrics.Build(tracks.original, "", "")
			}
		}
		if !usableLines(lines) {
			if err := ctx.Err(); err != nil {
				return Result{}, err
			}
			usedLRC = true
			tracks, e = qqLRC(ctx, c, cnd.s)
			if e != nil {
				lyricErr = errors.Join(lyricErr, retryErr, e)
				continue
			}
			lines = lyrics.Build(tracks.original, "", "")
		}
		if !usableLines(lines) {
			lyricErr = errors.Join(lyricErr, retryErr)
			continue
		}
		translated := qqLyricLines(tracks.translation)
		if !lines[0].Timed || !attachQQParallelTranslations(lines, translated) {
			attachQQTranslations(lines, translated)
		}
		// QQ's download and ordinary lyric endpoints can expose different
		// translation availability. Keep QRC timing while supplementing from the
		// same candidate only; failure must not discard a valid original.
		if !usedLRC && !hasTranslation(lines) && ctx.Err() == nil {
			extra, err := qqLRC(ctx, c, cnd.s)
			if err == nil {
				attachQQTranslations(lines, qqLyricLines(extra.translation))
				if tracks.romanization == "" {
					tracks.romanization = extra.romanization
				}
			} else if qqRetryable(err) {
				retryErr = err
			}
		}
		if tracks.romanization != "" {
			readings := qqLyricLines(tracks.romanization)
			if !lines[0].Timed || !attachQQParallel(lines, readings, setReading) {
				attachQQTimed(lines, readings, setReading)
			}
		}
		verbatim := false
		for _, l := range lines {
			verbatim = verbatim || l.Timed
		}
		return Result{Source: QQMusic, SourceID: id, Lines: lines, Verbatim: verbatim}, retryErr
	}
	if lyricErr != nil {
		return Result{}, lyricErr
	}
	return Result{}, errors.New("qq candidates have no parseable lyrics")
}

type qqCandidate struct {
	s     qqSong
	idx   int
	album bool
	diff  time.Duration
}

// QQ sometimes credits a producer by their Japanese name with a Latin
// alias ending in -P. Only substitute one explicit alias on a collaboration;
// the other artists must still match exactly, as must the album.
func qqProducerAlias(singers []qqSinger, names, want []string) bool {
	if len(want) < 2 || len(singers) != len(want) {
		return false
	}
	for i, artist := range singers {
		base, gloss, ok := strings.Cut(artist.Title, " (")
		if !ok || base != artist.Name || qqTitleScript(base) != "kana" || !strings.HasSuffix(gloss, "-P)") {
			continue
		}
		alias := strings.TrimSuffix(gloss, "-P)")
		if strings.ContainsAny(alias, "()") || qqTitleScript(alias) != "other" {
			continue
		}
		names[i] = alias
		match := sameArtists(names, want)
		names[i] = artist.Name
		if match {
			return true
		}
	}
	return false
}

func matchQQCandidates(songs []qqSong, m Metadata) []qqCandidate {
	var cs []qqCandidate
	for i, s := range songs {
		names := []string{}
		for _, a := range s.Singer {
			names = append(names, a.Name)
		}
		if qqSongID(s.ID) == "" || s.Interval <= 0 || s.Interval > 86400 {
			logf("match rejected source=qqmusic candidate=%d reason=duration", i)
			continue
		}
		dur := time.Duration(s.Interval) * time.Second
		album := canonical(s.Album.Name) == canonical(m.Album)
		diff := absDuration(dur - m.Duration)
		switch {
		case diff > 2*time.Second:
			logf("match rejected source=qqmusic candidate=%d reason=duration", i)
		case !sameArtists(names, m.Artists) && !(album && canonical(m.Album) != "" && qqProducerAlias(s.Singer, names, m.Artists)):
			logf("match rejected source=qqmusic candidate=%d reason=artist", i)
		case !qqTitleMatches(s, m, album):
			logf("match rejected source=qqmusic candidate=%d reason=title-or-version", i)
		default:
			cs = append(cs, qqCandidate{s, i, album, diff})
		}
	}
	// Stable insertion ranking: album, duration distance, original order.
	for i := 1; i < len(cs); i++ {
		for j := i; j > 0 && (cs[j].album && !cs[j-1].album || cs[j].album == cs[j-1].album && (cs[j].diff < cs[j-1].diff || cs[j].diff == cs[j-1].diff && cs[j].idx < cs[j-1].idx)); j-- {
			cs[j], cs[j-1] = cs[j-1], cs[j]
		}
	}
	return cs
}

func qqLyricLines(raw string) []lyrics.Line {
	lines := parseQRC(raw)
	if !usableLines(lines) {
		lines = lyrics.Build(raw, "", "")
	}
	return lines
}

func setReading(line *lyrics.Line, text string)     { line.Romanization = text }
func setTranslation(line *lyrics.Line, text string) { line.Translation = text }

func attachQQTranslations(lines, translations []lyrics.Line) {
	attachQQTimed(lines, translations, setTranslation)
}

func attachQQParallelTranslations(lines, translations []lyrics.Line) bool {
	return attachQQParallel(lines, translations, setTranslation)
}

// Translation LRC truncates QQ's millisecond QRC timestamps to centiseconds.
// Attach only unambiguous same-source lines; never change the original timeline.
func attachQQTimed(lines, translations []lyrics.Line, assign func(*lyrics.Line, string)) {
	const precision = 10 * time.Millisecond
	exact := make(map[time.Duration][]int)
	buckets := make(map[time.Duration][]int)
	counts := make(map[time.Duration]int)
	for i, line := range translations {
		exact[line.At] = append(exact[line.At], i)
		buckets[line.At.Truncate(precision)] = append(buckets[line.At.Truncate(precision)], i)
	}
	for _, line := range lines {
		counts[line.At.Truncate(precision)]++
	}
	used := make(map[int]bool)
	matched := make(map[int]bool)
	for i := range lines {
		if indexes := exact[lines[i].At]; len(indexes) == 1 && !used[indexes[0]] {
			assign(&lines[i], translations[indexes[0]].Text)
			used[indexes[0]], matched[i] = true, true
		}
	}
	for i := range lines {
		at := lines[i].At.Truncate(precision)
		indexes := buckets[at]
		if !matched[i] && counts[at] == 1 && len(indexes) == 1 && !used[indexes[0]] && translations[indexes[0]].At == at {
			assign(&lines[i], translations[indexes[0]].Text)
			used[indexes[0]] = true
		}
	}
}

// The translation in the same download can use a slightly different clock
// (e.g. the acoustic cut of Mukanjyo). Use close times only when the entire
// pair of timelines agrees and no adjacent line could be the intended match.
func attachQQParallel(lines, translations []lyrics.Line, assign func(*lyrics.Line, string)) bool {
	const tolerance = 60 * time.Millisecond
	if len(lines) < 2 || len(lines) != len(translations) {
		return false
	}
	for i, line := range lines {
		at := translations[i].At
		if absDuration(line.At-at) > tolerance || i > 0 &&
			(at-translations[i-1].At <= 0 || line.At-lines[i-1].At <= 0 ||
				at-lines[i-1].At <= tolerance || line.At-translations[i-1].At <= tolerance) {
			return false
		}
	}
	for i := range lines {
		assign(&lines[i], translations[i].Text)
	}
	return true
}

const qqCatalogURL = "https://c.y.qq.com/soso/fcgi-bin/search_for_qq_cp"

// Keep the anonymous web catalogue as a fallback. The two musicu search methods share
// a host and can both reject anonymous searches with business code 2001.
func qqCatalogSearch(ctx context.Context, c *http.Client, query string) ([]qqSong, error) {
	endpoint := qqCatalogURL + "?w=" + url.QueryEscape(query) + "&p=1&n=30&format=json"
	body, err := qqFetch(ctx, c, http.MethodGet, endpoint, "", "Mozilla/5.0", 2<<20)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Code int `json:"code"`
		Data struct {
			Song struct {
				List json.RawMessage `json:"list"`
			} `json:"song"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return nil, fmt.Errorf("%w: invalid catalog JSON", errQQTransient)
	}
	if doc.Code != 0 {
		return nil, fmt.Errorf("qq catalog business code=%d", doc.Code)
	}
	var entries []struct {
		ID       json.RawMessage `json:"songid"`
		Name     string          `json:"songname"`
		Mid      string          `json:"songmid"`
		Interval int             `json:"interval"`
		Album    string          `json:"albumname"`
		Singer   []qqSinger      `json:"singer"`
	}
	if json.Unmarshal(doc.Data.Song.List, &entries) != nil {
		return nil, fmt.Errorf("%w: missing or invalid catalog list", errQQTransient)
	}
	songs := make([]qqSong, 0, len(entries))
	for _, entry := range entries {
		song := qqSong{ID: entry.ID, Name: entry.Name, Mid: entry.Mid, Interval: entry.Interval, Singer: entry.Singer}
		song.Album.Name = entry.Album
		songs = append(songs, song)
	}
	return cleanQQSongs(songs), nil
}

func qqSearch(ctx context.Context, c *http.Client, query string, mobile bool) ([]qqSong, error) {
	method := "DoSearchForQQMusicDesktop"
	module := "music.search.SearchCgiService"
	reqKey := "req_1"
	data := map[string]any{}
	if mobile {
		method = "DoSearchForQQMusicMobile"
		reqKey = module + "." + method
		data["comm"] = map[string]any{"ct": "11", "v": "20080508", "tmeLoginType": "0", "tmeLoginMethod": "0"}
	}
	param := map[string]any{"query": query, "search_type": 0, "page_num": 1, "num_per_page": 30}
	if mobile {
		param["highlight"] = 1
		param["searchid"] = ""
		param["sub_searchid"] = 0
		param["nqc_flag"] = 0
		param["sin"] = 0
		param["ein"] = 30
		param["cat"] = 2
		param["grp"] = 1
		param["remoteplace"] = ""
		param["from"] = ""
		param["multi_zhida"] = 1
		param["sem"] = 0
		param["related_data"] = ""
		param["ambi_data"] = ""
	}
	data[reqKey] = map[string]any{"module": module, "method": method, "param": param}
	b, _ := json.Marshal(data)
	agent := "Mozilla/5.0"
	if mobile {
		agent = "QQMusic 20080508(android)"
	}
	body, e := qqPost(ctx, c, "https://u6.y.qq.com/cgi-bin/musicu.fcg", string(b), agent, 2<<20)
	if e != nil {
		return nil, e
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(body, &root) != nil {
		return nil, fmt.Errorf("%w: invalid search JSON", errQQTransient)
	}
	if err := qqSearchCode(root); err != nil {
		return nil, err
	}
	var reqObj map[string]json.RawMessage
	if json.Unmarshal(root[reqKey], &reqObj) != nil || reqObj == nil {
		return nil, fmt.Errorf("%w: missing search result", errQQTransient)
	}
	if err := qqSearchCode(reqObj); err != nil {
		return nil, err
	}
	var dataObj map[string]json.RawMessage
	_ = json.Unmarshal(reqObj["data"], &dataObj)
	var bodyObj map[string]json.RawMessage
	_ = json.Unmarshal(dataObj["body"], &bodyObj)
	var songObj map[string]json.RawMessage
	_ = json.Unmarshal(bodyObj["song"], &songObj)
	var songs []qqSong
	// Mobile returns body.item_song; Desktop uses body.song.list.
	validList := false
	if mobile {
		validList = json.Unmarshal(bodyObj["item_song"], &songs) == nil
	}
	if !validList || len(songs) == 0 {
		var desktopSongs []qqSong
		if json.Unmarshal(songObj["list"], &desktopSongs) == nil {
			songs, validList = desktopSongs, true
		}
	}
	if !validList {
		return nil, fmt.Errorf("%w: missing or invalid search list", errQQTransient)
	}
	return cleanQQSongs(songs), nil
}

func cleanQQSongs(songs []qqSong) []qqSong {
	clean := strings.NewReplacer("<em>", "", "</em>", "")
	for i := range songs {
		songs[i].Name = clean.Replace(songs[i].Name)
		songs[i].Title = clean.Replace(songs[i].Title)
		songs[i].Album.Name = clean.Replace(songs[i].Album.Name)
		for j := range songs[i].Singer {
			songs[i].Singer[j].Name = clean.Replace(songs[i].Singer[j].Name)
		}
	}
	return songs
}

func qqSearchCode(obj map[string]json.RawMessage) error {
	if raw, ok := obj["code"]; ok {
		var code int
		if json.Unmarshal(raw, &code) != nil {
			return fmt.Errorf("%w: invalid search status", errQQTransient)
		}
		if code == 2001 {
			// The same anonymous query can succeed on a later request.
			return fmt.Errorf("%w: search business code=%d", errQQTransient, code)
		}
		if code != 0 {
			return fmt.Errorf("qq search business code=%d", code)
		}
	}
	return nil
}

func qqLyrics(ctx context.Context, c *http.Client, id string) (qqTracks, error) {
	form := url.Values{"version": {"15"}, "miniversion": {"82"}, "lrctype": {"4"}, "musicid": {id}}
	b, err := qqRequest(ctx, c, "POST", "https://c.y.qq.com/qqmusic/fcgi-bin/lyric_download.fcg", form)
	if err != nil {
		return qqTracks{}, err
	}
	return decodeQQTracks(ctx, b)
}

func qqLRC(ctx context.Context, c *http.Client, s qqSong) (qqTracks, error) {
	form := url.Values{"format": {"json"}, "nobase64": {"0"}, "g_tk": {"5381"}, "loginUin": {"0"}, "inCharset": {"utf8"}, "outCharset": {"utf8"}, "platform": {"yqq"}}
	if s.Mid != "" {
		form.Set("songmid", s.Mid)
	} else {
		form.Set("songid", qqSongID(s.ID))
	}
	b, err := qqRequest(ctx, c, "POST", "https://c.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg", form)
	if err != nil {
		return qqTracks{}, err
	}
	var doc struct {
		Code  int    `json:"code"`
		Lyric string `json:"lyric"`
		Trans string `json:"trans"`
		Roma  string `json:"roma"`
	}
	if err = json.Unmarshal(b, &doc); err != nil {
		return qqTracks{}, fmt.Errorf("%w: invalid LRC JSON", errQQTransient)
	}
	if doc.Code != 0 {
		return qqTracks{}, fmt.Errorf("qq lrc business code=%d", doc.Code)
	}
	text, err := base64.StdEncoding.DecodeString(doc.Lyric)
	if err != nil {
		return qqTracks{}, errors.New("invalid qq lrc encoding")
	}
	trans, _ := base64.StdEncoding.DecodeString(doc.Trans)
	roma, _ := base64.StdEncoding.DecodeString(doc.Roma)
	return qqTracks{original: string(text), translation: string(trans), romanization: string(roma)}, nil
}

func qqRequest(ctx context.Context, c *http.Client, method, endpoint string, form url.Values) ([]byte, error) {
	if method != http.MethodPost {
		return nil, errors.New("unsupported qq request method")
	}
	return qqPost(ctx, c, endpoint, form.Encode(), "Mozilla/5.0", 4<<20)
}

const qqRequestBudget = 2500 * time.Millisecond

// One stalled endpoint must leave time for the alternative protocol in the
// source's three-second attempt. Only transient transport/5xx failures retry.
func qqPost(ctx context.Context, c *http.Client, endpoint, body, agent string, limit int64) ([]byte, error) {
	return qqFetch(ctx, c, http.MethodPost, endpoint, body, agent, limit)
}

func qqFetch(ctx context.Context, c *http.Client, method, endpoint, body, agent string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, qqRequestBudget)
	defer cancel()
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		req.Header.Set("Referer", "https://y.qq.com/")
		req.Header.Set("User-Agent", agent)
		resp, err := c.Do(req)
		if err != nil {
			var networkErr net.Error
			transient := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &networkErr) && (networkErr.Timeout() || networkErr.Temporary())
			if attempt == 0 && transient && ctx.Err() == nil {
				continue
			}
			return nil, err
		}
		status := resp.StatusCode
		data, readErr := readBounded(resp.Body, limit)
		resp.Body.Close()
		transient := status == 500 || status == 502 || status == 503 || status == 504
		if attempt == 0 && transient && resp.Header.Get("Retry-After") == "" {
			continue
		}
		if status != http.StatusOK {
			if transient && resp.Header.Get("Retry-After") == "" {
				return nil, fmt.Errorf("%w: status=%d", errQQTransient, status)
			}
			return nil, fmt.Errorf("qq lyrics status=%d", status)
		}
		if readErr != nil {
			if attempt == 0 && (errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF)) {
				continue
			}
			return nil, readErr
		}
		return data, nil
	}
	return nil, errors.New("qq request failed")
}

func canonical(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKC.String(strings.ToLower(strings.TrimSpace(s))) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func sameArtists(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	set := map[string]bool{}
	for _, x := range a {
		key := canonical(x)
		if key == "" {
			return false
		}
		set[key] = true
	}
	other := map[string]bool{}
	for _, x := range b {
		key := canonical(x)
		if key == "" {
			return false
		}
		other[key] = true
	}
	if len(set) != len(other) {
		return false
	}
	for x := range set {
		if !other[x] {
			return false
		}
	}
	return true
}
func versionOf(s string) string {
	x := canonical(s)
	var v []string
	for _, w := range []string{"live", "concert", "cover", "伴奏", "翻唱", "现场", "remix", "mix", "伴奏版", "acoustic", "demo", "instrumental", "remaster", "rerecording", "karaoke", "version", "edit", "演唱会", "版", "重录", "不插电", "纯音乐"} {
		if strings.Contains(x, canonical(w)) {
			v = append(v, canonical(w))
		}
	}
	return strings.Join(v, "/")
}
func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func qqSongID(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		s = string(raw)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n <= 0 {
		return ""
	}
	return strconv.FormatInt(n, 10)
}

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("response exceeds size limit")
	}
	return b, nil
}
