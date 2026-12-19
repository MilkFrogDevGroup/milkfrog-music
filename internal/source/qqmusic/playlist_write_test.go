package qqmusic

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"milkfrog-music/internal/source"
)

func mockMusicRPC(t *testing.T, answer func(string, map[string]any) string) {
	t.Helper()
	old := accountHTTP
	t.Cleanup(func() { accountHTTP = old })
	accountHTTP = &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		var body struct {
			Comm    map[string]any
			Request struct {
				Method string
				Param  map[string]any
			} `json:"req_0"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		if body.Request.Method == "AddSonglist" || body.Request.Method == "DelSonglist" {
			key, token := (session{Key: "test"}).webAuth()
			if body.Comm["uin"] != "42" || body.Comm["authst"] != key || body.Comm["g_tk"] != float64(token) || body.Comm["platform"] != "yqq.json" {
				t.Fatal("missing web write context")
			}
		}
		data := answer(body.Request.Method, body.Request.Param)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"code":0,"req_0":{"code":0,"data":%s}}`, data)))}, nil
	})}
}

// QQ rejects 30-row comment requests; the second page must carry the last sequence and not fetch hot comments again.
func TestQQCommentWindow(t *testing.T) {
	calls := 0
	mockMusicRPC(t, func(method string, p map[string]any) string {
		if method != "GetNewCommentList" || p["BizId"] != "97773" || p["PageSize"] != float64(20) || p["PageNum"] != float64(calls) || p["WithHot"] != float64(1-calls) || (calls == 1 && p["LastCommentSeqNo"] != "seq") {
			t.Fatalf("bad page request: %v %v", method, p)
		}
		calls++
		return `{"CommentList":{"Comments":[{"CmId":"a","SeqNo":"seq","Content":"a"}],"Total":123,"HasMore":1},"CommentList2":{"Comments":[{"CmId":"b"}]}}`
	})
	s := &Source{}
	first, e := s.ListSongComments(t.Context(), 97773, source.PageRequest{Limit: 30})
	if e != nil || !first.Page.HasMore || len(first.Hot) != 1 || len(first.Latest) != 1 || first.Page.Total != 123 {
		t.Fatalf("first: %+v %v", first, e)
	}
	next, e := s.ListSongComments(t.Context(), 97773, source.PageRequest{Limit: 30, Offset: first.Page.Limit, Cursor: first.Page.NextCursor})
	if e != nil || next.Page.HasMore || len(next.Hot) != 0 || calls != 2 {
		t.Fatalf("next: %+v %v", next, e)
	}
}

// Adding uses the listener's directory and the recording's actual type, never the public ID as a directory or a foreign account's list.
func TestQQPlaylistWrite(t *testing.T) {
	writes := 0
	response := `{"retCode":0,"result":{"songlist":[{"existed":0}]}}`
	mockMusicRPC(t, func(method string, p map[string]any) string {
		switch method {
		case "GetPlaylistByUin":
			if p["uin"] != "42" {
				t.Fatal("wrong account")
			}
			return `{"v_playlist":[{"tid":9876,"dirId":3,"uin":"42"},{"tid":9877,"dirId":201,"uin":"42"},{"tid":9878,"dirId":4,"uin":"99"},{"tid":9879,"dirId":5,"uin":"42","invalid":true}]}`
		case "get_song_detail_yqq":
			return `{"track_info":{"id":97773,"mid":"mid","type":0}}`
		case "AddSonglist":
			writes++
			song := p["v_songInfo"].([]any)[0].(map[string]any)
			if p["dirId"] != float64(3) || p["tid"] != nil || song["songId"] != float64(97773) || song["songType"] != float64(0) {
				t.Fatalf("bad target: %v", p)
			}
			return response
		default:
			t.Fatalf("unexpected method: %s", method)
			return ""
		}
	})
	s := &session{ID: "42", Key: "test"}
	add := func(dest source.Ref, id int64) (bool, error) {
		return s.writeTrack(t.Context(), dest, ref("mid"), id, addToList)
	}
	for _, dest := range []source.Ref{ref("9877"), ref("9878"), ref("9879"), {Source: source.SourceNetEase, ID: "9876"}} {
		if _, err := add(dest, 97773); err == nil {
			t.Fatalf("accepted %v", dest)
		}
	}
	if _, err := add(ref("9876"), 123); err == nil || writes != 0 {
		t.Fatal("wrote a mismatched song or playlist")
	}
	if dup, err := add(ref("9876"), 97773); err != nil || dup {
		t.Fatalf("add: %v %v", dup, err)
	}
	response = `{"retCode":0,"result":{"songlist":[{"existed":1}]}}`
	if dup, err := add(ref("9876"), 97773); err != nil || !dup {
		t.Fatalf("duplicate: %v %v", dup, err)
	}
	response = `{"retCode":1,"result":{"songlist":[{"existed":0}]}}`
	if _, err := add(ref("9876"), 97773); err == nil || writes != 3 {
		t.Fatal("failed write was retried or accepted")
	}
}

