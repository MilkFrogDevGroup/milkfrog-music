package lyricsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Suggestions are only locators: they lack duration and may omit version tags.
// Verify the actual recordings through the detail service before matching.
func qqSuggestedSongs(ctx context.Context, c *http.Client, m Metadata, album bool) ([]qqSong, error) {
	key := m.Title
	if album {
		key = m.Album
		if canonical(key) == "" {
			return nil, nil
		}
	} else if base, _, ok := strings.Cut(norm.NFKC.String(key), " ("); ok && canonical(base) != "" {
		key = base // Search more broadly, but still compare against the original title.
	}
	query := strings.TrimSpace(key + " " + strings.Join(m.Artists, " "))
	body, err := qqFetch(ctx, c, http.MethodGet, "https://c.y.qq.com/splcloud/fcgi-bin/smartbox_new.fcg?format=json&key="+url.QueryEscape(query), "", "Mozilla/5.0", 1<<20)
	if err != nil {
		return nil, err
	}
	type item struct{ Mid, Name string }
	var doc struct {
		Code *int
		Data struct{ Song, Album struct{ Itemlist []item } }
	}
	if json.Unmarshal(body, &doc) != nil || doc.Code == nil || *doc.Code != 0 {
		return nil, fmt.Errorf("%w: invalid suggestions", errQQTransient)
	}
	items := doc.Data.Song.Itemlist
	if album {
		items = doc.Data.Album.Itemlist
	}
	payload := map[string]any{"comm": map[string]any{"ct": 24, "cv": 0, "format": "json"}}
	var mids []string
	for _, it := range items {
		if it.Mid == "" || len(it.Mid) > 64 || album && canonical(it.Name) != canonical(key) {
			continue
		}
		req := fmt.Sprintf("req_%d", len(mids))
		mids = append(mids, it.Mid)
		if album {
			payload[req] = map[string]any{"module": "music.musichallAlbum.AlbumSongList", "method": "GetAlbumSongList", "param": map[string]any{"albumMid": it.Mid, "begin": 0, "num": 60}}
			break
		}
		payload[req] = map[string]any{"module": "music.pf_song_detail_svr", "method": "get_song_detail_yqq", "param": map[string]string{"song_mid": it.Mid}}
		if len(mids) == 3 {
			break
		}
	}
	if len(mids) == 0 {
		return nil, nil
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	b, err := qqPost(ctx, c, "https://u.y.qq.com/cgi-bin/musicu.fcg", string(data), "Mozilla/5.0", 2<<20)
	if err != nil {
		return nil, err
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(b, &root) != nil {
		return nil, fmt.Errorf("%w: invalid detail response", errQQTransient)
	}
	if err := qqSearchCode(root); err != nil {
		return nil, err
	}
	var songs []qqSong
	var detailErr error
	for i, mid := range mids {
		var result struct {
			Code *int
			Data struct {
				Track    qqSong `json:"track_info"`
				SongList []struct{ SongInfo qqSong }
			}
		}
		if json.Unmarshal(root[fmt.Sprintf("req_%d", i)], &result) != nil || result.Code == nil || *result.Code != 0 {
			detailErr = fmt.Errorf("%w: missing song details", errQQTransient)
			continue
		}
		if album {
			for _, row := range result.Data.SongList {
				if canonical(row.SongInfo.Album.Name) == canonical(m.Album) {
					songs = append(songs, row.SongInfo)
				}
			}
		} else if result.Data.Track.Mid == mid {
			songs = append(songs, result.Data.Track)
		}
	}
	return songs, detailErr
}

// QQ may append a translation before the version, e.g. ヒッチコック
// (Hitchcock) (Re-Recording). Never match on Name alone: even the acoustic
// recording can share it. Only remove one translated gloss on the same album.
func qqTitleMatches(s qqSong, m Metadata, sameAlbum bool) bool {
	title := s.Title
	if title == "" {
		title = s.Name
	}
	if canonical(title) == canonical(m.Title) {
		return true
	}
	if !sameAlbum || canonical(m.Album) == "" || canonical(s.Name) == "" {
		return false
	}
	base, rest, ok := strings.Cut(norm.NFKC.String(title), " (")
	if !ok || canonical(base) != canonical(s.Name) {
		return false
	}
	gloss, suffix, ok := strings.Cut(rest, ")")
	if !ok || canonical(gloss) == "" || versionOf(gloss) != "" || strings.Contains(gloss, "(") {
		return false
	}
	if strings.TrimSpace(suffix) == "" && (s.Version == nil || *s.Version != 0) {
		return false
	}
	if canonical(base+suffix) != canonical(m.Title) {
		return false
	}
	// A Japanese title can consist entirely of kanji (朝凪), and its Chinese
	// translation entirely of Han characters. Require Japanese artist metadata.
	script := qqTitleScript(base)
	return script != qqTitleScript(gloss) || script == "han" && qqTitleScript(strings.Join(m.Artists, " ")) == "kana"
}

func qqTitleScript(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) }) >= 0 {
		return "kana"
	}
	if strings.IndexFunc(s, func(r rune) bool { return unicode.In(r, unicode.Han) }) >= 0 {
		return "han"
	}
	return "other"
}

// Classify without logging HTTP errors, which can contain user queries or URLs.
func qqSearchFailure(err error) string {
	switch {
	case err == nil:
		return "no-reliable-match"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, errQQTransient):
		return "temporary-response"
	default:
		return "request-failed"
	}
}
