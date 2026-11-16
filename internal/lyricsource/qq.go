package lyricsource

import (
	"context"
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

	"netease-music-mygo/internal/lyrics"
)

// QQMusic uses the public QQ Music web search and lyric-download protocols.
type QQProvider struct{ Client *http.Client }

func (QQProvider) Name() string { return QQMusic }

var qqHTTP = &http.Client{Timeout: budget}

type qqSong struct {
	ID       json.RawMessage `json:"id"`
	Name     string          `json:"name"`
	Title    string          `json:"title"`
	Mid      string          `json:"mid"`
	Interval int             `json:"interval"`
	Album    struct {
		Name string `json:"name"`
	} `json:"album"`
	Singer []struct {
		Name string `json:"name"`
	} `json:"singer"`
}

const (
	qqAttemptBudget = 3 * time.Second
	qqRetries       = 3
	qqTotalBudget   = (qqRetries + 1) * qqAttemptBudget
)

var errQQTransient = errors.New("temporary qq response")

// Each source attempt includes search, matching, original lyrics and translation.
// A timed-out attempt cannot consume the budget reserved for the next attempt.
func (q QQProvider) Lookup(ctx context.Context, m Metadata) (Result, error) {
	var last error
	var partial Result
	for attempt := 0; attempt <= qqRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return partial, err
			}
			return Result{}, err
		}
		round, cancel := context.WithTimeout(ctx, qqAttemptBudget)
		got, err := q.lookup(round, m)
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
		logf("retry source=qqmusic attempt=%d reason=timeout-or-transient", attempt+1)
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

