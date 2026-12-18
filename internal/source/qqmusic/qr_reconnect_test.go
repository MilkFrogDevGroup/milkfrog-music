package qqmusic

import (
	"bufio"
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eclipse/paho.golang/packets"
	"golang.org/x/net/websocket"

	"milkfrog-music/internal/source"
)

// The server sends events and closes the socket without an MQTT disconnect.
func qrTestSocket(t *testing.T, events ...string) *subscription {
	t.Helper()
	const topic = "management.qrcode_login/test"
	server := httptest.NewServer(websocket.Handler(func(conn *websocket.Conn) {
		s := &subscription{conn: conn}
		for _, event := range events {
			msg := &packets.Publish{Topic: topic, Properties: &packets.Properties{User: []packets.User{{Key: "type", Value: event}}}}
			if err := s.send(packets.PUBLISH, msg); err != nil {
				t.Errorf("sending test event: %v", err)
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	conn, err := websocket.Dial("ws"+strings.TrimPrefix(server.URL, "http"), "", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &subscription{reader: bufio.NewReader(conn), conn: conn, topic: topic}
}

// A socket loss after scanning used to fail the login before the phone could send its decision.
func TestQRResumeScanned(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := &attempt{id: "test", cancel: cancel, result: source.LoginPoll{State: source.AuthPending}}
	a := &Auth{active: p}
	calls := 0
	a.listen(ctx, p, qrTestSocket(t, "scanned"), func(dialCtx context.Context, id string) (*subscription, error) {
		calls++
		state, err := a.Poll(dialCtx, id)
		if id != p.id || err != nil || state.State != source.AuthScanned {
			t.Fatal("lost challenge or scan state during reconnect")
		}
		if calls == 1 {
			return nil, &websocket.DialError{Err: context.DeadlineExceeded}
		}
		return qrTestSocket(t, "scanned", "canceled"), nil
	})
	if calls != 2 || p.result.State != source.AuthSignedOut {
		t.Fatalf("calls=%d state=%s", calls, p.result.State)
	}
}

// An explicit rejection, timeout, or dialog cancellation must never open a fresh connection.
func TestQRStopsListening(t *testing.T) {
	for _, tc := range []struct {
		name, event string
		want        source.AuthState
	}{
		{"rejected", "loginFailed", source.AuthFailed},
		{"expired", "timeout", source.AuthExpired},
		{"closed", "", source.AuthPending},
		{"deadline", "", source.AuthExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			p := &attempt{id: "test", cancel: cancel, result: source.LoginPoll{State: source.AuthPending}}
			a := &Auth{active: p}
			var events []string
			switch tc.name {
			case "closed":
				cancel()
			case "deadline":
				var stop context.CancelFunc
				ctx, stop = context.WithDeadline(ctx, time.Time{})
				defer stop()
			default:
				events = []string{tc.event}
			}
			a.listen(ctx, p, qrTestSocket(t, events...), func(context.Context, string) (*subscription, error) { t.Fatal("unexpected reconnect"); return nil, nil })
			if p.result.State != tc.want {
				t.Fatalf("state=%s, want %s", p.result.State, tc.want)
			}
		})
	}
}
