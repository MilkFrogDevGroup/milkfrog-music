//go:build windows || (darwin && !ios) || (linux && !android)

package player

import (
	"context"
	"errors"
	"io"
	"math"
	sourcepkg "milkfrog-music/internal/source"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"milkfrog-music/internal/netease"
)

// The same DASH audio can be decoded and seeked independently during playback,
// even when Windows promotes the open download into the cache.
func TestDesktopM4ADASHCacheAndSeek(t *testing.T) {
	const trackID int64 = 123
	cache := NewCache(t.TempDir(), 1<<20)
	src := filepath.Join(cache.Dir(), "yt-download.m4a")
	data, err := os.ReadFile("testdata/desktop-fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	meta := &netease.Stream{Path: src, Type: "m4a", Level: "higher"}
	d, err := cache.openLocal(trackID, meta, src)
	if err != nil {
		t.Fatal(err)
	}
	first, err := openStream(d, 0)
	if err != nil {
		d.Close()
		t.Fatal(err)
	}
	defer first.Close()
	second, err := openShared(d, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	cache.keepM4A(trackID, meta, d)
	if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("original path was not moved: %v", err)
	}
	cached, _, ok := cache.lookup(trackID, "exhigh")
	if !ok {
		t.Fatal("separate YouTube cache entry was not found")
	}
	fromCache, err := openStream(cached, 0)
	if err != nil {
		cached.Close()
		t.Fatal(err)
	}
	defer fromCache.Close()

	if first.SampleRate() != 44100 || first.Channels() != 2 || first.Len() < 37000 || first.Len() > 40000 {
		t.Fatalf("unexpected decoded stream: %d Hz, %d channels, %d frames", first.SampleRate(), first.Channels(), first.Len())
	}
	want := make([]float32, 2*first.Len())
	at := 0
	for at < len(want) {
		n, err := first.Read(want[at:])
		if n == 0 || err != nil {
			t.Fatalf("stream stopped early at %d: %v", at, err)
		}
		at += n
		if at > 7000 && at-n <= 7000 {
			compareAAC(t, second, 1207, 200, want[2414:2814])
		}
	}
	eof := make([]float32, 2)
	if n, err := first.Read(eof); n != 0 || err != io.EOF || first.Err() != nil {
		t.Fatalf("end = %d, %v (stream error %v)", n, err, first.Err())
	}
	for _, frame := range []int64{0, 11003, first.Len() - 64} {
		frames := int(min(300, first.Len()-frame))
		for _, dec := range []stream{second, fromCache} {
			compareAAC(t, dec, frame, frames, want[2*frame:][:2*frames])
		}
	}
	// The first playback reference can go away without disrupting an analyzer.
	first.Close()
	compareAAC(t, second, 19001, 100, want[38002:38202])
}

func compareAAC(t *testing.T, s stream, from int64, frames int, want []float32) {
	t.Helper()
	if err := s.SetPosition(from); err != nil {
		t.Fatal(err)
	}
	got := make([]float32, frames*2)
	for at := 0; at < len(got); {
		n, err := s.Read(got[at:])
		if n == 0 || err != nil {
			t.Fatalf("read after seek to %d: %v", from, err)
		}
		at += n
	}
	for i, v := range want {
		delta := got[i] - v
		if delta > 1.0/32768 || delta < -1.0/32768 {
			t.Fatalf("seek to %d, sample %d got %.5f want %.5f", from, i, got[i], v)
		}
	}
}

// The presentation window trims encoder priming and final padding, and mono
// stays one channel without reading past the last playable sample.
func TestDesktopM4AMonoPresentation(t *testing.T) {
	f, err := os.Open("testdata/desktop-mono.m4a")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	s, err := newDesktopM4A(f, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(14553); s.Len() != want {
		t.Fatalf("len=%d, want %d", s.Len(), want)
	}
	pcm := make([]float32, 512)
	n, err := s.Read(pcm)
	if err != nil || n == 0 {
		t.Fatalf("first read: %d, %v", n, err)
	}
	peak := float32(0)
	for i := 0; i < n; i++ {
		peak = max(peak, pcm[i], -pcm[i])
	}
	if peak < 0.05 {
		t.Fatalf("first block still has encoder priming: peak %g", peak)
	}
	if err := s.SetPosition(s.Len() - 1); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Read(pcm); n != 1 || err != nil {
		t.Fatalf("last frame: %d, %v", n, err)
	}
	if n, err := s.Read(pcm); n != 0 || err != io.EOF {
		t.Fatalf("end: %d, %v", n, err)
	}
}

// A rejected download must not enter the cache, and temporary downloads live
// only until the last reader closes when disk caching is off.
func TestDesktopM4ATemporaryCleanup(t *testing.T) {
	cache := NewCache(t.TempDir(), 0)
	for _, valid := range []bool{false, true} {
		src := filepath.Join(cache.Dir(), "download.m4a")
		data := []byte("bad container")
		if valid {
			var err error
			data, err = os.ReadFile("testdata/desktop-mono.m4a")
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(src, data, 0600); err != nil {
			t.Fatal(err)
		}
		meta := &netease.Stream{Path: src, Type: "m4a", Level: "higher"}
		d, err := cache.openLocal(7, meta, src)
		if err != nil {
			t.Fatal(err)
		}
		s, err := openStream(d, 0)
		if !valid {
			if err == nil {
				s.Close()
				t.Fatal("bad container opened")
			}
			d.Close()
		} else {
			if err != nil {
				d.Close()
				t.Fatal(err)
			}
			cache.keepM4A(7, meta, d)
			other, err := openShared(d, 0)
			if err != nil {
				s.Close()
				t.Fatal(err)
			}
			s.Close()
			if _, err := os.Stat(src); err != nil {
				other.Close()
				t.Fatalf("shared decoder lost its temporary file: %v", err)
			}
			other.Close()
		}
		if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("temporary file left behind: %v", err)
		}
		if d, _, ok := cache.lookup(7, "higher"); ok {
			d.Close()
			t.Fatal("unexpected cache entry")
		}
	}
}

// A complete m4a is measured, not skipped for want of a frame count: the
// container declares its presentation window, which is what tells a whole AAC
// track from a cut one, so YouTube sources are levelled like the others
// instead of keeping the metadata gain nobody filled in.
func TestLoudnessMeasuresM4A(t *testing.T) {
	f, err := os.Open("testdata/desktop-fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	st, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	dl := opened(f, st.Size())
	dl.localM4A = true
	defer dl.Close()
	const duration = 860
	src := newPreparedSource(nil, duration, true, nil, func(context.Context, func(string)) (*netease.Stream, stream, error) {
		s, e := openStream(dl, duration)
		return &netease.Stream{}, s, e
	})
	defer src.abandon()
	<-src.measured
	if src.measureErr != nil {
		t.Fatalf("measure: %v", src.measureErr)
	}
	if !src.result.Valid() || src.result.Silent {
		t.Fatalf("result %+v", src.result)
	}
	// The whole window is measured, so the gain is the one the player picks:
	// the peak limit here, this fixture being neither loud nor near silence.
	if got, want := src.result.GainDB(), -4.84; math.Abs(got-want) > 0.2 {
		t.Fatalf("gain %.2f dB, want %.2f", got, want)
	}
}

// A remote QQ M4A must reach the file-backed decoder even with the playback cache disabled.
func TestRemoteQQM4APlayback(t *testing.T) {
	data, err := os.ReadFile("testdata/desktop-fragmented.m4a")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer srv.Close()
	qq := &refTestSource{id: sourcepkg.SourceQQMusic, info: &sourcepkg.StreamInfo{Source: sourcepkg.SourceQQMusic, Delivery: sourcepkg.DeliveryURL, URL: srv.URL, Format: sourcepkg.FormatM4A, Size: int64(len(data)), Quality: sourcepkg.QualityLow}}
	installRefTestRegistry(t, qq)
	p := Player{Cache: NewCache(t.TempDir(), 0)}
	track := netease.Track{ID: netease.QQTrackOffset + 1, Ref: sourcepkg.Ref{Source: sourcepkg.SourceQQMusic, ID: "mid"}}
	_, decoder, err := p.open(track, "exhigh")
	if err != nil {
		t.Fatal(err)
	}
	defer decoder.Close()
	if err = decoder.SetPosition(1024); err != nil {
		t.Fatal(err)
	}
	if n, e := decoder.Read(make([]float32, 1024)); n == 0 || e != nil {
		t.Fatalf("read %d, error %v", n, e)
	}
}
