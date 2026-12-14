package qqmusic

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// The QR code is scannable only once the server has acknowledged the private event subscription.
func TestLiveQRSubscription(t *testing.T) {
	if os.Getenv("LIVE_QQMUSIC") == "" {
		t.Skip("set LIVE_QQMUSIC to contact QQ Music")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	id, _, err := createQR(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := subscribe(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	sub.conn.Close()
}

// A QR without client metadata could be subscribed to, but rendered a blank authorization page on the phone.
func TestLiveQRPhoneAuthorization(t *testing.T) {
	if os.Getenv("LIVE_QQMUSIC") == "" {
		t.Skip("set LIVE_QQMUSIC to contact QQ Music")
	}
	for _, platform := range []string{"linux", "android"} {
		t.Run(platform, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			// The status request represents scanning and must use a disposable challenge.
			id, _, err := createQRForClient(ctx, platform)
			if err != nil {
				t.Fatal(err)
			}
			var page struct{ WebConf string }
			err = musicRequest(ctx, "music.login.LoginServer", "GetQRCodeStatus", map[string]any{"ct": 24, "cv": 4747474}, map[string]any{"qrcodeID": id, "tmeAppID": "qqmusic"}, &page)
			if err != nil {
				t.Fatal(err)
			}
			var controls struct{ AuthorizeTitle, LoginBtnTxt string }
			if json.Unmarshal([]byte(page.WebConf), &controls) != nil || controls.AuthorizeTitle == "" || controls.LoginBtnTxt == "" {
				t.Fatal("missing authorization page controls")
			}
		})
	}
}
