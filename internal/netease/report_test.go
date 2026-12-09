package netease

import (
	"context"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"testing"
	"time"
)

// A report uses NetEase's scrobble log shape: whole-second time, the track's
// id, and playend only for a finished play.
func TestPlayReportLog(t *testing.T) {
	log := playReportLog(42, 181*time.Second+900*time.Millisecond, true)
	body, ok := log["json"].(map[string]any)
	if log["action"] != "play" || !ok {
		t.Fatalf("log = %#v", log)
	}
	if body["id"] != int64(42) || body["time"] != int64(181) || body["end"] != "playend" || body["type"] != "song" {
		t.Fatalf("report = %#v", body)
	}
	unfinished := playReportLog(42, 10*time.Second, false)["json"].(map[string]any)
	if unfinished["end"] != "" {
		t.Fatalf("unfinished end = %q", unfinished["end"])
	}
}

// The report goes through the Web API with the restored session, and NetEase's
// refusal keeps its code so the adapter can classify it.
func TestReportPlayContext(t *testing.T) {
	oldJar := httpClient.Jar
	httpClient.Jar, _ = cookiejar.New(nil)
	t.Cleanup(func() { httpClient.Jar = oldJar })
	httpClient.Jar.SetCookies(siteURL, []*http.Cookie{{Name: "MUSIC_U", Value: "test-session", Path: "/"}, {Name: "__csrf", Value: "csrf", Path: "/"}})

	response := `{"code":200,"data":"success"}`
	mockLyricsHTTP(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.String() != apiBase+"/weapi/feedback/weblog" {
			t.Fatalf("request = %s %s", r.Method, r.URL)
		}
		if cookie, err := r.Cookie("MUSIC_U"); err != nil || cookie.Value != "test-session" {
			t.Fatal("report did not carry the session")
		}
		if err := r.ParseForm(); err != nil || r.PostForm.Get("params") == "" || len(r.PostForm.Get("encSecKey")) != 256 {
			t.Fatal("report lacks the Web API encrypted form")
		}
		return lyricResponse(http.StatusOK, response), nil
	})
	if err := ReportPlayContext(context.Background(), 42, 181*time.Second, true); err != nil {
		t.Fatal(err)
	}

	response = `{"code":301,"message":"login required"}`
	err := ReportPlayContext(context.Background(), 42, 181*time.Second, true)
	var refused *ReportStatusError
	if !errors.As(err, &refused) || refused.Code != 301 {
		t.Fatalf("error = %v, want report status 301", err)
	}
}
