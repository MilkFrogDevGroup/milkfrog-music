package player

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"

	"milkfrog-music/internal/audiotags"
	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/source/qqmusic"
)

// The normal playback path decodes and seeks a full QQ recording with the stored session.
func TestLiveQQPlayback(t *testing.T) {
	if os.Getenv("LIVE_QQ_AUDIO") == "" {
		t.Skip("requires QQ Music and an audio output")
	}
	reg := installRefTestRegistry(t, &refTestSource{id: sourcepkg.SourceNetEase})
	if err := reg.Register(qqmusic.Factory{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	src, e := reg.Lookup(ctx, sourcepkg.SourceQQMusic)
	if e != nil {
		t.Fatal(e)
	}
	r := sourcepkg.Ref{Source: sourcepkg.SourceQQMusic, ID: "0016hfoy28wyTn"}
	track, e := src.GetTrack(ctx, r)
	if e != nil {
		t.Fatal(e)
	}
	p := Player{Cache: NewCache(t.TempDir(), 0), PlaybackCredential: func(id sourcepkg.SourceID) bool { return id == sourcepkg.SourceQQMusic && qqmusic.HasPlaybackSession() }}
	info, decoder, e := p.openForPlayback(ctx, netease.Track{ID: netease.QQTrackOffset + track.NumericID, Ref: r, Duration: track.Duration.Milliseconds()}, preparationKey{quality: "exhigh", unlock: true}, snapshotSourceLookup(&p), nil)
	if e != nil {
		t.Fatal(e)
	}
	rate := decoder.SampleRate()
	if e = decoder.SetPosition(int64(rate) * 10); e != nil {
		t.Fatal(e)
	}
	buf := make([]float32, 4096)
	n, e := decoder.Read(buf)
	if n <= 0 || e != nil {
		t.Fatal("no decoded samples", e)
	}
	audible := false
	for _, v := range buf {
		if v > 0.001 || v < -0.001 {
			audible = true
			break
		}
	}
	if !audible {
		t.Fatal("silent decoded samples")
	}
	out := audio.NewPlayer(decoder)
	defer out.Close()
	out.Seek(12 * time.Second)
	out.Play()
	for out.Position() <= 12*time.Second+500*time.Millisecond {
		select {
		case <-ctx.Done():
			t.Fatal("output did not advance", audio.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	t.Logf("%s: %s, %d Hz, position %v", track.Title, info.Level, rate, out.Position())
}

// A QQ download grant exports a decodable MP3 with album tags and artwork independently of playback.
func TestLiveQQDownload(t *testing.T) {
	testLiveQQDownload(t, "003E7HNb4SOvvc", "standard")
}

// A damaged high-quality grant must still yield a complete tagged export when a lower grant is valid.
func TestLiveQQExNihilo(t *testing.T) {
	testLiveQQDownload(t, "0010Eg5d0I2o2b", "exhigh")
}

func testLiveQQDownload(t *testing.T, mid, quality string) {
	if os.Getenv("LIVE_QQ_CATALOG") == "" {
		t.Skip("requires the acceptance QQ Music session")
	}
	reg := installRefTestRegistry(t)
	if err := reg.Register(qqmusic.Factory{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	src, err := reg.Lookup(ctx, sourcepkg.SourceQQMusic)
	if err != nil {
		t.Fatal(err)
	}
	r := sourcepkg.Ref{Source: sourcepkg.SourceQQMusic, ID: mid}
	v, err := src.GetTrack(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	tr := netease.Track{Ref: r, ID: netease.QQTrackOffset + v.NumericID, Name: v.Title, Duration: v.Duration.Milliseconds(), Album: netease.Album{Name: v.Album.Title, PicURL: v.CoverURL}}
	for _, artist := range v.Artists {
		tr.Artists = append(tr.Artists, netease.Artist{Name: artist.Name})
	}
	exported, err := ExportMP3(ctx, tr, ExportOptions{Quality: quality}, t.TempDir(), func(step string) { t.Log(step) })
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(exported.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	tags, err := audiotags.Read(f, stat.Size())
	if err != nil {
		t.Fatal(err)
	}
	if tags.Album() == "" || tags.Picture() == nil || exported.Frames <= 0 {
		t.Fatal("missing album, artwork or frames")
	}
	t.Logf("%s: %d bytes, %d frames, album and cover present", tr.Name, stat.Size(), exported.Frames)
}

// A signed-out NetEase queue can play a matching QQ recording using the destination MID, keeping the queue identity intact.
func TestLiveQQPlaybackFallback(t *testing.T) {
	if os.Getenv("LIVE_QQ_AUDIO") == "" {
		t.Skip("requires QQ session")
	}
	reg := installRefTestRegistry(t)
	if err := reg.Register(qqmusic.Factory{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	src, err := reg.Lookup(ctx, sourcepkg.SourceQQMusic)
	if err != nil {
		t.Fatal(err)
	}
	sample, err := src.GetTrack(ctx, sourcepkg.Ref{Source: sourcepkg.SourceQQMusic, ID: "0016hfoy28wyTn"})
	if err != nil {
		t.Fatal(err)
	}
	tr := netease.Track{ID: 1, Name: sample.Title, Duration: sample.Duration.Milliseconds()}
	for _, ar := range sample.Artists {
		tr.Artists = append(tr.Artists, netease.Artist{Name: ar.Name})
	}
	p := Player{Cache: NewCache(t.TempDir(), 0), SourceOrder: func() string { return "qqmusic,local,kuwo,youtube,netease" }, PlaybackCredential: func(id sourcepkg.SourceID) bool { return id == sourcepkg.SourceQQMusic && qqmusic.HasPlaybackSession() }}
	lookup := snapshotSourceLookup(&p)
	r := newStreamResolver(&p, tr, "exhigh", true, false, lookup, nil, 0)
	info, err := r.GetStreamURL(ctx, streamRequest(tr, "exhigh"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Source != sourcepkg.SourceQQMusic || info.Track.Source != sourcepkg.SourceQQMusic || info.Track.ID == "1" {
		t.Fatalf("incorrect match %v served by %s", info.Track, info.Source)
	}
	t.Logf("matched %s to QQ MID %s", tr.Name, info.Track.ID)
}
