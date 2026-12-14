package player

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"milkfrog-music/internal/audiotags"
	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/unlock"
)

// Export preserves original MP3 bytes and produces independently seekable MP3s from FLAC and AAC.
func TestLibraryExport(t *testing.T) {
	for _, tc := range []struct {
		file string
		ms   int64
	}{{"seek.mp3", 5000}, {"seek.flac", 5000}, {"desktop-mono.m4a", 330}, {"desktop-fragmented.m4a", 883}} {
		t.Run(tc.file, func(t *testing.T) {
			src := filepath.Join("testdata", tc.file)
			got, err := exportSource(context.Background(), netease.Track{Duration: tc.ms}, &netease.Stream{Path: src}, t.TempDir(), "fixture", func(string) {})
			if err != nil {
				t.Fatal(err)
			}
			if tc.file == "seek.mp3" && got.Path != src {
				t.Fatal("MP3 should not be re-encoded")
			}
			f, err := os.Open(got.Path)
			if err != nil {
				t.Fatal(err)
			}
			st, _ := f.Stat()
			dl := opened(f, st.Size())
			dl.savedFrames = got.Frames
			s, err := openSavedMP3(dl, false)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err = s.SetPosition(s.Len() / 2); err != nil {
				t.Fatal(err)
			}
			if n, err := s.Read(make([]float32, 128)); n != 128 || err != nil {
				t.Fatalf("seek/read: %d %v", n, err)
			}
		})
	}
}

