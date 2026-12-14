package qqmusic

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A confirmed scan must authenticate the same listener using the issued web cookies, including during any necessary exchange.
func TestVerifyConfirmedScan(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		firstCode                int
		profileID, replacementID string
		calls                    int
		wantOK                   bool
	}{
		{"issued web session", 0, "42", "", 1, true}, {"authorized exchange", 1000, "42", "42", 3, true}, {"other account profile", 0, "17", "", 1, false}, {"other account after exchange", 1000, "42", "17", 2, false}, {"unrelated failure", 500, "42", "", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := accountHTTP
			defer func() { accountHTTP = old }()
			calls := 0
			accountHTTP = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				var body string
				if calls < 3 {
					for name, want := range map[string]string{"qqmusic_key": "issued", "qm_keyst": "web-key", "uin": "42"} {
						c, err := r.Cookie(name)
						if err != nil || c.Value != want {
							t.Fatalf("missing issued %s", name)
						}
					}
				}
				if _, err := r.Cookie("unrelated"); err == nil {
					t.Fatal("forwarded unrelated cookie")
				}
				if calls == 2 {
					var rpc struct {
						Comm struct{ CT int }
						Req  struct {
							Method string
							Param  map[string]any
						} `json:"req_0"`
					}
					if err := json.NewDecoder(r.Body).Decode(&rpc); err != nil {
						t.Fatal(err)
					}
					ct, _ := qrClientVersion(runtime.GOOS)
					if rpc.Comm.CT != ct || rpc.Req.Method != "Login" || rpc.Req.Param["qrCodeID"] != "challenge" || rpc.Req.Param["loginType"] != float64(6) {
						t.Fatal("incorrect QR exchange request")
					}
					body = fmt.Sprintf(`{"code":0,"req_0":{"code":0,"data":{"musicid":%s,"musickey":"replacement","loginType":2}}}`, tc.replacementID)
				} else {
					q := r.URL.Query()
					if r.URL.Host != "c6.y.qq.com" || q.Get("hostUin") != "0" || q.Get("userid") != "0" {
						t.Fatal("expected self profile lookup")
					}
					code := tc.firstCode
					if calls == 3 {
						code = 0
						c, e := r.Cookie("qqmusic_key")
						if e != nil || c.Value != "replacement" {
							t.Fatal("expected exchanged session")
						}
					}
					body = fmt.Sprintf(`{"code":%d,"data":{"creator":{"nick":"Listener","uin":"%s"}}}`, code, tc.profileID)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			_, status, err := verifiedSession(t.Context(), "challenge", []byte(`{"cookies":{"qqmusic_uin":{"value":"42"},"qqmusic_key":{"value":"issued"},"qm_keyst":{"value":"web-key"},"uin":{"value":42},"unrelated":{"value":"unused"}}}`))
			if (err == nil) != tc.wantOK || status.SignedIn != tc.wantOK || calls != tc.calls {
				t.Fatalf("calls=%d signedIn=%v err=%v", calls, status.SignedIn, err)
			}
		})
	}
}

// A numeric UIN can be absent from the self profile; only the same encrypted ID on the scanned account's profile proves a match.
func TestEncryptedProfileIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, self, target string
		calls              int
		ok                 bool
	}{
		{"opaque IDs match", `{"nick":"Listener","encrypt_uin":"opaque-a"}`, `{"nick":"Another display name","encrypt_uin":"opaque-a"}`, 2, true},
		{"empty numeric ID", `{"nick":"Listener","uin":"","encrypt_uin":"opaque-a"}`, `{"encrypt_uin":"opaque-a"}`, 2, true},
		{"zero numeric placeholder", `{"nick":"Listener","uin":0,"encrypt_uin":"opaque-a"}`, `{"uin":42,"encrypt_uin":"opaque-a"}`, 2, true},
		{"same nickname different account", `{"nick":"Listener","encrypt_uin":"opaque-a"}`, `{"nick":"Listener","encrypt_uin":"opaque-b"}`, 2, false},
		{"missing identity", `{"nick":"Listener"}`, `{}`, 1, false},
		{"explicit numeric mismatch", `{"nick":"Listener","uin":"63","encrypt_uin":"opaque-a"}`, `{}`, 1, false},
		{"target numeric mismatch", `{"nick":"Listener","encrypt_uin":"opaque-a"}`, `{"uin":63,"encrypt_uin":"opaque-a"}`, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			old := accountHTTP
			defer func() { accountHTTP = old }()
			accountHTTP = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				id, body := "0", tc.self
				if calls == 2 {
					id, body = "42", tc.target
				}
				if r.URL.Query().Get("userid") != id {
					t.Fatal("incorrect profile lookup")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"creator":` + body + `}}`))}, nil
			})}
			profile, err := (session{ID: "42", Key: "issued", Type: 2}).verifiedProfile(t.Context())
			if (err == nil) != tc.ok || (tc.ok && profile.Nick != "Listener") || calls != tc.calls {
				t.Fatalf("name=%q calls=%d err=%v", profile.Nick, calls, err)
			}
		})
	}
}
