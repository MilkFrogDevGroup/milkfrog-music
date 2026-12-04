package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// The player response comes from Innertube with the VISIONOS client: it hands
// out itag 140 and 139 as plain URLs, with no cipher, no n-signature and no PO
// token, so neither a JavaScript runtime nor a separate extractor is needed.
//
// The client needs the visitor id a watch page carries, and a visitor id is
// good for a while, so it is fetched once and shared.
// Endpoints, as variables so a test can answer them itself.
var (
	playerEndpoint = "https://www.youtube.com/youtubei/v1/player?prettyPrint=false"
	visitorPage    = "https://www.youtube.com/"
)

const (

	// What the VISIONOS client identifies itself as.
	playerClient    = "VISIONOS"
	playerVersion   = "1.02"
	playerOS        = "visionOS"
	playerOSVersion = "26.5.23O471"
	playerDevice    = "RealityDevice17,1"
	playerMake      = "Apple"
	playerClientID  = "101"

	// The UA that client sends, and that googlevideo expects with its URLs.
	playerUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_7_3) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15"
)

var visitorRe = regexp.MustCompile(`"visitorData":"(.*?)"`)

// Player is one video's player response, as much of it as a cover needs.
type Player struct {
	Title    string
	Author   string
	Duration float64
	Formats  []Format
}

// Format is one audio stream of a video.
type Format struct {
	Itag     int
	URL      string
	MimeType string
}

type playerJSON struct {
	PlayabilityStatus struct {
		Status string
		Reason string
	}
	StreamingData struct {
		Formats         []formatJSON
		AdaptiveFormats []formatJSON
	}
	VideoDetails struct {
		Title         string
		Author        string
		LengthSeconds string
	}
}

type formatJSON struct {
	ItagNo   int    `json:"itag"`
	URL      string `json:"url"`
	MimeType string `json:"mimeType"`
	Cipher   string `json:"signatureCipher"`
}

// PlayerFor asks Innertube for one video's streams.
func PlayerFor(ctx context.Context, id string) (*Player, error) {
	visitor, err := visitorID(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := playerRequest(ctx, id, visitor)
	if err != nil {
		return nil, err
	}
	var p playerJSON
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("youtube: player json: %w", err)
	}
	if status := p.PlayabilityStatus.Status; status != "OK" {
		reason := p.PlayabilityStatus.Reason
		if reason == "" {
			reason = status
		}
		return nil, fmt.Errorf("youtube: video unavailable: %s", reason)
	}
	details := p.VideoDetails
	seconds, _ := strconv.ParseFloat(details.LengthSeconds, 64)
	out := &Player{Title: details.Title, Author: details.Author, Duration: seconds}
	for _, f := range append(p.StreamingData.Formats, p.StreamingData.AdaptiveFormats...) {
		if f.URL == "" {
			continue
		}
		out.Formats = append(out.Formats, Format{Itag: f.ItagNo, URL: f.URL, MimeType: f.MimeType})
	}
	if len(out.Formats) == 0 {
		return nil, errors.New("youtube: the player response lists no playable format")
	}
	return out, nil
}

// AudioFormat picks the AAC track, preferring 140.
func (p *Player) AudioFormat() (Format, bool) {
	for _, tag := range audioTags {
		for _, f := range p.Formats {
			if f.Itag == tag {
				return f, true
			}
		}
	}
	return Format{}, false
}

func playerRequest(ctx context.Context, id, visitor string) ([]byte, error) {
	body := map[string]any{
		"context": map[string]any{"client": map[string]any{
			"clientName":    playerClient,
			"clientVersion": playerVersion,
			"deviceMake":    playerMake,
			"deviceModel":   playerDevice,
			"osName":        playerOS,
			"osVersion":     playerOSVersion,
			"userAgent":     playerUserAgent,
			"visitorData":   visitor,
			"hl":            "en",
			"gl":            "US",
		}},
		"videoId":         id,
		"contentCheckOk":  true,
		"racyCheckOk":     true,
		"playbackContext": map[string]any{"contentPlaybackContext": map[string]any{"html5Preference": "HTML5_PREF_WANTS"}},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, playerEndpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", playerUserAgent)
	req.Header.Set("X-YouTube-Client-Name", playerClientID)
	req.Header.Set("X-YouTube-Client-Version", playerVersion)
	req.Header.Set("X-Goog-Api-Format-Version", "2")
	req.Header.Set("Origin", "https://www.youtube.com")
	if visitor != "" {
		req.Header.Set("X-Goog-Visitor-Id", visitor)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("youtube: player: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return nil, fmt.Errorf("youtube: player answered %d: %s", resp.StatusCode, body)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// A visitor id lives for hours: fetching a watch page for every video would
// cost more than the player request it makes possible.
var (
	visitorMu   sync.Mutex
	visitorVal  string
	visitorTime time.Time
)

const visitorTTL = 6 * time.Hour

func visitorID(ctx context.Context) (string, error) {
	visitorMu.Lock()
	cached, at := visitorVal, visitorTime
	visitorMu.Unlock()
	if cached != "" && time.Since(at) < visitorTTL {
		return cached, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, visitorPage, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", playerUserAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.AddCookie(&http.Cookie{Name: "CONSENT", Value: "YES+"})
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("youtube: visitor: %w", err)
	}
	defer resp.Body.Close()
	page, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("youtube: visitor: %w", err)
	}
	m := visitorRe.FindSubmatch(page)
	if m == nil {
		// Without one the player request is still worth trying: some
		// networks get one from the response alone.
		return "", nil
	}
	visitor := string(m[1])
	visitorMu.Lock()
	visitorVal, visitorTime = visitor, time.Now()
	visitorMu.Unlock()
	return visitor, nil
}

// resetVisitor drops the cached id, for a test that fakes the page.
func resetVisitor() {
	visitorMu.Lock()
	visitorVal, visitorTime = "", time.Time{}
	visitorMu.Unlock()
}
