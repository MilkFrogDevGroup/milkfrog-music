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
	"sync"
	"time"
)

type Video struct {
	BVID     string `json:"bvid"`
	AID      int64  `json:"aid"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Pic      string `json:"pic"`
	Duration string
	Page     json.Number // Search can send the part count as a number or a string.
}
type Part struct {
	CID      int64 `json:"cid"`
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
func (a *Account) Video(ctx context.Context, bv string) (Video, error) {
	var data struct {
		BVID  string `json:"bvid"`
		AID   int64  `json:"aid"`
		Title string `json:"title"`
		Owner struct {
			Name string `json:"name"`
		} `json:"owner"`
		Pic      string `json:"pic"`
		Duration int    `json:"duration"`
		Pages    []Part `json:"pages"`
	}
	err := a.request(ctx, "web-interface/view", url.Values{"bvid": {bv}}, false, &data)
	return Video{BVID: data.BVID, AID: data.AID, Title: html.UnescapeString(tags.ReplaceAllString(data.Title, "")), Author: data.Owner.Name, Pic: data.Pic, Duration: strconv.Itoa(data.Duration)}, err
}
func (a *Account) Parts(ctx context.Context, bv string) ([]Part, error) {
	var data struct {
		Pages []Part `json:"pages"`
	}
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

// FolderTypeSeason marks a UGC season (合集) a listener collected. Unlike a
// favourite folder it has no media id to page through; its videos are listed
// from the creator's season instead.
const FolderTypeSeason = 21

type Folder struct {
	ID       int64  `json:"id"`
	FID      int64  `json:"fid"`
	Mid      int64  `json:"mid"`
	Type     int    `json:"type"`
	State    int    `json:"state"`
	Attr     int    `json:"attr"`
	Title    string `json:"title"`
	Cover    string `json:"cover"`
	Count    int    `json:"media_count"`
	FavState int    `json:"fav_state"`
	Upper    struct {
		Mid  int64  `json:"mid"`
		Name string `json:"name"`
	} `json:"upper"`
}

func (f Folder) Season() bool { return f.Type == FolderTypeSeason }

type Favorite struct {
	Type     int    `json:"type"`
	Attr     int    `json:"attr"`
	Page     int    `json:"page"`
	Duration int    `json:"duration"`
	BVID     string `json:"bvid"`
	Title    string `json:"title"`
	Cover    string `json:"cover"`
	Upper    struct {
		Name string `json:"name"`
	} `json:"upper"`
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
		List    []Folder `json:"list"`
		Info    []Folder `json:"info"`
		HasMore bool     `json:"has_more"`
	}
	err := a.request(ctx, endpoint, q, false, &data)
	list := data.List
	if len(list) == 0 {
		list = data.Info
	}
	if collected {
		// Collected lists include withdrawn folders and seasons; they have
		// nothing left to play.
		list = slices.DeleteFunc(list, func(f Folder) bool { return f.State != 0 || f.Attr&1 != 0 })
	}
	return list, collected && data.HasMore, err
}

// SeasonArchives pages through the videos of a creator's UGC season, which
// is how a collected 合集 is read: fav/resource/list rejects a season id.
func (a *Account) SeasonArchives(ctx context.Context, mid, season int64, page int) ([]Favorite, bool, error) {
	if page < 1 {
		page = 1
	}
	const size = 20
	var data struct {
		Archives []struct {
			BVID     string `json:"bvid"`
			Title    string `json:"title"`
			Pic      string `json:"pic"`
			Duration int    `json:"duration"`
		} `json:"archives"`
		Page struct {
			Total int `json:"total"`
		} `json:"page"`
	}
	err := a.request(ctx, "polymer/web-space/seasons_archives_list", url.Values{
		"mid":          {strconv.FormatInt(mid, 10)},
		"season_id":    {strconv.FormatInt(season, 10)},
		"sort_reverse": {"false"},
		"page_num":     {strconv.Itoa(page)},
		"page_size":    {strconv.Itoa(size)},
	}, false, &data)
	if err != nil {
		return nil, false, err
	}
	out := make([]Favorite, 0, len(data.Archives))
	for _, v := range data.Archives {
		title := strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(v.Title, "")))
		if v.BVID == "" || title == "" {
			continue
		}
		out = append(out, Favorite{Type: 2, BVID: v.BVID, Title: title, Cover: v.Pic, Duration: v.Duration, Page: 1})
	}
	return out, page*size < data.Page.Total, nil
}
func (a *Account) FoldersContaining(ctx context.Context, aid int64) ([]Folder, error) {
	c := a.session()
	if c == nil {
		return nil, ErrLogin
	}
	var data struct {
		List []Folder `json:"list"`
	}
	err := a.request(ctx, "v3/fav/folder/created/list-all", url.Values{"up_mid": {c.user.Ref.ID}, "type": {"2"}, "rid": {strconv.FormatInt(aid, 10)}}, false, &data)
	return data.List, err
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

var favoriteFolderMu sync.Mutex

// LikeVideo maps the app's song-like action to a dedicated Bilibili folder.
// It preserves the listener's other favorites and only creates the named folder when absent.
func (a *Account) LikeVideo(ctx context.Context, bv string, liked bool) error {
	favoriteFolderMu.Lock()
	defer favoriteFolderMu.Unlock()
	c := a.session()
	if c == nil {
		return ErrLogin
	}
	video, err := a.Video(ctx, bv)
	if err != nil {
		return err
	}
	if video.AID <= 0 {
		return ErrUnavailable
	}
	folders, _, err := a.Folders(ctx, false, 1)
	if err != nil {
		return err
	}
	var folder int64
	for _, f := range folders {
		if f.Title == "我喜欢的音乐" {
			folder = f.ID
			break
		}
	}
	if folder == 0 && !liked {
		return nil
	}
	csrf := csrfToken(c)
	if csrf == "" {
		return errors.New("哔哩哔哩登录凭据缺少 CSRF，无法修改收藏")
	}
	if folder == 0 {
		var created struct {
			ID int64 `json:"id"`
		}
		form := url.Values{"title": {"我喜欢的音乐"}, "intro": {"由奶蛙音乐收藏的歌曲"}, "privacy": {"0"}, "csrf": {csrf}}
		if err := c.post(ctx, api+"v3/fav/folder/add", form, &created); err != nil {
			return err
		}
		folder = created.ID
		if folder <= 0 {
			return errors.New("哔哩哔哩未返回新收藏夹编号")
		}
	}
	if liked {
		return c.post(ctx, api+"v3/fav/resource/deal", url.Values{"rid": {strconv.FormatInt(video.AID, 10)}, "type": {"2"}, "add_media_ids": {strconv.FormatInt(folder, 10)}, "csrf": {csrf}}, nil)
	}
	return c.post(ctx, api+"v3/fav/resource/batch-del", url.Values{"resources": {strconv.FormatInt(video.AID, 10) + ":2"}, "media_id": {strconv.FormatInt(folder, 10)}, "platform": {"web"}, "csrf": {csrf}}, nil)
}

func csrfToken(c *client) string {
	u, _ := url.Parse(home)
	for _, cookie := range c.http.Jar.Cookies(u) {
		if cookie.Name == "bili_jct" {
			return cookie.Value
		}
	}
	return ""
}
func (a *Account) IsVideoLiked(ctx context.Context, bv string) (bool, error) {
	video, err := a.Video(ctx, bv)
	if err != nil {
		return false, err
	}
	folders, err := a.FoldersContaining(ctx, video.AID)
	if err != nil {
		return false, err
	}
	for _, f := range folders {
		if f.Title == "我喜欢的音乐" && f.FavState == 1 {
			return true, nil
		}
	}
	return false, nil
}
