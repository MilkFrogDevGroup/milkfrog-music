package bilibili

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Video struct {
	BVID, Title, Author, Pic string
	Duration                 string
	Page                     json.Number // Search can send the part count as a number or a string.
}
type Part struct {
	CID      int64
	Part     string
	Duration int
}

var tags = regexp.MustCompile(`<[^>]*>`)

func (a *Account) Search(ctx context.Context, keyword string) ([]Video, error) {
	var data struct{ Result []Video }
	err := a.request(ctx, "web-interface/wbi/search/type", url.Values{"search_type": {"video"}, "keyword": {keyword}, "page": {"1"}}, true, &data)
	for i, v := range data.Result {
		data.Result[i].Title = html.UnescapeString(tags.ReplaceAllString(v.Title, ""))
	}
	return data.Result, err
}
func (a *Account) Parts(ctx context.Context, bv string) ([]Part, error) {
	var data struct{ Pages []Part }
	err := a.request(ctx, "web-interface/view", url.Values{"bvid": {bv}}, false, &data)
	return data.Pages, err
}

type audio struct {
	Codecs, BaseURL string
	BackupURL       []string
	Bandwidth       int
}

func (a *Account) Audio(ctx context.Context, bv string, part Part, dir string, check func(string) error, progress func(string)) (string, int64, int, error) {
	var data struct {
		Preview    int `json:"is_preview"`
		IsPreview  int
		Timelength int64
		Dash       struct{ Audio []audio }
	}
	if progress != nil {
		progress("正在解析哔哩哔哩音轨…")
	}
	err := a.request(ctx, "player/wbi/playurl", url.Values{"bvid": {bv}, "cid": {strconv.FormatInt(part.CID, 10)}, "fnval": {"16"}, "fnver": {"0"}}, true, &data)
	if err != nil {
		return "", 0, 0, err
	}
	if data.Preview != 0 || data.IsPreview != 0 || part.Duration > 0 && data.Timelength > 0 && data.Timelength+3000 < int64(part.Duration)*1000 {
		return "", 0, 0, ErrUnavailable
	}
	slices.SortStableFunc(data.Dash.Audio, func(x, y audio) int { return y.Bandwidth - x.Bandwidth })
	if progress != nil {
		progress("正在缓冲哔哩哔哩音轨…")
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", 0, 0, err
		}
	}
	for _, track := range data.Dash.Audio {
		if track.Codecs != "mp4a.40.2" {
			continue
		}
		for _, link := range append([]string{track.BaseURL}, track.BackupURL...) {
			if ctx.Err() != nil {
				return "", 0, 0, ctx.Err()
			}
			file, size, err := transfer(ctx, link, dir)
			if err != nil {
				continue
			}
			if check != nil && check(file) != nil {
				os.Remove(file)
				break
			}
			return file, size, track.Bandwidth, nil
		}
	}
	return "", 0, 0, ErrUnavailable
}
func isCDN(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && u.Port() == "" && (strings.HasSuffix(u.Hostname(), ".bilivideo.com") || strings.HasSuffix(u.Hostname(), ".bilivideo.cn"))
}

var mediaClient = &http.Client{Timeout: 18 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) > 3 || !isCDN(req.URL) {
		return http.ErrUseLastResponse
	}
	return nil
}}

func transfer(ctx context.Context, link, dir string) (string, int64, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil || !isCDN(req.URL) {
		return "", 0, ErrUnavailable
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Referer", home)
	res, err := mediaClient.Do(req)
	if err != nil {
		return "", 0, ErrUnavailable
	}
	defer res.Body.Close()
	const maxSize = 128 << 20
	if res.StatusCode != 200 || res.ContentLength > maxSize {
		return "", 0, ErrUnavailable
	}
	f, err := os.CreateTemp(dir, "bili-*.m4a")
	if err != nil {
		return "", 0, err
	}
	n, err := io.Copy(f, io.LimitReader(res.Body, maxSize+1))
	var header [12]byte
	_, readErr := f.ReadAt(header[:], 0)
	closeErr := f.Close()
	if err != nil || readErr != nil || closeErr != nil || n > maxSize || n < 1024 || res.ContentLength >= 0 && n != res.ContentLength || string(header[4:8]) != "ftyp" || ctx.Err() != nil {
		os.Remove(f.Name())
		return "", 0, ErrUnavailable
	}
	return f.Name(), n, nil
}

type Folder struct {
	ID           int64
	Title, Cover string
	Count        int `json:"media_count"`
}
type Favorite struct {
	Type, Attr, Page, Duration int
	BVID, Title, Cover         string
	Upper                      struct{ Name string }
}

func (a *Account) Folders(ctx context.Context, collected bool, page int) ([]Folder, bool, error) {
	c := a.session()
	if c == nil {
		return nil, false, ErrLogin
	}
	endpoint := "v3/fav/folder/created/list-all"
	q := url.Values{"up_mid": {c.user.Ref.ID}, "type": {"2"}}
	if collected {
		endpoint = "v3/fav/folder/collected/list"
		q = url.Values{"up_mid": {c.user.Ref.ID}, "pn": {strconv.Itoa(page)}, "ps": {"20"}, "platform": {"web"}}
	}
	var data struct {
		List []Folder
		More bool `json:"has_more"`
	}
	err := a.request(ctx, endpoint, q, false, &data)
	return data.List, collected && data.More, err
}
func (a *Account) Favorites(ctx context.Context, id string, page int) ([]Favorite, bool, error) {
	var data struct {
		Medias []Favorite
		More   bool `json:"has_more"`
	}
	err := a.request(ctx, "v3/fav/resource/list", url.Values{"media_id": {id}, "pn": {strconv.Itoa(page)}, "ps": {"20"}, "order": {"mtime"}, "platform": {"web"}}, false, &data)
	return data.Medias, data.More, err
}
func (a *Account) FavoriteAudio(ctx context.Context, id, dir string, check func(string) error, progress func(string)) (string, int64, int, error) {
	bv, cid, _ := strings.Cut(id, ":")
	parts, err := a.Parts(ctx, bv)
	if err != nil {
		return "", 0, 0, err
	}
	for _, p := range parts {
		if cid == "" || strconv.FormatInt(p.CID, 10) == cid {
			return a.Audio(ctx, bv, p, dir, check, progress)
		}
	}
	return "", 0, 0, errors.New("收藏视频分 P 已失效")
}
