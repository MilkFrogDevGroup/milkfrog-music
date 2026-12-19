package qqmusic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eclipse/paho.golang/packets"
	"github.com/egoist/mygo"

	"milkfrog-music/internal/source"
)

const sessionKey = "qqmusic-session"

var qqSecrets = mygo.Secrets.Service("bond.naiwagroup.music")
var _ source.AuthService = (*Auth)(nil)

// Auth owns at most one QR subscription. The caller cancels Begin's context
// when the dialog closes. A replacement challenge invalidates older results.
type Auth struct {
	mu     sync.Mutex
	active *attempt
}
type attempt struct {
	id     string
	cancel context.CancelFunc
	result source.LoginPoll
}
type session struct {
	ID         json.Number       `json:"musicid"`
	Key        string            `json:"musickey"`
	Type       int               `json:"loginType"`
	WebCookies map[string]string `json:"webCookies,omitempty"`
}

func (a *Auth) Begin(ctx context.Context, method source.AuthMethod) (source.LoginChallenge, error) {
	if method != source.AuthQRCode {
		return source.LoginChallenge{}, errors.New("QQ 音乐仅支持扫码登录")
	}
	deadline := time.Now().Add(2 * time.Minute)
	ctx, cancel := context.WithDeadline(ctx, deadline)
	p := &attempt{cancel: cancel, result: source.LoginPoll{State: source.AuthPending}}
	a.mu.Lock()
	if a.active != nil {
		a.active.cancel()
	}
	a.active = p
	a.mu.Unlock()
	id, payload, err := createQR(ctx)
	if err != nil {
		cancel()
		return source.LoginChallenge{}, err
	}
	sub, err := initialSubscription(ctx, id)
	if err != nil {
		cancel()
		return source.LoginChallenge{}, err
	}
	a.mu.Lock()
	p.id = id
	a.mu.Unlock()
	go a.listen(ctx, p, sub, subscribe)
	return source.LoginChallenge{ID: id, Payload: payload, Method: method, ExpiresAt: deadline}, nil
}

// A dropped socket is not a rejected login. Keep the same challenge, deadline
// and scan state across a bounded number of short network interruptions.
func (a *Auth) listen(ctx context.Context, p *attempt, s *subscription, dial func(context.Context, string) (*subscription, error)) {
	defer p.cancel()
	started := time.Now()
	delays := [...]time.Duration{0, 350 * time.Millisecond, time.Second}
	err := a.receive(ctx, p, s)
	for retry, delay := range delays {
		if err == nil || ctx.Err() != nil {
			break
		}
		state, _ := a.Poll(ctx, p.id)
		if state.State != source.AuthPending && state.State != source.AuthScanned {
			return
		}
		// Never log errors verbatim: a broker URL or packet may contain private data.
		log.Printf("qq-qr: interrupted state=%s elapsed=%v reason=%s", state.State, time.Since(started).Round(time.Millisecond), qrErrorKind(err))
		if !qrTransportError(err) {
			a.update(p, source.LoginPoll{State: source.AuthFailed, Message: "扫码通知异常，请刷新二维码"})
			return
		}
		state.Message = "扫码通知正在重连…"
		a.update(p, state)
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
		if ctx.Err() != nil {
			break
		}
		dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		s, err = dial(dialCtx, p.id)
		cancel()
		if err != nil {
			continue
		}
		log.Printf("qq-qr: reconnected attempt=%d state=%s", retry+1, state.State)
		state.Message = ""
		if state.State == source.AuthScanned {
			// A confirmation sent during the gap may not be replayed.
			state.Message = "已重连，若已确认仍无响应，请刷新重扫"
		}
		a.update(p, state)
		err = a.receive(ctx, p, s)
	}
	if err == nil {
		return
	}
	switch ctx.Err() {
	case context.DeadlineExceeded:
		a.update(p, source.LoginPoll{State: source.AuthExpired})
	case nil:
		log.Printf("qq-qr: reconnect failed reason=%s", qrErrorKind(err))
		a.update(p, source.LoginPoll{State: source.AuthFailed, Message: "扫码通知重连失败，请刷新二维码"})
	}
}

