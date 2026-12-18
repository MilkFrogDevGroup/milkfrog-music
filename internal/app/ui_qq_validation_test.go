package app

import (
	"context"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
)

type waitingForQR struct {
	source.AuthService
	requested chan source.AuthMethod
}

func (s waitingForQR) Begin(ctx context.Context, m source.AuthMethod) (source.LoginChallenge, error) {
	s.requested <- m
	<-ctx.Done()
	return source.LoginChallenge{}, ctx.Err()
}

// Refreshing an expired QR starts a fresh challenge and cancels the superseded subscription.
func TestQQValidationRefresh(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	old, stop := context.WithCancel(ctx)
	defer stop()
	requests := make(chan source.AuthMethod, 1)
	v := qrLoginDialog{ctx: ctx, cancel: stop, retry: true, auth: waitingForQR{requested: requests}}
	tt := ui.NewTester(v.view, 420, 430)
	tt.Frame()
	if err := tt.Click("刷新二维码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if old.Err() == nil || v.retry {
		t.Fatal("old challenge is still active")
	}
	if m := <-requests; m != source.AuthQRCode {
		t.Fatalf("requested %v", m)
	}
}

// A reconnect must keep an unscanned QR visible and still deliver a later confirmation after a scan.
func TestQQValidationReconnect(t *testing.T) {
	img := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 10, 10)))
	var confirmed *source.User
	v := qrLoginDialog{image: img, confirmed: func(u *source.User) { confirmed = u }}
	tt := ui.NewTester(v.view, 420, 430)
	for _, message := range []string{"offline", ""} {
		v.showPoll(source.LoginPoll{State: source.AuthPending, Message: message})
		tt.Frame()
		if v.image != img || v.retry {
			t.Fatal("pending reconnect discarded the active QR")
		}
	}
	v.showPoll(source.LoginPoll{State: source.AuthScanned, Message: "reconnected"})
	tt.Frame()
	if !v.retry || v.image != nil || confirmed != nil {
		t.Fatal("scan is not a confirmation and must allow a fresh challenge")
	}
	user := &source.User{Name: "test"}
	v.showPoll(source.LoginPoll{State: source.AuthConfirmed, User: user})
	tt.Frame()
	if confirmed != user || v.retry {
		t.Fatal("confirmation after reconnection was not delivered")
	}
}
