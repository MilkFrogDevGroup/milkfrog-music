package netease

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// This opt-in probe reports only status and format, never URLs, lyrics or session secrets.
func TestSongURLPlaybackProbeLive(t *testing.T) {
	if os.Getenv("LIVE") != "1" {
		t.Skip("requires LIVE=1")
	}
	deviceOnce.Do(func() {
		b, err := os.ReadFile(os.Getenv("NM_PROBE_DEVICE_FILE"))
		if err == nil && len(b) == 52 {
			deviceID = string(b)
		} else {
			deviceID = strings.Repeat("0", 52)
		}
	})
	id := int64(511332759)
	if configured := os.Getenv("NM_PROBE_TRACK"); configured != "" {
		var err error
		id, err = strconv.ParseInt(configured, 10, 64)
		if err != nil || id <= 0 {
			t.Fatal("invalid NM_PROBE_TRACK")
		}
	}
	authenticated := false
	if os.Getenv("NM_PROBE_INSTALLED_SESSION") == "1" {
		// Read only this app's existing session, in memory. Never persist or log it.
		secret, err := mygo.Secrets.Service("dev.beriholic.rookiemusic").Get(sessionSecret)
		if err != nil {
			t.Fatalf("installed session unavailable: error_type=%T", err)
		}
		var cookies []*http.Cookie
		for _, part := range strings.Split(string(secret), ";") {
			name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
			if ok && (name == "MUSIC_U" || name == "__csrf") {
				cookies = append(cookies, &http.Cookie{Name: name, Value: value, Path: "/"})
				if name == "MUSIC_U" && value != "" {
					authenticated = true
				}
			}
		}
		if !authenticated {
			t.Fatal("installed session has no login cookie")
		}
		httpClient.Jar.SetCookies(siteURL, cookies)
	} else if path := os.Getenv("NM_SESSION"); path != "" {
		useSession(t, path)
		authenticated = true
	}
	if os.Getenv("NM_PROBE_RETRY") == "1" {
		info, err := SongURLContext(context.Background(), id, "exhigh")
		attempts, code := 0, 0
		var status *SongURLStatusError
		var retry *SongURLRetryError
		if errors.As(err, &status) {
			code = status.Code
		}
		if errors.As(err, &retry) {
			attempts = retry.Attempts
		}
		if info != nil {
			attempts = info.URLAttempts
		}
		t.Logf("retry_probe track=%d attempts=%d code=%d success=%t unavailable=%t authenticated=%t error_type=%T", id, attempts, code, err == nil, errors.Is(err, ErrUnavailable), authenticated, err)
		return
	}
	for attempt := 1; attempt <= 4; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		var res songURL
		err := eapiPostContext(ctx, "/api/song/enhance/player/url/v1", map[string]any{"ids": "[" + strconv.FormatInt(id, 10) + "]", "level": "exhigh", "encodeType": "mp3"}, &res)
		cancel()
		format := "none"
		hasURL, preview := false, false
		if len(res.Data) > 0 {
			switch strings.ToLower(res.Data[0].Type) {
			case "mp3", "flac", "m4a", "aac":
				format = strings.ToLower(res.Data[0].Type)
			default:
				format = "other"
			}
			hasURL = res.Data[0].URL != ""
			preview = len(res.Data[0].FreeTrialInfo) > 0 && string(res.Data[0].FreeTrialInfo) != "null"
		}
		_, streamErr := res.stream("exhigh")
		t.Logf("probe track=%d attempt=%d code=%d entries=%d format=%s has_url=%t preview=%t transport_error_type=%T unavailable=%t authenticated=%t", id, attempt, res.Code, len(res.Data), format, hasURL, preview, err, errors.Is(streamErr, ErrUnavailable), authenticated)
		if err != nil {
			t.Fail()
			return
		}
	}
}
