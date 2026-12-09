package player

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

// A song NetEase only previews plays from another platform when unlocking
// is on, and stays unplayable when it is off.
func TestOpenUnlocksASongNetEaseLocks(t *testing.T) {
	audio, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(audio)))
		w.Write(audio)
	}))
	defer srv.Close()

	oldURL, oldFind := songURL, findStream
	defer func() { songURL, findStream = oldURL, oldFind }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, netease.ErrUnavailable
	}
	asked := 0
	findStream = func(_ context.Context, q unlock.Query, level string, opts unlock.Options) (*unlock.Stream, error) {
		asked++
		if q.Name != "富士山下" || len(q.Artists) != 1 || q.Artists[0] != "陈奕迅" || q.Duration.Milliseconds() != 20000 {
			t.Errorf("asked for %+v", q)
		}
		return &unlock.Stream{URL: srv.URL, Type: "mp3", Size: int64(len(audio)), Level: "exhigh"}, nil
	}
	// The search that gave the track may not say it is VIP: NetEase
	// refusing it is what asks for another platform.
	tr := netease.Track{ID: 1, Name: "富士山下", Artists: []netease.Artist{{Name: "陈奕迅"}}, Duration: 20000}

	p := New(func(func()) {})
	p.Unlock = func() bool { return true }
	info, s, err := p.open(tr, "exhigh")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if info.Level != "exhigh" || asked != 1 {
		t.Errorf("got %+v after %d asks", info, asked)
	}

	p.Unlock = func() bool { return false }
	if _, _, err := p.open(tr, "exhigh"); !errors.Is(err, netease.ErrUnavailable) {
		t.Errorf("with unlocking off: %v", err)
	}
}

// LIVE=1 go test ./internal/player -run TestUnlockedStreamPlays -v
//
// What unlocking finds plays through the player's own downloader and
// decoder, not only through a range request.
func TestUnlockedStreamPlays(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE to play from the platforms")
	}
	st, err := unlock.Find(unlock.Query{Name: "富士山下", Artists: []string{"陈奕迅"}, Duration: 259 * time.Second}, "exhigh", unlock.Options{})
	if err != nil {
		t.Fatal(err)
	}
	dl := startDownload(st.URL, st.Size, nil, nil)
	defer dl.Close()
	s, err := openStream(dl, 259000)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	buf := make([]float32, 8192)
	var peak float32
	total := 0
	// A few seconds in, past the encoder's silence and the intro.
	for range 20 {
		n, err := s.Read(buf)
		if n == 0 && err != nil {
			break
		}
		total += n
		for _, v := range buf[:n] {
			if v > peak {
				peak = v
			} else if -v > peak {
				peak = -v
			}
		}
	}
	if peak < 0.05 {
		t.Errorf("decoded %d samples, peak %.3f: silence", total, peak)
	}
	t.Logf("%s %s: %d samples, peak %.2f", st.Type, st.Level, total, peak)
}

// A source that fetched the song to a file plays it, and the file goes
// when nothing reads it.
func TestOpenPlaysAFetchedFile(t *testing.T) {
	audio, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "song.mp3")
	if err := os.WriteFile(path, audio, 0o600); err != nil {
		t.Fatal(err)
	}
	oldURL, oldFind := songURL, findStream
	defer func() { songURL, findStream = oldURL, oldFind }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, netease.ErrUnavailable
	}
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		return &unlock.Stream{Path: path, Type: "mp3", Level: "exhigh", Size: int64(len(audio))}, nil
	}
	p := New(func(func()) {})
	p.Unlock = func() bool { return true }
	info, s, err := p.open(netease.Track{ID: 1, Name: "富士山下", Duration: 20000}, "exhigh")
	if err != nil {
		t.Fatal(err)
	}
	if info.Path != path || info.Type != "mp3" {
		t.Errorf("got %+v", info)
	}
	s.Close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the fetched file stayed")
	}
}

// With a cache, the fetched file is kept there, and plays again without
// asking the source.
func TestOpenKeepsAFetchedFile(t *testing.T) {
	audio, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "song.mp3")
	if err := os.WriteFile(path, audio, 0o600); err != nil {
		t.Fatal(err)
	}
	oldURL, oldFind := songURL, findStream
	defer func() { songURL, findStream = oldURL, oldFind }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return nil, netease.ErrUnavailable
	}
	asked := 0
	findStream = func(context.Context, unlock.Query, string, unlock.Options) (*unlock.Stream, error) {
		asked++
		return &unlock.Stream{Path: path, Type: "mp3", Level: "exhigh", Size: int64(len(audio))}, nil
	}
	p := New(func(func()) {})
	p.Unlock = func() bool { return true }
	p.Cache = NewCache(dir, 1<<30)
	tr := netease.Track{ID: 1, Name: "富士山下", Duration: 20000}

	_, s, err := p.open(tr, "exhigh")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	kept := filepath.Join(dir, "1-exhigh.mp3")
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("not kept: %v", err)
	}
	_, s, err = p.open(tr, "exhigh")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if asked != 1 {
		t.Errorf("asked the source %d times", asked)
	}
}

// The cache counts and prunes only its own songs, not a file a source
// fetched beside them, which is not yet one.
func TestCacheIgnoresFetchedFiles(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir, 1<<20)
	for name, size := range map[string]int{"1-exhigh.mp3": 10, "yt-123.mp3": 20} {
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := c.Size(); got != 10 {
		t.Errorf("counted %d bytes", got)
	}
}
