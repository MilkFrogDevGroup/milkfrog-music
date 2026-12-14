// Package subsonic implements tag-based Subsonic and OpenSubsonic libraries.
package subsonic

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	s "milkfrog-music/internal/source"
)

type Config struct {
	ID                        s.SourceID
	Name, Base, Username      string
	Key, AllowHTTP, Isolated  bool
	Rate                      int
	Server, Version, Protocol string
	Extensions                map[string]int
}

func NewID() s.SourceID {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return s.SourceID(fmt.Sprintf("subsonic:%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]))
}

func Normalize(raw string, allow bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "https" && u.Scheme != "http" {
		return "", errors.New("请填写有效的服务器地址，不要包含凭据或查询参数")
	}
	if u.Scheme == "http" && !allow {
		return "", errors.New("局域网 HTTP 未加密，请确认风险")
	}
	return strings.TrimSuffix(strings.TrimRight(u.String(), "/"), "/rest"), nil
}

var secrets = mygo.Secrets.Service("bond.naiwagroup.music")

func (c Config) SaveSecret(secret string) error { return secrets.Set(string(c.ID), []byte(secret)) }
func (c Config) Forget() error {
	e := secrets.Delete(string(c.ID))
	if errors.Is(e, mygo.ErrSecretNotFound) {
		return nil
	}
	return e
}

func (c Config) Secret() (string, error) { b, e := secrets.Get(string(c.ID)); return string(b), e }
func (c Config) Info() s.SourceInfo {
	f := s.CapSearchTracks | s.CapSearchAlbums | s.CapSearchArtists | s.CapSearchPlaylists | s.CapSearchSuggest | s.CapStreamURL | s.CapTrackDetail | s.CapArtist | s.CapArtistTracks | s.CapArtistAlbums | s.CapAlbum | s.CapPlaylist | s.CapPlaylistEdit | s.CapLikeTrack | s.CapRecommend | s.CapBrowse | s.CapPlaybackReport | s.CapLoginPassword | s.CapLyrics | s.CapFollowArtist
	methods := []s.AuthMethod{s.AuthPassword}
	if c.Extensions["apiKeyAuthentication"] > 0 {
		f |= s.CapLoginToken
		methods = append(methods, s.AuthToken)
	}
	if c.Extensions["songLyrics"] >= 2 {
		f |= s.CapWordLyrics | s.CapLyricsTranslation
	}
	return s.SourceInfo{ID: c.ID, DisplayName: c.Name, Capabilities: s.Capabilities{Features: f, AuthMethods: methods, MaxPageSize: 500}, Isolated: c.Isolated}
}

func (c Config) Open(ctx context.Context, _ s.SourceConfig) (s.MusicSource, error) {
	key, _ := c.Secret()
	return New(c, key), ctx.Err()
}

type Client struct {
	cfg      Config
	mu       sync.Mutex
	secret   string
	blocked  bool
	retry    time.Time
	http     *http.Client
	uploader *http.Client
	lifetime context.Context
	cancel   context.CancelFunc
	covers   chan struct{}
}

func New(c Config, secret string) *Client {
	life, cancel := context.WithCancel(context.Background())
	cl := &Client{cfg: c, secret: secret, lifetime: life, cancel: cancel, covers: make(chan struct{}, 4)}
	tr := &http.Transport{ResponseHeaderTimeout: 12 * time.Second, IdleConnTimeout: 60 * time.Second, TLSHandshakeTimeout: 8 * time.Second}
	if strings.HasPrefix(c.Base, "http://") {
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, e := net.SplitHostPort(addr)
			if e != nil {
				return nil, e
			}
			ips, e := net.DefaultResolver.LookupIPAddr(ctx, host)
			if e != nil {
				return nil, e
			}
			for _, ip := range ips {
				if ip.IP.IsPrivate() || ip.IP.IsLoopback() || ip.IP.IsLinkLocalUnicast() {
					return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				}
			}
			return nil, errors.New("HTTP 仅限局域网")
		}
	}
	cl.http = &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// Keep the preflight connection for the PUT. Import validation can outlast
	// the shorter catalog timeout; uploads have their own idle watchdog.
	ut := &http.Transport{DialContext: tr.DialContext, IdleConnTimeout: tr.IdleConnTimeout, TLSHandshakeTimeout: tr.TLSHandshakeTimeout, ForceAttemptHTTP2: true}
	cl.uploader = &http.Client{Transport: ut, CheckRedirect: cl.http.CheckRedirect}
	return cl
}

func (c *Client) Close() error {
	c.cancel()
	c.http.CloseIdleConnections()
	c.uploader.CloseIdleConnections()
	return nil
}
func (c *Client) ID() s.SourceID               { return c.cfg.ID }
func (c *Client) DisplayName() string          { return c.cfg.Name }
func (c *Client) Capabilities() s.Capabilities { return c.cfg.Info().Capabilities }
func (c *Client) ref(id string) s.Ref          { return s.Ref{Source: c.ID(), ID: id} }
func (c *Client) valid(r s.Ref) bool           { return r.Source == c.ID() && r.ID != "" }
func (c *Client) fail(op string, code s.ErrorCode, msg string) error {
	return &s.SourceError{Op: op, Source: c.ID(), Code: code, Err: errors.New(msg)}
}

func (c *Client) invalid() error {
	return c.fail("ref", s.CodeConfig, "曲库或资源标识不匹配")
}

func (c *Client) unsupported() error {
	return c.fail("unsupported", s.CodeUnsupported, "服务器未提供该功能")
}

type response struct {
	Status, Version, Type, ServerVersion string
	Error                                struct{ Code int }
	OpenSubsonicExtensions               []struct {
		Name     string
		Versions []int
	}
	TokenInfo                                                  struct{ Username string }
	SearchResult3, Starred2                                    group
	Song, Album, Playlist                                      item
	Artist                                                     artistInfo
	AlbumList2, RandomSongs, TopSongs, Playlists, SongsByGenre group
	Artists                                                    struct{ Index []group }
	Genres                                                     struct{ Genre []struct{ Value string } }
	Lyrics                                                     struct{ Value string }
	LyricsList                                                 struct{ StructuredLyrics []lyricSet }
}
type params = url.Values

func (c *Client) request(ctx context.Context, op string, q params, headers http.Header) (*http.Response, error) {
	if c.lifetime.Err() != nil {
		return nil, context.Canceled
	}
	if q == nil {
		q = params{}
	}
	q.Set("v", "1.13.0")
	q.Set("c", "MilkFrog")
	q.Set("f", "json")
	c.mu.Lock()
	secret, blocked, retry := c.secret, c.blocked, c.retry
	c.mu.Unlock()
	if op != "getOpenSubsonicExtensions" {
		if blocked || secret == "" {
			return nil, c.fail(op, s.CodeUnauthorized, "请重新认证私人音乐库")
		}
		if time.Now().Before(retry) {
			return nil, c.fail(op, s.CodeTemporary, "服务器暂时离线")
		}
		if c.cfg.Key {
			q.Set("apiKey", secret)
		} else {
			var salt [12]byte
			rand.Read(salt[:])
			ss := hex.EncodeToString(salt[:])
			q.Set("u", c.cfg.Username)
			q.Set("s", ss)
			q.Set("t", fmt.Sprintf("%x", md5.Sum([]byte(secret+ss))))
		}
	}
	endpoint := c.cfg.Base + "/rest/" + op + ".view"
	method := "GET"
	var body io.Reader
	if c.cfg.Extensions["formPost"] > 0 && headers == nil {
		method = "POST"
		body = strings.NewReader(q.Encode())
	} else {
		endpoint += "?" + q.Encode()
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, body)
	if e != nil || req.URL.Scheme == "http" && !c.cfg.AllowHTTP {
		return nil, c.invalid()
	}
	req.Header.Set("User-Agent", "MilkFrog/1.0")
	if method == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if r := headers.Get("Range"); r != "" {
		req.Header.Set("Range", r)
	}
	res, e := c.http.Do(req)
	if e != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		c.mu.Lock()
		c.retry = time.Now().Add(15 * time.Second)
		c.mu.Unlock()
		return nil, c.fail(op, s.CodeTemporary, "连接失败，请检查网络、服务器地址和证书")
	}
	if res.StatusCode == 200 || res.StatusCode == 206 {
		return res, nil
	}
	res.Body.Close()
	switch res.StatusCode {
	case 401:
		return nil, c.authError(op)
	case 403:
		return nil, c.fail(op, s.CodeForbidden, "服务器拒绝访问")
	case 404, 410, 501:
		return nil, c.unsupported()
	case 429:
		return nil, c.fail(op, s.CodeRateLimited, "服务器繁忙，请稍后再试")
	}
	return nil, c.fail(op, s.CodeTemporary, fmt.Sprintf("服务器返回 HTTP %d", res.StatusCode))
}

