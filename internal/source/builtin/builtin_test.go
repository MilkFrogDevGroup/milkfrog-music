package builtin

import (
	"context"
	"testing"

	"github.com/egoist/mygo"
	"milkfrog-music/internal/source"
)

// The default registration is lazy, exposes NetEase and local, keeps NetEase
// active, can run twice and can switch to local.
func TestRegisterDefaults(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	defer mygo.App.SetPath(mygo.PathUserData, "")
	r := source.NewRegistry()
	if err := RegisterDefaultsInto(r); err != nil {
		t.Fatal(err)
	}
	if err := RegisterDefaultsInto(r); err != nil {
		t.Fatalf("second registration: %v", err)
	}
	list := r.List()
	if len(list) != 4 || list[2].ID != source.SourceQQMusic || list[3].ID != source.SourceBilibili || list[0].ID != source.SourceNetEase || list[1].ID != source.SourceLocal ||
		!list[0].BuiltIn || !list[1].BuiltIn {
		t.Fatalf("list=%+v", list)
	}
	for _, status := range r.Statuses() {
		if status.State != source.SourceUnloaded {
			t.Fatalf("registration opened %s", status.Info.ID)
		}
	}
	if got := r.ActiveID(); got != source.SourceNetEase {
		t.Fatalf("default active=%q", got)
	}
	ctx := context.Background()
	if _, err := r.Lookup(ctx, source.SourceLocal); err != nil {
		t.Fatalf("lookup local: %v", err)
	}
	if err := r.SetActive(ctx, source.SourceLocal); err != nil {
		t.Fatalf("set active local: %v", err)
	}
	active, err := r.Active(ctx)
	if err != nil || active.ID() != source.SourceLocal {
		t.Fatalf("active source=%v err=%v", active, err)
	}
}
