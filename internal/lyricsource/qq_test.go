package lyricsource

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Legacy search fixtures isolate the mobile and desktop routes by returning
// no matches from the primary catalogue. Catalogue tests use fixtureTransport.
func legacyQQTransport(next fixtureTransport) fixtureTransport {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/splcloud/fcgi-bin/smartbox_new.fcg" {
			return fixtureResponse(200, `{"code":0,"data":{}}`), nil
		}
		if r.URL.Path == "/soso/fcgi-bin/search_for_qq_cp" {
			return fixtureResponse(200, `{"code":0,"data":{"song":{"list":[]}}}`), nil
		}
		return next(r)
	}
}

func fixtureResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Status: "200 OK", Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: nil}
}
func TestQQProviderMobileSearchAndLRCFallback(t *testing.T) {
	var searches, lyricRequests int
	client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(r.URL.Path, "musicu.fcg"):
			searches++
			if searches != 1 || !strings.Contains(r.Header.Get("User-Agent"), "QQMusic") {
				return fixtureResponse(500, "unexpected search protocol"), nil
			}
			return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"song":{"list":[{"id":1234,"name":"Track","interval":180,"album":{"name":"Album"},"singer":[{"name":"Singer"}]}]}}}}}`), nil
		case strings.Contains(r.URL.Path, "lyric_download.fcg"):
			lyricRequests++
			return fixtureResponse(200, `<root><content>[00:00.00]hello lyric</content></root>`), nil
		default:
			return fixtureResponse(404, "unexpected URL"), nil
		}
	})}
	got, err := (QQProvider{Client: client}).Lookup(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Album: "Album", Duration: 180 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if got.SourceID != "1234" || got.Verbatim || len(got.Lines) == 0 || got.Lines[0].Text != "hello lyric" || searches != 1 || lyricRequests != 1 {
		t.Fatalf("unexpected provider result=%+v searches=%d lyrics=%d", got, searches, lyricRequests)
	}
}
func TestQQMatchingNormalizesUnicodeAndRequiresArtistSetEquality(t *testing.T) {
	if canonical("ＡＢＣ – Café") != canonical("abc cafe\u0301") {
		t.Fatal("canonicalization did not normalize compatibility and composed Unicode")
	}
	if sameArtists([]string{"Singer A"}, []string{"Singer A", "Singer B"}) {
		t.Fatal("an extra QQ artist was accepted")
	}
}
func TestQQProviderFallsBackToDesktopSearch(t *testing.T) {
	var searches int
	client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
		searches++
		b, _ := io.ReadAll(r.Body)
		if searches == 1 {
			if !strings.Contains(string(b), "DoSearchForQQMusicMobile") {
				t.Fatalf("first protocol is not mobile: %s", b)
			}
			return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"code":2002,"data":{"body":{"item_song":[{"id":1,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
		}
		if !strings.Contains(string(b), "DoSearchForQQMusicDesktop") {
			t.Fatalf("fallback protocol is not desktop: %s", b)
		}
		return fixtureResponse(200, `{"req_1":{"data":{"body":{"song":{"list":[]}}}}}`), nil
	})}
	_, err := (QQProvider{Client: client}).Lookup(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second})
	if err == nil || searches != 2 {
		t.Fatalf("fallback search calls=%d err=%v", searches, err)
	}
}

// Real Mobile item_song responses and Desktop fallback both reach the ordinary base64 LRC endpoint.
func TestQQSearchShapesAndOrdinaryLRC(t *testing.T) {
	for _, desktop := range []bool{false, true} {
		t.Run(fmt.Sprint("desktop=", desktop), func(t *testing.T) {
			searches, lyricRequests := 0, 0
			client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
				switch {
				case strings.Contains(r.URL.Path, "musicu.fcg"):
					searches++
					if desktop && searches == 1 {
						return fixtureResponse(200, `{}`), nil
					}
					song := `{"id":42,"mid":"mid42","name":"<em>Track</em>","interval":180,"album":{"name":"<em>Album</em>"},"singer":[{"name":"<em>Singer</em>"}]}`
					if desktop {
						return fixtureResponse(200, `{"req_1":{"data":{"body":{"song":{"list":[`+song+`]}}}}}`), nil
					}
					return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[`+song+`]}}}}`), nil
				case strings.Contains(r.URL.Path, "lyric_download.fcg"):
					lyricRequests++
					return fixtureResponse(200, `<root><content>invalid hex</content></root>`), nil
				case strings.Contains(r.URL.Path, "fcg_query_lyric_new.fcg"):
					if r.Method != "POST" {
						t.Fatal("ordinary lyrics were not posted")
					}
					_ = r.ParseForm()
					if r.Form.Get("songmid") != "mid42" {
						t.Fatalf("wrong song identity: %v", r.Form)
					}
					b, _ := json.Marshal(map[string]any{"code": 0, "lyric": base64.StdEncoding.EncodeToString([]byte("[00:01.00]one\n[00:03.00]two")), "trans": base64.StdEncoding.EncodeToString([]byte("[00:03.00]second translation"))})
					return fixtureResponse(200, string(b)), nil
				}
				t.Fatalf("unexpected endpoint: %s", r.URL.Path)
				return nil, nil
			})}
			got, err := (QQProvider{Client: client}).Lookup(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Album: "Album", Duration: 180 * time.Second})
			wantSearches := 1
			if desktop {
				wantSearches = 2
			}
			if err != nil || searches != wantSearches || lyricRequests != 1 || got.Verbatim || len(got.Lines) != 2 {
				t.Fatalf("result=%+v err=%v searches=%d lyrics=%d", got, err, searches, lyricRequests)
			}
			if got.Lines[0].Translation != "" || got.Lines[1].Translation != "second translation" {
				t.Fatalf("translation shifted: %+v", got.Lines)
			}
		})
	}
}

