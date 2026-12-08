package builtin

import (
	"testing"

	"milkfrog-music/internal/source"
)

// The default registration is lazy, exposes NetEase, and can run twice.
func TestRegisterDefaults(t *testing.T) {
	r := source.NewRegistry()
	if err := RegisterDefaultsInto(r); err != nil {
		t.Fatal(err)
	}
	if err := RegisterDefaultsInto(r); err != nil {
		t.Fatalf("second registration: %v", err)
	}
	list := r.List()
	if len(list) != 1 || list[0].ID != source.SourceNetEase || !list[0].BuiltIn {
		t.Fatalf("list=%+v", list)
	}
	for _, status := range r.Statuses() {
		if status.State != source.SourceUnloaded {
			t.Fatalf("registration opened %s", status.Info.ID)
		}
	}
}
