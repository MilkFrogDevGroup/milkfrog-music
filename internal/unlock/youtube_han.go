package unlock

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Only the requested title can opt into folding. Rare kanji in an artist name
// (e.g. 𠮷) or a candidate written in Chinese aren't evidence of a Chinese song.
func youtubeCanFoldHan(q Query, e ytEntry, topicCredits string) bool {
	language, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(e.Language)), "-")
	language, _, _ = strings.Cut(language, "_")
	switch language {
	case "ja", "jpn", "ko", "kor":
		return false
	}
	query := norm.NFKC.String(q.keyword())
	result := norm.NFKC.String(e.Title + " " + e.Channel + " " + e.Uploader + " " + topicCredits)
	if strings.ContainsFunc(query, kanaOrHangul) || strings.ContainsFunc(result, kanaOrHangul) {
		return false
	}
	// Look for common Chinese pronouns/questions in either script, or a
	// simplified form outside the common Japanese repertoire. Shared Han
	// and unsupported old/rare kanji alone are ambiguous: leave them alone.
	return strings.ContainsFunc(norm.NFKC.String(q.Name), chineseHint)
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
