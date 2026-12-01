package unlock

import (
	_ "embed"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/unicode/norm"
)

//go:embed opencc/TSCharacters.txt
var youtubeHanDictionary string

var youtubeHanForms, youtubeSimplifiedHints = func() (map[rune]rune, map[rune]bool) {
	forms, simplified := make(map[rune]rune), make(map[rune]bool)
	for line := range strings.SplitSeq(youtubeHanDictionary, "\n") {
		key, values, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "\t")
		if !ok || utf8.RuneCountInString(key) != 1 {
			continue
		}
		first, _, _ := strings.Cut(values, " ")
		if utf8.RuneCountInString(first) != 1 {
			continue
		}
		from, _ := utf8.DecodeRuneInString(key)
		to, _ := utf8.DecodeRuneInString(first)
		if from != to {
			forms[from] = to
			simplified[to] = true
		}
	}
	// Some traditional inputs are already used as simplified forms of other
	// characters, e.g. 壞 → 坏, 坏 → 坯. Keep the simplified side stable.
	hints := make(map[rune]bool)
	encoder := japanese.ShiftJIS.NewEncoder()
	for r := range simplified {
		delete(forms, r)
		if _, err := encoder.String(string(r)); err != nil {
			hints[r] = true
		}
	}
	return forms, hints
}()

func youtubeHanKey(s string) string {
	return strings.Map(func(r rune) rune {
		if key, ok := youtubeHanForms[r]; ok {
			return key
		}
		return r
	}, s)
}

// Only the requested title can opt into folding. Rare kanji in an artist name
// (e.g. 𠮷) or a candidate written in Chinese aren't evidence of a Chinese song.
func youtubeCanFoldHan(q Query, e ytEntry, topicCredits string) bool {
	language, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(e.Language)), "-")
	language, _, _ = strings.Cut(language, "_")
	switch language {
	case "ja", "jpn", "ko", "kor":
		return false
	}
	isKanaOrHangul := func(r rune) bool {
		return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
	}
	query := norm.NFKC.String(q.keyword())
	result := norm.NFKC.String(e.Title + " " + e.Channel + " " + e.Uploader + " " + topicCredits)
	if strings.ContainsFunc(query, isKanaOrHangul) || strings.ContainsFunc(result, isKanaOrHangul) {
		return false
	}
	// Look for common Chinese pronouns/questions in either script, or a
	// simplified form outside the common Japanese repertoire. Shared Han
	// and unsupported old/rare kanji alone are ambiguous: leave them alone.
	return strings.ContainsFunc(norm.NFKC.String(q.Name), func(r rune) bool {
		return strings.ContainsRune("你妳您吗嗎", r) || youtubeSimplifiedHints[r]
	})
}

// youtubeTopicCredits reads the credits attached to a Topic track, never an
// arbitrary artist mention in the description. Flat search can squash the
// lines, including the one break between the artists and a self-titled album.
func youtubeTopicCredits(e ytEntry) string {
	if !strings.HasSuffix(e.Channel, " - Topic") && !strings.HasSuffix(e.Uploader, " - Topic") {
		return ""
	}
	desc := strings.TrimSpace(e.Description)
	if !strings.HasPrefix(desc, "Provided to YouTube by ") {
		return ""
	}
	credit, _, end := strings.Cut(desc, "℗")
	_, credit, title := strings.Cut(credit, e.Title)
	credit, dot := strings.CutPrefix(strings.TrimSpace(credit), "·")
	if !end || !title || !dot {
		return ""
	}
	line, _, multiline := strings.Cut(credit, "\n")
	if !multiline {
		var selfTitled bool
		line, selfTitled = strings.CutSuffix(strings.TrimSpace(line), e.Title)
		if !selfTitled {
			return "" // Can't separate the artists from the album title.
		}
	}
	return strings.ReplaceAll(strings.TrimSpace(line), "·", "、")
}
