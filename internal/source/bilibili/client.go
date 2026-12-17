// Package bilibili provides authenticated video search and read-only audio playback.
package bilibili

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"milkfrog-music/internal/source"
	"rsc.io/qr"
)

const (
	home       = "https://www.bilibili.com/"
	api        = "https://api.bilibili.com/x/"
	passport   = "https://passport.bilibili.com/x/passport-login/web/qrcode/"
	agent      = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36"
	sessionKey = "bilibili-session"
)

var (
	secrets        = mygo.Secrets.Service("bond.naiwagroup.music")
	ErrLogin       = errors.New("哔哩哔哩登录已失效，请重新登录")
	ErrVerify      = errors.New("哔哩哔哩需要安全验证")
	ErrUnavailable = errors.New("哔哩哔哩音轨不可用")
	Default        = &Account{}
)

// Only the fixed API hosts use the jar. Media URLs are short-lived and are
// fetched by a separate client, never with the listener's cookies.
type client struct {
	http *http.Client
	key  string
	user source.User
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
func newClient() *client {
	jar, _ := cookiejar.New(nil)
	return &client{http: &http.Client{Jar: jar, Timeout: 9 * time.Second, CheckRedirect: noRedirect}}
}
func (c *client) get(ctx context.Context, endpoint string, q url.Values, signed bool, out any) error {
	if signed {
		if len(c.key) != 32 {
			return ErrLogin
		}
		q.Set("wts", strconv.FormatInt(time.Now().Unix(), 10))
		for k := range q {
			q.Set(k, strings.Map(func(r rune) rune {
				if strings.ContainsRune("!'()*", r) {
					return -1
				}
				return r
			}, q.Get(k)))
		}
	}
	args := strings.ReplaceAll(q.Encode(), "+", "%20")
	if signed {
		args += fmt.Sprintf("&w_rid=%x", md5.Sum([]byte(args+c.key)))
	}
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint+"?"+args, nil)
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Referer", home)
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("哔哩哔哩连接失败")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("哔哩哔哩 HTTP %d", res.StatusCode)
	}
	if out == nil {
		return nil
	}
	var data struct {
		Code *int
		Data json.RawMessage
	}
	if json.NewDecoder(io.LimitReader(res.Body, 5<<20)).Decode(&data) != nil || data.Code == nil {
		return ErrUnavailable
	}
	switch *data.Code {
	case -101:
		return ErrLogin
	case -352, -412:
		return ErrVerify
	case 0:
	default:
		return fmt.Errorf("哔哩哔哩接口错误 %d", *data.Code)
	}
	var control struct {
		Voucher string `json:"v_voucher"`
	}
	_ = json.Unmarshal(data.Data, &control)
	if control.Voucher != "" {
		return ErrVerify
	}
	if string(data.Data) == "null" || json.Unmarshal(data.Data, out) != nil {
		return ErrUnavailable
	}
	return nil
}
func (c *client) post(ctx context.Context, endpoint string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Referer", home)
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("哔哩哔哩连接失败")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("哔哩哔哩 HTTP %d", res.StatusCode)
	}
	var data struct {
		Code    *int
		Message string
		Data    json.RawMessage
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&data) != nil || data.Code == nil {
		return ErrUnavailable
	}
	if *data.Code != 0 {
		return fmt.Errorf("哔哩哔哩收藏失败 (%d): %s", *data.Code, data.Message)
	}
	if out != nil && json.Unmarshal(data.Data, out) != nil {
		return ErrUnavailable
	}
	return nil
}

func (c *client) verify(ctx context.Context) error {
	var nav struct {
		IsLogin     bool
		Mid         int64
		Uname, Face string
		WBI         struct {
			Img string `json:"img_url"`
			Sub string `json:"sub_url"`
		} `json:"wbi_img"`
	}
	if err := c.get(ctx, api+"web-interface/nav", nil, false, &nav); err != nil {
		return err
	}
	if !nav.IsLogin || nav.Mid <= 0 {
		return ErrLogin
	}
	stem := func(s string) string { x, _, _ := strings.Cut(path.Base(s), "."); return x }
	raw := stem(nav.WBI.Img) + stem(nav.WBI.Sub)
	if len(raw) != 64 {
		return ErrUnavailable
	}
	var key strings.Builder
	for _, i := range []int{46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13} {
		key.WriteByte(raw[i])
	}
	c.key = key.String()
	c.user = source.User{Ref: source.Ref{Source: source.SourceBilibili, ID: strconv.FormatInt(nav.Mid, 10)}, Name: nav.Uname, AvatarURL: nav.Face}
	return nil
}

type Account struct {
	mu         sync.Mutex
	generation int
	qr         *client
	challenge  string
	current    *client
	expired    bool
}

