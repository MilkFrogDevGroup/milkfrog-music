package player

import (
	"context"
	"testing"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

type refTestSource struct {
	sourcepkg.MusicSource
	id    sourcepkg.SourceID
	info  *sourcepkg.StreamInfo
	err   error
	calls int
	got   sourcepkg.StreamRequest
}

func (s *refTestSource) ID() sourcepkg.SourceID { return s.id }

func (s *refTestSource) DisplayName() string { return string(s.id) }

func (s *refTestSource) GetStreamURL(_ context.Context, req sourcepkg.StreamRequest) (*sourcepkg.StreamInfo, error) {
	s.calls++
	s.got = req
	return s.info, s.err
}

type refTestFactory struct {
	src  *refTestSource
	info sourcepkg.SourceInfo
}

func (f refTestFactory) Info() sourcepkg.SourceInfo { return f.info }

func (f refTestFactory) Open(context.Context, sourcepkg.SourceConfig) (sourcepkg.MusicSource, error) {
	return f.src, nil
}

func installRefTestRegistry(t *testing.T, sources ...*refTestSource) sourcepkg.Registry {
	t.Helper()
	old := sourcepkg.DefaultRegistry()
	t.Cleanup(func() { sourcepkg.SetDefaultRegistry(old) })
	reg := sourcepkg.NewRegistry()
	for _, src := range sources {
		info := sourcepkg.SourceInfo{ID: src.id, DisplayName: string(src.id)}
		if err := reg.Register(refTestFactory{src: src, info: info}); err != nil {
			t.Fatal(err)
		}
	}
	sourcepkg.SetDefaultRegistry(reg)
	return reg
}

// A local file's negative id names the local source, and any other id stays
// NetEase, so playback does not follow the active catalogue source.
func TestTrackRefUsesTrackSource(t *testing.T) {
	if got, want := trackRef(netease.Track{ID: -12}), (sourcepkg.Ref{Source: sourcepkg.SourceLocal, ID: "file:-12"}); got != want {
		t.Fatalf("local ref=%+v, want %+v", got, want)
	}
	if got, want := trackRef(netease.Track{ID: 34}), (sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: "34"}); got != want {
		t.Fatalf("NetEase ref=%+v, want %+v", got, want)
	}
}

// A NetEase track still asks NetEase when local is the active source.
func TestNeteaseURLIgnoresActiveSource(t *testing.T) {
	neteaseSrc := &refTestSource{id: sourcepkg.SourceNetEase, info: &sourcepkg.StreamInfo{
		Source: sourcepkg.SourceNetEase, Delivery: sourcepkg.DeliveryURL,
		URL: "https://netease.test/audio", Quality: sourcepkg.QualityHigh,
	}}
	localSrc := &refTestSource{id: sourcepkg.SourceLocal}
	reg := installRefTestRegistry(t, neteaseSrc, localSrc)
	if err := reg.SetActive(context.Background(), sourcepkg.SourceLocal); err != nil {
		t.Fatal(err)
	}

	info, err := neteaseStreamURL(context.Background(), 42, "exhigh")
	if err != nil || info == nil || info.URL != "https://netease.test/audio" {
		t.Fatalf("info=%+v err=%v", info, err)
	}
	if neteaseSrc.calls != 1 || localSrc.calls != 0 {
		t.Fatalf("NetEase calls=%d local calls=%d", neteaseSrc.calls, localSrc.calls)
	}
	if want := (sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: "42"}); neteaseSrc.got.Track != want {
		t.Fatalf("NetEase got ref %+v, want %+v", neteaseSrc.got.Track, want)
	}
}

// A track whose ref names a non-active source streams from that source.
func TestResolverStreamsNonActiveSourceByRef(t *testing.T) {
	neteaseSrc := &refTestSource{id: sourcepkg.SourceNetEase}
	localSrc := &refTestSource{id: sourcepkg.SourceLocal, info: &sourcepkg.StreamInfo{
		Source: sourcepkg.SourceLocal, Delivery: sourcepkg.DeliveryURL,
		URL: "https://local.test/audio", Quality: sourcepkg.QualityHigh,
	}}
	installRefTestRegistry(t, neteaseSrc, localSrc)

	track := netease.Track{ID: -7, Name: "Local song"}
	resolver := newStreamResolver(&Player{}, track, "exhigh", false, false, sourceLookup{}, nil, 1)
	info, err := resolver.GetStreamURL(context.Background(), streamRequest(track, "exhigh"))
	if err != nil || info == nil || info.Source != sourcepkg.SourceLocal {
		t.Fatalf("info=%+v err=%v", info, err)
	}
	if localSrc.calls != 1 || neteaseSrc.calls != 0 {
		t.Fatalf("local calls=%d NetEase calls=%d", localSrc.calls, neteaseSrc.calls)
	}
	if want := (sourcepkg.Ref{Source: sourcepkg.SourceLocal, ID: "file:-7"}); localSrc.got.Track != want {
		t.Fatalf("local got ref %+v, want %+v", localSrc.got.Track, want)
	}
}
