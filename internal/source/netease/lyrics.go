package netease

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"milkfrog-music/internal/source"
)

var (
	lrcTag  = regexp.MustCompile(`^\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	yrcLine = regexp.MustCompile(`^\[(\d+),(\d+)\](.*)$`)
	yrcWord = regexp.MustCompile(`\((\d+),(\d+),-?\d+\)([^()]*)`)
)

// parseLyrics prefers word-timed YRC when NetEase has it, and falls back to
// the older line-timed LRC. Translation lines are matched by their start
// time, allowing for LRC's centisecond precision against YRC's milliseconds.
func parseLyrics(lrc, translation, yrc string) []source.LyricLine {
	lines := parseYRC(yrc)
	if len(lines) == 0 {
		lines = parseLRC(lrc)
	}
	if len(lines) == 0 {
		return nil
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Start < lines[j].Start })
	for i := range lines {
		if lines[i].End == 0 && i+1 < len(lines) {
			lines[i].End = lines[i+1].Start
		}
	}
	translations := parseLRC(translation)
	for i := range lines {
		lines[i].Translation = translationAt(lines[i].Start, translations)
	}
	return lines
}

func parseLRC(text string) []source.LyricLine {
	var lines []source.LyricLine
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if line == "" {
			continue
		}
		var stamps []time.Duration
		rest := line
		for {
			m := lrcTag.FindStringSubmatch(rest)
			if m == nil {
				break
			}
			stamps = append(stamps, lrcTime(m[1], m[2], m[3]))
			rest = rest[len(m[0]):]
		}
		if len(stamps) == 0 {
			continue
		}
		content := strings.TrimSpace(rest)
		if content == "" {
			continue
		}
		for _, start := range stamps {
			lines = append(lines, source.LyricLine{Start: start, Text: content})
		}
	}
	return lines
}

func lrcTime(minutes, seconds, fraction string) time.Duration {
	m, _ := strconv.Atoi(minutes)
	s, _ := strconv.Atoi(seconds)
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second + lrcFraction(fraction)
}

func lrcFraction(fraction string) time.Duration {
	if fraction == "" {
		return 0
	}
	if len(fraction) > 3 {
		fraction = fraction[:3]
	}
	n, _ := strconv.Atoi(fraction)
	switch len(fraction) {
	case 1:
		return time.Duration(n) * 100 * time.Millisecond
	case 2:
		return time.Duration(n) * 10 * time.Millisecond
	default:
		return time.Duration(n) * time.Millisecond
	}
}

func parseYRC(text string) []source.LyricLine {
	var lines []source.LyricLine
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		m := yrcLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		start := millis(m[1])
		duration := millis(m[2])
		body := m[3]
		var words []source.LyricWord
		var content strings.Builder
		for _, w := range yrcWord.FindAllStringSubmatch(body, -1) {
			wordStart := millis(w[1])
			wordEnd := wordStart + millis(w[2])
			words = append(words, source.LyricWord{Start: wordStart, End: wordEnd, Text: w[3]})
			content.WriteString(w[3])
		}
		if len(words) == 0 {
			plain := strings.TrimSpace(body)
			if plain == "" {
				continue
			}
			content.WriteString(plain)
		}
		lines = append(lines, source.LyricLine{Start: start, End: start + duration, Text: content.String(), Words: words})
	}
	return lines
}

func millis(s string) time.Duration {
	n, _ := strconv.ParseInt(s, 10, 64)
	return time.Duration(n) * time.Millisecond
}

func translationAt(start time.Duration, translations []source.LyricLine) string {
	best := ""
	bestDelta := 120 * time.Millisecond
	for _, t := range translations {
		delta := t.Start - start
		if delta < 0 {
			delta = -delta
		}
		if delta <= bestDelta {
			best, bestDelta = t.Text, delta
		}
	}
	return best
}

func lyricFlags(lines []source.LyricLine) (hasTranslation, hasWordTiming bool) {
	for _, line := range lines {
		if line.Translation != "" {
			hasTranslation = true
		}
		if len(line.Words) > 0 {
			hasWordTiming = true
		}
	}
	return hasTranslation, hasWordTiming
}
