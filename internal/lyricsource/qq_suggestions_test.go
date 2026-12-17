package lyricsource

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A suggestion can point at the original recording; only the matching album entry may supply the re-recording.
func TestQQSuggestedRecordingAndAlbum(t *testing.T) {
	for _, album := range []bool{false, true} {
		searches := 0
		client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/splcloud/fcgi-bin/smartbox_new.fcg":
				searches++
				switch r.URL.Query().Get("key") {
				case "朝凪 あたらよ":
					return fixtureResponse(200, `{"code":0,"data":{"song":{"itemlist":[{"mid":"wrong"},{"mid":"original"}]}}}`), nil
				case "記録 あたらよ":
					return fixtureResponse(200, `{"code":0,"data":{"album":{"itemlist":[{"name":"記録","mid":"album"}]}}}`), nil
				}
			case "/cgi-bin/musicu.fcg":
				body := readRequestBody(t, r)
				if strings.Contains(body, `"albumMid":"album"`) {
					return fixtureResponse(200, `{"code":0,"req_0":{"code":0,"data":{"songList":[{"songInfo":{"id":42,"title":"朝凪 (晨海无风) (Re-Recording)","name":"朝凪","interval":180,"album":{"name":"記録"},"singer":[{"name":"あたらよ"}]}}]}}}`), nil
				}
				if strings.Contains(body, `"song_mid":"original"`) && strings.Contains(body, `"song_mid":"wrong"`) {
					return fixtureResponse(200, `{"code":0,"req_0":{"code":0,"data":{"track_info":{"mid":"different","id":99,"title":"朝凪","interval":180,"album":{"name":"記録"},"singer":[{"name":"あたらよ"}]}}},"req_1":{"code":0,"data":{"track_info":{"mid":"original","id":41,"name":"朝凪","title":"朝凪 (晨海无风)","version":0,"interval":180,"album":{"name":"記録"},"singer":[{"name":"あたらよ"}]}}}}`), nil
				}
			case "/qqmusic/fcgi-bin/lyric_download.fcg":
				return fixtureResponse(200, `<root><content>[1000,1000]hello(1000,1000)</content><contentts>[00:01.00]translation</contentts></root>`), nil
			}
			t.Fatalf("unexpected request: %s", r.URL.Path)
			return nil, nil
		})}
		title, want, n := "朝凪", "41", 1
		if album {
			title, want, n = "朝凪 (Re-Recording)", "42", 2
		}
		got, err := (QQProvider{Client: client}).Lookup(context.Background(), Metadata{Title: title, Artists: []string{"あたらよ"}, Album: "記録", Duration: 180 * time.Second})
		if err != nil || got.SourceID != want || searches != n || !got.Verbatim || !hasTranslation(got.Lines) {
			t.Fatalf("title=%s id=%s searches=%d err=%v", title, got.SourceID, searches, err)
		}
	}
}

// Translated display titles must not make a live, cover, or acoustic edition equivalent to the studio track.
func TestQQTranslatedTitleVersionGuards(t *testing.T) {
	m := Metadata{Title: "火葬", Artists: []string{"ヨルシカ"}, Album: "二人称", Duration: 182 * time.Second}
	version := 0
	s := qqSong{Name: m.Title, ID: json.RawMessage("42"), Singer: []qqSinger{{Name: m.Artists[0]}}, Interval: 182, Version: &version}
	s.Album.Name = m.Album
	for _, gloss := range []string{"Live", "Acoustic", "Remix", "Cover", "现场版", "Cremation) (Re-Recording", "Cremation"} {
		s.Title = s.Name + " (" + gloss + ")"
		if (len(matchQQCandidates([]qqSong{s}, m)) > 0) != (gloss == "Cremation") {
			t.Errorf("unexpected match for %q", s.Title)
		}
	}
	version = 11
	if len(matchQQCandidates([]qqSong{s}, m)) != 0 {
		t.Error("accepted an alternate recording")
	}
	version = 0
	s.Album.Name = "other"
	if len(matchQQCandidates([]qqSong{s}, m)) != 0 {
		t.Error("ignored album mismatch")
	}
}

// A bare ampersand in QQ's lyric attribute used to discard the whole synchronized track.
func TestQRCBareAmpersand(t *testing.T) {
	const prefix = `<LyricInfo><Lyric_1 LyricType="1" LyricContent="`
	const end = `"/></LyricInfo>`
	got, err := extractQRCText(prefix + `A & B &amp; C` + end)
	if err != nil || got != "A & B & C" {
		t.Fatalf("text=%q err=%v", got, err)
	}
	if _, err := extractQRCText(prefix + `&unknown;` + end); err == nil {
		t.Error("accepted malformed entity")
	}
}
