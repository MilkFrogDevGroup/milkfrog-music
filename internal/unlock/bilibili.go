package unlock

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"milkfrog-music/internal/source/bilibili"
)

const SourceBilibili = "bilibili"

var biliOtherVersion = regexp.MustCompile(`(?i)鼓谱|鼓譜|乐谱|樂譜|曲[谱譜]|吉他[谱譜]|钢琴谱|鋼琴譜|[简簡][谱譜]|扒[谱譜]|五线谱|五線譜|教学|教學|教程|伴奏|翻唱|翻弹|翻彈|演奏|弹唱|混剪|剪辑|片段|纯人声|提取人声|消音|空耳|串烧|变调|升调|降调|慢速|加速|无鼓|跟唱|翻跳|音游|填词|改编|翻奏|\b(?:reaction|demo|tutorial|sheet[ -]*music|drum[ -]*(?:score|tab)|tv[ ._-]*(?:size|ver)|short[ ._-]*ver)\b`)

func biliDuration(raw string) int {
	n := 0
	for _, s := range strings.Split(raw, ":") {
		v, err := strconv.Atoi(s)
		if err != nil || v < 0 || v > 86400 || n > 86400 {
			return 0
		}
		n = n*60 + v
	}
	return n
}
func biliTitle(q Query, title string) bool {
	if biliOtherVersion.MatchString(title) {
		return false
	}
	for _, v := range youtubeVersions {
		if v.MatchString(title) && !v.MatchString(q.Name) {
			return false
		}
	}
	clean := func(s string) string {
		s = letters(strings.ToUpper(s))
		if !strings.ContainsFunc(s, kanaOrHangul) && !strings.ContainsFunc(q.Name, kanaOrHangul) {
			s = hanKey(s)
		}
		return s
	}
	want := clean(stripBrackets(q.Name))
	got := clean(title)
	if want == "" {
		want = clean(q.Name)
	}
	return want != "" && strings.Contains(got, want)
}
func biliRank(q Query, results []bilibili.Video) []bilibili.Video {
	var hits []bilibili.Video
	for _, v := range results {
		if v.BVID == "" || !biliTitle(q, v.Title) {
			continue
		}
		duration := time.Duration(biliDuration(v.Duration)) * time.Second
		if duration > 0 && q.Duration > 0 && duration+6*time.Second < q.Duration {
			continue
		}
		// A missing part count may hide a collection. Verify it against view.pages.
		if pages, _ := v.Page.Int64(); pages == 1 && q.Duration > 0 && duration > q.Duration+6*time.Second {
			continue
		}
		hits = append(hits, v)
	}
	score := func(v bilibili.Video) int {
		n := 0
		if artistScore(q.Artists, v.Title+" "+v.Author) >= .7 {
			n += 2
		}
		if strings.Contains(v.Title, "官方") || strings.Contains(v.Author, "官方") {
			n++
		}
		return n
	}
	slices.SortStableFunc(hits, func(a, b bilibili.Video) int { return score(b) - score(a) })
	return hits
}
func biliPart(q Query, v bilibili.Video, parts []bilibili.Part) (bilibili.Part, bool) {
	for _, part := range parts {
		if part.CID <= 0 || part.Duration <= 0 || !biliTitle(q, v.Title+" "+part.Part) {
			continue
		}
		if len(parts) > 1 && !biliTitle(q, part.Part) {
			continue
		}
		diff := absDuration(time.Duration(part.Duration)*time.Second - q.Duration)
		if q.Duration > 0 && diff > 6*time.Second {
			continue
		}
		if (q.Duration <= 0 || diff > 3*time.Second) && artistScore(q.Artists, v.Title+" "+v.Author+" "+part.Part) < .7 {
			continue
		}
		return part, true
	}
	return bilibili.Part{}, false
}
func findBilibili(ctx context.Context, q Query, opts Options) (*Stream, error) {
	if strings.TrimSpace(q.Name) == "" || len(q.Artists) == 0 {
		return nil, ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, 24*time.Second)
	defer cancel()
	if opts.Progress != nil {
		opts.Progress("正在搜索哔哩哔哩音源…")
	}
	keyword := strings.TrimSpace(q.Name + " " + q.Artists[0])
	results, err := bilibili.Default.Search(ctx, keyword)
	if err != nil {
		return nil, err
	}
	hits := biliRank(q, results)
	if opts.Trace != nil {
		opts.Trace("stage=search-result results=%d candidates=%d", len(results), len(hits))
	}
	for _, v := range hits[:min(4, len(hits))] {
		parts, err := bilibili.Default.Parts(ctx, v.BVID)
		if err != nil {
			if errors.Is(err, bilibili.ErrLogin) || errors.Is(err, bilibili.ErrVerify) || ctx.Err() != nil {
				return nil, err
			}
			continue
		}
		part, ok := biliPart(q, v, parts)
		if !ok {
			continue
		}
		path, size, br, err := bilibili.Default.Audio(ctx, v.BVID, part, opts.Dir, opts.CheckM4A, opts.Progress)
		if err == nil {
			return &Stream{Path: path, Size: size, Bitrate: br, Level: "higher", Source: SourceBilibili, Type: "m4a"}, nil
		}
		if !errors.Is(err, bilibili.ErrUnavailable) {
			return nil, err
		}
	}
	return nil, ErrNotFound
}
