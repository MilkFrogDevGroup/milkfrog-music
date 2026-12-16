package unlock

import (
	"testing"
	"time"

	"milkfrog-music/internal/source/bilibili"
)

// A near-exact drum score previously beat the original track by one second.
func TestBilibiliRecording(t *testing.T) {
	q := Query{Name: "无中生有", Artists: []string{"HOYO-MiX"}, Duration: 217 * time.Second}
	videos := []bilibili.Video{{BVID: "score", Title: "无中生有 HOYO-MiX 动态鼓谱", Duration: "3:37"}, {BVID: "original", Title: "《崩坏：星穹铁道》EP：无中生有", Duration: "3:38"}, {BVID: "reaction", Title: "无中生有 Reaction", Duration: "3:37"}}
	hits := biliRank(q, videos)
	if len(hits) != 1 || hits[0].BVID != "original" {
		t.Fatal(hits)
	}
	if _, ok := biliPart(q, hits[0], []bilibili.Part{{CID: 2, Duration: 218}}); !ok {
		t.Fatal("missed original")
	}
	for _, title := range []string{"伴奏", "翻唱", "教学", "乐谱", "TV Size", "Sheet Music", "鋼琴譜", "Cover", "翻弹", "现场", "Remix"} {
		if biliTitle(q, "无中生有 "+title) {
			t.Fatal(title)
		}
	}
}

// A collection of four TV edits must not qualify solely by its combined duration.
func TestBilibiliPartTiming(t *testing.T) {
	q := Query{Name: "你所在的森林", Artists: []string{"樹海"}, Duration: 368 * time.Second}
	v := bilibili.Video{Title: "樹海 你所在的森林"}
	parts := []bilibili.Part{{CID: 12, Duration: 92, Part: v.Title}, {CID: 13, Duration: 368, Part: "其他歌曲"}}
	if _, ok := biliPart(q, v, parts); ok {
		t.Fatal("matched the wrong part")
	}
	parts[1].Part = v.Title
	if part, ok := biliPart(q, v, parts); !ok || part.CID != 13 {
		t.Fatal("did not use per-part timing")
	}
}
