// Package youtube finds a song on YouTube and fetches its AAC track without
// yt-dlp, a JavaScript runtime or FFmpeg: both the search and the player
// response are plain Innertube requests, and the media is a ranged download of
// itag 140. The player is asked as the VISIONOS client, which hands out those
// URLs unsigned: no cipher, no n-signature, no PO token.
package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Endpoint, and the client a search is asked as. The web client needs no PO
// token for search; only media URLs may need one, which Fetch reports.
const (
	searchEndpoint  = "https://www.youtube.com/youtubei/v1/search?prettyPrint=false"
	searchClient    = "WEB"
	searchVersion   = "2.20241126.01.00"
	searchUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// Result is one video a search found, before it's known to hold the song.
type Result struct {
	ID      string
	Title   string
	Channel string
	Seconds int
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

// Search asks YouTube for query and returns the videos it lists, in its order.
func Search(ctx context.Context, query string) ([]Result, error) {
	body := map[string]any{
		"context": map[string]any{
			"client": map[string]any{
				"clientName":    searchClient,
				"clientVersion": searchVersion,
				"hl":            "en",
				"gl":            "US",
			},
		},
		"query": query,
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, searchEndpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", searchUserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("youtube: search answered %d", resp.StatusCode)
	}
	var page any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&page); err != nil {
		return nil, fmt.Errorf("youtube: search body: %w", err)
	}
	var out []Result
	collectVideos(page, &out)
	return out, nil
}

// collectVideos walks the answer for videoRenderer objects: the page's layout
// has changed more than once, the renderer's name has not.
func collectVideos(v any, out *[]Result) {
	switch t := v.(type) {
	case map[string]any:
		if renderer, ok := t["videoRenderer"].(map[string]any); ok {
			if r, ok := videoFrom(renderer); ok {
				*out = append(*out, r)
			}
		}
		for _, child := range t {
			collectVideos(child, out)
		}
	case []any:
		for _, child := range t {
			collectVideos(child, out)
		}
	}
}

func videoFrom(renderer map[string]any) (Result, bool) {
	id, _ := renderer["videoId"].(string)
	title := runsText(renderer["title"])
	if id == "" || title == "" {
		return Result{}, false
	}
	r := Result{ID: id, Title: title, Channel: runsText(renderer["ownerText"]), Seconds: clock(renderer["lengthText"])}
	return r, true
}

// runsText reads a text object in either shape YouTube uses: runs, or a plain
// string in simpleText.
func runsText(v any) string {
	obj, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	if s, ok := obj["simpleText"].(string); ok {
		return s
	}
	runs, ok := obj["runs"].([]any)
	if !ok || len(runs) == 0 {
		return ""
	}
	run, ok := runs[0].(map[string]any)
	if !ok {
		return ""
	}
	s, _ := run["text"].(string)
	return s
}

// clock reads a duration the way search lists it, as m:ss or h:mm:ss.
func clock(v any) int {
	obj, ok := v.(map[string]any)
	if !ok {
		return 0
	}
	s, _ := obj["simpleText"].(string)
	parts := strings.Split(s, ":")
	total := 0
	for _, part := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return 0
		}
		total = total*60 + n
	}
	return total
}

// pickBest returns the result most likely to be the song asked for: the first
// whose title carries every word of the query, else the first.
func pickBest(results []Result, query string) (Result, bool) {
	if len(results) == 0 {
		return Result{}, false
	}
	words := strings.Fields(strings.ToLower(query))
	for _, r := range results {
		title := strings.ToLower(r.Title)
		all := true
		for _, w := range words {
			if !strings.Contains(title, w) {
				all = false
				break
			}
		}
		if all {
			return r, true
		}
	}
	return results[0], true
}