// Only an explicit heart action may write directory 201; it can never be redirected to a normal playlist.
func TestQQFavoriteDirectory(t *testing.T) {
	var methods []string
	mockMusicRPC(t, func(method string, p map[string]any) string {
		switch method {
		case "GetPlaylistByUin":
			return `{"v_playlist":[{"tid":9876,"dirId":3,"uin":"42"},{"tid":9877,"dirId":201,"uin":"42"}]}`
		case "get_song_detail_yqq":
			return `{"track_info":{"id":97773,"mid":"mid","type":13}}`
		case "AddSonglist", "DelSonglist":
			methods = append(methods, method)
			song := p["v_songInfo"].([]any)[0].(map[string]any)
			if p["dirId"] != float64(201) || p["tid"] != nil || song["songId"] != float64(97773) || song["songType"] != float64(13) {
				t.Fatalf("wrong target %v", p)
			}
			return `{"retCode":0,"result":{"songlist":[{"existed":0}]}}`
		default:
			t.Fatal(method)
			return ""
		}
	})
	s := &session{ID: "42", Key: "test"}
	for _, op := range []playlistOp{addFavorite, removeFavorite} {
		if _, err := s.writeTrack(t.Context(), ref("9876"), ref("mid"), 97773, op); err == nil {
			t.Fatal("wrote a normal playlist")
		}
		if _, err := s.writeTrack(t.Context(), ref("9877"), ref("mid"), 97773, op); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(methods, ",") != "AddSonglist,DelSonglist" {
		t.Fatal(methods)
	}
}

// A missing acknowledgement must trigger verification, not a second write or a false success.
func TestQQFavoriteAcknowledgement(t *testing.T) {
	var reply, mid string
	var writes, reads int
	mockMusicRPC(t, func(method string, p map[string]any) string {
		switch method {
		case "GetPlaylistByUin":
			return `{"v_playlist":[{"tid":9877,"dirId":201,"uin":"42"}]}`
		case "get_song_detail_yqq":
			return `{"track_info":{"id":97773,"mid":"mid","type":0}}`
		case "AddSonglist":
			writes++
			return reply
		case "CgiGetDiss":
			reads++
			return `{"total_song_num":1,"songlist":[{"id":97773,"mid":"` + mid + `","title":"test"}]}`
		}
		t.Fatal(method)
		return ""
	})
	s := &session{ID: "42", Key: "test"}
	for _, tc := range []struct {
		result, returned string
		ok, dup          bool
		checks           int
	}{
		{`{"result":{"songlist":[{"existed":0}]}}`, "", true, false, 0},
		{`{"result":{"songlist":[{"existed":1}]}}`, "", true, true, 0},
		{`{"result":{"songlist":[{"existed":0,"code":5}]}}`, "", false, false, 0},
		{`{"result":{"songlist":[{"existed":0,"songId":13}]}}`, "", false, false, 0},
		{`{}`, "mid", true, false, 1}, {`{}`, "other", false, false, 1},
	} {
		reply, mid = tc.result, tc.returned
		writes, reads = 0, 0
		dup, err := s.writeTrack(t.Context(), ref("9877"), ref("mid"), 97773, addFavorite)
		if (err == nil) != tc.ok || dup != tc.dup || writes != 1 || reads != tc.checks {
			t.Fatalf("%+v: dup=%t err=%v writes=%d reads=%d", tc, dup, err, writes, reads)
		}
	}
}
