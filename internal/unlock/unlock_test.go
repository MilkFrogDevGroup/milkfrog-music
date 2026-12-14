package unlock

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// The closest of what a platform offers is the original, not a karaoke
// take, a live one, or another artist's cover of it.
func TestScorePicksTheOriginal(t *testing.T) {
	q := Query{Name: "富士山下", Artists: []string{"陈奕迅"}, Duration: 259 * time.Second}
	original := candidate{name: "富士山下", artist: "陈奕迅", duration: 259 * time.Second}
	karaoke := candidate{name: "富士山下 (KTV版伴奏)", artist: "陈奕迅", duration: 259 * time.Second}
	live := candidate{name: "富士山下 (Live)", artist: "陈奕迅", duration: 298 * time.Second}
	cover := candidate{name: "富士山下", artist: "华语群星", duration: 264 * time.Second}

	want, ok := scoreCandidate(q, original)
	if !ok {
		t.Fatal("the original did not match")
	}
	for name, c := range map[string]candidate{"karaoke": karaoke, "live": live, "cover": cover} {
		if score, ok := scoreCandidate(q, c); ok && score >= want {
			t.Errorf("%s scored %.2f, the original %.2f", name, score, want)
		}
	}
}

// Kuwo's River accompaniment must not outrank the vocal original just because its duration is closer.
func TestScoreSeparatesVocalAndAccompaniment(t *testing.T) {
	q := Query{Name: "River", Artists: []string{"Anonymouz"}, Duration: 197997 * time.Millisecond}
	vocal := candidate{name: "River", artist: "Anonymouz", duration: 197 * time.Second}
	if _, ok := scoreCandidate(q, vocal); !ok {
		t.Fatal("the vocal original did not match")
	}
	requested := q
	requested.Name = "River (Instrumental)"
	if _, ok := scoreCandidate(requested, vocal); ok {
		t.Error("matched the vocal original for the requested accompaniment")
	}
	for _, name := range []string{
		"River (Instrumental)", "River - Off Vocal", "River【Ｏｆｆ‑Ｖｏｃａｌ】", "River (Karaoke Version)", "River (伴奏)",
	} {
		t.Run(name, func(t *testing.T) {
			c := candidate{name: name, artist: "Anonymouz", duration: 198 * time.Second}
			if _, ok := scoreCandidate(q, c); ok {
				t.Error("matched an accompaniment for the vocal original")
			}
			if _, ok := scoreCandidate(requested, c); !ok {
				t.Error("did not match the requested accompaniment")
			}
		})
	}
}

// A song of the same name by another artist, and one much longer or
// shorter, are another song.
func TestScoreRejectsAnotherSong(t *testing.T) {
	q := Query{Name: "晴天", Artists: []string{"周杰伦"}, Duration: 269 * time.Second}
	for _, c := range []candidate{
		{name: "晴天", artist: "五月天", duration: 269 * time.Second},
		{name: "晴天", artist: "周杰伦", duration: 400 * time.Second},
		{name: "七里香", artist: "周杰伦", duration: 269 * time.Second},
	} {
		if score, ok := scoreCandidate(q, c); ok {
			t.Errorf("%q by %s scored %.2f", c.name, c.artist, score)
		}
	}
}

// A duet's song still matches when the platform credits more artists, and
// a title's version in brackets or after a dash does not hide the song.
func TestScoreTakesTheVersionOut(t *testing.T) {
	q := Query{Name: "富士山下", Artists: []string{"陈奕迅"}, Duration: 259 * time.Second}
	if _, ok := scoreCandidate(q, candidate{name: "富士山下-《爱情转移》粤语版", artist: "陈奕迅&华语群星", duration: 259 * time.Second}); !ok {
		t.Error("the Cantonese version did not match")
	}
	if _, ok := scoreCandidate(q, candidate{name: "富士山下 (粤语版)", artist: "陈奕迅", duration: 259 * time.Second}); !ok {
		t.Error("the Cantonese version in brackets did not match")
	}
}

type fakeSource struct {
	candidates []candidate
	fail       map[string]bool // ids whose stream fails
}

func (f fakeSource) name() string { return "fake" }

func (f fakeSource) search(context.Context, Query) ([]candidate, error) {
	return f.candidates, nil
}

func (f fakeSource) stream(_ context.Context, c candidate, _ bool) (*Stream, error) {
	if f.fail[c.id] {
		return nil, ErrNotFound
	}
	return &Stream{URL: "https://example.com/" + c.id, Type: "mp3", Level: "exhigh", Size: 1 << 20}, nil
}