// A preview or truncated NetEase response is rejected and the enabled fallback still gets a turn.
func TestLibraryExportFallback(t *testing.T) {
	dir := t.TempDir()
	src := "testdata/seek.mp3"
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	short := filepath.Join(dir, "cut")
	if err = os.WriteFile(short, b[:len(b)-5], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = exportSource(context.Background(), netease.Track{}, &netease.Stream{Path: short}, dir, "", func(string) {}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated stream: %v", err)
	}
	if _, err = exportSource(context.Background(), netease.Track{Duration: 180000}, &netease.Stream{Path: src}, dir, "", func(string) {}); err == nil {
		t.Fatal("accepted preview")
	}
	url, find := songURL, findStream
	defer func() { songURL, findStream = url, find }()
	songURL = func(context.Context, int64, string) (*sourcepkg.StreamInfo, error) {
		return infoFromLegacy(&netease.Stream{Path: short}), nil
	}
	findStream = func(_ context.Context, _ unlock.Query, _ string, opt unlock.Options) (*unlock.Stream, error) {
		if opt.Source != unlock.SourceKuwo || opt.Dir != dir {
			t.Fatalf("unexpected fallback: %+v", opt)
		}
		return &unlock.Stream{Path: src}, nil
	}
	if _, err := ExportMP3(context.Background(), netease.Track{ID: 10, Duration: 5000}, ExportOptions{Unlock: true}, dir, func(string) {}); err != nil {
		t.Fatal(err)
	}
}

// Restoring a missing local track holds its position in the queue and never calls the network resolver.
func TestLibraryOfflineRestore(t *testing.T) {
	p, posts, requests := preloadFixture(t)
	p.Restore(Session{LocalOnly: true, Queue: []netease.Track{{ID: 31}, {ID: 32}}, Order: []int{0, 1}})
	for p.loading {
		next(t, posts)
	}
	s, ok := p.Session()
	if !ok || !s.LocalOnly || p.track.ID != 31 || p.playing || p.Err() != localPlaybackError {
		t.Fatalf("restored %v, %s", s, p.Err())
	}
	p.Next()
	for p.loading {
		next(t, posts)
	}
	if p.track.ID != 32 || requests.Load() != 0 || !p.localOnly {
		t.Fatalf("manual skip: track %d, requests %d", p.track.ID, requests.Load())
	}
}

// A valid local MP3 wins in ordinary queues; an unreadable one falls back only when the queue allows it.
func TestLibraryPlaybackPreference(t *testing.T) {
	p, _, requests := preloadFixture(t)
	tr := netease.Track{ID: 1, Duration: 5000}
	info, err := exportSource(context.Background(), tr, &netease.Stream{Path: "testdata/seek.mp3"}, t.TempDir(), "test", func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	p.LocalAudio = func(context.Context, int64) (*os.File, int64, error) {
		f, e := os.Open(info.Path)
		return f, info.Frames, e
	}
	key := p.preparationKey(tr)
	for _, local := range []bool{false, true} {
		key.localOnly = local
		_, s, err := p.openForPlayback(context.Background(), tr, key, snapshotSourceLookup(p), nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := s.(*savedMP3); !ok {
			t.Fatal("local file not preferred")
		}
		s.Close()
	}
	if requests.Load() != 0 {
		t.Fatal("network accessed despite local file")
	}
	p.LocalAudio = func(context.Context, int64) (*os.File, int64, error) { return nil, 0, os.ErrNotExist }
	key.localOnly = false
	_, s, err := p.openForPlayback(context.Background(), tr, key, snapshotSourceLookup(p), nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if requests.Load() != 1 {
		t.Fatal("missing file did not fall back online")
	}
}

// Imported local files lease their original decoder (including secondary playback/analysis leases) rather than forcing MP3.
func TestMusicFileDecoders(t *testing.T) {
	for _, tc := range []struct {
		name, typ string
		ms        int64
	}{{"seek.mp3", "mp3", 5000}, {"seek.flac", "flac", 5000}, {"desktop-mono.m4a", "m4a", 330}} {
		t.Run(tc.name, func(t *testing.T) {
			p, _, requests := preloadFixture(t)
			p.LocalAudio = func(context.Context, int64) (*os.File, int64, error) {
				f, e := os.Open(filepath.Join("testdata", tc.name))
				return f, 0, e
			}
			tr := netease.Track{ID: -10, Duration: tc.ms}
			key := p.preparationKey(tr)
			key.localOnly = true
			info, s, err := p.openForPlayback(context.Background(), tr, key, snapshotSourceLookup(p), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			dl, _ := s.source()
			lease, err := openShared(dl, tr.Duration)
			if err != nil {
				t.Fatal(err)
			}
			defer lease.Close()
			if err = lease.SetPosition(lease.Len() / 2); err != nil {
				t.Fatal(err)
			}
			n, err := lease.Read(make([]float32, 128))
			if info.Type != tc.typ || n == 0 || err != nil || requests.Load() != 0 {
				t.Fatalf("%s seek/read: %d %v", info.Type, n, err)
			}
		})
	}
}

// Downloaded MP3s carry standalone tags and artwork even after transcoding; tagging again keeps the original art and audio.
func TestExportEmbeddedMetadata(t *testing.T) {
	var artwork bytes.Buffer
	if err := png.Encode(&artwork, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	pic := artwork.Bytes()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(pic) }))
	defer server.Close()
	for _, source := range []string{"seek.mp3", "seek.flac", "desktop-mono.m4a"} {
		t.Run(source, func(t *testing.T) {
			tr := netease.Track{Name: "我不难过", Artists: []netease.Artist{{Name: "李荣浩"}}, Album: netease.Album{Name: "专辑", PicURL: server.URL}}
			src := filepath.Join("testdata", source)
			dir := t.TempDir()
			r, e := exportSource(context.Background(), tr, &netease.Stream{Path: src}, dir, "test", func(string) {})
			if e != nil {
				t.Fatal(e)
			}
			f, e := os.Open(r.Path)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			st, e := f.Stat()
			if e != nil {
				t.Fatal(e)
			}
			m, e := audiotags.Read(f, st.Size())
			if e != nil {
				t.Fatal(e)
			}
			if m.Title() != tr.Name || m.Artist() != tr.ArtistNames() || m.Album() != tr.Album.Name || m.Picture() == nil || !bytes.Equal(m.Picture().Data, pic) {
				t.Fatal("lost exported metadata")
			}
			tr.Album.PicURL = "invalid://do-not-request"
			again, e := tagExport(context.Background(), tr, r.Path, r.Path, dir)
			if e != nil || again != r.Path {
				t.Fatalf("existing tags should survive without a fetch: %s, %v", again, e)
			}
			if source == "seek.mp3" {
				before, e := os.ReadFile(src)
				if e != nil {
					t.Fatal(e)
				}
				after, e := os.ReadFile(r.Path)
				if e != nil || !bytes.HasSuffix(after, before) {
					t.Fatal("audio bytes changed")
				}
			}
		})
	}
}

// Transcoding transfers the M4A's own cover, track number and album without needing a catalogue artwork request.
func TestExportRetainsSourceAlbum(t *testing.T) {
	src := "testdata/tagged-mono.m4a"
	tr := netease.Track{Name: "其他标题", Album: netease.Album{Name: "其他专辑", PicURL: "invalid://not-needed"}}
	r, e := exportSource(context.Background(), tr, &netease.Stream{Path: src}, t.TempDir(), "test", func(string) {})
	if e != nil {
		t.Fatal(e)
	}
	f, e := os.Open(r.Path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		t.Fatal(e)
	}
	m, e := audiotags.Read(f, st.Size())
	if e != nil {
		t.Fatal(e)
	}
	n, total := m.Track()
	if m.Album() != "原始专辑" || m.Artist() != "原始歌手" || m.Title() != "原始标题" || m.Picture() == nil || n != 3 || total != 8 {
		t.Fatal("source tags not transferred")
	}
}

type qqDownloadGrant func(context.Context, sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error)

func (g qqDownloadGrant) GetDownloadURL(ctx context.Context, req sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
	return g(ctx, req)
}

// Ex Nihilo's 320 kbps file matched its declared size but ended inside the last MP3 frame.
func TestQQDownloadTruncatedGrant(t *testing.T) {
	full, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	cut := full[:len(full)-5]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/full" {
			w.Write(full)
			return
		}
		w.Write(cut)
	}))
	defer srv.Close()
	tr := netease.Track{Ref: sourcepkg.Ref{Source: sourcepkg.SourceQQMusic, ID: "0010Eg5d0I2o2b"}, Duration: 5000}
	for _, allow := range []bool{true, false} {
		calls := 0
		grant := qqDownloadGrant(func(_ context.Context, r sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
			calls++
			if r.Track != tr.Ref || calls > 2 {
				t.Fatal("wrong track or unbounded retries", r)
			}
			info := &sourcepkg.StreamInfo{Track: r.Track, Source: r.Track.Source, Quality: r.Quality, Format: sourcepkg.FormatMP3, Size: int64(len(cut)), URL: srv.URL + "/cut"}
			if calls == 2 {
				if r.Quality != sourcepkg.QualityLow {
					t.Fatal(r.Quality)
				}
				if !allow {
					return nil, &sourcepkg.SourceError{Code: sourcepkg.CodeForbidden, Err: errors.New("denied")}
				}
				info.Size, info.URL = int64(len(full)), srv.URL+"/full"
			}
			return info, nil
		})
		dir := t.TempDir()
		got, e := exportQQ(t.Context(), tr, streamRequest(tr, "exhigh"), grant, dir, func(string) {})
		entries, _ := os.ReadDir(dir)
		if calls != 2 {
			t.Fatal(calls, e)
		}
		if !allow {
			if e == nil || got.Path != "" || len(entries) != 0 {
				t.Fatal("denied grant published a file", got, e)
			}
			continue
		}
		saved, readErr := os.ReadFile(got.Path)
		if e != nil || readErr != nil || got.Frames <= 0 || !bytes.Equal(saved, full) || len(entries) != 1 {
			t.Fatal("invalid fallback", got, e, readErr)
		}
	}
}
