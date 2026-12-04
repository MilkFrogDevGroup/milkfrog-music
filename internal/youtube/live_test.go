package youtube

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A search finds the song, its AAC track downloads, and the app's decoder
// plays it: the whole path with no yt-dlp, JavaScript runtime or FFmpeg.
func TestLiveSearchFetchVerify(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("live: needs network")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	query := "Rick Astley Never Gonna Give You Up"
	results, err := Search(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("search found nothing")
	}
	best, _ := pickBest(results, query)
	t.Logf("search: %d results, picked %q (%s, %ds, %s)", len(results), best.Title, best.ID, best.Seconds, best.Channel)

	path := filepath.Join(t.TempDir(), best.ID+".m4a")
	started := time.Now()
	tr, err := Fetch(ctx, best.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("fetch: itag %d, status %d, %d bytes in %s, %q", tr.Itag, tr.Status, tr.Bytes, time.Since(started).Round(time.Millisecond), tr.Title)

	got, err := Verify(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("verify: %d bytes of PCM, %.1fs", got.Bytes, got.Duration)
	if got.Duration < 30 {
		t.Fatalf("decoded %.1fs, want the whole track", got.Duration)
	}
}

// A Chinese title finds its song too: the app's listeners search in Chinese,
// and the search asks Innertube with the query as typed.
func TestLiveSearchChinese(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("live: needs network")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	query := "周杰伦 晴天"
	results, err := Search(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("search found nothing")
	}
	best, _ := pickBest(results, query)
	t.Logf("%d results, picked %q (%s, %ds, %s)", len(results), best.Title, best.ID, best.Seconds, best.Channel)
	if !strings.Contains(best.Title, "晴天") {
		t.Fatalf("picked %q, which is not the song", best.Title)
	}
}
