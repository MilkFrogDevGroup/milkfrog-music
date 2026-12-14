package player

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

type testPrivateFactory struct {
	subsonic.Config
	client *subsonic.Client
}

func (f testPrivateFactory) Open(context.Context, sourcepkg.SourceConfig) (sourcepkg.MusicSource, error) {
	return f.client, nil
}

// The disposable Navidrome fixture must yield actual non-silent PCM after a seek and a byte-identical offline file.
func TestPrivateAudioLive(t *testing.T) {
	dir := os.Getenv("MILKFROG_NAVIDROME_FIXTURE")
	if dir == "" {
		t.Skip()
	}
	pw, err := os.ReadFile(dir + "/pw")
	if err != nil {
		t.Fatal(err)
	}
	key := strings.TrimSpace(string(pw))
	ctx := context.Background()
	cfg, e := subsonic.Probe(ctx, subsonic.Config{ID: subsonic.NewID(), Name: "demo", Username: "frog", Base: "http://127.0.0.1:19483/demo", AllowHTTP: true}, key)
	if e != nil {
		t.Fatal(e)
	}
	reg := sourcepkg.NewRegistry()
	prev := sourcepkg.DefaultRegistry()
	sourcepkg.SetDefaultRegistry(reg)
	defer sourcepkg.SetDefaultRegistry(prev)
	defer reg.Close(ctx)
	check := func(st stream) {
		t.Helper()
		defer st.Close()
		if err := st.SetPosition(int64(st.SampleRate() * 4)); err != nil {
			t.Fatal(err)
		}
		buf := make([]float32, 8192)
		n, e := st.Read(buf)
		if e != nil {
			t.Fatal(e)
		}
		for _, f := range buf[:n] {
			if f > 0.001 {
				return
			}
		}
		t.Fatal("silent audio")
	}
	for _, rate := range []int{0, 128} {
		cfg.ID = subsonic.NewID()
		cfg.Rate = rate
		c := subsonic.New(cfg, key)
		if err := reg.Register(testPrivateFactory{cfg, c}); err != nil {
			t.Fatal(err)
		}
		v, e := c.Search(ctx, sourcepkg.SearchRequest{Query: "Frog"})
		if e != nil || len(v.Tracks) == 0 {
			t.Fatal(e)
		}
		tr := v.Tracks[0]
		track := netease.Track{Ref: tr.Ref, ID: 1<<61 + int64(rate), Duration: tr.Duration.Milliseconds(), Name: tr.Title}
		p := new(Player)
		info, st, err := p.openSourceContext(ctx, track, "exhigh", false, false, snapshotSourceLookup(p), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(info.Type, info.Level)
		check(st)
		file, err := ExportMP3(ctx, track, ExportOptions{}, t.TempDir(), nil)
		if err != nil {
			t.Fatal(err)
		}
		original, _ := os.ReadFile(dir + "/music/Frog.flac")
		saved, _ := os.ReadFile(file.Path)
		if !bytes.Equal(saved, original) {
			t.Fatal("original modified")
		}
		p.LocalAudio = func(context.Context, int64) (*os.File, int64, error) {
			f, err := os.Open(file.Path)
			return f, file.Frames, err
		}
		_, st, err = p.openForPlayback(ctx, track, preparationKey{localOnly: true}, sourceLookup{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		check(st)
	}
}