func (a *Account) HasSession() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.current != nil }
func (a *Account) Expired() bool    { a.mu.Lock(); defer a.mu.Unlock(); return a.expired }
func (a *Account) session() *client { a.mu.Lock(); defer a.mu.Unlock(); return a.current }
func (a *Account) request(ctx context.Context, endpoint string, q url.Values, signed bool, out any) error {
	c := a.session()
	if c == nil {
		return ErrLogin
	}
	err := c.get(ctx, api+endpoint, q, signed, out)
	if errors.Is(err, ErrLogin) {
		a.mu.Lock()
		if a.current == c {
			a.expired = true
			a.current = nil
		}
		a.mu.Unlock()
	}
	return err
}
func (a *Account) Begin(ctx context.Context, method source.AuthMethod) (source.LoginChallenge, error) {
	var ch source.LoginChallenge
	if method != source.AuthQRCode {
		return ch, errors.New("仅支持扫码登录")
	}
	a.mu.Lock()
	a.generation++
	gen := a.generation
	a.qr = nil
	a.mu.Unlock()
	c := newClient()
	_ = c.get(ctx, home, nil, false, nil)
	var data struct {
		URL string
		Key string `json:"qrcode_key"`
	}
	if err := c.get(ctx, passport+"generate", nil, false, &data); err != nil {
		return ch, err
	}
	u, err := url.Parse(data.URL)
	if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), ".bilibili.com") || data.Key == "" {
		return ch, errors.New("哔哩哔哩二维码无效")
	}
	code, err := qr.Encode(data.URL, qr.M)
	if err != nil {
		return ch, errors.New("生成二维码失败")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil || gen != a.generation {
		return ch, context.Canceled
	}
	a.qr = c
	a.challenge = data.Key
	context.AfterFunc(ctx, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.qr == c {
			a.qr = nil
			a.challenge = ""
		}
	})
	return source.LoginChallenge{ID: data.Key, Method: method, Payload: base64.StdEncoding.EncodeToString(code.PNG()), ExpiresAt: time.Now().Add(3 * time.Minute)}, nil
}
func (a *Account) Poll(ctx context.Context, id string) (source.LoginPoll, error) {
	var result source.LoginPoll
	a.mu.Lock()
	c, key := a.qr, a.challenge
	a.mu.Unlock()
	if c == nil || key != id {
		return result, context.Canceled
	}
	var poll struct{ Code *int }
	if err := c.get(ctx, passport+"poll", url.Values{"qrcode_key": {id}}, false, &poll); err != nil {
		return result, err
	}
	if poll.Code == nil {
		return result, ErrUnavailable
	}
	switch *poll.Code {
	case 86101:
		result.State = source.AuthPending
	case 86090:
		result.State = source.AuthScanned
	case 86038:
		result.State = source.AuthExpired
	case 0:
		if err := c.verify(ctx); err != nil {
			return result, err
		}
		u, _ := url.Parse(api)
		cookies := map[string]string{}
		for _, v := range c.http.Jar.Cookies(u) {
			cookies[v.Name] = v.Value
		}
		if cookies["SESSDATA"] == "" {
			return result, ErrLogin
		}
		raw, _ := json.Marshal(cookies)
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.qr != c || ctx.Err() != nil {
			return result, context.Canceled
		}
		if err := secrets.Set(sessionKey, raw); err != nil {
			return result, errors.New("无法安全保存哔哩哔哩登录状态")
		}
		a.current = c
		a.expired = false
		a.qr = nil
		a.challenge = ""
		result.State = source.AuthConfirmed
		result.User = &c.user
	default:
		return result, errors.New("哔哩哔哩扫码失败")
	}
	return result, nil
}
func (a *Account) Status(ctx context.Context) (source.AuthStatus, error) {
	var st source.AuthStatus
	a.mu.Lock()
	gen := a.generation
	a.mu.Unlock()
	raw, err := secrets.Get(sessionKey)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	var cookies map[string]string
	if json.Unmarshal(raw, &cookies) != nil || cookies["SESSDATA"] == "" {
		return st, ErrLogin
	}
	c := newClient()
	u, _ := url.Parse(api)
	for k, v := range cookies {
		c.http.Jar.SetCookies(u, []*http.Cookie{{Name: k, Value: v, Path: "/", Secure: true}})
	}
	err = c.verify(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	if gen != a.generation {
		return st, context.Canceled
	}
	if err != nil {
		if errors.Is(err, ErrLogin) {
			a.current = nil
			a.expired = true
		}
		return st, err
	}
	a.current = c
	a.expired = false
	return source.AuthStatus{SignedIn: true, User: &c.user, Method: source.AuthQRCode}, nil
}
func (a *Account) Login(context.Context, source.Credential) (source.AuthStatus, error) {
	return source.AuthStatus{}, errors.New("请使用哔哩哔哩扫码登录")
}
func (a *Account) Logout(context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.generation++
	a.qr = nil
	a.challenge = ""
	if err := secrets.Delete(sessionKey); err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
		return err
	}
	a.current = nil
	a.expired = false
	return nil
}
