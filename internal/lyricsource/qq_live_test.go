package lyricsource

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"milkfrog-music/internal/lyrics"
)

func reportedQQSongs() []struct {
	metadata Metadata
	id       string
} {
	return []struct {
		metadata Metadata
		id       string
	}{
		{Metadata{ID: 1939401645, Title: "回夏", Artists: []string{"cadode"}, Album: "回夏", Duration: 214117 * time.Millisecond}, "393590767"},
		{Metadata{ID: 3446954477, Title: "Odd Dice", Artists: []string{"millsage"}, Album: "Odd Dice", Duration: 248828 * time.Millisecond}, "732976920"},
		{Metadata{ID: 2043951580, Title: "Mukanjyo (Acoustic)", Artists: []string{"Survive Said The Prophet"}, Album: "Paradox", Duration: 252517 * time.Millisecond}, "409335952"},
		{Metadata{ID: 2009677539, Title: "River", Artists: []string{"Anonymouz"}, Album: "River", Duration: 197997 * time.Millisecond}, "389492256"},
		{Metadata{ID: 1401456829, Title: "Drown", Artists: []string{"milet"}, Album: "Drown / You & I", Duration: 213855 * time.Millisecond}, "263960623"},
		{Metadata{ID: 2611341333, Title: "昨日の夢", Artists: []string{"藍空と月"}, Album: "昨日の夢", Duration: 240000 * time.Millisecond}, "504331800"},
	}
}

// Reported recordings resolve to QQ lyrics with their original word timing and translation through the real source selector.
func TestQQLiveReportedSongs(t *testing.T) {
	if os.Getenv("LIVE") != "1" {
		t.Skip("set LIVE=1 for QQ HTTPS tests")
	}
	for _, song := range reportedQQSongs() {
		t.Run(song.metadata.Title, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), qqTotalBudget)
			defer cancel()
			resolver := New()
			start := time.Now()
			result, err := resolver.Resolve(ctx, song.metadata, []string{QQMusic, NetEase})
			if err != nil {
				t.Fatal(err)
			}
			translated := 0
			for _, line := range result.Lines {
				if line.Translation != "" {
					translated++
				}
			}
			t.Logf("selected source=%s sourceID=%s lines=%d verbatim=%v translated=%d elapsed=%v", result.Source, result.SourceID, len(result.Lines), result.Verbatim, translated, time.Since(start).Round(time.Millisecond))
			if result.Source != QQMusic || result.SourceID != song.id || !result.Verbatim || translated == 0 {
				t.Error("expected QQ word timing and translation for reported song")
			}
			if song.metadata.Title == "Mukanjyo (Acoustic)" && translated != len(result.Lines) {
				t.Error("expected the complete QQ Acoustic translation despite timestamp differences")
			}
		})
	}
}

// The production envelope parser handles the reported live QRC and translation payloads.
func TestQQLiveDirectPayloads(t *testing.T) {
	if os.Getenv("LIVE") != "1" {
		t.Skip("set LIVE=1 for QQ HTTPS diagnostics")
	}
	for _, song := range reportedQQSongs()[:2] {
		t.Run(song.metadata.Title, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), budget)
			defer cancel()
			b, err := qqRequest(ctx, qqHTTP, "POST", "https://c.y.qq.com/qqmusic/fcgi-bin/lyric_download.fcg", url.Values{"version": {"15"}, "miniversion": {"82"}, "lrctype": {"4"}, "musicid": {song.id}})
			if err != nil {
				t.Fatal(err)
			}
			orig, trans, err := decodeQQXML(ctx, b)
			if err != nil {
				t.Fatal(err)
			}
			lines := parseQRC(orig)
			trs := parseQRC(trans)
			if len(trs) == 0 {
				trs = lyrics.Build(trans, "", "")
			}
			if !usableLines(lines) || len(trs) == 0 {
				t.Fatal("payload missing valid QRC or translation")
			}
			exact, near := 0, 0
			for _, line := range lines {
				best := maxLyricTime
				for _, translation := range trs {
					best = min(best, absDuration(line.At-translation.At))
				}
				if best == 0 {
					exact++
				}
				if best < 10*time.Millisecond {
					near++
				}
			}
			t.Logf("direct id=%s QRC=%d translation=%d exactTimeMatches=%d within10ms=%d", song.id, len(lines), len(trs), exact, near)
			if near != len(lines) {
				t.Error("translation needs more than sub-centisecond matching")
			}
		})
	}
}
