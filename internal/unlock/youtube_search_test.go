package unlock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

type youtubeFixture struct {
	Name     string
	Artists  []string
	Duration float64
	Keyword  string
	WantID   string
	Entries  []ytEntry
}

func youtubeFixtures(t *testing.T) []youtubeFixture {
	t.Helper()
	b, err := os.ReadFile("testdata/youtube-search.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []youtubeFixture
	if err = json.Unmarshal(b, &fixtures); err != nil {
		t.Fatal(err)
	}
	return fixtures
}

// These real failed searches must reach a valid candidate without dropping
// artist/version checks or changing the original metadata used by playback.
func TestYouTubeProgressiveSearchRegression(t *testing.T) {
	for _, f := range youtubeFixtures(t) {
		t.Run(f.Name, func(t *testing.T) {
			q := Query{Name: f.Name, Artists: f.Artists, Duration: time.Duration(f.Duration * float64(time.Second))}
			var calls []string
			lookup := func(ctx context.Context, keyword, lang string) ([]ytEntry, error) {
				if lang != "ja" && lang != "zh-CN" {
					t.Errorf("language=%q", lang)
				}
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > youtubeQueryTimeout {
					t.Error("unbounded query")
				}
				calls = append(calls, keyword)
				if keyword == f.Keyword {
					return f.Entries, nil
				}
				return nil, nil
			}
			found, err := (ytDlp{}).searchWith(context.Background(), q, lookup)
			if err != nil || len(found) == 0 {
				t.Fatalf("found=%v err=%v calls=%v", found, err, calls)
			}
			if found[0].id != "https://www.youtube.com/watch?v="+f.WantID {
				t.Fatalf("wrong candidate: %+v", found)
			}
			if calls[len(calls)-1] != f.Keyword {
				t.Fatalf("queries=%v", calls)
			}
			for _, c := range found {
				if strings.Contains(strings.ToLower(c.name), "cover") {
					t.Fatalf("cover accepted: %+v", c)
				}
			}
			if q.Name != f.Name || q.Duration != time.Duration(f.Duration*float64(time.Second)) {
				t.Fatal("query mutated")
			}
		})
	}
}

// A simplified search must reject same-name artists, wrong versions, and
// invalid lengths; ordinary words containing LIVE must remain playable.
func TestYouTubeMatchingSafety(t *testing.T) {
	q := Query{Name: "ALIVE feat. Guest", Artists: []string{"Artist", "Guest"}, Duration: 200 * time.Second}
	for _, tc := range []struct {
		name, title, channel string
		duration             float64
		broad, want          bool
	}{
		{"featured-prefix", "[feat. Guest] ALIVE / Artist", "Artist", 200, false, true},
		{"case-insensitive-artist", "ARTIST / ALIVE", "Artist", 200, false, true},
		{"title-only-identified", "ALIVE", "Artist", 200, true, true},
		{"title-only-wrong-artist", "ALIVE", "Stranger", 200, true, false},
		{"title-only-no-channel", "ALIVE", "", 200, true, false},
		{"live", "ALIVE (Live)", "Artist", 200, false, false},
		{"cover", "ALIVE covered by Someone", "Artist", 200, false, false},
		{"japanese-cover", "ALIVE 弾いてみた", "Artist", 200, false, false},
		{"remix", "ALIVE remix", "Artist", 200, false, false},
		{"reversed", "ALIVE 逆再生", "Artist", 200, false, false},
		{"karaoke", "ALIVE カラオケ", "Artist", 200, false, false},
		{"wrong-duration", "ALIVE", "Artist", 260, false, false},
		{"zero-duration", "ALIVE", "Artist", 0, false, false},
		{"nan-duration", "ALIVE", "Artist", math.NaN(), false, false},
		{"infinite-duration", "ALIVE", "Artist", math.Inf(1), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, reason := matchYouTube(q, ytEntry{Title: tc.title, Channel: tc.channel, Duration: tc.duration}, tc.broad)
			if got := reason == "accepted"; got != tc.want {
				t.Fatalf("accepted=%v reason=%s", got, reason)
			}
		})
	}
	// Having one requested version marker cannot authorize other versions.
	q.Name = "ALIVE (Live)"
	if _, ok := scoreYouTube(q, ytEntry{Title: "ALIVE", Channel: "Artist", Duration: 200}); ok {
		t.Fatal("studio version accepted for live request")
	}
	q.Name = "ALIVE (Remix)"
	if _, ok := scoreYouTube(q, ytEntry{Title: "ALIVE (Live Remix)", Channel: "Artist", Duration: 200}); ok {
		t.Fatal("live remix accepted")
	}
	for _, q := range []Query{{Name: "ALIVE", Duration: 200 * time.Second}, {Name: "ALIVE", Artists: []string{"Artist"}}} {
		if _, reason := matchYouTube(q, ytEntry{Title: "ALIVE", Channel: "Artist", Duration: 200}, true); reason == "accepted" {
			t.Fatal("broad search accepted missing identity")
		}
	}
}

