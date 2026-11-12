package loudness

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A cache entry is reusable only for its exact content and measurement version.
func TestContentCache(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	digest := strings.Repeat("ab", 32)
	r := Result{Integrated: -20, TruePeak: -6}
	if err := s.Put(digest, r); err != nil {
		t.Fatal(err)
	}
	got, ok := s.Get(digest)
	if !ok || got != r {
		t.Fatalf("%+v %v", got, ok)
	}
	if _, ok = s.Get(strings.Repeat("cd", 32)); ok {
		t.Fatal("reused another audio's result")
	}
	path := filepath.Join(dir, digest+".json")
	b, _ := os.ReadFile(path)
	b = []byte(strings.Replace(string(b), `"version":1`, `"version":0`, 1))
	_ = os.WriteFile(path, b, 0600)
	if _, ok = s.Get(digest); ok {
		t.Fatal("reused obsolete measurement")
	}
	r.Integrated = math.Inf(-1)
	if err := s.Put(digest, r); err == nil {
		t.Fatal("kept non-finite result")
	}
	if err := s.Put("../bad", Result{}); err == nil {
		t.Fatal("accepted invalid digest")
	}
}
