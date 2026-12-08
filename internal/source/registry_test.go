package source

import (
	"context"
	"errors"
	"testing"
)

type fakeSource struct {
	MusicSource
	id   SourceID
	name string
}

func (f *fakeSource) ID() SourceID               { return f.id }
func (f *fakeSource) DisplayName() string        { return f.name }
func (f *fakeSource) Capabilities() Capabilities { return Capabilities{} }

type fakeFactory struct {
	info  SourceInfo
	opens int
	errs  []error
}

func (f *fakeFactory) Info() SourceInfo { return f.info }
func (f *fakeFactory) Open(context.Context, SourceConfig) (MusicSource, error) {
	f.opens++
	if len(f.errs) >= f.opens {
		if err := f.errs[f.opens-1]; err != nil {
			return nil, err
		}
	}
	return &fakeSource{id: f.info.ID, name: f.info.DisplayName}, nil
}

// Register is lazy, Lookup shares one instance, and List/Statuses report it.
func TestRegistryLoadsOnceAndLists(t *testing.T) {
	r := NewRegistry()
	f := &fakeFactory{info: SourceInfo{ID: "one", DisplayName: "One", BuiltIn: true}}
	if err := r.Register(f); err != nil {
		t.Fatal(err)
	}
	if f.opens != 0 {
		t.Fatal("register opened the source")
	}
	src, err := r.Lookup(context.Background(), "one")
	if err != nil {
		t.Fatal(err)
	}
	again, err := r.Lookup(context.Background(), "one")
	if err != nil || again != src || f.opens != 1 {
		t.Fatalf("lookup=%v opens=%d err=%v", again, f.opens, err)
	}
	list := r.List()
	if len(list) != 1 || list[0].ID != "one" || !list[0].BuiltIn {
		t.Fatalf("list=%+v", list)
	}
	statuses := r.Statuses()
	if len(statuses) != 1 || statuses[0].State != SourceReady || statuses[0].LastUsedAt.IsZero() {
		t.Fatalf("statuses=%+v", statuses)
	}
}

