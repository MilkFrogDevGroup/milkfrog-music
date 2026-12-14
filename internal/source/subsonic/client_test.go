package subsonic

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	s "milkfrog-music/internal/source"
)

// Standard servers can omit extensions and must never receive the plaintext password.
func TestStandard(t *testing.T) {
	var salt string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if strings.Contains(r.URL.String(), "testpass") {
			t.Error("exposed password")
		}
		switch r.URL.Path {
		case "/base/rest/getOpenSubsonicExtensions.view":
			http.NotFound(w, r)
		case "/base/rest/ping.view", "/base/rest/search3.view":
			if q.Get("s") == salt || q.Get("t") == "" || q.Get("u") != "user" {
				t.Error("bad auth")
			}
			salt = q.Get("s")
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[{"id":"007-A","title":"Song"}]}}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	cfg, e := Probe(ctx, Config{ID: NewID(), Name: "demo", Username: "user", Base: server.URL + "/base/rest/", AllowHTTP: true}, "testpass")
	if e != nil {
		t.Fatal(e)
	}
	c := New(cfg, "testpass")
	defer c.Close()
	r, e := c.Search(ctx, s.SearchRequest{Query: "song"})
	if e != nil || len(r.Tracks) != 1 || r.Tracks[0].Ref != c.ref("007-A") {
		t.Fatal(e, r)
	}
}

// A revoked API key stops further requests, including on HTTP 200 failures.
func TestRevokedKey(t *testing.T) {
	n := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		q := r.URL.Query()
		if q.Get("apiKey") == "" || q.Has("u") || q.Has("s") || q.Has("t") {
			t.Error("mixed credentials")
		}
		fmt.Fprint(w, `{"subsonic-response":{"status":"failed","error":{"code":44}}}`)
	}))
	defer server.Close()
	c := New(Config{ID: NewID(), Base: server.URL, AllowHTTP: true, Key: true}, "test")
	defer c.Close()
	for range 2 {
		if _, e := c.GetTrack(context.Background(), c.ref("song")); e == nil {
			t.Fatal("accepted revoked key")
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
}

// A disposable Navidrome library exercises real Subsonic reads and writes with duplicate entries.
func TestDisposableNavidrome(t *testing.T) {
	dir := os.Getenv("MILKFROG_NAVIDROME_FIXTURE")
	if dir == "" {
		t.Skip()
	}
	pw, e := os.ReadFile(dir + "/pw")
	if e != nil {
		t.Fatal(e)
	}
	key := strings.TrimSpace(string(pw))
	ctx := context.Background()
	cfg, e := Probe(ctx, Config{ID: NewID(), Name: "demo", Username: "frog", Base: "http://127.0.0.1:19483/demo", AllowHTTP: true}, key)
	if e != nil {
		t.Fatal(e)
	}
	c := New(cfg, key)
	defer c.Close()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	v, e := c.Search(ctx, s.SearchRequest{Query: "Frog"})
	check(e)
	if len(v.Tracks) == 0 {
		t.Fatal("no results")
	}
	tr := v.Tracks[0]
	r := tr.Ref
	_, e = c.GetArtist(ctx, tr.Artists[0].Ref)
	check(e)
	_, e = c.GetAlbum(ctx, tr.Album.Ref, s.PageRequest{})
	check(e)
	_, e = c.GetRecommend(ctx, s.RecommendRequest{})
	check(e)
	l, e := c.GetLyric(ctx, r)
	check(e)
	if len(l.Lines) == 0 {
		t.Fatal("missing lyrics")
	}
	for _, op := range []string{"stream", "download", "transcode"} {
		u := c.resource("stream", r.ID)
		if op == "download" {
			u = c.resource(op, r.ID)
		}
		if op == "transcode" {
			u += "&format=mp3&maxBitRate=128&timeOffset=2"
		}
		req, _ := http.NewRequest("GET", u, nil)
		if op == "stream" {
			req.Header.Set("Range", "bytes=0-2047")
		}
		res, e := c.media(req)
		check(e)
		b, e := io.ReadAll(res.Body)
		res.Body.Close()
		check(e)
		if len(b) < 128 || op == "stream" && res.StatusCode != 206 || op == "download" && string(b[:4]) != "fLaC" {
			t.Fatal(op, len(b))
		}
		t.Log(op, res.StatusCode, len(b), res.Header.Get("Content-Type"))
	}
	pl, e := c.CreatePlaylist(ctx, s.CreatePlaylistRequest{Title: "Frog Test"})
	check(e)
	defer c.DeletePlaylist(ctx, pl.Ref)
	check(c.Edit(ctx, pl.Ref, "Frog 2", "Test"))
	check(c.AddTracks(ctx, pl.Ref, []s.Ref{r, r}))
	if c.RemoveAt(ctx, pl.Ref, []s.Ref{r}, []int{0}) == nil {
		t.Fatal("stale deletion")
	}
	check(c.RemoveAt(ctx, pl.Ref, []s.Ref{r, r}, []int{1}))
	d, e := c.GetPlaylist(ctx, pl.Ref, s.PageRequest{})
	check(e)
	if len(d.TrackRefs) != 1 {
		t.Fatal(d.TrackRefs)
	}
	check(c.SetTrackLiked(ctx, r, true))
	check(c.SetTrackLiked(ctx, r, false))
	check(c.ReportPlayback(ctx, s.PlaybackReport{Track: r, Source: c.ID()}))
}

// Enhanced cue times must follow the main lyric offset and only matching translation lines may attach.
func TestEnhancedTiming(t *testing.T) {
	c := New(Config{ID: NewID()}, "test")
	defer c.Close()
	v, e := c.decode("getLyricsBySongId", strings.NewReader(`{"subsonic-response":{"status":"ok","lyricsList":{"structuredLyrics":[{"kind":"main","synced":true,"offset":100,"line":[{"start":1100,"value":"A B"}],"cueLine":[{"index":0,"value":"A B","cue":[{"start":1100,"value":"A "},{"start":1450,"end":1700,"value":"B"}]}]},{"kind":"translation","lang":"zh","synced":true,"line":[{"start":1000,"value":"甲乙"},{"start":2000,"value":"丙"}]}]}}}`))
	if e != nil {
		t.Fatal(e)
	}
	l := new(s.Lyric)
	structured(l, v.LyricsList.StructuredLyrics)
	if !l.HasWordTiming || !l.HasTranslation || len(l.Lines) != 1 || l.Lines[0].Translation != "甲乙" || len(l.Lines[0].Words) != 2 || l.Lines[0].Words[0].End.Milliseconds() != 1350 || l.Lines[0].Words[1].End.Milliseconds() != 1600 {
		t.Fatal(l)
	}
}

// A server redirect must not expose authentication parameters to another origin.
func TestMediaRedirect(t *testing.T) {
	dst := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("redirect followed") }))
	defer dst.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, dst.URL, 302) }))
	defer srv.Close()
	c := New(Config{ID: NewID(), Base: srv.URL, AllowHTTP: true, Key: true}, "test-secret")
	defer c.Close()
	req, _ := http.NewRequest("GET", c.cover("A?B#C"), nil)
	if _, e := c.media(req); e == nil || strings.Contains(e.Error(), "test-secret") || strings.Contains(e.Error(), srv.URL) {
		t.Fatal("redirect did not fail privately")
	}
}

