package unlock

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Kuwo answers searches with its songs, and where each streams, once asked
// in the query its mobile client sends: encrypted with a DES of its own,
// and with user=0, without which it answers another song.
var (
	kuwoSearchBase = "http://search.kuwo.cn/r.s?&correct=1&vipver=1&stype=comprehensive&encoding=utf8&rformat=json&mobi=1&show_copyright_off=1&searchapi=6&all="
	kuwoMobiBase   = "http://mobi.kuwo.cn/mobi.s?f=kuwo&q="
	kuwoUA         = "okhttp/3.10.0"
)

const kuwoSource = "kuwo"

var unlockClient = &http.Client{Timeout: 20 * time.Second}

type kuwo struct{}

func (kuwo) name() string { return kuwoSource }

func (k kuwo) search(ctx context.Context, q Query) ([]candidate, error) {
	keywords := []string{q.keyword()}
	// A duet's title may be listed under one of its artists only.
	if len(q.Artists) > 1 {
		keywords = append(keywords, strings.TrimSpace(q.Name+" "+q.Artists[0]))
	}
	var found []candidate
	var failure error
	seen := make(map[string]bool)
	for _, keyword := range keywords {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		list, err := k.searchOne(ctx, keyword)
		if err != nil {
			failure = err
			continue
		}
		for _, c := range list {
			if seen[c.id] {
				continue
			}
			seen[c.id] = true
			if score, ok := scoreCandidate(q, c); ok {
				c.score = score
				found = append(found, c)
			}
		}
		if len(found) > 0 {
			break
		}
	}
	if len(found) == 0 && failure != nil {
		return nil, failure
	}
	return found, nil
}

func (k kuwo) searchOne(ctx context.Context, keyword string) ([]candidate, error) {
	body, err := get(ctx, kuwoSearchBase+url.QueryEscape(keyword))
	if err != nil {
		return nil, err
	}
	var res struct {
		Content []struct {
			MusicPage struct {
				AbsList []struct {
					Name     string `json:"SONGNAME"`
					Artist   string `json:"ARTIST"`
					Duration string `json:"DURATION"`
					MusicRID string `json:"MUSICRID"`
				} `json:"abslist"`
			} `json:"musicpage"`
		} `json:"content"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, err
	}
	var out []candidate
	for _, part := range res.Content {
		for _, s := range part.MusicPage.AbsList {
			id, ok := strings.CutPrefix(s.MusicRID, "MUSIC_")
			if !ok || id == "" {
				continue
			}
			seconds, _ := strconv.Atoi(s.Duration)
			out = append(out, candidate{
				id:       id,
				name:     html.UnescapeString(s.Name),
				artist:   html.UnescapeString(s.Artist),
				duration: time.Duration(seconds) * time.Second,
			})
		}
	}
	return out, nil
}

func (k kuwo) stream(ctx context.Context, c candidate, lossless bool) (*Stream, error) {
	format := "mp3"
	if lossless {
		format = "flac|mp3"
	}
	query := "user=0&corp=kuwo&source=kwplayer_ar_5.1.0.0_B_jiakong_vh.apk&p2p=1&type=convert_url2&sig=0&format=" +
		format + "&rid=" + c.id
	encrypted := base64.StdEncoding.EncodeToString(kuwoEncrypt([]byte(query)))
	body, err := get(ctx, kuwoMobiBase+url.QueryEscape(encrypted))
	if err != nil {
		return nil, err
	}
	fields := make(map[string]string, 8)
	for _, line := range strings.Split(string(body), "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			fields[key] = value
		}
	}
	address := strings.TrimSpace(fields["url"])
	if address == "" {
		return nil, ErrNotFound
	}
	st := &Stream{
		URL:     strings.Replace(address, "http://", "https://", 1),
		Type:    "mp3",
		Level:   "exhigh",
		Bitrate: 320000,
	}
	if strings.EqualFold(fields["format"], "flac") {
		st.Type, st.Level = "flac", "lossless"
	}
	if br, err := strconv.Atoi(fields["bitrate"]); err == nil && br > 0 {
		st.Bitrate = br * 1000
		if st.Type == "mp3" {
			switch {
			case br >= 300:
				st.Level = "exhigh"
			case br >= 180:
				st.Level = "higher"
			default:
				st.Level = "standard"
			}
		}
	}
	if err := checkStream(ctx, st, c.duration); err != nil {
		return nil, err
	}
	return st, nil
}

// checkStream makes sure the song at st's URL is whole: Kuwo serves the
// first seconds of songs it has no rights to, and a page where a song
// should be.
func checkStream(ctx context.Context, st *Stream, want time.Duration) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, st.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", "bytes=0-15")
	req.Header.Set("User-Agent", kuwoUA)
	res, err := unlockClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("unlock: %s", res.Status)
	}
	contentType := strings.ToLower(res.Header.Get("Content-Type"))
	if !strings.Contains(contentType, "audio") && !strings.Contains(contentType, "octet-stream") {
		return errors.New("unlock: not audio")
	}
	head := make([]byte, 16)
	n, _ := io.ReadFull(res.Body, head)
	head = head[:n]
	switch st.Type {
	case "flac":
		if !bytes.HasPrefix(head, []byte("fLaC")) {
			return errors.New("unlock: not flac")
		}
	case "mp3":
		if !isMP3(head) {
			return errors.New("unlock: not mp3")
		}
	}
	st.Size = streamSize(res.Header)
	// A preview of a 320k song lasts a few seconds, so it is far smaller
	// than the bitrate says for the song's length.
	if st.Type == "mp3" && st.Size > 0 && want > 0 && st.Bitrate > 0 {
		actual := float64(st.Size) * 8 / want.Seconds()
		if actual < 0.6*float64(st.Bitrate) {
			return errors.New("unlock: preview")
		}
	}
	return nil
}

// isMP3 says whether head starts an MP3 frame, with or without its ID3 tag.
func isMP3(head []byte) bool {
	if bytes.HasPrefix(head, []byte("ID3")) {
		return true
	}
	return len(head) >= 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0
}

// streamSize is how many bytes a stream is, as its headers say.
func streamSize(h http.Header) int64 {
	if contentRange := h.Get("Content-Range"); contentRange != "" {
		if _, total, ok := strings.Cut(contentRange, "/"); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(total), 10, 64); err == nil {
				return n
			}
		}
	}
	if n, err := strconv.ParseInt(h.Get("Content-Length"), 10, 64); err == nil {
		return n
	}
	return 0
}

func get(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", kuwoUA)
	res, err := unlockClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unlock: %s", res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}
