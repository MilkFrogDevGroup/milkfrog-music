package bilibili

import (
	"context"
	"encoding/base64"
	"errors"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"milkfrog-music/internal/source"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
func response(text string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(text)), ContentLength: int64(len(text))}
}

// A verification challenge is not an empty search result, and a rejected session must stop further lookups.
func TestSearchAndExpiry(t *testing.T) {
	c := newClient()
	c.key = strings.Repeat("A", 32)
	a := &Account{current: c}
	calls := 0
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		q := r.URL.Query()
		if q.Get("keyword") != "火葬 yorushika" || len(q.Get("w_rid")) != 32 || q.Get("wts") == "" || !strings.Contains(r.URL.RawQuery, "%20") {
			t.Fatal("wrong search parameters")
		}
		switch calls {
		case 1:
			return response(`{"code":0,"data":{"result":[{"bvid":"BV1","title":"<em>火葬</em> &amp; MV","duration":"3:03","page":"2"}]}}`), nil
		case 2:
			return response(`{"code":0,"data":{"v_voucher":"challenge"}}`), nil
		default:
			return response(`{"code":-101}`), nil
		}
	})
	rows, err := a.Search(t.Context(), "火葬 yorushika")
	if err != nil || len(rows) != 1 || rows[0].Title != "火葬 & MV" || rows[0].BVID != "BV1" || rows[0].Page != "2" {
		t.Fatal(rows, err)
	}
	for _, want := range []error{ErrVerify, ErrLogin, ErrLogin} {
		if _, err := a.Search(t.Context(), "火葬 yorushika"); !errors.Is(err, want) {
			t.Fatal(err)
		}
	}
	if calls != 3 || a.HasSession() || !a.Expired() {
		t.Fatal("expired session reused")
	}
}

// Refuse preview audio and remove short responses before trying a backup CDN with no account cookies.
func TestAudioBackup(t *testing.T) {
	c := newClient()
	c.key = strings.Repeat("x", 32)
	a := &Account{current: c}
	dir := t.TempDir()
	preview := true
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("cid") != "5" {
			t.Fatal("wrong part")
		}
		if preview {
			return response(`{"code":0,"data":{"is_preview":1}}`), nil
		}
		return response(`{"code":0,"data":{"dash":{"audio":[{"codecs":"mp4a.40.2","baseUrl":"https://a.bilivideo.com/a","backupUrl":["https://b.bilivideo.com/b"],"bandwidth":185000}]}}}`), nil
	})
	old := mediaClient
	defer func() { mediaClient = old }()
	calls := 0
	mediaClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Cookie") != "" || r.Referer() != home {
			t.Fatal("unsafe media request")
		}
		res := response("0000ftyp" + strings.Repeat("x", 2048))
		if calls == 1 {
			res.ContentLength++
		}
		return res, nil
	})}
	play := func() error { _, _, _, err := a.Audio(t.Context(), "BV1", Part{CID: 5}, dir, nil, nil); return err }
	if !errors.Is(play(), ErrUnavailable) || calls != 0 {
		t.Fatal("accepted preview")
	}
	preview = false
	if err := play(); err != nil {
		t.Fatal(err)
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 || calls != 2 {
		t.Fatal("incomplete transfer retained", calls, len(files))
	}
}

// Obtain a disposable QR and check the waiting state without storing any user data.
func TestLiveBiliChallenge(t *testing.T) {
	if os.Getenv("LIVE_BILIBILI") == "" {
		t.Skip("set LIVE_BILIBILI to contact Bilibili")
	}
	a := &Account{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ch, err := a.Begin(ctx, source.AuthQRCode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(ch.Payload))); err != nil {
		t.Fatal(err)
	}
	result, err := a.Poll(ctx, ch.ID)
	if err != nil || result.State != source.AuthPending {
		t.Fatal("QR not waiting", err)
	}
}

// Collected folders and video pages have separate pagination and must keep the selected folder's identity.
func TestFavoritesPagination(t *testing.T) {
	c := newClient()
	c.user.Ref.ID = "44"
	a := Account{current: c}
	c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if q.Get("pn") != "2" {
			t.Fatal("lost pagination")
		}
		if strings.HasSuffix(r.URL.Path, "collected/list") {
			if q.Get("up_mid") != "44" {
				t.Fatal("wrong user")
			}
			return response(`{"code":0,"data":{"list":[{"id":78,"title":"music","media_count":55}],"has_more":true}}`), nil
		}
		if q.Get("media_id") != "78" || q.Get("order") != "mtime" {
			t.Fatal("wrong collection or ordering")
		}
		return response(`{"code":0,"data":{"medias":[{"bvid":"BV777","type":2,"page":3,"upper":{"name":"artist"}}],"has_more":false}}`), nil
	})
	folders, more, err := a.Folders(t.Context(), true, 2)
	if err != nil || !more || len(folders) != 1 || folders[0].ID != 78 || folders[0].Count != 55 {
		t.Fatal(folders, err)
	}
	videos, more, err := a.Favorites(t.Context(), "78", 2)
	if err != nil || more || len(videos) != 1 || videos[0].Page != 3 || videos[0].BVID != "BV777" {
		t.Fatal(videos, err)
	}
}
