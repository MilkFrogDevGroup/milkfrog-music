//go:build !android && !ios

package stems

import (
	"context"
	"os"
	"testing"
)

// With LIVE set, a first separation's download brings the runtime and the
// model in, and what it keeps is whole: the digests in the manifest are
// the official archives' and libs', so this fails if they drift.
func TestDownloadLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE to download the model and the runtime")
	}
	s := Store{Root: t.TempDir()}
	var last int64
	err := s.Download(context.Background(), Six, func(done, total int64) {
		if total <= 0 {
			t.Errorf("a total of %d bytes to download", total)
		}
		if done < last {
			t.Fatalf("progress went back, from %d to %d", last, done)
		}
		last = done
	})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Installed(Six) {
		t.Fatal("the store is not whole after the download")
	}
	if last != s.DownloadSize(Six) {
		t.Fatalf("progress ended at %d of %d bytes", last, s.DownloadSize(Six))
	}
}
