// Package qqmusic implements QQ Music's source-specific account protocol.
package qqmusic

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/eclipse/paho.golang/packets"
	"golang.org/x/net/websocket"
)

// Account requests can carry a session key. Never forward one on a redirect.
var accountHTTP = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type apiError struct {
	method string
	code   int
}

func (e *apiError) APIStatusCode() int { return e.code }
func (e *apiError) Error() string      { return fmt.Sprintf("%s 返回 %d", e.method, e.code) }

func musicRequest(ctx context.Context, module, method string, comm, params map[string]any, out any) error {
	return requestWithSession(ctx, module, method, comm, params, out, nil)
}

func requestWithSession(ctx context.Context, module, method string, comm, params map[string]any, out any, s *session) error {
	body, err := json.Marshal(map[string]any{"comm": comm, "req_0": map[string]any{"module": module, "method": method, "param": params}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://u.y.qq.com/cgi-bin/musicu.fcg", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Referer", "https://y.qq.com/")
	if s != nil {
		for _, c := range s.cookies() {
			req.AddCookie(c)
		}
	}
	res, err := accountHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%s 请求失败: %w", method, err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s HTTP %d", method, res.StatusCode)
	}
	var envelope struct {
		Code   *int
		Result struct {
			Code *int
			Data json.RawMessage
		} `json:"req_0"`
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&envelope); err != nil {
		return fmt.Errorf("%s 响应格式无效", method)
	}
	for _, c := range []*int{envelope.Code, envelope.Result.Code} {
		if c == nil {
			return fmt.Errorf("%s 缺少返回码", method)
		}
		if *c != 0 {
			return &apiError{method, *c}
		}
	}
	if err = json.Unmarshal(envelope.Result.Data, out); err != nil {
		return fmt.Errorf("%s 响应数据无效", method)
	}
	return nil
}

func createQR(ctx context.Context) (id, payload string, err error) {
	return createQRForClient(ctx, runtime.GOOS)
}

func createQRForClient(ctx context.Context, platform string) (id, payload string, err error) {
	var data struct {
		QRCode   string
		QRCodeID string
	}
	// These identify the device requesting login in the QR itself. The outer
	// comm values alone yield an image but no usable phone authorization page.
	ct, cv := qrClientVersion(platform)
	params := map[string]any{"tmeAppID": "qqmusic", "ct": ct, "cv": cv}
	err = musicRequest(ctx, "music.login.LoginServer", "CreateQRCode", map[string]any{"ct": 23, "cv": 0}, params, &data)
	if err != nil {
		return "", "", err
	}
	if data.QRCodeID == "" || len(data.QRCodeID) > 256 || strings.ContainsAny(data.QRCodeID, "+#/\x00") {
		return "", "", errors.New("二维码标识无效")
	}
	_, payload, found := strings.Cut(data.QRCode, ",")
	if !found {
		payload = data.QRCode
	}
	b, e := base64.StdEncoding.DecodeString(payload)
	if e != nil {
		return "", "", errors.New("二维码编码无效")
	}
	cfg, _, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return "", "", errors.New("二维码图像无效")
	}
	return data.QRCodeID, payload, nil
}

type subscription struct {
	reader *bufio.Reader
	conn   *websocket.Conn
	topic  string
}

// Check the length before the MQTT decoder reserves a payload buffer.
func (s *subscription) read() (*packets.ControlPacket, error) {
	for n := 2; n <= 5; n++ {
		header, err := s.reader.Peek(n)
		if err != nil {
			return nil, err
		}
		if header[n-1]&0x80 != 0 {
			continue
		}
		size, _ := binary.Uvarint(header[1:])
		if size > 64<<10 {
			return nil, errors.New("扫码通知超出长度限制")
		}
		return packets.ReadPacket(s.reader)
	}
	return nil, errors.New("扫码通知长度无效")
}

func (s *subscription) send(kind byte, content packets.Packet) error {
	cp := packets.NewControlPacket(kind)
	cp.Content = content
	var buf bytes.Buffer
	if _, err := cp.WriteTo(&buf); err != nil {
		return err
	}
	return websocket.Message.Send(s.conn, buf.Bytes())
}