func qqFixtureSong(id int, title, artist, album string, seconds int) map[string]any {
	return map[string]any{"id": id, "name": title, "singer": []map[string]string{{"name": artist}}, "album": map[string]string{"name": album}, "interval": seconds}
}

// Album agreement ranks before duration distance, rejected versions never request lyrics, and attempts stop at three.
func TestQQCandidateRankingAndCap(t *testing.T) {
	songs := []map[string]any{
		qqFixtureSong(90, "Track (Live)", "Singer", "Album", 180),
		qqFixtureSong(91, "Track", "Other Singer", "Album", 180),
		qqFixtureSong(92, "Track", "Singer", "Album", 183),
		qqFixtureSong(1, "Track", "Singer", "Other Album", 180),
		qqFixtureSong(2, "Track", "Singer", "Album", 182),
		qqFixtureSong(3, "Track", "Singer", "Album", 181),
		qqFixtureSong(4, "Track", "Singer", "Album", 180),
		qqFixtureSong(5, "Track", "Singer", "Album", 180),
	}
	var attempted []string
	client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "musicu.fcg") {
			b, _ := json.Marshal(map[string]any{"music.search.SearchCgiService.DoSearchForQQMusicMobile": map[string]any{"data": map[string]any{"body": map[string]any{"item_song": songs}}}})
			return fixtureResponse(200, string(b)), nil
		}
		_ = r.ParseForm()
		if strings.Contains(r.URL.Path, "lyric_download.fcg") {
			attempted = append(attempted, r.Form.Get("musicid"))
		}
		return fixtureResponse(404, `unavailable`), nil
	})}
	_, err := (QQProvider{Client: client}).Lookup(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Album: "Album", Duration: 180 * time.Second})
	if err == nil || !reflect.DeepEqual(attempted, []string{"4", "5", "3"}) {
		t.Fatalf("attempts=%v err=%v", attempted, err)
	}
}

