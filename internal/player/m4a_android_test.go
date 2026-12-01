//go:build android && cgo

package player

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"milkfrog-music/internal/netease"
)

// AAC priming frames at negative timestamps used to stop playback before any PCM could be read.
func TestAndroidDirectAAC(t *testing.T) {
	sample := os.Getenv("MILKFROG_TEST_AAC")
	if sample == "" {
		t.Skip("set MILKFROG_TEST_AAC to a complete local AAC/M4A track of at least 10 seconds")
	}
	data, err := os.ReadFile(sample)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "yt-test.m4a")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	c := NewCache(dir, int64(len(data))*8)
	st := &netease.Stream{Type: "m4a", Level: "higher", Size: int64(len(data))}
	dl, err := c.openLocal(123, st, path)
	if err != nil {
		t.Fatal(err)
	}
	root, err := openStream(dl, 0)
	if err != nil {
		dl.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	c.keepM4A(123, st, dl)
	rate := int64(root.SampleRate())
	if root.Channels() != 2 || rate <= 0 || root.Len() < 10*rate {
		t.Fatalf("unexpected AAC format: %d Hz, %d channels, %d frames", rate, root.Channels(), root.Len())
	}
	t.Logf("%d Hz, %d frames, %.3f seconds", rate, root.Len(), float64(root.Len())/float64(rate))
	shared, err := openShared(dl, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { shared.Close() })
	read := func(s stream, n int) []float32 {
		t.Helper()
		buf := make([]float32, n)
		for at := 0; at < n; {
			got, err := s.Read(buf[at:])
			if got <= 0 || err != nil {
				t.Fatalf("PCM ended at %d/%d: %d, %v", at, n, got, err)
			}
			at += got
		}
		return buf
	}
	check := func(got, want []float32) {
		t.Helper()
		var signal, noise float64
		for i, w := range want {
			d := float64(got[i] - w)
			noise += d * d
			signal += float64(w) * float64(w)
		}
		if signal < 1e-6 || noise/signal > .01 {
			t.Fatalf("PCM mismatch: signal %.4f, error %.4f (%.3f relative RMS)", signal, noise, math.Sqrt(noise/signal))
		}
	}
	seek := func(s stream, frame int64) {
		t.Helper()
		if err := s.SetPosition(frame); err != nil {
			t.Fatal(err)
		}
	}
	const n = 4096
	first := read(root, int(2*rate*5)+n)
	want := first[len(first)-n:]
	seek(shared, 5*rate) // player restores position on a fresh lease
	check(read(shared, n), want)
	seek(root, 5*rate) // decoder must drop the old output after a seek
	check(read(root, n), want)
	seek(root, root.Len()-rate/4)
	tail := make([]float32, n)
	var samples int64
	for {
		got, err := root.Read(tail)
		samples += int64(got)
		if err == io.EOF {
			break
		}
		if got <= 0 || err != nil || samples > 2*(rate/4) {
			t.Fatalf("AAC didn't drain at the end: samples=%d err=%v", samples, err)
		}
	}
	// Track duration is rounded by the extractor and can include priming.
	if samples < 2*(rate/4-2048) {
		t.Fatalf("AAC ended early: frames=%d want about %d", samples/2, rate/4)
	}
	root.Close()
	seek(shared, 5*rate)
	check(read(shared, n), want)
	shared.Close()
	if d, _, found := c.lookupAudio(123, "higher", false); found {
		d.Close()
		t.Fatal("normal source lookup reused YouTube cache")
	}
	kept, _, ok := c.lookup(123, "higher")
	if !ok {
		t.Fatal("missing cached AAC")
	}
	reopened, err := openStream(kept, 0)
	if err != nil {
		kept.Close()
		t.Fatal(err)
	}
	defer reopened.Close()
	seek(reopened, 5*rate)
	check(read(reopened, n), want)
}