// YouTube's Traditional title and Topic credits used to miss the Simplified request.
func TestYouTubeChineseScriptMatch(t *testing.T) {
	q := Query{Name: "你不是一个人", Artists: []string{"张信哲", "薛之谦"}, Duration: 264369 * time.Millisecond}
	topic := ytEntry{
		ID: "H-vCa-tHNeY", Title: "你不是一個人", Duration: 265, Channel: "Jeff Chang - Topic",
		Description: "Provided to YouTube by YOYOROCK 你不是一個人· 張信哲· 薛之謙你不是一個人℗ 潮水音樂有限公司",
	}
	var calls []string
	found, err := (ytDlp{}).searchWith(context.Background(), q, func(_ context.Context, key, _ string) ([]ytEntry, error) {
		calls = append(calls, key)
		if len(calls) == 1 {
			return []ytEntry{{ID: topic.ID, Title: topic.Title, Duration: 265}}, nil
		}
		return []ytEntry{topic}, nil
	})
	if err != nil || len(found) != 1 || found[0].name != topic.Title || !strings.HasSuffix(found[0].id, "="+topic.ID) {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if len(calls) != 2 || calls[0] != "你不是一个人 张信哲 薛之谦" || calls[1] != "你不是一个人 张信哲" {
		t.Fatalf("conversion changed the search terms or skipped credit verification: %v", calls)
	}
	if _, ok := scoreCandidate(q, candidate{name: topic.Title, artist: "張信哲", duration: 265 * time.Second}); ok {
		t.Fatal("the general (Kuwo) matcher also folded the title")
	}
	traditional := Query{Name: topic.Title, Artists: []string{"張信哲", "薛之謙"}, Duration: q.Duration}
	if _, ok := scoreYouTube(traditional, ytEntry{Title: q.Name, Channel: q.Artists[0], Duration: topic.Duration}); !ok {
		t.Fatal("Traditional requests should also match Simplified results")
	}
}

// The Chinese fallback must not substitute a different artist, version, or duration for the original song.
func TestYouTubeChineseScriptMatchRequiresEvidence(t *testing.T) {
	q := Query{Name: "你不是一个人", Artists: []string{"张信哲", "薛之谦"}, Duration: 264369 * time.Millisecond}
	for _, e := range []ytEntry{
		{Title: "你不是一個人", Channel: "Another artist", Duration: 265},
		{Title: "你不是一個人", Channel: "Another artist", Duration: 265, Description: "張信哲 · 薛之謙 original"},
		{Title: "你不是一個人", Channel: "Another artist", Duration: 265, Description: "Provided to YouTube by distributor 你不是一個人· 張信哲你不是一個人℗ Label"},
		{Title: "你不是一個人", Channel: "Another artist - Topic", Duration: 265, Description: "Provided to YouTube by distributor 你不是一個人· Other album by 張信哲℗ Label"},
		{Title: "你不是一個人 (伴奏)", Channel: "張信哲", Duration: 265},
		{Title: "你不是一個人 (純音樂)", Channel: "張信哲", Duration: 265},
		{Title: "你不是一個人", Channel: "張信哲", Duration: 278},
	} {
		if _, ok := scoreYouTube(q, e); ok {
			t.Fatalf("accepted an unverified source: %+v", e)
		}
	}
}

// Kana, explicit language metadata, and ambiguous all-kanji Japanese must keep the original matcher.
func TestYouTubeChineseScriptMatchLeavesJapaneseAlone(t *testing.T) {
	for _, tc := range []struct {
		name, title, artist, channel, lang string
	}{
		{"櫻色", "樱色", "𠮷田美奈子", "𠮷田美奈子", ""}, // rare kanji in the artist name
		{"舊都", "旧都", "山田一郎", "山田一郎", ""},   // all kanji, no Chinese evidence
		{"你不是一个人 (ﾒﾛﾃﾞｨ)", "你不是一個人", "張信哲", "張信哲", ""},
		{"你不是一个人", "你不是一個人", "張信哲", "張信哲の音楽", ""},
		{"你不是一个人", "你不是一個人", "張信哲", "張信哲", "ja-JP"},
		{"你不是一个人", "你不是一個人", "張信哲", "張信哲", "jpn"},
	} {
		q := Query{Name: tc.name, Artists: []string{tc.artist}, Duration: 200 * time.Second}
		e := ytEntry{Title: tc.title, Channel: tc.channel, Language: tc.lang, Duration: 200}
		if _, ok := scoreYouTube(q, e); ok {
			t.Fatalf("script folding permitted for %+v", tc)
		}
		// Exact matches still work for these same language/script inputs.
		e.Title = q.Name
		if _, ok := scoreYouTube(q, e); !ok {
			t.Fatalf("normal match failed for %+v", tc)
		}
	}
}

// Retries share cancellation, preserve actual search failures, retain partial
// results, and never run simpler queries after the first acceptable result.
func TestYouTubeSearchFailureAndCancellation(t *testing.T) {
	q := Query{Name: "Song feat. Guest", Artists: []string{"Artist", "Guest"}, Duration: 200 * time.Second}
	good := ytEntry{ID: "public-video", Title: "Song / Artist", Duration: 200, Channel: "Artist"}
	for _, tc := range []string{"cancel", "deadline", "failure", "partial", "deduplicate", "miss"} {
		t.Run(tc, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			failure := errors.New("private tool error must not enter logs")
			var log strings.Builder
			y := ytDlp{trace: func(format string, args ...any) { fmt.Fprintf(&log, format+"\n", args...) }}
			found, err := y.searchWith(ctx, q, func(_ context.Context, _, _ string) ([]ytEntry, error) {
				calls++
				switch tc {
				case "cancel":
					cancel()
					return []ytEntry{good}, nil
				case "deadline":
					return nil, context.DeadlineExceeded
				case "failure":
					if calls == 1 {
						return nil, failure
					}
					return nil, nil
				case "partial":
					return []ytEntry{good}, failure
				case "miss":
					return []ytEntry{{ID: "other", Title: "Different song", Duration: 200}}, nil
				default:
					return []ytEntry{good, good}, nil
				}
			})
			switch tc {
			case "cancel":
				if !errors.Is(err, context.Canceled) || calls != 1 || len(found) != 0 {
					t.Fatalf("calls=%d found=%v err=%v", calls, found, err)
				}
			case "deadline":
				if !errors.Is(err, context.DeadlineExceeded) || calls != 3 {
					t.Fatalf("calls=%d err=%v", calls, err)
				}
			case "miss":
				if !errors.Is(err, ErrYouTubeNoMatch) || !errors.Is(err, ErrNotFound) || calls != 3 || len(found) != 0 {
					t.Fatalf("calls=%d found=%v err=%v", calls, found, err)
				}
			case "failure":
				if !errors.Is(err, failure) || calls != 3 {
					t.Fatalf("calls=%d err=%v", calls, err)
				}
			default:
				if err != nil || calls != 1 || len(found) != 1 {
					t.Fatalf("calls=%d found=%v err=%v", calls, found, err)
				}
			}
			if strings.Contains(log.String(), "private tool") || strings.Contains(log.String(), good.ID) || strings.Contains(log.String(), "https://") {
				t.Fatalf("unsafe diagnostics: %s", log.String())
			}
		})
	}
}