func (q QQProvider) lookup(ctx context.Context, m Metadata) (Result, error) {
	if canonical(m.Title) == "" || !sameArtists(m.Artists, m.Artists) || m.Duration <= 0 || m.Duration > 24*time.Hour {
		logf("match rejected source=qqmusic reason=missing-metadata")
		return Result{}, errors.New("insufficient metadata for qq matching")
	}
	c := q.Client
	if c == nil {
		c = qqHTTP
	}
	var cs []qqCandidate
	var searchErr error
	for _, mobile := range []bool{true, false} {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		songs, err := qqSearch(ctx, c, m, mobile)
		searchErr = err
		if err == nil {
			cs = matchQQCandidates(songs, m)
		}
		if len(cs) > 0 {
			break
		}
		logf("search fallback source=qqmusic mobile=%v reason=no-reliable-match-or-request-failed", mobile)
	}
	if len(cs) == 0 {
		if searchErr != nil {
			return Result{}, searchErr
		}
		return Result{}, errors.New("qq matching rejected all candidates")
	}
	var lyricErr error
	for _, cnd := range cs[:min(3, len(cs))] {
		id := qqSongID(cnd.s.ID)
		if id == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		raw, trans, e := qqLyrics(ctx, c, id)
		// A usable LRC fallback must not hide a temporary QRC failure from
		// the source-level retry loop. Keep it as a fallback while retrying.
		var retryErr error
		if qqRetryable(e) {
			retryErr = e
		}
		usedLRC := false
		var lines []lyrics.Line
		if e == nil {
			lines = parseQRC(raw)
			if len(lines) == 0 {
				lines = lyrics.Build(raw, "", "")
			}
		}
		if !usableLines(lines) {
			if err := ctx.Err(); err != nil {
				return Result{}, err
			}
			usedLRC = true
			raw, trans, e = qqLRC(ctx, c, cnd.s)
			if e != nil {
				lyricErr = e
				continue
			}
			lines = lyrics.Build(raw, "", "")
		}
		if !usableLines(lines) {
			continue
		}
		attachQQTranslations(lines, qqLyricLines(trans))
		// QQ's download and ordinary lyric endpoints can expose different
		// translation availability. Keep QRC timing while supplementing from the
		// same candidate only; failure must not discard a valid original.
		if !usedLRC && !hasTranslation(lines) && ctx.Err() == nil {
			_, extra, err := qqLRC(ctx, c, cnd.s)
			if err == nil {
				attachQQTranslations(lines, qqLyricLines(extra))
			} else if qqRetryable(err) {
				retryErr = err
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

func matchQQCandidates(songs []qqSong, m Metadata) []qqCandidate {
	var cs []qqCandidate
	for i, s := range songs {
		names := []string{}
		for _, a := range s.Singer {
			names = append(names, a.Name)
		}
		title := s.Name
		if title == "" {
			title = s.Title
		}
		if qqSongID(s.ID) == "" || s.Interval <= 0 || s.Interval > 86400 {
			logf("match rejected source=qqmusic candidate=%d reason=duration", i)
			continue
		}
		dur := time.Duration(s.Interval) * time.Second
		if canonical(title) != canonical(m.Title) || !sameArtists(names, m.Artists) || dur <= 0 || absDuration(dur-m.Duration) > 2*time.Second || versionOf(title) != versionOf(m.Title) {
			logf("match rejected source=qqmusic candidate=%d reason=identity-or-version-or-duration", i)
			continue
		}
		cs = append(cs, qqCandidate{s, i, canonical(s.Album.Name) == canonical(m.Album), absDuration(dur - m.Duration)})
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

// Translation LRC truncates QQ's millisecond QRC timestamps to centiseconds.
// Attach only unambiguous same-source lines; never change the original timeline.
func attachQQTranslations(lines, translations []lyrics.Line) {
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
			lines[i].Translation = translations[indexes[0]].Text
			used[indexes[0]], matched[i] = true, true
		}
	}
	for i := range lines {
		at := lines[i].At.Truncate(precision)
		indexes := buckets[at]
		if !matched[i] && counts[at] == 1 && len(indexes) == 1 && !used[indexes[0]] && translations[indexes[0]].At == at {
			lines[i].Translation = translations[indexes[0]].Text
			used[indexes[0]] = true
		}
	}
}

func qqSearch(ctx context.Context, c *http.Client, m Metadata, mobile bool) ([]qqSong, error) {
	query := strings.TrimSpace(m.Title + " " + strings.Join(m.Artists, " "))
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
		return nil, errors.New("invalid qq search json")
	}
	if err := qqSearchCode(root); err != nil {
		return nil, err
	}
	var reqObj map[string]json.RawMessage
	if json.Unmarshal(root[reqKey], &reqObj) != nil || reqObj == nil {
		return nil, errors.New("missing qq search result")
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
	if mobile {
		_ = json.Unmarshal(bodyObj["item_song"], &songs)
	}
	if len(songs) == 0 {
		_ = json.Unmarshal(songObj["list"], &songs)
	}
	clean := strings.NewReplacer("<em>", "", "</em>", "")
	for i := range songs {
		songs[i].Name = clean.Replace(songs[i].Name)
		songs[i].Title = clean.Replace(songs[i].Title)
		songs[i].Album.Name = clean.Replace(songs[i].Album.Name)
		for j := range songs[i].Singer {
			songs[i].Singer[j].Name = clean.Replace(songs[i].Singer[j].Name)
		}
	}
	return songs, nil
}
func qqSearchCode(obj map[string]json.RawMessage) error {
	if raw, ok := obj["code"]; ok {
		var code int
		if json.Unmarshal(raw, &code) != nil {
			return errors.New("invalid qq search status")
		}
		if code != 0 {
			return fmt.Errorf("qq search business code=%d", code)
		}
	}
	return nil
}

func qqLyrics(ctx context.Context, c *http.Client, id string) (string, string, error) {
	form := url.Values{"version": {"15"}, "miniversion": {"82"}, "lrctype": {"4"}, "musicid": {id}}
	b, err := qqRequest(ctx, c, "POST", "https://c.y.qq.com/qqmusic/fcgi-bin/lyric_download.fcg", form)
	if err != nil {
		return "", "", err
	}
	return decodeQQXML(ctx, b)
}

func qqLRC(ctx context.Context, c *http.Client, s qqSong) (string, string, error) {
	form := url.Values{"format": {"json"}, "nobase64": {"0"}, "g_tk": {"5381"}, "loginUin": {"0"}, "inCharset": {"utf8"}, "outCharset": {"utf8"}, "platform": {"yqq"}}
	if s.Mid != "" {
		form.Set("songmid", s.Mid)
	} else {
		form.Set("songid", qqSongID(s.ID))
	}
	b, err := qqRequest(ctx, c, "POST", "https://c.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg", form)
	if err != nil {
		return "", "", err
	}
	var doc struct {
		Code  int    `json:"code"`
		Lyric string `json:"lyric"`
		Trans string `json:"trans"`
	}
	if err = json.Unmarshal(b, &doc); err != nil || doc.Code != 0 {
		return "", "", errors.New("invalid qq lrc response")
	}
	text, err := base64.StdEncoding.DecodeString(doc.Lyric)
	if err != nil {
		return "", "", errors.New("invalid qq lrc encoding")
	}
	trans, _ := base64.StdEncoding.DecodeString(doc.Trans)
	return string(text), string(trans), nil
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
	ctx, cancel := context.WithTimeout(ctx, qqRequestBudget)
	defer cancel()
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
	for _, w := range []string{"live", "concert", "cover", "伴奏", "翻唱", "现场", "remix", "mix", "伴奏版", "acoustic", "demo"} {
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
