package netease

import (
	"net/http"
	"testing"
)

// The read-only session header carries the sign-in cookies and nothing else,
// and stays empty until MUSIC_U is there.
func TestSessionCookieHeader(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cookies []*http.Cookie
		want    string
	}{
		{"empty", nil, ""},
		{"csrf alone", []*http.Cookie{{Name: "__csrf", Value: "csrf"}}, ""},
		{"signed in", []*http.Cookie{
			{Name: "NMTID", Value: "device"},
			{Name: "MUSIC_U", Value: "session"},
			{Name: "__csrf", Value: "csrf"},
		}, "MUSIC_U=session; __csrf=csrf"},
		{"music only", []*http.Cookie{{Name: "MUSIC_U", Value: "session"}}, "MUSIC_U=session"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sessionCookieHeader(tc.cookies); got != tc.want {
				t.Fatalf("header = %q, want %q", got, tc.want)
			}
		})
	}
}