// Identical query variants are not repeated, and simplifying the title keeps
// version labels so a requested live/remix version remains distinguishable.
func TestYouTubeQueryIdentity(t *testing.T) {
	q := Query{Name: "Song (Live) feat. Guest", Artists: []string{"Artist", "Guest"}}
	queries := youtubeQueries(q)
	if len(queries) != 3 || queries[1].keyword != "Song (Live) Artist" || queries[2].keyword != "Song (Live)" {
		t.Fatalf("queries=%v", queries)
	}
	if got := youtubeQueries(Query{Name: "Song", Artists: []string{"Artist"}}); len(got) != 2 {
		t.Fatalf("duplicate searches: %v", got)
	}
	if got := youtubeQueries(Query{Name: "Song"}); len(got) != 1 {
		t.Fatalf("duplicate searches: %v", got)
	}
	if got := youtubeQueries(Query{Name: "  "}); len(got) != 0 {
		t.Fatalf("blank searches: %v", got)
	}
}

// Explicit online smoke test exercises the three failed songs through the
// actual installed yt-dlp; download checks are opt-in to avoid fetching media.
func TestYouTubeSearchRegressionLive(t *testing.T) {
	if os.Getenv("LIVE") != "1" {
		t.Skip("set LIVE=1 to contact YouTube")
	}
	bin := YtDlpPath()
	if bin == "" {
		t.Fatal("yt-dlp not found")
	}
	for _, f := range youtubeFixtures(t) {
		t.Run(f.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			y := ytDlp{bin: bin, direct: DesktopDirectAudio, dir: t.TempDir(), trace: t.Logf}
			q := Query{Name: f.Name, Artists: f.Artists, Duration: time.Duration(f.Duration * float64(time.Second))}
			found, err := y.search(ctx, q)
			if err != nil || len(found) == 0 {
				t.Fatalf("candidates=%d err_type=%T", len(found), err)
			}
			t.Logf("matched=%d duration=%s", len(found), found[0].duration)
			if os.Getenv("LIVE_DOWNLOAD") != "1" {
				return
			}
			st, err := find(ctx, q, "exhigh", []source{y})
			if err != nil {
				t.Fatalf("download err_type=%T", err)
			}
			b, err := os.ReadFile(st.Path)
			if err != nil || len(b) < 100<<10 || !isMP3(b[:min(4, len(b))]) {
				t.Fatalf("invalid mp3: bytes=%d err=%v", len(b), err)
			}
			t.Logf("downloaded mp3 bytes=%d", len(b))
		})
	}
}
