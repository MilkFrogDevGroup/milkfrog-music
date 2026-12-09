package netease

import (
	"testing"
	"time"
)

type lyricFixture struct {
	Lrc struct {
		Lyric string `json:"lyric"`
	} `json:"lrc"`
	Tlyric struct {
		Lyric string `json:"lyric"`
	} `json:"tlyric"`
	Yrc struct {
		Lyric string `json:"lyric"`
	} `json:"yrc"`
}

// Older line-timed LRC still parses with its translation and without word
// timing when NetEase has no YRC.
func TestParseOldLRCLyrics(t *testing.T) {
	f := decodeFixture[lyricFixture](t, "lyrics_lrc.json")
	lines := parseLyrics(f.Lrc.Lyric, f.Tlyric.Lyric, "")
	if len(lines) != 2 {
		t.Fatalf("lines: %+v", lines)
	}
	if lines[0].Start != time.Second || lines[0].End != 3500*time.Millisecond {
		t.Fatalf("timing: %+v", lines[0])
	}
	if lines[0].Text != "故事的小黄花" || lines[0].Translation != "The little yellow flower" {
		t.Fatalf("text/translation: %+v", lines[0])
	}
	if len(lines[0].Words) != 0 {
		t.Fatalf("old LRC grew word timing: %+v", lines[0].Words)
	}
	if hasTranslation, hasWords := lyricFlags(lines); !hasTranslation || hasWords {
		t.Fatalf("flags: %v %v", hasTranslation, hasWords)
	}
}

// Newer YRC wins when present: the same lyrics carry per-word timing and
// still receive the LRC translation.
func TestParseNewYRCLyrics(t *testing.T) {
	lrc := decodeFixture[lyricFixture](t, "lyrics_lrc.json")
	yrc := decodeFixture[lyricFixture](t, "lyrics_yrc.json")
	lines := parseLyrics(lrc.Lrc.Lyric, lrc.Tlyric.Lyric, yrc.Yrc.Lyric)
	if len(lines) != 2 {
		t.Fatalf("lines: %+v", lines)
	}
	if lines[0].Text != "故事的小黄花" || lines[0].Start != time.Second || lines[0].End != 3*time.Second {
		t.Fatalf("line: %+v", lines[0])
	}
	if len(lines[0].Words) != 3 || lines[0].Words[1].Text != "的" || lines[0].Words[1].Start != 1500*time.Millisecond {
		t.Fatalf("words: %+v", lines[0].Words)
	}
	if lines[0].Translation != "The little yellow flower" || lines[1].Translation != "Has drifted since the year I was born" {
		t.Fatalf("translations: %+v", lines)
	}
	if hasTranslation, hasWords := lyricFlags(lines); !hasTranslation || !hasWords {
		t.Fatalf("flags: %v %v", hasTranslation, hasWords)
	}
}

// A line may carry several timestamps, metadata tags are ignored, and
// fractional seconds of one, two or three digits are milliseconds.
func TestParseLRCVariants(t *testing.T) {
	lines := parseLRC("[ti:歌名]\n[00:01.00][00:03.000]重复\n[00:05.5]尾句\n[00:07]")
	if len(lines) != 3 {
		t.Fatalf("lines: %+v", lines)
	}
	want := []time.Duration{time.Second, 3 * time.Second, 5500 * time.Millisecond}
	for i := range want {
		if lines[i].Start != want[i] {
			t.Fatalf("line %d: %+v", i, lines[i])
		}
	}
	if lines[0].Text != "重复" || lines[1].Text != "重复" || lines[2].Text != "尾句" {
		t.Fatalf("text: %+v", lines)
	}
}

// YRC metadata and empty lines are skipped rather than becoming blank lyrics.
func TestParseYRCSkipsMetadata(t *testing.T) {
	lines := parseYRC("[ti:歌名]\n[ar:歌手]\n\n[1200,800](1200,400,0)一(1600,400,0)句")
	if len(lines) != 1 || lines[0].Text != "一句" || len(lines[0].Words) != 2 {
		t.Fatalf("lines: %+v", lines)
	}
}
