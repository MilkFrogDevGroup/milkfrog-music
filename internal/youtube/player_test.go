package youtube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A player response names its AAC stream, and the id it needs is picked out
// of the whole list.
func TestPlayerForPicksAAC(t *testing.T) {
	resetVisitor()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Write([]byte(`ytcfg: {"visitorData":"VISITOR123"}`))
		case "/player":
			if r.Header.Get("X-Goog-Visitor-Id") != "VISITOR123" {
				w.Write([]byte(`{"playabilityStatus":{"status":"LOGIN_REQUIRED","reason":"Sign in to confirm you're not a bot"}}`))
				return
			}
			w.Write([]byte(`{"playabilityStatus":{"status":"OK"},
				"videoDetails":{"title":"Summer","author":"Joe Hisaishi","lengthSeconds":"243"},
				"streamingData":{"adaptiveFormats":[
					{"itag":251,"url":"https://media.example/opus"},
					{"itag":139,"url":"https://media.example/139"},
					{"itag":140,"url":"https://media.example/140","mimeType":"audio/mp4"}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldPlayer, oldVisitor := playerEndpoint, visitorPage
	playerEndpoint, visitorPage = srv.URL+"/player", srv.URL+"/page"
	t.Cleanup(func() { playerEndpoint, visitorPage = oldPlayer, oldVisitor; resetVisitor() })

	p, err := PlayerFor(context.Background(), "abc")
	if err != nil {
		t.Fatal(err)
	}
	f, ok := p.AudioFormat()
	if !ok || f.Itag != 140 || f.URL != "https://media.example/140" {
		t.Fatalf("picked %+v", f)
	}
	if p.Title != "Summer" || p.Author != "Joe Hisaishi" || p.Duration != 243 {
		t.Fatalf("details came back as %+v", p)
	}
}

// A video that refuses playback says why, and one without an AAC stream says
// that instead of handing back an undecodable file.
func TestPlayerForRefusals(t *testing.T) {
	resetVisitor()
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/page" {
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	oldPlayer, oldVisitor := playerEndpoint, visitorPage
	playerEndpoint, visitorPage = srv.URL+"/player", srv.URL+"/page"
	t.Cleanup(func() { playerEndpoint, visitorPage = oldPlayer, oldVisitor; resetVisitor() })

	body = `{"playabilityStatus":{"status":"LOGIN_REQUIRED","reason":"Sign in to confirm you're not a bot"}}`
	if _, err := PlayerFor(context.Background(), "abc"); err == nil {
		t.Fatal("a refused video was accepted")
	}
	body = `{"playabilityStatus":{"status":"OK"},"streamingData":{"adaptiveFormats":[{"itag":251,"url":"https://media.example/opus"}]}}`
	p, err := PlayerFor(context.Background(), "abc")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.AudioFormat(); ok {
		t.Fatal("an opus-only video reported an AAC format")
	}
}