// A registered source can become active, and a save callback sees the choice
// before it is committed.
func TestRegistryActiveSource(t *testing.T) {
	var saved SourceID
	cfg := NewActiveSourceConfig("", func(id SourceID) error { saved = id; return nil })
	r := NewRegistry(WithActiveSourceConfig(cfg))
	for _, id := range []SourceID{SourceNetEase, SourceLocal} {
		if err := r.Register(&fakeFactory{info: SourceInfo{ID: id, DisplayName: string(id)}}); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.ActiveID(); got != DefaultActiveSource {
		t.Fatalf("default active=%q", got)
	}
	if _, err := r.Active(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := r.SetActive(context.Background(), SourceLocal); err != nil {
		t.Fatal(err)
	}
	if got := r.ActiveID(); got != SourceLocal || saved != SourceLocal {
		t.Fatalf("active=%q saved=%q", got, saved)
	}
	src, err := r.Active(context.Background())
	if err != nil || src.ID() != SourceLocal {
		t.Fatalf("active source=%v err=%v", src, err)
	}
	var se *SourceError
	if err := r.SetActive(context.Background(), "missing"); !errors.As(err, &se) || se.Code != CodeNotFound {
		t.Fatalf("missing source error=%v", err)
	}
}

// A failed save does not move the active source.
func TestActiveSourceSaveFailureLeavesChoice(t *testing.T) {
	saveErr := errors.New("disk full")
	cfg := NewActiveSourceConfig(SourceNetEase, func(SourceID) error { return saveErr })
	if err := cfg.Set(SourceLocal); !errors.Is(err, saveErr) {
		t.Fatalf("set error=%v", err)
	}
	if got := cfg.Get(); got != SourceNetEase {
		t.Fatalf("active moved to %q", got)
	}
}

// One source failing to open does not hide another, and the failed one retries
// on the next lookup instead of staying broken for the session.
func TestRegistryIsolatesFailedSource(t *testing.T) {
	r := NewRegistry()
	broken := &fakeFactory{info: SourceInfo{ID: "broken"}, errs: []error{errors.New("not ready")}}
	good := &fakeFactory{info: SourceInfo{ID: "good"}}
	if err := r.Register(broken); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(good); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Lookup(context.Background(), "broken"); err == nil {
		t.Fatal("broken source opened")
	}
	if src, err := r.Lookup(context.Background(), "good"); err != nil || src.ID() != "good" {
		t.Fatalf("good source: %v %v", src, err)
	}
	statuses := r.Statuses()
	if statuses[0].State != SourceFailed || statuses[0].LastErr == "" {
		t.Fatalf("broken status=%+v", statuses[0])
	}
	if src, err := r.Lookup(context.Background(), "broken"); err != nil || src.ID() != "broken" || broken.opens != 2 {
		t.Fatalf("retry: %v opens=%d err=%v", src, broken.opens, err)
	}
}

// The listener's order and enabled set decide both views, while List keeps
// registration order and an unlisted source joins enabled at the end.
func TestRegistryOrdersEnabledSources(t *testing.T) {
	prefs := NewSourcePreferences([]SourcePreference{
		{ID: SourceLocal, Enabled: true},
		{ID: SourceNetEase, Enabled: false},
	}, nil)
	r := NewRegistry(WithSourcePreferences(prefs))
	for _, id := range []SourceID{SourceNetEase, SourceLocal, "extra"} {
		if err := r.Register(&fakeFactory{info: SourceInfo{ID: id, DisplayName: string(id)}}); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := sourceIDs(r.OrderedSources()), []SourceID{SourceLocal, SourceNetEase, "extra"}; !equalSourceIDs(got, want) {
		t.Fatalf("ordered sources=%v, want %v", got, want)
	}
	if got, want := sourceIDs(r.EnabledSources()), []SourceID{SourceLocal, "extra"}; !equalSourceIDs(got, want) {
		t.Fatalf("enabled sources=%v, want %v", got, want)
	}
	if got, want := sourceIDs(r.List()), []SourceID{SourceNetEase, SourceLocal, "extra"}; !equalSourceIDs(got, want) {
		t.Fatalf("registered sources=%v, want registration order %v", got, want)
	}
}

// Turning off the active source activates the first source still on in the
// listener's order.
func TestDisablingActiveSourceSelectsFirstEnabled(t *testing.T) {
	prefs := NewSourcePreferences([]SourcePreference{
		{ID: SourceNetEase, Enabled: true},
		{ID: "extra", Enabled: false},
		{ID: SourceLocal, Enabled: true},
	}, nil)
	r := NewRegistry(WithActiveSourceConfig(NewActiveSourceConfig(SourceNetEase, nil)), WithSourcePreferences(prefs))
	for _, id := range []SourceID{SourceNetEase, "extra", SourceLocal} {
		if err := r.Register(&fakeFactory{info: SourceInfo{ID: id, DisplayName: string(id)}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.SetSourceEnabled(context.Background(), SourceNetEase, false); err != nil {
		t.Fatal(err)
	}
	if got := r.ActiveID(); got != SourceLocal {
		t.Fatalf("active source=%q, want %q", got, SourceLocal)
	}
	if got, want := sourceIDs(r.EnabledSources()), []SourceID{SourceLocal}; !equalSourceIDs(got, want) {
		t.Fatalf("enabled sources=%v, want %v", got, want)
	}
}

// The last enabled source cannot be turned off.
func TestRegistryKeepsOneSourceEnabled(t *testing.T) {
	prefs := NewSourcePreferences([]SourcePreference{
		{ID: SourceNetEase, Enabled: true},
		{ID: SourceLocal, Enabled: false},
	}, nil)
	r := NewRegistry(WithSourcePreferences(prefs))
	for _, id := range []SourceID{SourceNetEase, SourceLocal} {
		if err := r.Register(&fakeFactory{info: SourceInfo{ID: id, DisplayName: string(id)}}); err != nil {
			t.Fatal(err)
		}
	}
	err := r.SetSourceEnabled(context.Background(), SourceNetEase, false)
	var se *SourceError
	if !errors.As(err, &se) || se.Code != CodeConfig {
		t.Fatalf("last source error=%v, want config", err)
	}
	if got, want := sourceIDs(r.EnabledSources()), []SourceID{SourceNetEase}; !equalSourceIDs(got, want) {
		t.Fatalf("enabled sources=%v, want %v", got, want)
	}
}

// A failed save leaves the order, the enabled set and the active source as
// they were, even when disabling the active source moved it first.
func TestSourcePreferencesSaveFailureRollsBack(t *testing.T) {
	saveErr := errors.New("disk full")
	prefs := NewSourcePreferences([]SourcePreference{
		{ID: SourceNetEase, Enabled: true},
		{ID: SourceLocal, Enabled: true},
	}, func([]SourcePreference) error { return saveErr })
	r := NewRegistry(WithActiveSourceConfig(NewActiveSourceConfig(SourceNetEase, nil)), WithSourcePreferences(prefs))
	for _, id := range []SourceID{SourceNetEase, SourceLocal} {
		if err := r.Register(&fakeFactory{info: SourceInfo{ID: id, DisplayName: string(id)}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.MoveSource(context.Background(), 0, 1); !errors.Is(err, saveErr) {
		t.Fatalf("move error=%v, want %v", err, saveErr)
	}
	if got, want := sourceIDs(r.OrderedSources()), []SourceID{SourceNetEase, SourceLocal}; !equalSourceIDs(got, want) {
		t.Fatalf("order after failed save=%v, want %v", got, want)
	}
	if err := r.SetSourceEnabled(context.Background(), SourceNetEase, false); !errors.Is(err, saveErr) {
		t.Fatalf("disable error=%v, want %v", err, saveErr)
	}
	if got := r.ActiveID(); got != SourceNetEase {
		t.Fatalf("active after failed save=%q, want %q", got, SourceNetEase)
	}
	if got, want := sourceIDs(r.EnabledSources()), []SourceID{SourceNetEase, SourceLocal}; !equalSourceIDs(got, want) {
		t.Fatalf("enabled after failed save=%v, want %v", got, want)
	}
}

func sourceIDs(infos []SourceInfo) []SourceID {
	out := make([]SourceID, len(infos))
	for i, info := range infos {
		out[i] = info.ID
	}
	return out
}

func equalSourceIDs(a, b []SourceID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
