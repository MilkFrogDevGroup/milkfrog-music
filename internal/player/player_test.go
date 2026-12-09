package player

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

func TestPlayEmptyQueue(t *testing.T) {
	p := &Player{at: -1}
	p.PlayQueue(nil, 0) // an empty playlist's play button
	if p.Current() != nil {
		t.Error("playing from an empty queue")
	}
}

// silence is a long song of nothing.
type silence struct{}

func (silence) SampleRate() int               { return 48000 }
func (silence) Channels() int                 { return 2 }
func (silence) Len() int64                    { return 48000 * 600 }
func (silence) SetPosition(int64) error       { return nil }
func (silence) Read(b []float32) (int, error) { clear(b); return len(b), nil }

// posted collects what the player posts to the main thread, for the test
// to run there.
func posted() (chan func(), *Player) {
	ch := make(chan func(), 16)
	p := New(func(fn func()) { ch <- fn })
	p.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 600000}})
	out := audio.NewPlayer(silence{})
	out.SetVolume(0)
	out.Play()
	p.Attach(out)
	p.fade.attach(out, 1)
	return ch, p
}

func next(t *testing.T, ch chan func()) {
	t.Helper()
	select {
	case fn := <-ch:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("nothing posted")
	}
}

// Pausing fades out before the music stops; playing again fades it in.
func TestPauseFades(t *testing.T) {
	ch, p := posted()
	defer p.out.Close()
	p.TogglePlay()
	if p.Playing() || !p.out.Playing() {
		t.Fatal("paused at once, or not at all")
	}
	next(t, ch)
	if p.out.Playing() {
		t.Fatal("still playing after fading out")
	}
	if !p.fade.silent() {
		t.Error("faded out to something")
	}
	p.TogglePlay()
	if !p.Playing() || !p.out.Playing() {
		t.Fatal("did not play again")
	}
	time.Sleep(fadeIn + 50*time.Millisecond)
	p.fade.mu.Lock()
	level := p.fade.level(time.Now())
	p.fade.mu.Unlock()
	if level != 1 {
		t.Errorf("faded in to %v", level)
	}
}

// A seek playing pauses, which fades out over a few milliseconds, and
// plays again once there, its position the one asked for meanwhile.
func TestSeekWithoutClick(t *testing.T) {
	ch, p := posted()
	defer p.out.Close()
	p.Seek(90 * time.Second)
	if p.out.Playing() {
		t.Error("jumped while playing")
	}
	if p.Position() != 90*time.Second {
		t.Errorf("position %v while seeking", p.Position())
	}
	next(t, ch)
	if !p.out.Playing() || p.out.Position() < 90*time.Second {
		t.Errorf("after the seek: playing %v at %v", p.out.Playing(), p.out.Position())
	}
}

// Play pressed before a paused seek finishes must resume the audio at the new position.
func TestPlayWhilePausedSeekFinishes(t *testing.T) {
	ch, p := posted()
	t.Cleanup(p.out.Close)
	p.TogglePlay()
	next(t, ch) // Finish pausing before starting the seek.
	p.Seek(90 * time.Second)
	p.TogglePlay()
	if !p.Playing() || p.out.Playing() {
		t.Fatal("play did not wait for the pending seek")
	}
	next(t, ch)
	if !p.out.Playing() || p.Position() < 90*time.Second {
		t.Fatalf("after the seek: audio playing %v at %v", p.out.Playing(), p.Position())
	}
}

// Seeks one after the other, as the progress bar asks when let go, play
// on from the last.
func TestSeekTwicePlaysOn(t *testing.T) {
	ch, p := posted()
	defer p.out.Close()
	p.Seek(90 * time.Second)
	p.Seek(95 * time.Second)
	next(t, ch)
	for len(ch) > 0 {
		next(t, ch)
	}
	time.Sleep(seekGap * 2)
	for len(ch) > 0 {
		next(t, ch)
	}
	if !p.out.Playing() || p.out.Position() < 95*time.Second {
		t.Errorf("after two seeks: playing %v at %v", p.out.Playing(), p.out.Position())
	}
}

// A radio asks for more as its queue nears its end, and adds what is not
// in it already.
func TestRadioRefills(t *testing.T) {
	p := &Player{at: -1}
	p.Cue([]netease.Track{{ID: 1}, {ID: 2}})
	asked := 0
	p.AttachRadio("fm:DEFAULT", func(got func([]netease.Track)) {
		asked++
		got([]netease.Track{{ID: 2}, {ID: 3}})
	})
	if asked != 1 || len(p.Queue()) != 3 || p.Queue()[2].ID != 3 {
		t.Fatalf("asked %d, queue %v", asked, p.Queue())
	}
	if p.Radio() != "fm:DEFAULT" {
		t.Errorf("radio %q", p.Radio())
	}
	// Playing something else ends the radio.
	p.endRadio()
	if p.Radio() != "" || p.feed != nil {
		t.Error("radio still on")
	}
}

func TestNormGain(t *testing.T) {
	for _, c := range []struct {
		st   *netease.Stream
		want float64
	}{
		{nil, 1},
		{&netease.Stream{}, 1},
		{&netease.Stream{Gain: -6.6, Peak: 1}, math.Pow(10, -2.6/20)},
		// Quiet, it is lifted, but not past its peak.
		{&netease.Stream{Gain: 3, Peak: 0.8}, 1.25},
		{&netease.Stream{Gain: -4, Peak: 0}, 1},
	} {
		if g := normGain(c.st); math.Abs(g-c.want) > 1e-9 {
			t.Errorf("%+v: %v, want %v", c.st, g, c.want)
		}
	}
}