// receive owns one socket. Its heartbeat must stop before another socket takes over.
func (a *Auth) receive(ctx context.Context, p *attempt, s *subscription) error {
	closeConn := sync.OnceFunc(func() {
		s.conn.SetDeadline(time.Now())
		s.conn.Close()
	})
	defer closeConn()
	stop := context.AfterFunc(ctx, closeConn)
	defer stop()
	done := make(chan struct{})
	defer close(done)
	go func() {
		tick := time.NewTicker(12 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				s.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if err := s.send(packets.PINGREQ, &packets.Pingreq{}); err != nil {
					log.Printf("qq-qr: heartbeat error=%T", err)
					closeConn()
					return
				}
			}
		}
	}()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		s.conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		cp, err := s.read()
		if err != nil {
			return err
		}
		if cp.Type == packets.DISCONNECT {
			a.update(p, source.LoginPoll{State: source.AuthFailed, Message: "服务端已结束本次连接"})
			return nil
		}
		msg, ok := cp.Content.(*packets.Publish)
		if !ok || msg.Topic != s.topic || msg.Properties == nil {
			continue
		}
		for _, prop := range msg.Properties.User {
			if prop.Key != "type" {
				continue
			}
			state := source.LoginPoll{}
			switch prop.Value {
			case "scanned":
				if previous, _ := a.Poll(ctx, p.id); previous.State == source.AuthScanned {
					continue
				}
				log.Print("qq-qr: scanned")
				state.State = source.AuthScanned
			case "timeout":
				state.State = source.AuthExpired
			case "canceled":
				state = source.LoginPoll{State: source.AuthSignedOut, Message: "已取消登录"}
			case "loginFailed":
				state = source.LoginPoll{State: source.AuthFailed, Message: "QQ 音乐未确认登录"}
			case "cookies":
				log.Print("qq-qr: confirmation received")
				a.finish(ctx, p, msg.Payload)
				return nil
			default:
				continue
			}
			a.update(p, state)
			if state.State != source.AuthScanned {
				return nil
			}
		}
	}
}

