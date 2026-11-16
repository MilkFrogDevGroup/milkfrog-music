package lyricsource

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"netease-music-mygo/internal/lyrics"
)

func reportedQQSongs() []struct {
	metadata Metadata
	id       string
} {
	return []struct {
		metadata Metadata
		id       string
	}{
		{Metadata{ID: 1939401645, Title: "回夏", Artists: []string{"cadode"}, Album: "回夏", Duration: 214117 * time.Millisecond}, "393590767"},
		{Metadata{ID: 3446954477, Title: "Odd Dice", Artists: []string{"millsage"}, Album: "Odd Dice", Duration: 248828 * time.Millisecond}, "732976920"},
	}
}

func qqLiveClient(t *testing.T, http1 bool) *http.Client {
	t.Helper()
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if http1 {
		tr.ForceAttemptHTTP2 = false
		tr.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Timeout: budget, Transport: fixtureTransport(func(req *http.Request) (*http.Response, error) {
		resp, err := tr.RoundTrip(req)
		if err != nil {
			return resp, err
		}
		if req.URL.Path != "/cgi-bin/musicu.fcg" {
			return resp, nil
		}
		b, err := readBounded(resp.Body, 2<<20)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		resp.Body = io.NopCloser(bytes.NewReader(b))
		var root map[string]json.RawMessage
		_ = json.Unmarshal(b, &root)
		for _, key := range []string{"music.search.SearchCgiService.DoSearchForQQMusicMobile", "req_1"} {
			if raw, ok := root[key]; ok {
				var result struct {
					Code int `json:"code"`
				}
				_ = json.Unmarshal(raw, &result)
				t.Logf("search protocol=%s request=%s businessCode=%d responseBytes=%d", resp.Proto, key, result.Code, len(b))
			}
		}
		return resp, nil
	})}
}

// Live regressions exercise the complete provider with the two reported songs, without using account credentials or launching the app.
func TestQQLiveReportedSongs(t *testing.T) {
	if os.Getenv("LIVE") != "1" {
		t.Skip("set LIVE=1 for QQ HTTPS tests")
	}
	for _, http1 := range []bool{false, true} {
		mode := "default"
		if http1 {
			mode = "http1"
		}
		t.Run(mode, func(t *testing.T) {
			client := qqLiveClient(t, http1)
			for _, song := range reportedQQSongs() {
				t.Run(song.metadata.Title, func(t *testing.T) {
					ctx, cancel := context.WithTimeout(context.Background(), qqTotalBudget)
					defer cancel()
					result, err := (QQProvider{Client: client}).Lookup(ctx, song.metadata)
					if err != nil {
						t.Fatal(err)
					}
					translated := 0
					for _, line := range result.Lines {
						if line.Translation != "" {
							translated++
						}
					}
					t.Logf("provider sourceID=%s lines=%d verbatim=%v translated=%d", result.SourceID, len(result.Lines), result.Verbatim, translated)
					if !result.Verbatim || translated != len(result.Lines) {
						t.Error("expected QQ word timing and translation for reported song")
					}
				})
			}
		})
	}
}

// The production envelope parser handles the reported live QRC and translation payloads.
func TestQQLiveDirectPayloads(t *testing.T) {
	if os.Getenv("LIVE") != "1" {
		t.Skip("set LIVE=1 for QQ HTTPS diagnostics")
	}
	client := qqLiveClient(t, true)
	for _, song := range reportedQQSongs() {
		t.Run(song.metadata.Title, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), budget)
			defer cancel()
			b, err := qqRequest(ctx, client, "POST", "https://c.y.qq.com/qqmusic/fcgi-bin/lyric_download.fcg", url.Values{"version": {"15"}, "miniversion": {"82"}, "lrctype": {"4"}, "musicid": {song.id}})
			if err != nil {
				t.Fatal(err)
			}
			orig, trans, err := decodeQQXML(ctx, b)
			if err != nil {
				t.Fatal(err)
			}
			lines := parseQRC(orig)
			trs := parseQRC(trans)
			if len(trs) == 0 {
				trs = lyrics.Build(trans, "", "")
			}
			if !usableLines(lines) || len(trs) == 0 {
				t.Fatal("payload missing valid QRC or translation")
			}
			exact, near := 0, 0
			for _, line := range lines {
				best := maxLyricTime
				for _, translation := range trs {
					best = min(best, absDuration(line.At-translation.At))
				}
				if best == 0 {
					exact++
				}
				if best < 10*time.Millisecond {
					near++
				}
			}
			t.Logf("direct id=%s QRC=%d translation=%d exactTimeMatches=%d within10ms=%d", song.id, len(lines), len(trs), exact, near)
			if near != len(lines) {
				t.Error("translation needs more than sub-centisecond matching")
			}
		})
	}
}
