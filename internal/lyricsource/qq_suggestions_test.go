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

// Playlist lookup needs a unique recording with both identifiers and must never depend on lyrics.
func TestQQMatchRecording(t *testing.T) {
	for _, tied := range []bool{false, true} {
		client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/splcloud/fcgi-bin/smartbox_new.fcg":
				return fixtureResponse(200, `{"code":0,"data":{"song":{"itemlist":[{"mid":"a"},{"mid":"b"}]}}}`), nil
			case "/cgi-bin/musicu.fcg":
				album := "Other"
				if tied {
					album = "Album"
				}
				return fixtureResponse(200, `{"code":0,"req_0":{"code":0,"data":{"track_info":{"id":11,"mid":"a","title":"Song","interval":200,"album":{"name":"`+album+`"},"singer":[{"name":"Singer"}]}}},"req_1":{"code":0,"data":{"track_info":{"id":"12","mid":"b","title":"Song","interval":200,"album":{"name":"Album"},"singer":[{"name":"Singer"}]}}}}`), nil
			}
			t.Fatalf("unexpected request: %v", r.URL.Path)
			return nil, nil
		})}
		mid, id, err := (QQProvider{Client: client}).MatchRecording(t.Context(), Metadata{Title: "Song", Artists: []string{"Singer"}, Duration: 200 * time.Second, Album: "Album"})
		if tied && (err == nil || mid != "" || id != 0) || !tied && (err != nil || mid != "b" || id != 12) {
			t.Fatalf("tied=%t got %q %d %v", tied, mid, id, err)
		}
	}
}

// Title-only suggestions rescued a collaboration, but a nearly identical instrumental must not win.
func TestQQCollaborativeRecording(t *testing.T) {
	m := Metadata{Title: "ピッカーン！", Album: "ピッカーン！", Artists: []string{"Giga", "TeddyLoid"}, Duration: 166208 * time.Millisecond}
	const song = `{"id":12,"mid":"b","title":"ピッカーン！ (皮卡！)","name":"ピッカーン！","version":0,"interval":166,"album":{"name":"ピッカーン！"},"singer":[{"name":"ギガP","title":"ギガP (Giga-P)"},{"name":"TeddyLoid"}]}`
	var orig qqSong
	if err := json.Unmarshal([]byte(song), &orig); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Metadata{{Title: m.Title, Album: "Other", Artists: m.Artists, Duration: m.Duration}, {Title: m.Title, Album: m.Album, Artists: []string{"Giga", "Other"}, Duration: m.Duration}} {
		if len(matchQQCandidates([]qqSong{orig}, bad)) != 0 {
			t.Fatal("unsafe alias")
		}
	}
	instrumental := strings.NewReplacer(`"b"`, `"a"`, `"id":12`, `"id":11`, " (皮卡！)", " (Instrumental)", `"interval":166`, `"interval":167`).Replace(song)
	client := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/splcloud/fcgi-bin/smartbox_new.fcg":
			if r.URL.Query().Get("key") != m.Title {
				return fixtureResponse(200, `{"code":0,"data":{}}`), nil
			}
			return fixtureResponse(200, `{"code":0,"data":{"song":{"itemlist":[{"mid":"a"},{"mid":"b"}]}}}`), nil
		case "/cgi-bin/musicu.fcg":
			return fixtureResponse(200, `{"code":0,"req_0":{"code":0,"data":{"track_info":`+instrumental+`}},"req_1":{"code":0,"data":{"track_info":`+song+`}}}`), nil
		}
		t.Fatal(r.URL.Path)
		return nil, nil
	})}
	mid, id, err := (QQProvider{Client: client}).MatchRecording(t.Context(), m)
	if err != nil || mid != "b" || id != 12 {
		t.Fatalf("%s %d %v", mid, id, err)
	}
	var other qqSong
	if err := json.Unmarshal([]byte(instrumental), &other); err != nil || len(matchQQCandidates([]qqSong{other}, m)) != 0 {
		t.Fatal("instrumental not rejected", err)
	}
}