func (a *Auth) update(p *attempt, r source.LoginPoll) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active == p {
		p.result = r
	}
}
func (a *Auth) Poll(ctx context.Context, id string) (source.LoginPoll, error) {
	if err := ctx.Err(); err != nil {
		return source.LoginPoll{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active == nil || id == "" || id != a.active.id {
		return source.LoginPoll{State: source.AuthExpired}, nil
	}
	return a.active.result, nil
}

// The cookies event is addressed to this challenge. Desktop and mobile clients
// can receive a usable music session here; validate it before storing anything.
func issuedSession(payload []byte) (session, error) {
	var evt struct {
		Cookies map[string]struct{ Value json.RawMessage }
	}
	if json.Unmarshal(payload, &evt) != nil {
		return session{}, errors.New("扫码确认响应格式无效")
	}
	var id json.Number
	var key string
	if json.Unmarshal(evt.Cookies["qqmusic_uin"].Value, &id) != nil || json.Unmarshal(evt.Cookies["qqmusic_key"].Value, &key) != nil {
		return session{}, errors.New("扫码确认缺少账号凭据")
	}
	if n, err := id.Int64(); err != nil || n <= 0 || key == "" || (&http.Cookie{Name: "qqmusic_key", Value: key}).Valid() != nil {
		return session{}, errors.New("扫码确认的账号凭据格式无效")
	}
	var typ json.Number
	_ = json.Unmarshal(evt.Cookies["login_type"].Value, &typ)
	loginType, _ := strconv.Atoi(typ.String())
	if loginType == 0 {
		loginType = 2
		if strings.HasPrefix(key, "W_X") {
			loginType = 1
		}
	}
	s := session{ID: id, Key: key, Type: loginType, WebCookies: make(map[string]string)}
	// Forward only music account fields from the confirmed event, to QQ Music hosts.
	for _, name := range []string{"uin", "wxuin", "qm_keyst", "psrf_qqunionid", "psrf_qqopenid", "psrf_access_token_expiresIn", "psrf_qqaccess_token", "wxopenid", "wxunionid", "tmeLoginType", "login_type"} {
		field, ok := evt.Cookies[name]
		if !ok {
			continue
		}
		var value string
		if json.Unmarshal(field.Value, &value) != nil {
			var n json.Number
			if json.Unmarshal(field.Value, &n) != nil {
				continue
			}
			value = n.String()
		}
		if value != "" && (&http.Cookie{Name: name, Value: value}).Valid() == nil {
			s.WebCookies[name] = value
		}
	}
	return s, nil
}

func (s session) cookies() []*http.Cookie {
	cookies := []*http.Cookie{{Name: "qqmusic_uin", Value: s.ID.String()}, {Name: "qqmusic_key", Value: s.Key}}
	if _, ok := s.WebCookies["login_type"]; !ok {
		cookies = append(cookies, &http.Cookie{Name: "login_type", Value: strconv.Itoa(s.Type)})
	}
	for name, value := range s.WebCookies {
		cookies = append(cookies, &http.Cookie{Name: name, Value: value})
	}
	return cookies
}

func verifiedSession(ctx context.Context, id string, payload []byte) (session, source.AuthStatus, error) {
	issued, err := issuedSession(payload)
	if err != nil {
		return session{}, source.AuthStatus{}, err
	}
	status, err := issued.profile(ctx)
	if err == nil {
		return issued, status, nil
	}
	var rejected *apiError
	if !errors.As(err, &rejected) || (rejected.code != 1000 && rejected.code != 104400 && rejected.code != 104401) {
		return session{}, source.AuthStatus{}, err
	}
	var exchanged session
	params := map[string]any{"qrCodeID": id, "musicid": issued.ID, "token": issued.Key, "loginType": 6, "needCookie": 1}
	ct, cv := qrClientVersion(runtime.GOOS)
	err = requestWithSession(ctx, "music.login.LoginServer", "Login", map[string]any{"ct": ct, "cv": cv, "tmeAppID": "qqmusic", "tmeLoginType": 6}, params, &exchanged, &issued)
	if err != nil {
		return session{}, source.AuthStatus{}, fmt.Errorf("扫码已确认，%s；会话交换失败：%w", rejected, err)
	}
	if exchanged.Key == "" || exchanged.ID != issued.ID {
		return session{}, source.AuthStatus{}, errors.New("QQ 音乐返回的会话与扫码账号不符")
	}
	if exchanged.Type == 0 {
		exchanged.Type = issued.Type
	}
	status, err = exchanged.profile(ctx)
	if err != nil {
		return session{}, source.AuthStatus{}, err
	}
	return exchanged, status, nil
}

func (s session) profile(ctx context.Context) (source.AuthStatus, error) {
	p, err := s.verifiedProfile(ctx)
	if err != nil {
		return source.AuthStatus{}, err
	}
	return s.profileStatus(p), nil
}

func (s session) profileStatus(p profileCreator) source.AuthStatus {
	return source.AuthStatus{SignedIn: true, Method: source.AuthQRCode, User: &source.User{Ref: ref(s.ID.String()), Name: p.Nick, AvatarURL: p.HeadPic}}
}

type accountPlaylist struct {
	DissID                  int64
	PicURL, Title, Subtitle string
}
type profileCreator struct {
	Playlists   []accountPlaylist `json:"-"`
	HeadPic     string            `json:"headpic"`
	Nick        string            `json:"nick"`
	Uin         profileUIN        `json:"uin"`
	EncryptedID string            `json:"encrypt_uin"`
}

// The web API uses both JSON numbers and strings, including an empty string.
type profileUIN string

func (u *profileUIN) UnmarshalJSON(b []byte) error {
	var text string
	if len(b) > 0 && b[0] == '"' {
		if err := json.Unmarshal(b, &text); err != nil {
			return err
		}
	} else {
		var n json.Number
		if err := json.Unmarshal(b, &n); err != nil {
			return err
		}
		text = n.String()
	}
	*u = profileUIN(text)
	return nil
}

// The web profile can omit its numeric UIN. Bind the authenticated self
// profile to the QR account by resolving both to the same opaque identifier.
func (s session) verifiedProfile(ctx context.Context) (profileCreator, error) {
	self, err := s.readProfile(ctx, "0")
	if err != nil {
		return profileCreator{}, err
	}
	if self.Nick == "" {
		return profileCreator{}, errors.New("当前账号资料缺少昵称")
	}
	if self.Uin != "" && self.Uin != "0" {
		if string(self.Uin) != s.ID.String() {
			return profileCreator{}, errors.New("当前账号的数字 ID 与扫码账号不一致")
		}
		return self, nil
	}
	if self.EncryptedID == "" {
		return profileCreator{}, errors.New("当前账号资料缺少可核对的账号标识")
	}
	target, err := s.readProfile(ctx, s.ID.String())
	if err != nil {
		return profileCreator{}, fmt.Errorf("核对扫码账号资料失败：%w", err)
	}
	if (target.Uin != "" && target.Uin != "0" && string(target.Uin) != s.ID.String()) || target.EncryptedID != self.EncryptedID {
		return profileCreator{}, errors.New("当前账号与扫码账号的资料标识不匹配")
	}
	return self, nil
}

func (s session) webAuth() (string, uint32) {
	var hash uint32 = 5381
	key := s.WebCookies["qm_keyst"]
	if key == "" {
		key = s.Key
	}
	for _, b := range []byte(key) {
		hash = hash*33 + uint32(b)
	}
	return key, hash & 0x7fffffff
}

func (s session) readProfile(ctx context.Context, userID string) (profileCreator, error) {
	_, token := s.webAuth()
	query := url.Values{"g_tk": {strconv.FormatUint(uint64(token), 10)}, "format": {"json"}, "cid": {"205360838"}, "ct": {"24"}, "reqtype": {"0"}, "userid": {userID}, "hostUin": {"0"}, "needNewCode": {"0"}, "reqfrom": {"1"}}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://c6.y.qq.com/rsc/fcgi-bin/fcg_get_profile_homepage.fcg?"+query.Encode(), nil)
	if err != nil {
		return profileCreator{}, err
	}
	req.Header.Set("Referer", "https://y.qq.com/")
	for _, c := range s.cookies() {
		req.AddCookie(c)
	}
	res, err := accountHTTP.Do(req)
	if err != nil {
		return profileCreator{}, errors.New("读取当前 QQ 音乐账号资料失败")
	}
	defer res.Body.Close()
	var result struct {
		Code *int
		Data struct {
			Creator profileCreator
			MyDiss  struct{ List []accountPlaylist }
		}
	}
	if res.StatusCode != http.StatusOK {
		return profileCreator{}, fmt.Errorf("当前账号接口 HTTP %d", res.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result) != nil || result.Code == nil {
		return profileCreator{}, errors.New("当前账号资料格式无效")
	}
	if *result.Code != 0 {
		return profileCreator{}, &apiError{"当前账号接口", *result.Code}
	}
	result.Data.Creator.Playlists = result.Data.MyDiss.List
	return result.Data.Creator, nil
}

// CreatedPlaylists reads the authenticated account’s own read-only catalogue.
func (s *Source) CreatedPlaylists(ctx context.Context) ([]source.Playlist, error) {
	_, lists, err := s.AccountOverview(ctx)
	return lists, err
}

// AccountOverview reads identity, avatar and personal playlists from the same verified profile.
func (*Source) AccountOverview(ctx context.Context) (source.AuthStatus, []source.Playlist, error) {
	sess, err := savedSession()
	if err != nil || sess == nil {
		return source.AuthStatus{}, nil, err
	}
	p, err := sess.verifiedProfile(ctx)
	if err != nil {
		return source.AuthStatus{}, nil, err
	}
	var out []source.Playlist
	if dirs, err := sess.directories(ctx); err == nil {
		for _, d := range dirs {
			out = append(out, d.playlist())
		}
		return sess.profileStatus(p), out, nil
	}
	for _, v := range p.Playlists {
		if v.DissID <= 0 {
			continue
		}
		count := -1
		if prefix, _, ok := strings.Cut(v.Subtitle, "首"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(prefix)); err == nil && n >= 0 {
				count = n
			}
		}
		out = append(out, source.Playlist{Ref: ref(strconv.FormatInt(v.DissID, 10)), Title: v.Title, CoverURL: v.PicURL, TrackCount: count})
	}
	return sess.profileStatus(p), out, nil
}
func (a *Auth) finish(ctx context.Context, p *attempt, payload []byte) {
	s, status, err := verifiedSession(ctx, p.id, payload)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active != p {
		return
	}
	if ctx.Err() != nil {
		p.result = source.LoginPoll{State: source.AuthExpired}
		return
	}
	if err == nil {
		var data []byte
		data, err = json.Marshal(s)
		if err == nil {
			err = qqSecrets.Set(sessionKey, data)
		}
	}
	if err != nil {
		p.result = source.LoginPoll{State: source.AuthFailed, Message: err.Error()}
		return
	}
	p.result = source.LoginPoll{State: source.AuthConfirmed, User: status.User}
}
func (*Auth) Status(ctx context.Context) (source.AuthStatus, error) {
	if err := ctx.Err(); err != nil {
		return source.AuthStatus{}, err
	}
	s, err := savedSession()
	if err != nil || s == nil {
		return source.AuthStatus{}, err
	}
	return s.profile(ctx)
}
func (*Auth) Login(context.Context, source.Credential) (source.AuthStatus, error) {
	return source.AuthStatus{}, errors.New("请使用 QQ 音乐扫码登录")
}
func (a *Auth) Logout(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active != nil {
		a.active.cancel()
		a.active = nil
	}
	return qqSecrets.Delete(sessionKey)
}
