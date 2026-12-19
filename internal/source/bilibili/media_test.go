package bilibili

import (
	"net/http"
	"net/url"
	"testing"

	"milkfrog-music/internal/source"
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

// A collected folder list keeps 合集 seasons addressable by creator and drops withdrawn entries.
func TestCollectedFoldersKeepSeasons(t *testing.T) {
	c := newClient()
	c.user = source.User{Ref: source.Ref{Source: source.SourceBilibili, ID: "42"}}
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/x/v3/fav/folder/collected/list" {
			t.Fatalf("unexpected endpoint %s", r.URL)
		}
		if q := r.URL.Query(); q.Get("up_mid") != "42" || q.Get("platform") != "web" {
			t.Fatalf("wrong collected query: %v", q)
		}
		return response(`{"code":0,"data":{"has_more":true,"list":[{"id":9465322,"fid":0,"mid":3747575452667567,"type":21,"state":0,"title":"电网深处","media_count":17,"upper":{"name":"频谱之外"}},{"id":1513762000,"fid":15137620,"mid":426949000,"type":11,"state":0,"attr":22,"title":"色差即坏苹果001宇宙","media_count":138},{"id":1291813,"fid":0,"mid":0,"type":21,"state":1,"attr":1,"title":"该合集已失效","media_count":0}]}}`), nil
	})
	got, more, err := (&Account{current: c}).Folders(t.Context(), true, 1)
	if err != nil || !more || len(got) != 2 {
		t.Fatalf("got %v more=%v err=%v", got, more, err)
	}
	if !got[0].Season() || got[0].Mid != 3747575452667567 || got[0].Upper.Name != "频谱之外" {
		t.Fatalf("season metadata lost: %+v", got[0])
	}
	if got[1].Season() || got[1].ID != 1513762000 {
		t.Fatalf("ordinary collected folder changed: %+v", got[1])
	}
}

// A collected 合集 is read from its creator's season endpoint, one page at a time, in seconds.
func TestSeasonArchivesPagesThroughSeason(t *testing.T) {
	c := newClient()
	c.user = source.User{Ref: source.Ref{Source: source.SourceBilibili, ID: "42"}}
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/x/polymer/web-space/seasons_archives_list" {
			t.Fatalf("a season must not be fetched as a favourite folder: %s", r.URL)
		}
		q := r.URL.Query()
		if q.Get("mid") != "3747575452667567" || q.Get("season_id") != "9465322" || q.Get("page_num") != "1" || q.Get("page_size") != "20" {
			t.Fatalf("wrong season query: %v", q)
		}
		return response(`{"code":0,"data":{"archives":[{"aid":1,"bvid":"BV1aa","title":"第一集 &amp; 开场","pic":"https://i0.hdslb.com/a.jpg","duration":527},{"aid":2,"bvid":"","title":"已删除","duration":10}],"page":{"page_num":1,"page_size":20,"total":21}}}`), nil
	})
	got, more, err := (&Account{current: c}).SeasonArchives(t.Context(), 3747575452667567, 9465322, 1)
	if err != nil || !more || len(got) != 1 {
		t.Fatalf("got %v more=%v err=%v", got, more, err)
	}
	v := got[0]
	if v.BVID != "BV1aa" || v.Title != "第一集 & 开场" || v.Type != 2 || v.Duration != 527 || v.Cover != "https://i0.hdslb.com/a.jpg" {
		t.Fatalf("archive mapped wrongly: %+v", v)
	}
}