// The cache gives back what it kept, at the level asked for or a better
// one, and drops what was played longest ago once over its limit.
func TestCache(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir, 400)
	store := func(id int64, st *netease.Stream, n int) {
		f := c.part(st)
		f.Write(make([]byte, n))
		f.Close()
		c.keep(id, st, f.Name(), int64(n))
	}
	store(1, &netease.Stream{Level: "lossless", Type: "flac", Gain: -3}, 100)
	dl, st, ok := c.lookup(1, "exhigh")
	if !ok || dl.size != 100 || st.Type != "flac" || st.Gain != -3 {
		t.Fatalf("lookup: %v %+v", ok, st)
	}
	dl.Close()
	if _, _, ok := c.lookup(1, "hires"); ok {
		t.Error("found a lossless song for Hi-Res")
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(dir, "1-lossless.flac"), old, old)
	store(2, &netease.Stream{Level: "exhigh", Type: "mp3"}, 100)
	store(3, &netease.Stream{Level: "exhigh", Type: "mp3"}, 100)
	store(4, &netease.Stream{Level: "exhigh", Type: "mp3"}, 100)
	store(5, &netease.Stream{Level: "exhigh", Type: "mp3"}, 100)
	if _, _, ok := c.lookup(1, "standard"); ok {
		t.Error("kept the song played longest ago")
	}
	if dl, _, ok := c.lookup(5, "standard"); !ok {
		t.Error("dropped the song just kept")
	} else {
		dl.Close()
	}
	if n := c.Size(); n > 400 {
		t.Errorf("takes %d of 400", n)
	}
	c.Clear()
	if n := c.Size(); n != 0 {
		t.Errorf("cleared to %d", n)
	}
}

// A previously cached accompaniment must not bypass source matching, but its replacement should play from cache.
func TestCacheRefreshesUnverifiedSong(t *testing.T) {
	const id, level = 2009677539, "exhigh"
	dir := t.TempDir()
	c := NewCache(dir, 1<<20)
	base := filepath.Join(dir, "2009677539-exhigh")
	if err := os.WriteFile(base+".mp3", []byte("instrumental"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base+".json", []byte(`{"size":12,"type":"mp3","level":"exhigh","gain":0,"peak":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if dl, _, ok := c.lookup(id, level); ok {
		dl.Close()
		t.Error("reused the old unverified stream")
	}

	const vocal = "vocal original"
	part := filepath.Join(dir, "replacement.part")
	if err := os.WriteFile(part, []byte(vocal), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.keep(id, &netease.Stream{Level: level, Type: "mp3"}, part, int64(len(vocal))); !ok {
		t.Fatal("did not store the replacement stream")
	}
	dl, _, ok := c.lookup(id, level)
	if !ok {
		t.Fatal("did not find the replacement stream in cache")
	}
	defer dl.Close()
	if got := string(dl.peek(0, len(vocal))); got != vocal {
		t.Errorf("cached content: got %q, want %q", got, vocal)
	}
}

// Leaving a radio keeps the song playing and those before it, drops those
// it queued after, and asks it for no more.
func TestEndRadio(t *testing.T) {
	p := &Player{at: -1}
	p.Cue([]netease.Track{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}})
	p.setCurrentFirst(1)
	p.track = &p.queue[0]
	asked := 0
	p.AttachRadio("heart", func(got func([]netease.Track)) { asked++ })
	p.EndRadio()
	if p.Radio() != "" || p.Current().ID != 2 {
		t.Fatalf("radio %q, current %v", p.Radio(), p.Current())
	}
	if q := p.Queue(); len(q) != 1 || q[0].ID != 2 {
		t.Fatalf("queue %v", q)
	}
	p.refill()
	if asked != 0 {
		t.Error("asked the radio after leaving it")
	}
}

// A song whose bytes stopped short is picked up again from where they
// stopped, once: loading starts afresh and took the note of the retry with
// it, so a connection that stayed down was reloaded forever.
func TestBrokeRetriesOnce(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(b)
	}))
	defer srv.Close()
	old := songURL
	defer func() { songURL = old }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return infoFromLegacy(&netease.Stream{URL: srv.URL, Size: int64(len(b)), Level: "exhigh", Type: "mp3"}), nil
	}
	waited := stubFetch(t)
	defer waited()
	posts := make(chan func(), 32)
	p := &Player{post: func(fn func()) { posts <- fn }, at: 0, playing: true, volume: 0.8, gain: 1}
	p.Cache = NewCache(t.TempDir(), 1<<30)
	p.Quality = func() string { return "exhigh" }
	p.Cue([]netease.Track{{ID: 1, Name: "一", Duration: 5000}})
	p.out = audio.NewPlayer(silence{})
	p.broke(errors.New("short"))
	if !p.retried {
		t.Fatal("the retry was not kept for the song after")
	}
	// Let the reload land before the fake goes: it reads it from its own
	// goroutine, after this test would have put the real one back.
	deadline := time.After(5 * time.Second)
	for p.loading {
		select {
		case fn := <-posts:
			fn()
		case <-deadline:
			t.Fatal("the reload never landed")
		}
	}
	// Release the shared playback lease before Windows removes the cache.
	defer p.out.Close()
	p.broke(errors.New("short"))
	if p.playing || p.err == "" {
		t.Errorf("after the second stop: playing %v, %q", p.playing, p.err)
	}
}