func (c *Client) authError(op string) error {
	if op != "getOpenSubsonicExtensions" {
		c.mu.Lock()
		c.blocked = true
		c.mu.Unlock()
	}
	return c.fail(op, s.CodeUnauthorized, "账号或密钥无效，请重新认证")
}

func (c *Client) decode(op string, r io.Reader) (response, error) {
	var v struct {
		Data response `json:"subsonic-response"`
	}
	if json.NewDecoder(io.LimitReader(r, 64<<20)).Decode(&v) != nil || v.Data.Status == "" {
		return response{}, c.fail(op, s.CodeDecode, "无法识别服务器响应")
	}
	d := v.Data
	if d.Status == "ok" {
		return d, nil
	}
	switch d.Error.Code {
	case 40, 41, 42, 43, 44:
		return d, c.authError(op)
	case 50:
		return d, c.fail(op, s.CodeForbidden, "没有操作权限或歌单只读")
	case 70:
		return d, c.fail(op, s.CodeNotFound, "资源不存在或不可见")
	case 20, 30:
		return d, c.unsupported()
	}
	return d, c.fail(op, s.CodeUnavailable, fmt.Sprintf("服务器错误 %d", d.Error.Code))
}

func (c *Client) call(ctx context.Context, op string, q params) (response, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	stop := context.AfterFunc(c.lifetime, cancel)
	defer stop()
	r, e := c.request(ctx, op, q, nil)
	if e != nil {
		return response{}, e
	}
	defer r.Body.Close()
	return c.decode(op, r.Body)
}

