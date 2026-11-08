package unlock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// YouTube titles name the song, and often the artist, while the channel
// may be a lyric uploader's or the artist's English name.
func TestScoreYouTube(t *testing.T) {
	q := Query{Name: "富士山下", Artists: []string{"陈奕迅"}, Duration: 259 * time.Second}
	for _, e := range []ytEntry{
		{Title: "富士山下", Channel: "Eason Chan", Duration: 260},
		{Title: "富士山下 陈奕迅 (歌词版)", Channel: "GM Lyric", Duration: 263},
	} {
		if _, ok := scoreYouTube(q, e); !ok {
			t.Errorf("%q by %s did not match", e.Title, e.Channel)
		}
	}
	for _, e := range []ytEntry{
		{Title: "富士山下 (Live)", Channel: "Eason Chan", Duration: 299},
		{Title: "富士山下 (Cover)", Channel: "Someone", Duration: 259},
		{Title: "富士山下", Channel: "PowPing Sia", Duration: 252},
		{Title: "七里香", Channel: "Eason Chan", Duration: 259},
	} {
		if score, ok := scoreYouTube(q, e); ok {
			t.Errorf("%q by %s matched %.2f", e.Title, e.Channel, score)
		}
	}
}

// yt-dlp prints one JSON result a line, and some entries are not songs.
func TestParseYtDlp(t *testing.T) {
	body := `{"id":"a","title":"富士山下","duration":260,"channel":"Eason Chan","webpage_url":"https://youtu.be/a"}
{"id":"","title":"","duration":0}
{"id":"b","title":"晴天","duration":269,"uploader":"Jay Chou","webpage_url":"https://youtu.be/b"}`
	entries := parseYtDlp(strings.NewReader(body))
	if len(entries) != 2 || entries[0].ID != "a" || entries[1].Uploader != "Jay Chou" {
		t.Fatalf("got %+v", entries)
	}
}

// A tools folder set in the settings is looked in first, and looked in
// again once it changes.
func TestToolDir(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"yt-dlp", "yt-dlp.exe", "ffmpeg", "ffmpeg.exe"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	SetToolDir(dir)
	defer SetToolDir("")
	if got := YtDlpPath(); got != filepath.Join(dir, "yt-dlp") {
		t.Errorf("yt-dlp at %q", got)
	}
	if got := FfmpegPath(); got != filepath.Join(dir, "ffmpeg") {
		t.Errorf("ffmpeg at %q", got)
	}
	SetToolDir("")
	if got := YtDlpPath(); got == filepath.Join(dir, "yt-dlp") {
		t.Errorf("still the old folder: %q", got)
	}
}