// The broker can change nodes during setup. Retry a transient connection
// failure once, before showing any QR, without creating a second challenge.
func initialSubscription(ctx context.Context, id string) (*subscription, error) {
	for n := 0; n < 2; n++ {
		dialCtx, cancel := context.WithTimeout(ctx, 7*time.Second)
		s, err := subscribe(dialCtx, id)
		cancel()
		if err == nil {
			return s, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		log.Printf("qq-qr: subscribe attempt=%d reason=%s", n+1, qrErrorKind(err))
		if !qrTransportError(err) {
			return nil, errors.New("QQ 音乐扫码通知订阅失败，请刷新二维码")
		}
	}
	return nil, errors.New("无法连接 QQ 音乐扫码通知，请检查网络后重试")
}

// x/net/websocket.DialError doesn't implement Unwrap, even for TCP timeouts.
func qrErrorKind(err error) string {
	var dial *websocket.DialError
	if errors.As(err, &dial) {
		err = dial.Err
	}
	var network net.Error
	switch {
	case errors.Is(err, io.EOF):
		return "eof"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "truncated"
	case errors.Is(err, net.ErrClosed):
		return "closed"
	case errors.As(err, &network):
		if network.Timeout() {
			return "timeout"
		}
		return "network"
	default:
		return "protocol"
	}
}

func qrTransportError(err error) bool { return qrErrorKind(err) != "protocol" }

func subscribe(ctx context.Context, id string) (*subscription, error) {
	suffix, err := rand.Int(rand.Reader, big.NewInt(9000))
	if err != nil {
		return nil, err
	}
	clientID := strconv.FormatInt(time.Now().UnixMilli()*10000+1000+suffix.Int64(), 10)
	path := "wss://mu.y.qq.com/ws/handshake"
	for range 4 {
		s, err := connectNode(ctx, path, id, clientID)
		var next *brokerRedirect
		if !errors.As(err, &next) {
			return s, err
		}
		// The MQTT broker supplies a host:port as a routing segment on the same TLS origin.
		if _, _, e := net.SplitHostPort(next.node); e != nil || strings.ContainsAny(next.node, "/\\?#%") {
			return nil, errors.New("二维码通知节点无效")
		}
		path = "wss://mu.y.qq.com/ws/handshake/" + url.PathEscape(next.node)
	}
	return nil, errors.New("二维码通知节点重定向过多")
}

type brokerRedirect struct{ node string }

func (*brokerRedirect) Error() string { return "二维码通知节点已变更" }
func connectNode(ctx context.Context, path, id, clientID string) (*subscription, error) {
	cfg, err := websocket.NewConfig(path, "https://y.qq.com")
	if err != nil {
		return nil, err
	}
	cfg.Protocol = []string{"mqtt"}
	cfg.Header.Set("Referer", "https://y.qq.com/")
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := cfg.DialContext(dialCtx)
	if err != nil {
		return nil, fmt.Errorf("二维码通知连接失败: %w", err)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	ok := false
	defer func() {
		if !ok {
			conn.Close()
		}
	}()
	conn.SetDeadline(time.Now().Add(12 * time.Second))
	s := &subscription{reader: bufio.NewReader(conn), conn: conn, topic: "management.qrcode_login/" + id}
	props := &packets.Properties{AuthMethod: "pass", User: []packets.User{{Key: "tmeAppID", Value: "qqmusic"}, {Key: "business", Value: "management"}, {Key: "hashTag", Value: id}, {Key: "clientTag", Value: "management.user"}, {Key: "userID", Value: id}}}
	err = s.send(packets.CONNECT, &packets.Connect{ProtocolVersion: 5, ProtocolName: "MQTT", ClientID: clientID, CleanStart: true, KeepAlive: 45, Properties: props})
	if err != nil {
		return nil, err
	}
	cp, err := s.read()
	if err != nil {
		return nil, fmt.Errorf("读取 CONNACK: %w", err)
	}
	ca, okAck := cp.Content.(*packets.Connack)
	if !okAck {
		return nil, errors.New("未收到 CONNACK")
	}
	if (ca.ReasonCode == 0x9c || ca.ReasonCode == 0x9d) && ca.Properties != nil {
		return nil, &brokerRedirect{ca.Properties.ServerReference}
	}
	if ca.ReasonCode != 0 {
		return nil, fmt.Errorf("MQTT 连接被拒绝 (%d)", ca.ReasonCode)
	}
	err = s.send(packets.SUBSCRIBE, &packets.Subscribe{PacketID: 1, Properties: &packets.Properties{User: []packets.User{{Key: "authorization", Value: "tmelogin"}, {Key: "pubsub", Value: "unicast"}}}, Subscriptions: []packets.SubOptions{{Topic: s.topic}}})
	if err != nil {
		return nil, err
	}
	cp, err = s.read()
	if err != nil {
		return nil, fmt.Errorf("读取 SUBACK: %w", err)
	}
	sa, isSub := cp.Content.(*packets.Suback)
	if !isSub || sa.PacketID != 1 || len(sa.Reasons) != 1 {
		return nil, errors.New("无效的 SUBACK")
	}
	if sa.Reasons[0] != 0 {
		return nil, fmt.Errorf("二维码订阅被拒绝 (%d)", sa.Reasons[0])
	}
	conn.SetDeadline(time.Time{})
	ok = true
	return s, nil
}

func qrClientVersion(platform string) (int, int) {
	if platform == "android" {
		return 11, 20090008
	}
	return 19, 2201
}