// Automatic QQ matching rejects missing metadata and accepts exactly the two-second duration boundary.
func TestQQMatchingMetadataAndDurationBoundary(t *testing.T) {
	for _, tc := range []struct {
		title, artist string
		duration      time.Duration
		want          bool
	}{
		{"Track", "Singer", 180 * time.Second, true},
		{"Track", "Singer", 179 * time.Second, false},
		{"Track (Live)", "Singer", 180 * time.Second, false},
		{"Track", "Other", 180 * time.Second, false},
		{"Track", "", 180 * time.Second, false},
		{"", "Singer", 180 * time.Second, false},
		{"Track", "Singer", 0, false},
	} {
		t.Run(fmt.Sprintf("%s/%s/%v", tc.title, tc.artist, tc.duration), func(t *testing.T) {
			requests := 0
			client := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
				if strings.Contains(r.URL.Path, "musicu.fcg") {
					return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":1,"name":"Track","interval":182,"singer":[{"name":"Singer"}]}]}}}}`), nil
				}
				requests++
				return fixtureResponse(200, `<root><content>[00:00.00]matched</content></root>`), nil
			})}
			_, err := (QQProvider{Client: client}).Lookup(context.Background(), Metadata{Title: tc.title, Artists: []string{tc.artist}, Duration: tc.duration})
			if (err == nil) != tc.want || (requests > 0) != tc.want {
				t.Fatalf("matched=%v requests=%d want=%v", err == nil, requests, tc.want)
			}
		})
	}
}

// A nonempty Mobile result can still be the wrong recording; try Desktop before giving up.
func TestQQDesktopAfterRejectedMobileMatches(t *testing.T) {
	searches := 0
	c := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "musicu.fcg") {
			searches++
			if searches == 1 {
				return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":1,"name":"Track (Live)","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
			}
			return fixtureResponse(200, `{"req_1":{"data":{"body":{"song":{"list":[{"id":2,"name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}}`), nil
		}
		if strings.Contains(r.URL.Path, "lyric_download.fcg") {
			return fixtureResponse(200, `<root><content>[00:01.00]original</content><contentts>[00:01.00]translation</contentts></root>`), nil
		}
		return fixtureResponse(404, ""), nil
	})}
	got, err := (QQProvider{Client: c}).Lookup(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second})
	if err != nil || got.SourceID != "2" || searches != 2 {
		t.Fatalf("result=%+v searches=%d err=%v", got, searches, err)
	}
}

// Ordinary QQ translation may supplement QRC without replacing its original word timestamps.
func TestQQSupplementsTranslationWithoutLosingQRC(t *testing.T) {
	lrcCalls := 0
	c := &http.Client{Transport: legacyQQTransport(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(r.URL.Path, "musicu.fcg"):
			return fixtureResponse(200, `{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":[{"id":1,"mid":"mid1","name":"Track","interval":180,"singer":[{"name":"Singer"}]}]}}}}`), nil
		case strings.Contains(r.URL.Path, "lyric_download.fcg"):
			return fixtureResponse(200, `<root><content>[1000,3000]hello(1000,3000)</content></root>`), nil
		default:
			lrcCalls++
			b, _ := json.Marshal(map[string]any{"code": 0, "lyric": base64.StdEncoding.EncodeToString([]byte("[00:01.00]hello")), "trans": base64.StdEncoding.EncodeToString([]byte("[00:01.00]translation"))})
			return fixtureResponse(200, string(b)), nil
		}
	})}
	got, err := (QQProvider{Client: c}).Lookup(context.Background(), Metadata{Title: "Track", Artists: []string{"Singer"}, Duration: 180 * time.Second})
	if err != nil || lrcCalls != 1 || !got.Verbatim || got.Lines[0].Translation != "translation" || got.Lines[0].Words[0].Start != time.Second || got.Lines[0].Words[0].End != 4*time.Second {
		t.Fatalf("result=%+v lrc=%d err=%v", got, lrcCalls, err)
	}
}

// QQ's pronunciation and translation must both attach without moving a QRC word.
func TestQQRomanization(t *testing.T) {
	client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		return fixtureResponse(200, `<root><content>[1005,3000]風(1005,3000)</content><contentts>[00:01.00]风</contentts><contentroma>[00:01.00]kaze</contentroma></root>`), nil
	})}
	got, err := qqCandidateLyrics(context.Background(), client, []qqCandidate{{s: qqSong{ID: json.RawMessage("1")}}})
	if err != nil || len(got.Lines) != 1 {
		t.Fatalf("%+v: %v", got, err)
	}
	l := got.Lines[0]
	if l.Romanization != "kaze" || l.Translation != "风" || len(l.Words) != 1 || l.Words[0].Start != 1005*time.Millisecond {
		t.Fatalf("wrong tracks: %+v", l)
	}
}