// The closest candidate whose stream fails, as a preview does, gives way
// to the next.
func TestFindFallsBackToTheNext(t *testing.T) {
	f := fakeSource{
		candidates: []candidate{
			{id: "preview", name: "晴天", artist: "周杰伦", duration: 269 * time.Second, score: 1},
			{id: "full", name: "晴天", artist: "周杰伦", duration: 269 * time.Second, score: 0.9},
		},
		fail: map[string]bool{"preview": true},
	}
	st, err := find(context.Background(), Query{Name: "晴天"}, "exhigh", []source{f})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(st.URL, "/full") || st.Source != "fake" {
		t.Errorf("got %+v", st)
	}
}

// Kuwo lists its search results in the second content block, with the
// entities its names carry escaped.
func TestKuwoSearchParsesResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Query().Get("all"), "富士山下") {
			t.Errorf("searched %q", r.URL.RawQuery)
		}
		fmt.Fprint(w, `{"content":[{"interestpage":{}},{"musicpage":{"abslist":[`+
			`{"SONGNAME":"富士山下","ARTIST":"陈奕迅","ALBUM":"What's Going On...?","DURATION":"259","MUSICRID":"MUSIC_317730"},`+
			`{"SONGNAME":"富士山下&nbsp;(Live)","ARTIST":"陈奕迅","ALBUM":"","DURATION":"298","MUSICRID":"MUSIC_818411"}`+
			`]}}]}`)
	}))
	defer srv.Close()
	old := kuwoSearchBase
	kuwoSearchBase = srv.URL + "/?all="
	defer func() { kuwoSearchBase = old }()

	found, err := kuwo{}.search(context.Background(), Query{Name: "富士山下", Artists: []string{"陈奕迅"}, Duration: 259 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].id != "317730" || found[0].name != "富士山下" || found[0].duration != 259*time.Second {
		t.Fatalf("got %+v", found)
	}
}

// audioServer serves a stream of size bytes, as Kuwo's CDN does, and its
// URL as the mobile API's answer for a song.
func audioServer(t *testing.T, format, contentType string, head []byte, size int64) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mobi" {
			bitrate := "320"
			if format == "flac" {
				bitrate = "2000"
			}
			fmt.Fprintf(w, "format=%s\nbitrate=%s\nurl=%s/audio\nsig=1\nrid=1\ntype=0\n", format, bitrate, srv.URL)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-15/%d", size))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(head)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Kuwo's mobile answer gives the song's URL, whole: a 320k mp3 of the
// length its headers say.
func TestKuwoStreamResolvesMP3(t *testing.T) {
	srv := audioServer(t, "mp3", "audio/mpeg", []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), 10_367_741)
	old, oldClient := kuwoMobiBase, unlockClient
	kuwoMobiBase, unlockClient = srv.URL+"/mobi?q=", srv.Client()
	defer func() { kuwoMobiBase, unlockClient = old, oldClient }()

	st, err := kuwo{}.stream(context.Background(), candidate{id: "317730", duration: 259 * time.Second}, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Type != "mp3" || st.Level != "exhigh" || st.Size != 10_367_741 || st.Bitrate != 320000 {
		t.Errorf("got %+v", st)
	}
	if !strings.HasPrefix(st.URL, "https://") {
		t.Errorf("URL %q is not https", st.URL)
	}
}

// A lossless song comes back as flac, and stands for the lossless level.
func TestKuwoStreamResolvesFLAC(t *testing.T) {
	srv := audioServer(t, "flac", "audio/x-flac", []byte("fLaC\x00\x00\x00\x22"), 27_911_997)
	old, oldClient := kuwoMobiBase, unlockClient
	kuwoMobiBase, unlockClient = srv.URL+"/mobi?q=", srv.Client()
	defer func() { kuwoMobiBase, unlockClient = old, oldClient }()

	st, err := kuwo{}.stream(context.Background(), candidate{id: "317730", duration: 259 * time.Second}, true)
	if err != nil {
		t.Fatal(err)
	}
	if st.Type != "flac" || st.Level != "lossless" || st.Size != 27_911_997 {
		t.Errorf("got %+v", st)
	}
}

// Kuwo serves the first seconds of a song it has no rights to: far less
// than its bitrate says, which is no song.
func TestKuwoStreamRejectsPreview(t *testing.T) {
	srv := audioServer(t, "mp3", "audio/mpeg", []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), 181_521)
	old, oldClient := kuwoMobiBase, unlockClient
	kuwoMobiBase, unlockClient = srv.URL+"/mobi?q=", srv.Client()
	defer func() { kuwoMobiBase, unlockClient = old, oldClient }()

	if st, err := (kuwo{}).stream(context.Background(), candidate{id: "317730", duration: 259 * time.Second}, false); err == nil {
		t.Errorf("took a preview: %+v", st)
	}
}