// A key-only player must discover the logged-in account and read songs and artwork without exposing its key.
func TestDisposableNavidromeKey(t *testing.T) {
	dir := os.Getenv("MILKFROG_NAVIDROME_FIXTURE")
	if dir == "" {
		t.Skip()
	}
	b, err := os.ReadFile(dir + "/fixture-key")
	if os.IsNotExist(err) {
		t.Skip("optional player key missing")
	}
	if err != nil {
		t.Fatal(err)
	}
	key := strings.TrimSpace(string(b))
	ctx := context.Background()
	cfg, e := Probe(ctx, Config{ID: NewID(), Name: "demo", Base: "http://127.0.0.1:19483/demo/rest/", Key: true, AllowHTTP: true}, key)
	if e != nil {
		t.Fatal(e)
	}
	if cfg.Username != "frog" {
		t.Fatal("tokenInfo did not identify the owner")
	}
	c := New(cfg, key)
	defer c.Close()
	v, e := c.Search(ctx, s.SearchRequest{Query: "Frog"})
	if e != nil || len(v.Tracks) == 0 {
		t.Fatal("key search failed", e)
	}
	tr := v.Tracks[0]
	info, e := c.GetStreamURL(ctx, s.StreamRequest{Track: tr.Ref})
	if e != nil {
		t.Fatal(e)
	}
	if tr.CoverURL == "" {
		t.Fatal("fixture album has no cover")
	}
	for _, u := range []string{info.URL, tr.CoverURL + "&size=128"} {
		if !strings.HasPrefix(u, "milkfrog://") || strings.Contains(u, key) || strings.Contains(u, cfg.Base) {
			t.Fatal("resource exposed private configuration")
		}
		req, e := http.NewRequest("GET", u, nil)
		if e != nil {
			t.Fatal(e)
		}
		res, e := c.media(req)
		if e != nil {
			t.Fatal(e)
		}
		n, e := io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if e != nil || n < 100 {
			t.Fatal(n, e)
		}
		t.Log(res.Header.Get("Content-Type"), n)
	}
}
