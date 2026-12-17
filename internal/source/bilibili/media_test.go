package bilibili

import (
	"net/http"
	"net/url"
	"testing"
)

// A like is only the membership of the dedicated playlist, not a video's generic favorite state.
func TestLikeReadsDedicatedFolderMembership(t *testing.T) {
	c := newClient()
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/x/web-interface/view":
			return response(`{"code":0,"data":{"bvid":"BV1","aid":123,"title":"Song","owner":{"name":"Artist"}}}`), nil
		case "/x/v3/fav/folder/created/list-all":
			if r.URL.Query().Get("rid") != "123" {
				t.Fatalf("membership lookup omitted video aid: %v", r.URL.Query())
			}
			return response(`{"code":0,"data":{"list":[{"id":88,"title":"我喜欢的音乐","fav_state":1}]}}`), nil
		default:
			t.Fatalf("unexpected endpoint %s", r.URL)
			return nil, nil
		}
	})
	a := &Account{current: c}
	liked, err := a.IsVideoLiked(t.Context(), "BV1")
	if err != nil || !liked {
		t.Fatalf("liked=%v err=%v", liked, err)
	}
}

// Saving a Bilibili like updates its named folder using the video AID and folder ID in their distinct API fields.
func TestLikeAddsVideoToDedicatedFolder(t *testing.T) {
	c := newClient()
	u, _ := url.Parse(home)
	c.http.Jar.SetCookies(u, []*http.Cookie{{Name: "bili_jct", Value: "csrf-value", Path: "/", Secure: true}})
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/x/web-interface/view":
			return response(`{"code":0,"data":{"bvid":"BV1","aid":123,"title":"Song","owner":{"name":"Artist"}}}`), nil
		case "/x/v3/fav/folder/created/list-all":
			return response(`{"code":0,"data":{"list":[{"id":88,"title":"我喜欢的音乐"}]}}`), nil
		case "/x/v3/fav/resource/deal":
			if r.FormValue("rid") != "123" || r.FormValue("type") != "2" || r.FormValue("add_media_ids") != "88" || r.FormValue("csrf") != "csrf-value" {
				t.Fatalf("wrong add request: %v", r.Form)
			}
			return response(`{"code":0,"data":0}`), nil
		default:
			t.Fatalf("unexpected endpoint %s", r.URL)
			return nil, nil
		}
	})
	a := &Account{current: c}
	if err := a.LikeVideo(t.Context(), "BV1", true); err != nil {
		t.Fatal(err)
	}
}
