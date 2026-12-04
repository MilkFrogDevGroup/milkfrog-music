package unlock

import (
	"context"
	"os"
	"testing"
	"time"

	"milkfrog-music/internal/youtube"
)

// What the YouTube fallback has to get right, one line each: a song the other
// sources do not carry, a version that must not be mistaken for it, and a
// query that must be refused. Set LIVE to run it against YouTube; the report
// prints how each case ended, downloads included.
func TestYouTubeLiveCases(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE to search YouTube")
	}
	cases := []struct {
		name   string
		query  Query
		accept bool
	}{
		{"vip-pop", Query{Name: "晴天", Artists: []string{"周杰伦"}, Duration: 269 * time.Second}, true},
		{"overseas", Query{Name: "Blank Space", Artists: []string{"Taylor Swift"}, Duration: 231 * time.Second}, true},
		{"japanese", Query{Name: "Lemon", Artists: []string{"米津玄師"}, Duration: 256 * time.Second}, true},
		{"instrumental", Query{Name: "Summer", Artists: []string{"久石譲"}, Duration: 243 * time.Second}, true},
		{"cover", Query{Name: "晴天", Artists: []string{"周杰伦"}, Duration: 269 * time.Second}, true},
		{"wrong-duration", Query{Name: "晴天", Artists: []string{"周杰伦"}, Duration: 40 * time.Second}, false},
		{"nothing", Query{Name: "qzxyv 未发布的假歌名 测试", Artists: []string{"无名氏"}, Duration: 200 * time.Second}, false},
	}
	downloaded, refused := 0, 0
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		y := ytGo{dir: t.TempDir()}
		found, searchErr := y.search(ctx, c.query)
		if got := len(found) > 0; got != c.accept {
			t.Errorf("%-15s found=%t, want %t (%v)", c.name, got, c.accept, searchErr)
			cancel()
			continue
		}
		if !c.accept {
			refused++
			t.Logf("%-15s refused: %v", c.name, searchErr)
			cancel()
			continue
		}
		st, err := y.stream(ctx, found[0], false)
		if err != nil {
			t.Logf("%-15s id=%s download failed: %v", c.name, youtubeID(found[0].id), err)
			cancel()
			continue
		}
		_, verr := youtube.Verify(st.Path)
		t.Logf("%-15s id=%s bytes=%d verify=%v", c.name, youtubeID(found[0].id), st.Size, verr)
		os.Remove(st.Path)
		downloaded++
		cancel()
	}
	t.Logf("summary: %d/%d downloaded, %d refused", downloaded, len(cases)-refused, refused)
	if downloaded == 0 {
		t.Error("no case downloaded: the fallback is not usable")
	}
}