// A page where a song should be is no stream.
func TestKuwoStreamRejectsAPage(t *testing.T) {
	srv := audioServer(t, "mp3", "text/html", []byte("<html>no</html>"), 100)
	old, oldClient := kuwoMobiBase, unlockClient
	kuwoMobiBase, unlockClient = srv.URL+"/mobi?q=", srv.Client()
	defer func() { kuwoMobiBase, unlockClient = old, oldClient }()

	if _, err := (kuwo{}).stream(context.Background(), candidate{id: "317730", duration: 259 * time.Second}, false); err == nil {
		t.Error("took a page for a song")
	}
}

// Find says ErrNotFound when no platform has the song, rather than an
// error of its own.
func TestFindNotFound(t *testing.T) {
	_, err := find(context.Background(), Query{Name: "没有这首歌"}, "exhigh", []source{fakeSource{}})
	if err != ErrNotFound {
		t.Errorf("got %v", err)
	}
}

// LIVE=1 go test ./internal/unlock -run TestFindLive -v
func TestFindLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE to search the platforms")
	}
	for _, q := range []Query{
		{Name: "富士山下", Artists: []string{"陈奕迅"}, Duration: 259 * time.Second},
		{Name: "晴天", Artists: []string{"周杰伦"}, Duration: 269 * time.Second},
	} {
		for _, level := range []string{"exhigh", "lossless"} {
			st, err := Find(q, level, Options{})
			if err != nil {
				t.Errorf("%s at %s: %v", q.Name, level, err)
				continue
			}
			t.Logf("%s at %s: %s %s %d bytes, %s", q.Name, level, st.Type, st.Level, st.Size, st.URL)
		}
	}
}

// A version in brackets, one bracket within another, and one never
// closed do not hide the song.
func TestTitlePartsDropBrackets(t *testing.T) {
	for title, want := range map[string]string{
		"晴天 (Live [Remastered])": "晴天",
		"晴天（Live）":               "晴天",
		"晴天 (Live":               "晴天",
	} {
		if got := strings.Join(titleParts(title), ""); got != want {
			t.Errorf("%q: %q", title, got)
		}
	}
}

// LIVE=1 go test ./internal/unlock -run TestFindFallsThroughToYouTube -v
//
// When the other platforms have no match, Find goes on to YouTube.
func TestFindFallsThroughToYouTube(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE to search the platforms")
	}
	st, err := Find(Query{Name: "Me at the zoo", Duration: 19 * time.Second}, "exhigh",
		Options{YouTube: true, Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(st.Path)
	if st.Source != "youtube" || st.Path == "" {
		t.Fatalf("got %+v", st)
	}
	t.Logf("%s %s %d bytes", st.Type, st.Level, st.Size)
}

// Script variants used to hide the original recording even when the Japanese title matched exactly.
func TestCatalogueHanVariants(t *testing.T) {
	for _, pair := range [][2]Query{
		{{Name: "あなたがいた森 (你所在的森林)", Artists: []string{"树海"}, Duration: 299 * time.Second}, {Name: "あなたがいた森", Artists: []string{"樹海", "じゅかい", "Jyukai"}, Duration: 299800 * time.Millisecond}},
		{{Name: "你不是一个人", Artists: []string{"张信哲"}, Duration: 264 * time.Second}, {Name: "你不是一個人", Artists: []string{"張信哲"}, Duration: 265 * time.Second}},
	} {
		a, b := pair[0], pair[1]
		if _, ok := RecordingMatch(a, b); !ok {
			t.Errorf("missed %s", a.Name)
		}
		if _, ok := RecordingMatch(b, a); !ok {
			t.Errorf("missed reverse %s", b.Name)
		}
		for _, suffix := range []string{" (Instrumental)", " (現場)", " (Remix)", " (翻唱)"} {
			other := b
			other.Name += suffix
			if _, ok := RecordingMatch(a, other); ok {
				t.Errorf("wrong version %s", other.Name)
			}
		}
		other := b
		other.Duration += 10 * time.Second
		if _, ok := RecordingMatch(a, other); ok {
			t.Errorf("wrong duration %s", other.Name)
		}
	}
	if sameCatalogueName("樹の海", "树の海") || sameCatalogueName("舊都", "旧都") {
		t.Fatal("folded Japanese text without sufficient Chinese evidence")
	}
}