func Probe(ctx context.Context, cfg Config, secret string) (Config, error) {
	base, e := Normalize(cfg.Base, cfg.AllowHTTP)
	if e != nil {
		return cfg, e
	}
	cfg.Base = base
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Username = strings.TrimSpace(cfg.Username)
	if cfg.Name == "" || (!cfg.Key && cfg.Username == "") || secret == "" {
		return cfg, errors.New("请填写名称和认证信息")
	}
	if cfg.Key {
		cfg.Username = ""
	}
	cfg.Extensions = map[string]int{}
	c := New(cfg, secret)
	defer c.Close()
	d, _ := c.call(ctx, "getOpenSubsonicExtensions", nil)
	for _, x := range d.OpenSubsonicExtensions {
		for _, v := range x.Versions {
			cfg.Extensions[x.Name] = max(cfg.Extensions[x.Name], v)
		}
	}
	d, e = c.call(ctx, "ping", nil)
	if e != nil {
		return cfg, e
	}
	cfg.Server = d.Type
	if cfg.Server == "" {
		cfg.Server = "Subsonic"
	}
	cfg.Version = d.ServerVersion
	cfg.Protocol = d.Version
	if cfg.Key {
		if data, err := c.call(ctx, "tokenInfo", nil); err == nil && data.TokenInfo.Username != "" {
			cfg.Username = data.TokenInfo.Username
		}
	}
	return cfg, nil
}

func (c *Client) Auth() s.AuthService { return c }
func (c *Client) Status(ctx context.Context) (s.AuthStatus, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	method := s.AuthPassword
	if c.cfg.Key {
		method = s.AuthToken
	}
	return s.AuthStatus{Method: method, SignedIn: c.secret != "" && !c.blocked, NeedsRelogin: c.blocked, User: &s.User{Name: c.cfg.Username}}, ctx.Err()
}

func (c *Client) Login(ctx context.Context, cred s.Credential) (s.AuthStatus, error) {
	key := cred.Password
	if c.cfg.Key {
		key = cred.Token
	} else if cred.Username != c.cfg.Username {
		return s.AuthStatus{}, c.invalid()
	}
	cfg, e := Probe(ctx, c.cfg, key)
	if e != nil {
		return s.AuthStatus{}, e
	}
	if cfg.Username != c.cfg.Username {
		return s.AuthStatus{}, c.invalid()
	}
	if e = cfg.SaveSecret(key); e != nil {
		return s.AuthStatus{}, e
	}
	c.mu.Lock()
	c.secret = key
	c.blocked = false
	c.retry = time.Time{}
	c.mu.Unlock()
	return c.Status(ctx)
}

func (c *Client) Logout(context.Context) error {
	c.mu.Lock()
	c.secret = ""
	c.mu.Unlock()
	return c.cfg.Forget()
}

func (c *Client) Begin(context.Context, s.AuthMethod) (s.LoginChallenge, error) {
	return s.LoginChallenge{}, c.unsupported()
}

func (c *Client) Poll(context.Context, string) (s.LoginPoll, error) {
	return s.LoginPoll{}, c.unsupported()
}
